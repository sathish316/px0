import test from 'node:test';
import assert from 'node:assert/strict';
import { filterCatalog } from './refactor-filter.js';

const cats = [
  { name: 'Structure & Size', strategies: [
    { id: 'a', name: 'Extract Method', summary: 'Break a long function up.', prompt: 'Split into smaller functions.' },
    { id: 'b', name: 'Guard Clauses', summary: 'Flatten nesting.', prompt: 'Use early returns.' },
  ] },
  { name: 'Readability & Naming', strategies: [
    { id: 'c', name: 'Clarify Names', summary: 'Rename vague identifiers.', prompt: 'Rename unclear variables.' },
  ] },
];
const ids = r => r.flatMap(c => c.strategies.map(s => s.id));

test('empty query keeps the catalog', () => assert.equal(filterCatalog(cats, '  '), cats));
test('category name keeps its whole category', () => assert.deepEqual(ids(filterCatalog(cats, 'structure')), ['a', 'b']));
test('strategy name drops other categories', () => assert.deepEqual(ids(filterCatalog(cats, 'clarify')), ['c']));
test('fuzzy letters match a name', () => assert.deepEqual(ids(filterCatalog(cats, 'extmth')), ['a']));
test('prompt text matches by substring', () => assert.deepEqual(ids(filterCatalog(cats, 'early returns')), ['b']));
test('every token must match', () => assert.deepEqual(ids(filterCatalog(cats, 'naming extract')), []));
test('category plus strategy tokens narrow together', () => assert.deepEqual(ids(filterCatalog(cats, 'structure guard')), ['b']));
