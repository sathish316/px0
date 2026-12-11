// web/src/prgrok.js
// PRGrok: the sidebar footer's PR button opens a pull request browser in the
// left pane and an explained diff in the center. Standalone: it talks only to
// /api/prgrok/*. The explained-diff view (Explain Hunks, Explain visually,
// Narrate) is shared with CommitGrok: see grokview.js. Server side: prgrok.go;
// prompts: prgrok/prompts/.
import { S, api, esc } from './state.js';
import { on } from './bus.js';
import { layout, render } from './renderer.js';
import { closeVisualizer } from './viz.js';
import { closeOtherGroks, createGrokView, registerGrok } from './grokview.js';
import { CODEGROK_KEYS, isCodeGrokFeatureEnabled } from './codegrok-features.js';

// Bitbucket has no draft state: a draft is an open PR flagged as one, so "Open"
// is a non-draft open PR and Open + Draft is every open PR.
const PRG_TYPES = ['draft', 'open', 'merged', 'declined'];
const PRG_DEFAULT_TYPES = ['draft', 'open'];
const prgLabel = t => t[0].toUpperCase() + t.slice(1);
const prgIsBitbucket = () => prgS.info?.provider === 'bitbucket';

const prgS = {
  open: false,
  info: null,
  list: { items: [], page: 1, hasMore: false, state: 'open' },
  types: [...PRG_DEFAULT_TYPES],  // Bitbucket type filter, sent to the server
  author: '',                     // Bitbucket author filter, applied to the page on screen ('' = All)
  number: 0,         // the pull request on screen
  listSeq: 0,
};

const prgEl = id => document.getElementById(id);

const prgView = createGrokView({
  prefix: 'prg',
  name: 'PRGrok',
  allLabel: 'Entire PR',
  bodyLabel: 'Description',
  endpoints: { result: '/api/prgrok/result', run: '/api/prgrok/run', job: '/api/prgrok/job' },
  params: subject => ({ number: subject.key }),
  onClose: () => closePRGrok(),
});

// ---------------------------------------------------------------- list (left pane)

async function prgLoadList(page = 1) {
  const seq = ++prgS.listSeq;
  const list = prgEl('prg-list');
  list.innerHTML = '<div class="prg-empty">Loading pull requests...</div>';
  for (const id of ['first', 'prev', 'next', 'last']) prgEl(`prg-${id}`).disabled = true;
  try {
    const state = prgIsBitbucket() ? prgS.types.join(',') : prgEl('prg-state').value || 'open';
    const sort = prgIsBitbucket() ? prgEl('prg-sort').value : '';
    const r = await api('/api/prgrok/prs', { page, state, sort });
    if (seq !== prgS.listSeq) return;
    prgS.list = r;
    prgDrawAuthors();
    prgDrawList();
  } catch (e) {
    if (seq !== prgS.listSeq) return;
    list.innerHTML = `<div class="prg-empty prg-error">${esc(e.message)}</div>`;
    for (const id of ['first', 'prev', 'next', 'last']) prgEl(`prg-${id}`).disabled = true;
    prgEl('prg-page').textContent = '';
  }
}

// Type multiselect (Bitbucket): All, then one checkbox per type.
function prgDrawTypes() {
  const on = new Set(prgS.types);
  const all = PRG_TYPES.every(t => on.has(t));
  const box = (value, label, checked, cls = '') =>
    `<label class="${cls}"><input type="checkbox" value="${value}"${checked ? ' checked' : ''}> ${label}</label>`;
  prgEl('prg-types-menu').innerHTML = box('all', 'All', all, 'prg-multi-all')
    + PRG_TYPES.map(t => box(t, prgLabel(t), on.has(t))).join('');
  const isDefault = PRG_DEFAULT_TYPES.length === on.size && PRG_DEFAULT_TYPES.every(t => on.has(t));
  prgEl('prg-types-label').textContent = 'Type: ' + (all ? 'All' : isDefault ? 'Open, Draft' : PRG_TYPES.filter(t => on.has(t)).map(prgLabel).join(', '));
}

function prgToggleType(value, checked) {
  if (value === 'all') prgS.types = checked ? [...PRG_TYPES] : [...PRG_DEFAULT_TYPES];
  else {
    const on = new Set(prgS.types);
    if (checked) on.add(value); else on.delete(value);
    prgS.types = on.size ? PRG_TYPES.filter(t => on.has(t)) : [...PRG_DEFAULT_TYPES];
  }
  prgDrawTypes();
  prgLoadList(1);
}

// Author dropdown: the distinct authors on the page on screen. A selected
// author stays in the list when the next page has none of their PRs.
function prgDrawAuthors() {
  const authors = new Set(prgS.list.items.map(p => p.author).filter(Boolean));
  if (prgS.author) authors.add(prgS.author);
  prgEl('prg-author').innerHTML = '<option value="">All authors</option>'
    + [...authors].sort((a, b) => a.localeCompare(b)).map(a => `<option value="${esc(a)}">${esc(a)}</option>`).join('');
  prgEl('prg-author').value = prgS.author;
}

function prgDrawList() {
  const { page, hasMore, lastPage } = prgS.list;
  const items = prgIsBitbucket() && prgS.author ? prgS.list.items.filter(p => p.author === prgS.author) : prgS.list.items;
  const list = prgEl('prg-list');
  if (!items.length) list.innerHTML = '<div class="prg-empty">No pull requests.</div>';
  else {
    list.innerHTML = items.map(p => `
      <button class="prg-pr${prgS.number === p.number ? ' active' : ''}" data-n="${p.number}" title="${esc(p.title)}">
        <span class="prg-pr-top"><span class="prg-pr-n">#${p.number}</span>
          <span class="prg-pr-state prg-st-${esc(p.state)}">${esc(p.draft ? 'draft' : p.state)}</span></span>
        <span class="prg-pr-title">${esc(p.title)}</span>
        <span class="prg-pr-sub">${esc(p.author)}${p.source ? ' &middot; ' + esc(p.source) + ' &rarr; ' + esc(p.dest) : ''}</span>
      </button>`).join('');
  }
  prgEl('prg-first').disabled = prgEl('prg-prev').disabled = page <= 1;
  prgEl('prg-last').disabled = prgEl('prg-next').disabled = !hasMore;
  prgEl('prg-page').textContent = lastPage ? `Page ${page} of ${lastPage}` : `Page ${page}`;
}

// ---------------------------------------------------------------- opening a PR

async function prgOpenPR(number) {
  prgS.number = number;
  const seq = prgView.begin(`PR #${number}`);
  prgDrawList();
  try {
    const r = await api('/api/prgrok/pr', { number });
    prgView.load(seq, {
      key: r.meta.number, body: r.meta.body, files: r.files, additions: r.additions, deletions: r.deletions,
      titleHtml: `<a href="${esc(r.meta.url)}" target="_blank" rel="noopener">#${r.meta.number}</a> ${esc(r.meta.title)}`,
    });
  } catch (e) {
    prgView.fail(seq, e.message);
  }
}

// ---------------------------------------------------------------- open / close

async function prgOpen() {
  if (!isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.prgrok)) return;
  if (prgS.open) return;
  closeVisualizer();
  closeOtherGroks('prg');
  prgS.open = true;
  prgView.setOpen(true);
  document.body.classList.add('prgrok-active');
  prgEl('btn-prgrok')?.classList.add('prg-on');
  prgEl('prgrok-panel').hidden = false;
  prgEl('prgrokview').hidden = false;
  try {
    prgS.info = await api('/api/prgrok/info');
  } catch (e) {
    prgS.info = { reason: e.message, states: ['open'] };
  }
  const info = prgS.info;
  prgEl('prg-repo').textContent = info.repo ? `${info.provider === 'bitbucket' ? 'Bitbucket' : 'GitHub'} ${info.repo}` : 'PRGrok';
  const bb = prgIsBitbucket();
  prgEl('prg-state').hidden = bb;
  prgEl('prg-sort').hidden = !bb;
  prgEl('prg-filters').hidden = !bb;
  if (bb) prgDrawTypes();
  else prgEl('prg-state').innerHTML = (info.states || ['open']).map(s => `<option value="${s}">${prgLabel(s)}</option>`).join('');
  if (!info.provider) {
    prgEl('prg-list').innerHTML = `<div class="prg-empty prg-error">${esc(info.reason || 'No GitHub or Bitbucket remote found.')}</div>`;
    prgView.empty('PRGrok needs a project with a GitHub or Bitbucket remote.');
    return;
  }
  if (info.tool && !info.toolOk) {
    prgEl('prg-list').innerHTML = `<div class="prg-empty prg-error">The ${esc(info.tool)} CLI is not installed or not on PATH.</div>`;
    return;
  }
  if (!prgS.number) prgView.empty('Pick a pull request on the left.');
  prgLoadList(prgS.list.page || 1);
}

export function closePRGrok() {
  if (!prgS.open) return;
  prgS.open = false;
  prgView.setOpen(false);
  document.body.classList.remove('prgrok-active');
  prgEl('btn-prgrok')?.classList.remove('prg-on');
  prgEl('prgrok-panel').hidden = true;
  prgEl('prgrokview').hidden = true;
  layout();
  render();
}

function prgSyncFeature() {
  const enabled = isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.prgrok);
  const btn = prgEl('btn-prgrok');
  if (btn) btn.hidden = !enabled;
  if (!enabled && prgS.open) closePRGrok();
}

export function initPRGrok() {
  prgView.mount(prgEl('prgrokview'));
  registerGrok('prg', closePRGrok);
  prgEl('btn-prgrok')?.addEventListener('click', () => (prgS.open ? closePRGrok() : prgOpen()));
  on('codegrok:features-changed', prgSyncFeature);
  prgSyncFeature();
  prgEl('prg-refresh').onclick = () => prgLoadList(prgS.list.page);
  prgEl('prg-state').onchange = () => prgLoadList(1);
  prgEl('prg-sort').onchange = () => prgLoadList(1);
  prgEl('prg-types-menu').addEventListener('change', e => prgToggleType(e.target.value, e.target.checked));
  prgEl('prg-author').onchange = e => { prgS.author = e.target.value; prgDrawList(); };
  document.addEventListener('click', e => { if (!prgEl('prg-types').contains(e.target)) prgEl('prg-types').open = false; });
  prgEl('prg-first').onclick = () => prgLoadList(1);
  prgEl('prg-last').onclick = () => prgLoadList(prgS.list.lastPage || -1);
  prgEl('prg-prev').onclick = () => prgLoadList(Math.max(1, prgS.list.page - 1));
  prgEl('prg-next').onclick = () => prgLoadList(prgS.list.page + 1);
  prgEl('prg-list').addEventListener('click', e => {
    const b = e.target.closest('.prg-pr');
    if (b) prgOpenPR(Number(b.dataset.n));
  });
  // A visualization takes over the center pane too: yield to it.
  new MutationObserver(() => { if (document.body.classList.contains('viz-active')) closePRGrok(); })
    .observe(document.body, { attributes: true, attributeFilter: ['class'] });
}
