// web/src/smells.js
// The Smells tab of the right inspector: a catalog of code smells (category -> smell)
// read from ~/.px0/data/catalog/CodeSmellCatalog.md. Tick smells and press Detect: the
// server runs one detector per smell on the open file (STATIC and LSP answer at once,
// LLM runs an agent thread) and the answers fill the Results box. Fix opens an unsent
// thread with the findings and the file, so you pick the harness and model and press Send.
import { $, esc, S, doc_, api, apiPostJson } from './state.js';
import { on } from './bus.js';
import { showToast } from './ui.js';
import { draftThread } from './thread.js';
import { jumpToSourceLine } from './tabs.js';
import { filterCatalog } from './refactor-filter.js';
import { placeholders } from './refactor.js';
import { firstInspectorTab, setRightInspectorTab, fitInspectorTabs } from './inspector.js';
import { CODEGROK_KEYS, isCodeGrokFeatureEnabled } from './codegrok-features.js';

const PREVIEW_CHARS = 110;
const POLL_MS = 1500;

const sm = {
  cats: [],
  loaded: false,
  query: '',
  checked: new Set(),   // smell ids
  edits: new Map(),     // 'id|name' -> value typed in a placeholder box
  results: new Map(),   // smell id -> result from the server
  resultPath: '',       // the file the results are for
  running: false,       // a Detect request is in flight
  polls: new Map(),     // thread id -> timer
};

const pane = () => $('#pane-right-smells');
const paneActive = () => !!pane()?.classList.contains('active');
const allSmells = () => sm.cats.flatMap(c => c.smells);
const tagClass = d => 'sm-tag sm-tag-' + String(d || '').toLowerCase();

/* The catalog in the shape filterCatalog expects: its strategies are our smells. */
const asFilterable = cats => cats.map(c => ({ ...c, strategies: c.smells.map(s => ({ ...s, summary: (s.summary || '') + ' ' + s.detector, prompt: s.detector === 'LLM' ? '' : s.prompt })) }));
const filteredSmells = () => filterCatalog(asFilterable(sm.cats), sm.query).map(c => ({ name: c.name, smells: c.strategies }));
const visibleIds = () => filteredSmells().flatMap(c => c.smells.map(s => s.id));

function preview(text) {
  const flat = text.replace(/\{(\w+):([^}]*)\}/g, '$2').replace(/\s+/g, ' ').trim();
  return flat.length > PREVIEW_CHARS ? flat.slice(0, PREVIEW_CHARS).trimEnd() + '…' : flat;
}

function drawTarget() {
  const el = $('#sm-target');
  if (!el) return;
  const d = doc_();
  el.textContent = d && d.path ? d.path : 'No file open';
}

function paramValues(id) {
  const out = {};
  const s = allSmells().find(x => x.id === id);
  if (!s) return out;
  for (const p of placeholders(s.prompt)) {
    const v = sm.edits.get(id + '|' + p.name);
    if (v !== undefined && v.trim() !== '') out[p.name] = v.trim();
  }
  return out;
}

function drawList() {
  const list = $('#sm-list');
  if (!list) return;
  list.querySelectorAll('.rf-param-in').forEach(i => sm.edits.set(i.closest('.sm-item').dataset.id + '|' + i.dataset.name, i.value));
  if (!sm.cats.length) {
    list.innerHTML = '<div class="hint">No smells yet. Use the pencil to edit the catalog, then reload.</div>';
    drawToolbar();
    return;
  }
  const shown = filteredSmells();
  if (!shown.length) {
    list.innerHTML = '<div class="hint">No smell matches "<b>' + esc(sm.query) + '</b>".</div>';
    drawToolbar();
    return;
  }
  let html = '';
  for (const c of shown) {
    html += '<div class="rf-cat">' + esc(c.name) + '</div>';
    for (const s of c.smells) {
      const id = esc(s.id);
      const phs = placeholders(s.prompt);
      html += '<div class="rf-item sm-item' + (sm.checked.has(s.id) ? ' sel' : '') + '" data-id="' + id + '" title="' + esc(s.detector === 'LLM' ? s.summary : s.prompt) + '">' +
        '<input type="checkbox" class="rf-radio sm-check" aria-label="' + esc(s.name) + '"' + (sm.checked.has(s.id) ? ' checked' : '') + '>' +
        '<div class="rf-body"><div class="rf-name">' + esc(s.name) + ' <span class="' + tagClass(s.detector) + '">' + esc(s.detector) + '</span></div>' +
        (s.summary ? '<div class="rf-sum">' + esc(s.summary) + '</div>' : '') +
        (s.detector === 'LLM' ? '' : '<div class="rf-prompt">' + esc(preview(s.prompt)) + '</div>');
      if (phs.length) {
        html += '<div class="rf-params">';
        for (const p of phs) {
          html += '<label class="rf-param"><span>' + esc(p.name.replace(/_/g, ' ')) + '</span>' +
            '<input type="text" class="rf-param-in" data-name="' + esc(p.name) + '" value="' + esc(sm.edits.get(s.id + '|' + p.name) ?? p.def) + '" spellcheck="false"></label>';
        }
        html += '</div>';
      }
      html += '</div></div>';
    }
  }
  list.innerHTML = html;
  drawToolbar();
}

function drawToolbar() {
  const ids = visibleIds();
  const n = ids.filter(id => sm.checked.has(id)).length;
  const all = $('#sm-all');
  if (all) {
    all.checked = ids.length > 0 && n === ids.length;
    all.indeterminate = n > 0 && n < ids.length;
    all.disabled = !ids.length;
  }
  const count = $('#sm-count');
  if (count) count.textContent = sm.checked.size ? sm.checked.size + ' selected' : '';
  const btn = $('#sm-detect');
  if (btn) {
    btn.disabled = sm.running || !sm.checked.size;
    btn.textContent = sm.running ? 'Detecting…' : 'Detect';
  }
}

const STATUS = {
  present: ['YES', 'sm-yes'], absent: ['NO', 'sm-no'], unavailable: ['N/A', 'sm-na'],
  error: ['ERR', 'sm-err'], running: ['…', 'sm-run'],
};

function drawResults() {
  const box = $('#sm-results');
  if (!box) return;
  const rows = allSmells().filter(s => sm.results.has(s.id));
  box.hidden = !rows.length;
  if (!rows.length) return;
  const present = rows.filter(s => sm.results.get(s.id).status === 'present');
  $('#sm-result-head').textContent = 'Results · ' + sm.resultPath + ' · ' + present.length + ' of ' + rows.length + ' found';
  const fix = $('#sm-fix');
  if (fix) fix.disabled = !present.length;
  let html = '';
  for (const s of rows) {
    const r = sm.results.get(s.id);
    const [label, cls] = STATUS[r.status] || ['?', 'sm-na'];
    html += '<div class="sm-res" data-id="' + esc(s.id) + '"><div class="sm-res-head">' +
      '<span class="sm-badge ' + cls + '">' + label + '</span>' +
      '<span class="sm-res-name">' + esc(s.name) + '</span>' +
      '<span class="' + tagClass(s.detector) + '">' + esc(s.detector) + '</span>' +
      (r.status === 'present' ? '<button class="mini sm-fix-one" title="Fix this smell in a thread">Fix</button>' : '') +
      '</div><div class="sm-res-sum">' + esc(r.summary || '') + '</div>';
    for (const f of r.findings || []) {
      html += '<div class="sm-find" data-line="' + (f.line || '') + '">' +
        (f.line ? '<span class="sm-find-line">' + f.line + (f.end_line && f.end_line > f.line ? '-' + f.end_line : '') + '</span>' : '') +
        '<span>' + esc(f.message || '') + '</span></div>';
    }
    html += '</div>';
  }
  $('#sm-result-list').innerHTML = html;
}

export async function loadSmellCatalog(manual) {
  try {
    const j = await api('/api/smells/catalog');
    sm.cats = j.categories || [];
    sm.loaded = true;
    const ids = new Set(allSmells().map(s => s.id));
    sm.checked = new Set([...sm.checked].filter(id => ids.has(id)));
    drawList();
    if (manual) showToast('✓', 'Catalog reloaded');
  } catch (e) {
    if (!sm.loaded) $('#sm-list').innerHTML = '<div class="hint">Could not load the catalog: ' + esc(e.message) + '</div>';
    else showToast('!', e.message);
  }
}

function stopPolling() {
  sm.polls.forEach(t => clearTimeout(t));
  sm.polls.clear();
}

/* Waits for one LLM detector; its thread is visible in the Threads tab meanwhile. */
function poll(smellId, job) {
  const tick = async () => {
    sm.polls.delete(job);
    try {
      const j = await api('/api/smells/job', { id: job });
      sm.results.set(smellId, j.result);
      drawResults();
      if (j.result.status === 'running') sm.polls.set(job, setTimeout(tick, POLL_MS));
    } catch (e) {
      sm.results.set(smellId, { ...sm.results.get(smellId), status: 'error', summary: e.message, job: '' });
      drawResults();
    }
  };
  sm.polls.set(job, setTimeout(tick, POLL_MS));
}

async function detect() {
  const d = doc_();
  if (!d || !d.path) { showToast('!', 'Open a file first'); return; }
  const picked = allSmells().filter(s => sm.checked.has(s.id));
  if (!picked.length || sm.running) return;
  $('#sm-list').querySelectorAll('.rf-param-in').forEach(i => sm.edits.set(i.closest('.sm-item').dataset.id + '|' + i.dataset.name, i.value));
  stopPolling();
  sm.running = true;
  sm.results = new Map();
  sm.resultPath = d.path;
  for (const s of picked) sm.results.set(s.id, { id: s.id, name: s.name, detector: s.detector, status: 'running', summary: 'Running…' });
  drawToolbar();
  drawResults();
  try {
    const j = await apiPostJson('/api/smells/detect', {
      path: d.path,
      smells: picked.map(s => ({ id: s.id, params: paramValues(s.id) })),
    });
    for (const r of j.results) {
      sm.results.set(r.id, r);
      if (r.status === 'running' && r.job) poll(r.id, r.job);
    }
  } catch (e) {
    sm.results.clear();
    showToast('!', e.message, 6000);
  } finally {
    sm.running = false;
    drawToolbar();
    drawResults();
  }
}

/* The thread message for these present smells: what, where, and how to fix. */
function fixMessage(path, smells) {
  const parts = ['Fix the following code smells in `' + path + '` (the whole file is the context). Keep behavior unchanged.'];
  for (const s of smells) {
    const r = sm.results.get(s.id);
    let t = '\n## ' + s.name + ' (' + s.detector + ')\n';
    if (s.fix) t += 'Suggested fix: ' + s.fix + '\n';
    t += 'Findings:\n';
    for (const f of r.findings || []) {
      const at = f.line ? 'lines ' + f.line + (f.end_line && f.end_line > f.line ? '-' + f.end_line : '') + ': ' : '';
      t += '- ' + at + (f.message || '') + '\n';
    }
    parts.push(t.trimEnd());
  }
  return parts.join('\n');
}

function startFix(only) {
  const d = doc_();
  const present = allSmells().filter(s => sm.results.get(s.id)?.status === 'present' && (!only || s.id === only));
  if (!present.length) return;
  if (!d || d.path !== sm.resultPath) { showToast('!', 'Open ' + sm.resultPath + ' to fix it, or run Detect again'); return; }
  draftThread(fixMessage(d.path, present), { path: d.path, l1: 1, l2: Math.max(1, d.total || 1) });
}

function smSyncFeature() {
  const enabled = isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.smells);
  const tab = $('#tab-smells');
  if (tab) tab.hidden = !enabled;
  if (!enabled) {
    stopPolling();
    if (paneActive()) setRightInspectorTab(firstInspectorTab());
  }
  fitInspectorTabs();
}

export function initSmells() {
  const root = pane();
  if (!root) return;

  const load = () => {
    if (!isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.smells)) return;
    if (!sm.loaded) loadSmellCatalog(false);
    drawTarget();
  };
  on('smells:shown', load);
  on('codegrok:features-changed', smSyncFeature);
  smSyncFeature();
  on('tab:activated', () => { if (paneActive()) drawTarget(); });
  if (paneActive()) load();

  // Keep the editor selection alive while the pane is clicked; text boxes still take focus.
  root.addEventListener('mousedown', e => {
    if (!e.target.closest('input[type="text"], input[type="search"], input[type="checkbox"]')) e.preventDefault();
  });

  root.addEventListener('change', e => {
    if (e.target.id === 'sm-all') {
      for (const id of visibleIds()) e.target.checked ? sm.checked.add(id) : sm.checked.delete(id);
      drawList();
      return;
    }
    const item = e.target.closest('.sm-item');
    if (item && e.target.classList.contains('sm-check')) {
      e.target.checked ? sm.checked.add(item.dataset.id) : sm.checked.delete(item.dataset.id);
      item.classList.toggle('sel', e.target.checked);
      drawToolbar();
    }
  });

  root.addEventListener('click', e => {
    if (e.target.closest('input')) return;
    const fixOne = e.target.closest('.sm-fix-one');
    if (fixOne) { startFix(fixOne.closest('.sm-res').dataset.id); return; }
    const find = e.target.closest('.sm-find');
    if (find && find.dataset.line && doc_()?.path === sm.resultPath) { jumpToSourceLine(+find.dataset.line); return; }
    const item = e.target.closest('.sm-item');
    if (item && !e.target.closest('label')) item.querySelector('.sm-check').click();
  });

  $('#sm-q')?.addEventListener('input', e => { sm.query = e.target.value; drawList(); });
  $('#sm-detect')?.addEventListener('click', detect);
  $('#sm-fix')?.addEventListener('click', () => startFix(null));
  $('#sm-refresh')?.addEventListener('click', () => loadSmellCatalog(true));
  $('#sm-edit')?.addEventListener('click', async () => {
    try {
      await apiPostJson('/api/smells/open', {});
    } catch (e) {
      showToast('!', e.message, 6000);
    }
  });
}
