// web/src/codegrok.js
// CodeGrok: explain the open file inline. The sidebar footer's CodeGrok button
// shows a control bar above the editor (it is not a mode: the editor stays). The
// agent explains the file class by class and function by function (Explain
// CodeElements), draws diagrams for the elements that need one (Explain
// visually), or turns either into spoken talking points (Narrate). The notes and
// diagrams are inserted between the editor's rows, above the element they are
// about, each with a speak pill.
//
// The toolbar, the agent run, the saved results and the narration are the ones
// PRGrok and CommitGrok use (grokview.js); the inline blocks are inline.js.
// Server side: codegrok.go, over the same engine as prgrok.go.
import { S, doc_, esc } from './state.js';
import { on } from './bus.js';
import { vp, showToast } from './ui.js';
import { render } from './renderer.js';
import { setInline, rowTop } from './inline.js';
import { renderMermaidBlocks } from './mermaid.js';
import { closeOtherGroks, createGrokView, registerGrok } from './grokview.js';
import { CODEGROK_KEYS, isCodeGrokFeatureEnabled } from './codegrok-features.js';

const cdgS = {
  open: false,
  path: '',          // the file the bar is explaining (the active tab's)
  blocks: [],        // [{ line, el }] currently inline
  drawSeq: 0,
};

const cdgEl = id => document.getElementById(id);

const cdgView = createGrokView({
  prefix: 'cdg',
  name: 'CodeGrok',
  allLabel: '',
  bodyLabel: '',
  diffControls: false,
  stage: false,
  closeLabel: 'Close',
  closeTip: 'Hide CodeGrok and its notes',
  labels: { plain: 'Code', explain: 'Explain CodeElements', visual: 'Explain visually' },
  tips: {
    plain: 'Plain code, without notes',
    explain: 'Explain each class, function and significant block, right above it in the editor',
    visual: 'Explain each element and draw a diagram where one helps',
    narrate: 'Turn the explanation into spoken talking points',
  },
  endpoints: { result: '/api/codegrok/result', run: '/api/codegrok/run', job: '/api/codegrok/job' },
  params: subject => ({ path: subject.key }),
  onClose: () => closeCodeGrok(),
  draw: cdgDraw,
  activate: cdgActivate,
});

const cdgDoc = () => S.tabs.find(t => t.path === cdgS.path) || null;

// ---------------------------------------------------------------- the inline blocks

/** One element per line, so notes and diagrams for the same line share a block. */
function cdgContainer(map, line) {
  let el = map.get(line);
  if (!el) {
    el = document.createElement('div');
    el.className = 'cg-block';
    el.addEventListener('click', e => {
      const pill = e.target.closest('.prg-pill');
      if (pill) cdgView.playAt(pill.dataset.sid);
    });
    map.set(line, el);
  }
  return el;
}

async function cdgDraw({ mode, result }) {
  const d = cdgDoc();
  if (!d) return;
  const seq = ++cdgS.drawSeq;
  if (mode === 'diff' || !result) {
    cdgS.blocks = [];
    setInline(d, []);
    return;
  }
  const map = new Map();
  if (result.overall || (mode === 'visual' && result.diagrams?.length)) {
    const el = cdgContainer(map, 1);
    if (result.overall) el.append(cdgView.noteEl(result.overall, 'overall', 'Overview', 'cg-note cg-note-overall'));
    if (mode === 'visual' && result.diagrams?.length) el.append(cdgView.diagramsEl(result.diagrams));
  }
  for (const e of result.elements || []) {
    const el = cdgContainer(map, e.line);
    if (e.summary) el.append(cdgView.noteEl(e.summary, e.id, `${e.kind || 'element'}${e.name ? ' ' + e.name : ''}`, 'cg-note'));
    if (mode === 'visual' && e.diagrams?.length) el.append(cdgView.diagramsEl(e.diagrams));
  }
  cdgS.blocks = [...map].map(([line, el]) => ({ line, el }));
  setInline(d, cdgS.blocks);
  // Diagrams are drawn where the blocks are measured; the blocks follow their own height from there.
  for (const { el } of cdgS.blocks) {
    if (seq !== cdgS.drawSeq || !cdgS.open) return;
    await renderMermaidBlocks(el, () => seq === cdgS.drawSeq && cdgS.open);
  }
}

/** The note being spoken: highlight it and bring it into view. */
function cdgActivate(section) {
  for (const el of document.querySelectorAll('.cg-block .speaking')) el.classList.remove('speaking');
  if (!section) return;
  const hit = cdgS.blocks.find(b => [...b.el.querySelectorAll('[data-sid]')].some(n => n.dataset.sid === section.id));
  const d = cdgDoc();
  if (!hit || !d) return;
  const target = [...hit.el.querySelectorAll('[data-sid]')].find(n => n.dataset.sid === section.id && !n.classList.contains('prg-pill'));
  target?.classList.add('speaking');
  vp.scrollTo({ top: Math.max(0, rowTop(d, hit.line) - 24), behavior: 'smooth' });
  render();
}

// ---------------------------------------------------------------- the file on screen

/** Point the bar at the active tab's file. */
function cdgFollowTab() {
  const d = doc_();
  const previous = cdgDoc();
  if (previous && previous.path !== d?.path) setInline(previous, []);
  cdgS.blocks = [];
  if (!d || d.image || !d.path) {
    cdgS.path = '';
    cdgView.empty('Open a file to explain it.');
    return;
  }
  cdgS.path = d.path;
  const seq = cdgView.begin(d.path);
  cdgView.load(seq, { key: d.path, titleHtml: esc(d.path), body: '', files: [], additions: 0, deletions: 0 });
}

// ---------------------------------------------------------------- open / close

function openCodeGrok() {
  if (!isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.inline)) return;
  if (cdgS.open) return;
  if (!doc_()) {
    showToast('!', 'Open a file first, then use CodeGrok to explain it');
    return;
  }
  closeOtherGroks('cdg');
  cdgS.open = true;
  cdgView.setOpen(true);
  cdgEl('codegrokbar').hidden = false;
  cdgEl('btn-codegrok')?.classList.add('prg-on');
  cdgFollowTab();
}

export function closeCodeGrok() {
  if (!cdgS.open) return;
  cdgS.open = false;
  cdgView.setOpen(false);
  const d = cdgDoc();
  if (d) setInline(d, []);
  cdgS.blocks = [];
  cdgS.path = '';
  cdgEl('codegrokbar').hidden = true;
  cdgEl('btn-codegrok')?.classList.remove('prg-on');
  render();
}

function cdgSyncFeature() {
  const enabled = isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.inline);
  const btn = cdgEl('btn-codegrok');
  if (btn) btn.hidden = !enabled;
  if (!enabled && cdgS.open) closeCodeGrok();
}

export function initCodeGrok() {
  cdgView.mount(cdgEl('codegrokbar'));
  registerGrok('cdg', closeCodeGrok);
  cdgEl('btn-codegrok')?.addEventListener('click', () => (cdgS.open ? closeCodeGrok() : openCodeGrok()));
  on('codegrok:features-changed', cdgSyncFeature);
  cdgSyncFeature();
  on('tab:activated', () => { if (cdgS.open && doc_()?.path !== cdgS.path) cdgFollowTab(); });
  const gone = () => { if (cdgS.open && !cdgDoc()) cdgFollowTab(); };
  on('tab:closed', gone);
  on('tabs:cleared', gone);
}
