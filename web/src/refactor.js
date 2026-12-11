// web/src/refactor.js
// The Refactor tab of the right inspector: a two-level catalog (category -> strategy)
// read from ~/.px0/data/catalog/RefactorCatalog.md. Choosing a strategy opens an
// unsent thread anchored to the selection (or the open file) with the strategy's
// prompt already in the composer; the user picks harness and model and presses Send.
import { $, esc, S, doc_, api, apiPostJson } from './state.js';
import { on } from './bus.js';
import { showToast } from './ui.js';
import { getSelectedRangeInfo } from './selbar.js';
import { draftThread } from './thread.js';
import { filterCatalog } from './refactor-filter.js';
import { firstInspectorTab, setRightInspectorTab, fitInspectorTabs } from './inspector.js';
import { CODEGROK_KEYS, isCodeGrokFeatureEnabled } from './codegrok-features.js';

const PLACEHOLDER = /\{(\w+):([^}]*)\}/g;
const PREVIEW_CHARS = 110;

const rf = {
  cats: [],
  loaded: false,
  query: '',
  edits: new Map(), // placeholder values typed by the user, kept across redraws: 'id|name' -> value
  selected: null, // strategy id of the checked radio
  held: null,     // the editor selection as it was before the pane took focus
};

const pane = () => $('#pane-right-refactor');
const paneActive = () => !!pane()?.classList.contains('active');

/* Placeholders of a prompt, one per distinct name, in order of appearance. */
export function placeholders(prompt) {
  const seen = new Map();
  for (const m of prompt.matchAll(PLACEHOLDER)) if (!seen.has(m[1])) seen.set(m[1], m[2]);
  return Array.from(seen, ([name, def]) => ({ name, def }));
}

export function fillPrompt(prompt, values) {
  return prompt.replace(PLACEHOLDER, (_, name, def) => {
    const v = values[name];
    return v === undefined || v.trim() === '' ? def : v.trim();
  });
}

function preview(prompt) {
  const flat = prompt.replace(PLACEHOLDER, '$2').replace(/\s+/g, ' ').trim();
  return flat.length > PREVIEW_CHARS ? flat.slice(0, PREVIEW_CHARS).trimEnd() + '…' : flat;
}

/* What a strategy would act on right now: the selection, else the whole open file. */
function currentTarget() {
  const d = doc_();
  if (!d || !d.path) return null;
  const sel = rf.held && rf.held.path === d.path ? rf.held : null;
  if (sel) return { path: d.path, l1: sel.l1, l2: sel.l2, whole: false };
  return { path: d.path, l1: 1, l2: Math.max(1, d.total || 1), whole: true };
}

function drawTarget() {
  const el = $('#rf-target');
  if (!el) return;
  const t = currentTarget();
  if (!t) { el.textContent = 'No file open'; return; }
  el.textContent = t.path + (t.whole ? '' : ':' + (t.l1 === t.l2 ? t.l1 : t.l1 + '-' + t.l2));
}

function drawList() {
  const list = $('#rf-list');
  if (!list) return;
  list.querySelectorAll('.rf-param-in').forEach(i => rf.edits.set(i.closest('.rf-item').dataset.id + '|' + i.dataset.name, i.value));
  if (!rf.cats.length) {
    list.innerHTML = '<div class="hint">No strategies yet. Use the pencil to edit the catalog, then reload.</div>';
    return;
  }
  const shown = filterCatalog(rf.cats, rf.query);
  if (!shown.length) {
    list.innerHTML = '<div class="hint">No strategy matches "<b>' + esc(rf.query) + '</b>".</div>';
    return;
  }
  let html = '';
  for (const c of shown) {
    html += '<div class="rf-cat">' + esc(c.name) + '</div>';
    for (const s of c.strategies) {
      const id = esc(s.id);
      const phs = placeholders(s.prompt);
      html += '<div class="rf-item' + (rf.selected === s.id ? ' sel' : '') + '" data-id="' + id + '" title="' + esc(s.prompt) + '">' +
        '<input type="radio" name="rf-strategy" class="rf-radio" aria-label="' + esc(s.name) + '"' + (rf.selected === s.id ? ' checked' : '') + '>' +
        '<div class="rf-body"><div class="rf-name">' + esc(s.name) + '</div>' +
        (s.summary ? '<div class="rf-sum">' + esc(s.summary) + '</div>' : '') +
        '<div class="rf-prompt">' + esc(preview(s.prompt)) + '</div>';
      if (phs.length) {
        html += '<div class="rf-params">';
        for (const p of phs) {
          html += '<label class="rf-param"><span>' + esc(p.name.replace(/_/g, ' ')) + '</span>' +
            '<input type="text" class="rf-param-in" data-name="' + esc(p.name) + '" value="' + esc(rf.edits.get(s.id + '|' + p.name) ?? p.def) + '" spellcheck="false"></label>';
        }
        html += '</div>';
      }
      html += '</div></div>';
    }
  }
  list.innerHTML = html;
}

export async function loadCatalog(manual) {
  try {
    const j = await api('/api/refactor/catalog');
    rf.cats = j.categories || [];
    rf.loaded = true;
    if (!rf.cats.some(c => c.strategies.some(s => s.id === rf.selected))) rf.selected = null;
    drawList();
    if (manual) showToast('✓', 'Catalog reloaded');
  } catch (e) {
    if (!rf.loaded) $('#rf-list').innerHTML = '<div class="hint">Could not load the catalog: ' + esc(e.message) + '</div>';
    else showToast('!', e.message);
  }
}

/* Opens an unsent thread for the strategy; nothing runs until the user presses Send. */
function startRefactor(id, itemEl) {
  const strat = rf.cats.flatMap(c => c.strategies).find(s => s.id === id);
  const t = currentTarget();
  if (!strat) return;
  if (!t) { showToast('!', 'Open a file first, or select some lines'); return; }
  const values = {};
  itemEl.querySelectorAll('.rf-param-in').forEach(i => { values[i.dataset.name] = i.value; });
  const ref = t.path + (t.whole ? '' : ':' + (t.l1 === t.l2 ? t.l1 : t.l1 + '-' + t.l2));
  const where = t.whole ? 'the whole file `' + t.path + '`' : 'lines ' + (t.l1 === t.l2 ? t.l1 : t.l1 + '-' + t.l2) + ' of `' + t.path + '`';
  const message = 'Refactor ' + where + ' (' + ref + ').\n\n' + fillPrompt(strat.prompt, values);
  if (!draftThread(message, { path: t.path, l1: t.l1, l2: t.l2 })) return;
  rf.selected = id;
  drawList();
}

function rfSyncFeature() {
  const enabled = isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.refactor);
  const tab = $('#tab-refactor');
  if (tab) tab.hidden = !enabled;
  if (!enabled && paneActive()) setRightInspectorTab(firstInspectorTab());
  fitInspectorTabs();
}

export function initRefactor() {
  const root = pane();
  if (!root) return;

  const load = () => {
    if (!isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.refactor)) return;
    if (!rf.loaded) loadCatalog(false);
    drawTarget();
  };
  on('refactor:shown', load);
  on('codegrok:features-changed', rfSyncFeature);
  rfSyncFeature();
  on('tab:activated', () => { rf.held = null; if (paneActive()) drawTarget(); });
  if (paneActive()) load();

  document.addEventListener('selectionchange', () => {
    if (root.contains(document.activeElement) && document.activeElement.tagName === 'INPUT' && document.activeElement.type !== 'radio') return;
    if (!paneActive()) { rf.held = null; return; }
    rf.held = getSelectedRangeInfo();
    drawTarget();
  });

  // Keep the editor selection alive while the pane is clicked; text boxes still take focus.
  root.addEventListener('mousedown', e => {
    if (!e.target.closest('input[type="text"], input[type="search"]')) e.preventDefault();
  });

  root.addEventListener('click', e => {
    if (e.target.closest('input[type="text"], input[type="search"]')) return;
    const item = e.target.closest('.rf-item');
    if (item) startRefactor(item.dataset.id, item);
  });

  $('#rf-q')?.addEventListener('input', e => { rf.query = e.target.value; drawList(); });
  $('#rf-refresh')?.addEventListener('click', () => loadCatalog(true));
  $('#rf-edit')?.addEventListener('click', async () => {
    try {
      await apiPostJson('/api/refactor/open', {});
    } catch (e) {
      showToast('!', e.message, 6000);
    }
  });
}
