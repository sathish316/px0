// web/src/refactor-filter.js
// Filtering for the Refactor catalog. No DOM, so it is unit-testable.

/* True when every character of `needle` appears in `text` in order. */
function subsequence(needle, text) {
  let i = 0;
  for (let j = 0; j < text.length && i < needle.length; j++) if (text[j] === needle[i]) i++;
  return i === needle.length;
}

/* A token matches a short field (name, category, summary) by substring or
   in-order letters; the long prompt only by substring, where letters would
   match almost anything. */
function tokenMatches(tok, fields, prompt) {
  if (fields.some(f => f.includes(tok) || (tok.length > 1 && subsequence(tok, f)))) return true;
  return prompt.includes(tok);
}

/* Categories and strategies matching `query`. Every space-separated token must
   match the strategy or its category, so "naming clarify" narrows to one item
   while a category name alone keeps that whole category. Names the matches in
   `categories`' original order; an empty query returns the catalog untouched. */
export function filterCatalog(categories, query) {
  const toks = (query || '').toLowerCase().split(/\s+/).filter(Boolean);
  if (!toks.length) return categories;
  const out = [];
  for (const c of categories) {
    const cat = c.name.toLowerCase();
    const strategies = c.strategies.filter(s => {
      const fields = [cat, s.name.toLowerCase(), (s.summary || '').toLowerCase()];
      const prompt = s.prompt.toLowerCase();
      return toks.every(t => tokenMatches(t, fields, prompt));
    });
    if (strategies.length) out.push({ ...c, strategies });
  }
  return out;
}
