// web/src/inline.js
// Inline blocks: explanatory notes and diagrams (CodeGrok) placed between the
// editor's rows. The editor is virtualized on a fixed line height, so a block is
// part of the row below it: a row's top is its line number times the line height
// plus the height of every block above it. With no blocks every function here
// reduces to that plain arithmetic.
//
// A block is one persistent element per line (it keeps its listeners and any
// rendered diagram across repaints); the renderer drops it into the row stream
// each time it paints. Its height is measured, not guessed: all blocks are laid
// out once in a hidden host, and a ResizeObserver follows later changes.
import { LH } from './state.js';
import { vp, editor } from './ui.js';

const ESTIMATE = 120; // until a block has been measured

let onResize = () => {};
/** The renderer re-lays-out and repaints when a block's height changes. */
export function setInlineResizeHandler(fn) { onResize = fn; }

let host = null;
function measureHost() {
  if (!host) {
    host = document.createElement('div');
    host.className = 'cg-measure';
    host.setAttribute('aria-hidden', 'true');
    editor.append(host);
  }
  return host;
}

const observer = new ResizeObserver(entries => {
  const d = observed;
  if (!d?.inline) return;
  const heights = [];
  for (const e of entries) {
    const it = d.inline.items.find(x => x.el === e.target);
    const h = Math.round(e.target.getBoundingClientRect().height);
    if (it && h > 0 && Math.abs(h - it.h) >= 1) heights.push([it, h]);
  }
  if (!heights.length) return;
  // Keep the line at the top of the viewport where it is while blocks above it change.
  const anchor = lineAtY(d, vp.scrollTop);
  const offset = vp.scrollTop - rowTop(d, anchor);
  for (const [it, h] of heights) it.h = h;
  onResize();
  vp.scrollTop = rowTop(d, anchor) + offset;
});
let observed = null; // the document whose blocks the observer is watching

export const hasInline = d => !!d?.inline?.items.length;

/** The block above `line`, if any. */
export function blockAt(d, line) {
  return d?.inline?.byLine.get(line) || null;
}

/**
 * Replace the document's blocks. `blocks` is [{ line, el }], one element per
 * line; `el` is positioned above that line's row. Pass [] to remove them all.
 */
export function setInline(d, blocks) {
  if (d.inline) for (const it of d.inline.items) { observer.unobserve(it.el); it.el.remove(); }
  if (observed === d) observed = null;
  if (!blocks.length) { d.inline = null; onResize(); return; }
  const w = vp.clientWidth;
  const items = blocks
    .filter(b => b.line >= 1 && b.line <= d.total)
    .sort((a, b) => a.line - b.line)
    .map(b => ({ line: b.line, el: b.el, h: ESTIMATE }));
  const h = measureHost();
  h.style.width = w + 'px';
  for (const it of items) {
    it.el.classList.add('cg-inline');
    h.append(it.el);
    it.h = Math.round(it.el.getBoundingClientRect().height) || ESTIMATE;
  }
  d.inline = { items, byLine: new Map(items.map(it => [it.line, it])) };
  observed = d;
  for (const it of items) observer.observe(it.el);
  onResize();
}

/** Total height of the blocks above row index `idx` (0-based). */
const above = (d, idx) => {
  let y = 0;
  for (const it of d.inline.items) { if (it.line - 1 < idx) y += it.h; else break; }
  return y;
};

export const inlineTotal = d => (hasInline(d) ? d.inline.items.reduce((n, it) => n + it.h, 0) : 0);

/** Top of a line's row, which starts with its block when it has one. `line` is 1-based. */
export const rowTop = (d, line) => (line - 1) * LH + (hasInline(d) ? above(d, line - 1) : 0);

/** Top of the line's code, below its block. */
export const lineTop = (d, line) => rowTop(d, line) + (blockAt(d, line)?.h || 0);

/** The 1-based line whose row (block included) contains vertical position y. */
export function lineAtY(d, y) {
  if (!hasInline(d)) return Math.max(1, Math.floor(y / LH) + 1);
  let acc = 0;
  for (const it of d.inline.items) {
    const start = (it.line - 1) * LH + acc;
    if (y < start) break;
    if (y < start + it.h) return it.line;
    acc += it.h;
  }
  return Math.max(1, Math.floor((y - acc) / LH) + 1);
}
