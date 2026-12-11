// web/src/agentreview.js
// AgentReview: the sidebar's review button opens a GitHub pull request finder in
// the left pane and the PR in the center. "Draft Review" opens an unsent thread
// with the PR Reviewer prompt: the user picks a harness and model and sends it,
// the agent writes an overall review and line-level comments to a file, and they
// are drawn in the diff where they belong. Each comment can be accepted, rejected,
// edited or simplified, and the lot is published to GitHub from the bar on top.
// Server side: agentreview.go; prompt: prgrok/prompts/agentreview.prompt.md.
import { S, api, apiPostJson, esc } from './state.js';
import { on } from './bus.js';
import { layout, render } from './renderer.js';
import { closeVisualizer } from './viz.js';
import { closeOtherGroks, registerGrok } from './grokview.js';
import { showToast } from './ui.js';
import { draftThread } from './thread.js';
import { CODEGROK_KEYS, isCodeGrokFeatureEnabled } from './codegrok-features.js';

const ar = {
  open: false,
  info: null,
  items: [],
  number: 0,     // the pull request on screen
  pr: null,      // { meta, files }
  review: null,  // the draft review being curated
  waiting: null, // { number, token, since }: a drafted prompt whose agent has not finished
  expanded: new Set(), // file paths the user opened or closed explicitly, as path -> bool in `fileOpen`
  fileOpen: new Map(),
  editing: null, // id of the comment being edited
  busy: new Set(), // ids being simplified
  publishing: false,
  seq: 0,
};
let pollTimer = null;
let saveTimer = null;

const $id = id => document.getElementById(id);
const VERDICTS = { approve: 'Approve', approve_with_suggestions: 'Approve with suggestions', request_changes: 'Request changes' };
const SEV = { blocker: 'Blocker', major: 'Major', minor: 'Minor', nit: 'Nit' };

// ---------------------------------------------------------------- small helpers

/** Tiny Markdown for comment text: fences, `code`, **bold**, paragraphs. */
export function md(src) {
  const inline = t => esc(t).replace(/`([^`]+)`/g, '<code>$1</code>').replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  const out = [];
  let rest = String(src || '');
  const fence = /```[\w-]*\n([\s\S]*?)```/;
  for (let m; (m = fence.exec(rest));) {
    out.push(paras(rest.slice(0, m.index), inline), '<pre class="ar-code">' + esc(m[1].replace(/\n$/, '')) + '</pre>');
    rest = rest.slice(m.index + m[0].length);
  }
  out.push(paras(rest, inline));
  return out.join('');
}

function paras(text, inline) {
  return text.split(/\n{2,}/).map(p => p.trim()).filter(Boolean).map(p => {
    const lines = p.split('\n');
    if (lines.every(l => /^\s*[-*] /.test(l))) return '<ul>' + lines.map(l => '<li>' + inline(l.replace(/^\s*[-*] /, '')) + '</li>').join('') + '</ul>';
    return '<p>' + lines.map(inline).join('<br>') + '</p>';
  }).join('');
}

/** What a comment is published as: a bold severity (and title) line, then the text. */
export function publishedBody(c) {
  const head = SEV[c.severity] ? (c.title ? `${SEV[c.severity]}: ${c.title}` : SEV[c.severity]) : c.title;
  return (head ? `**${head}**\n\n` : '') + c.body;
}

const allComments = () => (ar.review ? [...ar.review.comments, ...ar.review.general] : []);
const findComment = id => allComments().find(c => c.id === id);

function saveSoon() {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(async () => {
    if (!ar.review) return;
    try {
      await apiPostJson('/api/agentreview/save', ar.review);
    } catch (e) {
      showToast('!', 'Could not save the draft review: ' + e.message);
    }
  }, 400);
}

// ---------------------------------------------------------------- left pane: find a PR

async function arSearch() {
  const list = $id('ar-list');
  const q = $id('ar-q').value.trim();
  const seq = ++ar.seq;
  list.innerHTML = '<div class="prg-empty">Searching...</div>';
  try {
    const r = await api('/api/agentreview/search', { q });
    if (seq !== ar.seq) return;
    ar.items = r.items;
    drawList(q);
  } catch (e) {
    if (seq !== ar.seq) return;
    list.innerHTML = `<div class="prg-empty prg-error">${esc(e.message)}</div>`;
  }
}

function drawList(q) {
  const list = $id('ar-list');
  if (!ar.items.length) {
    list.innerHTML = `<div class="prg-empty">${q ? 'No pull requests match "' + esc(q) + '".' : 'No open pull requests.'}</div>`;
    return;
  }
  list.innerHTML = (q ? '' : '<div class="ar-listhead">Open pull requests</div>') + ar.items.map(p => `
    <button class="prg-pr${ar.number === p.number ? ' active' : ''}" data-n="${p.number}" title="${esc(p.title)}">
      <span class="prg-pr-top"><span class="prg-pr-n">#${p.number}</span>
        <span class="prg-pr-state prg-st-${esc(p.state)}">${esc(p.draft ? 'draft' : p.state)}</span></span>
      <span class="prg-pr-title">${esc(p.title)}</span>
      <span class="prg-pr-sub">${esc(p.author)}${p.source ? ' &middot; ' + esc(p.source) + ' &rarr; ' + esc(p.dest) : ''}</span>
    </button>`).join('');
}

// ---------------------------------------------------------------- center: the PR

async function openPR(number) {
  const seq = ++ar.seq;
  ar.number = number;
  ar.pr = null;
  ar.review = null;
  ar.editing = null;
  ar.fileOpen.clear();
  drawList($id('ar-q').value.trim());
  $id('agentreviewview').innerHTML = '<div class="prg-empty">Loading pull request...</div>';
  try {
    const [pr, saved] = await Promise.all([
      api('/api/prgrok/pr', { number }),
      api('/api/agentreview/review', { number }),
    ]);
    if (seq !== ar.seq) return;
    ar.pr = pr;
    ar.review = saved.review;
    draw();
  } catch (e) {
    if (seq !== ar.seq) return;
    $id('agentreviewview').innerHTML = `<div class="prg-empty prg-error">${esc(e.message)}</div>`;
  }
}

function waitingHere() { return !!ar.waiting && ar.waiting.number === ar.number; }

function barHtml() {
  const m = ar.pr.meta, rv = ar.review;
  const n = rv ? rv.comments.length + rv.general.length + (rv.summary ? 1 : 0) : 0;
  const draftLabel = waitingHere() ? 'Cancel draft' : rv ? 'Redraft' : 'Draft Review';
  const stale = rv && rv.head && m.head && rv.head !== m.head;
  return `<div class="ar-bar">
    <div class="ar-title"><a href="${esc(m.url)}" target="_blank" rel="noopener">#${m.number}</a> ${esc(m.title)}
      <span class="prg-pr-state prg-st-${esc(m.state)}">${esc(m.draft ? 'draft' : m.state)}</span></div>
    <div class="ar-controls">
      <span class="ar-status" id="ar-status">${waitingHere()
        ? 'Waiting for the agent: pick a harness and model in Threads, then Send.'
        : stale ? 'The PR has new commits since this draft.'
          : rv ? `${rv.comments.length} line comment${rv.comments.length === 1 ? '' : 's'}${rv.general.length ? ', ' + rv.general.length + ' general' : ''}` : ''}</span>
      <button class="prg-btn" data-act="draft" title="Have an agent review this PR (PR Reviewer prompt)">${draftLabel}</button>
      <button class="prg-btn ar-publish" data-act="publish" ${n && !ar.publishing ? '' : 'disabled'} title="Publish the overall comment and line comments as one GitHub review">
        <svg viewBox="0 0 16 16" width="13" height="13" fill="currentColor" aria-hidden="true"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>
        ${ar.publishing ? 'Publishing...' : rv && rv.published ? 'Publish again' : 'Publish'}${n ? ` (${n})` : ''}</button>
      ${rv && rv.published ? `<a class="ar-pub-link" href="${esc(rv.published.url)}" target="_blank" rel="noopener">Published &#10003;</a>` : ''}
    </div></div>`;
}

const ICONS = {
  accept: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>',
  reject: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18M6 6l12 12"/></svg>',
  edit: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>',
  simplify: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 3 1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/><path d="M19 17v4M17 19h4"/></svg>',
};

/** One comment (or the overall one, id "summary") with its four actions. */
function cardHtml(id, c, where) {
  const sev = c.severity || '';
  const editing = ar.editing === id, busy = ar.busy.has(id);
  const body = editing
    ? `<textarea class="ar-edit" data-id="${esc(id)}" rows="${Math.min(14, Math.max(4, c.body.split('\n').length + 1))}" spellcheck="false">${esc(c.body)}</textarea>
       <div class="ar-edit-foot"><span class="ar-hint">Ctrl/Cmd+Enter to save, Esc to cancel</span>
       <button class="prg-btn" data-act="edit-cancel" data-id="${esc(id)}">Cancel</button>
       <button class="prg-btn active" data-act="edit-save" data-id="${esc(id)}">Save</button></div>`
    : `<div class="ar-body${busy ? ' ar-dim' : ''}">${md(c.body)}</div>`;
  const btn = (act, label) => `<button class="ar-act ar-act-${act}${act === 'accept' && c.accepted ? ' on' : ''}" data-act="${act}" data-id="${esc(id)}" title="${label}" aria-label="${label}" ${busy || (editing && act !== 'edit') ? 'disabled' : ''}>${ICONS[act]}</button>`;
  return `<div class="ar-card${c.accepted ? ' accepted' : ''}${sev ? ' sev-' + esc(sev) : ''}" data-card="${esc(id)}">
    <div class="ar-card-head">
      ${sev ? `<span class="ar-sev">${esc(SEV[sev] || sev)}</span>` : ''}
      <span class="ar-card-title">${esc(c.title || where || '')}</span>
      <span class="ar-acts">${busy ? '<span class="ar-spin" title="Simplifying...">&#8987;</span>' : ''}${c.prev ? `<button class="ar-undo" data-act="undo" data-id="${esc(id)}" title="Restore the text before Simplify">Undo</button>` : ''}
        ${btn('accept', 'Accept')}${btn('edit', 'Edit')}${btn('simplify', 'Simplify with the agent')}${btn('reject', 'Reject (remove)')}</span>
    </div>${body}</div>`;
}

function overallHtml() {
  const rv = ar.review;
  if (!rv) return '';
  const parts = [];
  if (rv.summary) {
    parts.push(`<div class="ar-sec-title">Overall review <span class="ar-verdict v-${esc(rv.verdict)}">${esc(VERDICTS[rv.verdict] || rv.verdict)}</span></div>`,
      cardHtml('summary', { body: rv.summary, accepted: rv.summaryAccepted, prev: rv.summaryPrev }, ''));
  }
  if (rv.general.length) {
    parts.push('<div class="ar-sec-title">Other findings <span class="ar-sub">no line in the diff to attach them to; published with the overall comment</span></div>',
      rv.general.map(c => cardHtml(c.id, c, c.path ? `${c.path}:${c.line}` : '')).join(''));
  }
  return parts.length ? `<div class="ar-overall">${parts.join('')}</div>` : '';
}

function fileHtml(f) {
  const cms = ar.review ? ar.review.comments.filter(c => c.path === f.path) : [];
  const open = ar.fileOpen.has(f.path) ? ar.fileOpen.get(f.path) : cms.length > 0;
  return `<details class="ar-file" data-path="${esc(f.path)}"${open ? ' open' : ''}>
    <summary><span class="ar-fp">${esc(f.path)}</span>${f.status && f.status !== 'modified' ? `<span class="ar-fs">${esc(f.status)}</span>` : ''}
      <span class="ar-add">+${f.additions}</span><span class="ar-del">&minus;${f.deletions}</span>
      ${cms.length ? `<span class="ar-count" title="Line comments in this file">${cms.length}</span>` : ''}</summary>
    <div class="ar-lines">${open ? linesHtml(f) : ''}</div></details>`;
}

function linesHtml(f) {
  if (f.binary) return '<div class="prg-empty">Binary file.</div>';
  const byLine = new Map();
  if (ar.review) for (const c of ar.review.comments) if (c.path === f.path) (byLine.get(c.line) || byLine.set(c.line, []).get(c.line)).push(c);
  let h = '';
  for (const hk of f.hunks) {
    h += `<div class="ar-hunk">${esc(hk.header)}</div>`;
    for (const l of hk.lines) {
      h += `<div class="ar-row t-${esc(l.t)}"><span class="ar-o">${l.o || ''}</span><span class="ar-n">${l.n || ''}</span><span class="ar-x">${esc(l.x)}</span></div>`;
      if ((l.t === 'a' || l.t === 'c') && byLine.has(l.n)) h += `<div class="ar-cmts">${byLine.get(l.n).map(c => cardHtml(c.id, c, '')).join('')}</div>`;
    }
  }
  return h;
}

function draw() {
  const view = $id('agentreviewview');
  if (!ar.pr) return;
  const scroll = view.querySelector('.ar-scroll')?.scrollTop || 0;
  const rv = ar.review;
  const noComments = rv && !rv.comments.length && !rv.general.length && !rv.summary;
  view.innerHTML = barHtml() + `<div class="ar-scroll">
    ${rv ? '' : '<div class="ar-intro">Press <b>Draft Review</b>: an unsent thread opens with the PR Reviewer prompt. Pick a harness and model, then Send; the agent\'s overall review and line comments appear here.</div>'}
    ${noComments ? '<div class="ar-intro">Every comment was removed. Nothing is left to publish.</div>' : ''}
    ${overallHtml()}
    <div class="ar-sec-title">Files <span class="ar-sub">${ar.pr.files.length} changed &middot; +${ar.pr.additions} &minus;${ar.pr.deletions}</span></div>
    ${ar.pr.files.map(fileHtml).join('')}</div>`;
  view.querySelector('.ar-scroll').scrollTop = scroll;
  const ta = view.querySelector('.ar-edit');
  if (ta) { ta.focus(); ta.setSelectionRange(ta.value.length, ta.value.length); }
}

// ---------------------------------------------------------------- drafting

function stopPolling() { clearInterval(pollTimer); pollTimer = null; }

async function draftReview() {
  if (waitingHere()) {
    ar.waiting = null;
    stopPolling();
    draw();
    return;
  }
  if (ar.review && !confirm('Replace the current draft review (including your edits) with a new one?')) return;
  let r;
  try {
    r = await apiPostJson('/api/agentreview/draft', { number: ar.number });
  } catch (e) {
    showToast('!', 'AgentReview: ' + e.message, 5000);
    return;
  }
  if (!draftThread(r.prompt)) return;
  ar.waiting = { number: ar.number, token: r.token, since: Date.now() };
  showToast('✓', 'Review prompt ready in Threads: pick a harness and model, then Send.', 5000);
  draw();
  stopPolling();
  pollTimer = setInterval(pollDraft, 2000);
}

async function pollDraft() {
  const w = ar.waiting;
  if (!w) return stopPolling();
  if (Date.now() - w.since > 90 * 60 * 1000) { ar.waiting = null; stopPolling(); draw(); return; }
  let r;
  try {
    r = await api('/api/agentreview/review', { number: w.number, token: w.token });
  } catch (e) {
    if (/unknown draft/.test(e.message)) { ar.waiting = null; stopPolling(); draw(); showToast('!', e.message); }
    return; // a network blip: try again on the next tick
  }
  if (r.waiting) return;
  ar.waiting = null;
  stopPolling();
  if (r.error) {
    showToast('!', 'The agent\'s review could not be used: ' + r.error, 7000);
    if (ar.number === w.number) draw();
    return;
  }
  if (ar.number === w.number) {
    ar.review = r.review;
    draw();
    showToast('✓', `Review drafted: ${r.review.comments.length} line comment${r.review.comments.length === 1 ? '' : 's'}`);
  } else {
    showToast('✓', `The review for #${w.number} is ready: open that pull request to see it.`, 5000);
  }
}

// ---------------------------------------------------------------- comment actions

function setBody(id, text) {
  if (id === 'summary') ar.review.summary = text;
  else findComment(id).body = text;
}

function reject(id) {
  const rv = ar.review;
  if (id === 'summary') { rv.summary = ''; rv.summaryAccepted = false; rv.summaryPrev = ''; }
  else {
    rv.comments = rv.comments.filter(c => c.id !== id);
    rv.general = rv.general.filter(c => c.id !== id);
  }
  saveSoon();
  draw();
}

async function simplify(id) {
  const rv = ar.review;
  const c = id === 'summary' ? { body: rv.summary, path: '', line: 0 } : findComment(id);
  if (!c || ar.busy.has(id)) return;
  ar.busy.add(id);
  draw();
  const fail = msg => { ar.busy.delete(id); draw(); showToast('!', 'Simplify: ' + msg, 6000); };
  let job;
  try {
    job = await apiPostJson('/api/agentreview/simplify', { path: c.path || '', line: c.line || 0, body: c.body });
  } catch (e) { return fail(e.message); }
  for (let i = 0; i < 240; i++) {
    await new Promise(r => setTimeout(r, 1500));
    if (!ar.review || ar.review !== rv) return; // the PR changed under us
    let st;
    try { st = await api('/api/agentreview/simplify-job', { id: job.thread }); } catch (e) { return fail(e.message); }
    if (st.running) continue;
    if (st.error) return fail(st.error);
    if (id === 'summary') { rv.summaryPrev = rv.summary; rv.summary = st.text; }
    else { const t = findComment(id); t.prev = t.body; t.body = st.text; }
    ar.busy.delete(id);
    saveSoon();
    draw();
    return;
  }
  fail('the agent took too long');
}

function onAction(btn) {
  const act = btn.dataset.act, id = btn.dataset.id;
  if (act === 'draft') return draftReview();
  if (act === 'publish') return publish();
  if (!ar.review) return;
  const c = id === 'summary' ? null : findComment(id);
  switch (act) {
    case 'accept':
      if (id === 'summary') ar.review.summaryAccepted = !ar.review.summaryAccepted;
      else c.accepted = !c.accepted;
      saveSoon(); draw(); break;
    case 'reject': reject(id); break;
    case 'edit': ar.editing = id; draw(); break;
    case 'edit-cancel': ar.editing = null; draw(); break;
    case 'edit-save': {
      const ta = $id('agentreviewview').querySelector(`.ar-edit[data-id="${CSS.escape(id)}"]`);
      const text = ta ? ta.value.trim() : '';
      if (!text) { showToast('!', 'A comment cannot be empty: reject it to remove it.'); return; }
      setBody(id, text);
      ar.editing = null;
      saveSoon(); draw(); break;
    }
    case 'simplify': simplify(id); break;
    case 'undo':
      if (id === 'summary') { ar.review.summary = ar.review.summaryPrev; ar.review.summaryPrev = ''; }
      else { c.body = c.prev; delete c.prev; }
      saveSoon(); draw(); break;
  }
}

// ---------------------------------------------------------------- publish

async function publish() {
  const rv = ar.review;
  if (!rv || ar.publishing) return;
  const lineCount = rv.comments.length, general = rv.general.length;
  if (!lineCount && !general && !rv.summary) return;
  const m = ar.pr.meta;
  const stale = rv.head && m.head && rv.head !== m.head;
  const ok = confirm(`Publish to GitHub PR #${m.number} (${ar.info?.repo || ''})?\n\n` +
    `${rv.summary ? '1 overall comment, ' : ''}${lineCount} line comment${lineCount === 1 ? '' : 's'}${general ? `, ${general} other finding${general === 1 ? '' : 's'} (in the overall comment)` : ''}.\n` +
    'It is posted as one review under your GitHub account and is visible to everyone on the PR.' +
    (rv.published ? '\n\nThis draft was already published once: this posts it again.' : '') +
    (stale ? '\n\nThe PR has new commits since this draft; comments stay attached to the commit that was reviewed.' : ''));
  if (!ok) return;
  const verdict = VERDICTS[rv.verdict];
  const summary = [rv.summary, verdict && (rv.summary || lineCount || general) ? `**Verdict:** ${verdict}` : ''].filter(Boolean).join('\n\n');
  ar.publishing = true;
  draw();
  try {
    const r = await apiPostJson('/api/agentreview/publish', {
      number: m.number, head: rv.head || m.head, summary,
      general: rv.general.map(c => (c.path ? `\`${c.path}:${c.line}\` ` : '') + publishedBody(c)),
      comments: rv.comments.map(c => ({ path: c.path, line: c.line, body: publishedBody(c) })),
    });
    rv.published = { url: r.url || m.url, at: new Date().toISOString() };
    saveSoon();
    showToast('✓', 'Published the review to GitHub', 4000);
  } catch (e) {
    showToast('!', e.message, 9000);
  } finally {
    ar.publishing = false;
    draw();
  }
}

// ---------------------------------------------------------------- open / close

async function arOpen() {
  if (!isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.agentreview)) return;
  if (ar.open) return;
  closeVisualizer();
  closeOtherGroks('ar');
  ar.open = true;
  document.body.classList.add('agentreview-active');
  $id('btn-agentreview')?.classList.add('prg-on');
  $id('agentreview-panel').hidden = false;
  $id('agentreviewview').hidden = false;
  try {
    ar.info = await api('/api/agentreview/info');
  } catch (e) {
    ar.info = { reason: e.message };
  }
  const info = ar.info;
  $id('ar-repo').textContent = info.github ? `GitHub ${info.repo}` : 'AgentReview';
  const empty = msg => { $id('ar-list').innerHTML = `<div class="prg-empty prg-error">${esc(msg)}</div>`; };
  if (!info.github) {
    empty(info.provider ? 'AgentReview works with GitHub repositories only.' : (info.reason || 'No GitHub remote found.'));
    $id('agentreviewview').innerHTML = '<div class="prg-empty">AgentReview needs a project with a GitHub remote.</div>';
    return;
  }
  if (!info.ghOk) { empty('The gh CLI is not installed or not on PATH.'); return; }
  if (!ar.pr) $id('agentreviewview').innerHTML = '<div class="prg-empty">Search for a pull request on the left, by number or text.</div>';
  if (!ar.items.length) arSearch();
  else drawList($id('ar-q').value.trim());
}

export function closeAgentReview() {
  if (!ar.open) return;
  ar.open = false;
  document.body.classList.remove('agentreview-active');
  $id('btn-agentreview')?.classList.remove('prg-on');
  $id('agentreview-panel').hidden = true;
  $id('agentreviewview').hidden = true;
  layout();
  render();
}

function arSyncFeature() {
  const enabled = isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.agentreview);
  const btn = $id('btn-agentreview');
  if (btn) btn.hidden = !enabled;
  if (!enabled && ar.open) closeAgentReview();
}

export function initAgentReview() {
  registerGrok('ar', closeAgentReview);
  $id('btn-agentreview')?.addEventListener('click', () => (ar.open ? closeAgentReview() : arOpen()));
  on('codegrok:features-changed', arSyncFeature);
  arSyncFeature();
  $id('ar-form')?.addEventListener('submit', e => { e.preventDefault(); arSearch(); });
  $id('ar-list')?.addEventListener('click', e => {
    const b = e.target.closest('.prg-pr');
    if (b) openPR(Number(b.dataset.n));
  });
  const view = $id('agentreviewview');
  view?.addEventListener('click', e => {
    const b = e.target.closest('[data-act]');
    if (b && !b.disabled) onAction(b);
  });
  view?.addEventListener('keydown', e => {
    const ta = e.target.closest?.('.ar-edit');
    if (!ta) return;
    if (e.key === 'Escape') { e.stopPropagation(); ar.editing = null; draw(); }
    else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); view.querySelector(`[data-act="edit-save"][data-id="${CSS.escape(ta.dataset.id)}"]`)?.click(); }
  });
  // Files draw their lines when first opened: a big PR has thousands of rows.
  view?.addEventListener('toggle', e => {
    const d = e.target;
    if (!(d instanceof HTMLDetailsElement) || !d.classList.contains('ar-file')) return;
    ar.fileOpen.set(d.dataset.path, d.open);
    const box = d.querySelector('.ar-lines');
    const f = ar.pr?.files.find(x => x.path === d.dataset.path);
    if (d.open && f && !box.hasChildNodes()) box.innerHTML = linesHtml(f);
  }, true);
  // A visualization takes over the center pane too: yield to it.
  new MutationObserver(() => { if (document.body.classList.contains('viz-active')) closeAgentReview(); })
    .observe(document.body, { attributes: true, attributeFilter: ['class'] });
}
