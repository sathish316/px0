import { describe, expect, test } from 'bun:test';

// inline.js only needs a ResizeObserver and the editor's elements at import.
globalThis.ResizeObserver = class { observe() {} unobserve() {} };
globalThis.document = globalThis.document || { querySelector: () => null, baseURI: 'http://x/', documentElement: { style: {} } };
globalThis.navigator = globalThis.navigator || { platform: '' };
globalThis.localStorage = globalThis.localStorage || { getItem: () => null, setItem() {} };

const { lineAtY, lineTop, rowTop, hasInline, inlineTotal, blockAt } = await import('./inline.js');
const LH = 20;

const doc = blocks => ({
  total: 100,
  inline: blocks.length ? {
    items: blocks.map(([line, h]) => ({ line, h, el: null })),
    byLine: new Map(blocks.map(([line, h]) => [line, { line, h }])),
  } : null,
});

describe('inline blocks and the virtualized rows', () => {
  test('without blocks it is the plain line-height arithmetic', () => {
    const d = doc([]);
    expect(hasInline(d)).toBe(false);
    expect(rowTop(d, 1)).toBe(0);
    expect(rowTop(d, 11)).toBe(10 * LH);
    expect(lineTop(d, 11)).toBe(10 * LH);
    expect(lineAtY(d, 0)).toBe(1);
    expect(lineAtY(d, 10 * LH + 5)).toBe(11);
    expect(inlineTotal(d)).toBe(0);
  });

  test('a block pushes the rows below it down and belongs to its own row', () => {
    const d = doc([[1, 100], [5, 60]]);
    expect(inlineTotal(d)).toBe(160);
    expect(rowTop(d, 1)).toBe(0); // the row starts with its block
    expect(lineTop(d, 1)).toBe(100); // the code is below the block
    expect(rowTop(d, 2)).toBe(100 + LH);
    expect(rowTop(d, 5)).toBe(100 + 4 * LH);
    expect(lineTop(d, 5)).toBe(100 + 4 * LH + 60);
    expect(rowTop(d, 6)).toBe(160 + 5 * LH);
    expect(blockAt(d, 5).h).toBe(60);
    expect(blockAt(d, 4)).toBe(null);
  });

  test('lineAtY inverts rowTop everywhere, blocks included', () => {
    const d = doc([[1, 100], [5, 60], [40, 33]]);
    for (let line = 1; line <= 100; line++) {
      const top = rowTop(d, line);
      const height = LH + (blockAt(d, line)?.h || 0);
      expect(lineAtY(d, top)).toBe(line);
      expect(lineAtY(d, top + height - 1)).toBe(line);
    }
  });
});
