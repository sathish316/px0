// web/src/codegrok-features.js
// Single source of truth for all CodeGrok & code-understanding feature toggles
// introduced on this branch. Pure helpers (no DOM imports) so they are trivial
// to unit-test and safe to import anywhere without circular dependencies.

export const CODEGROK_CATEGORY = 'CodeGrok';
export const CODEGROK_MASTER_KEY = 'codegrok.enabled';

export const CODEGROK_KEYS = {
  master: CODEGROK_MASTER_KEY,
  inline: 'codegrok.inline.enabled',
  prgrok: 'codegrok.prgrok.enabled',
  commitgrok: 'codegrok.commitgrok.enabled',
  codewiki: 'codegrok.codewiki.enabled',
  visualizations: 'codegrok.visualizations.enabled',
  agentreview: 'codegrok.agentreview.enabled',
  refactor: 'codegrok.refactor.enabled',
  smells: 'codegrok.smells.enabled',
  visualDiagrams: 'codegrok.visualDiagrams.enabled',
  narration: 'codegrok.narration.enabled',
  queueThread: 'codegrok.queueThread.enabled',
};

export const CODEGROK_SCHEMA = [
  {
    key: CODEGROK_KEYS.master,
    title: 'CodeGrok Features (Master Switch)',
    description: 'Master switch for all CodeGrok and code understanding features. Turning this off hides every feature below without resetting your individual toggles.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.inline,
    title: 'CodeGrok (Inline File Explanation)',
    description: 'Show the CodeGrok button in the sidebar footer to explain the open file inline, element by element, inside the editor.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.prgrok,
    title: 'PRGrok (Pull Request Explanation)',
    description: 'Show the PRGrok button in the sidebar footer to browse GitHub or Bitbucket pull requests and explain diffs hunk by hunk.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.commitgrok,
    title: 'CommitGrok (Commit History Explanation)',
    description: 'Show the CommitGrok button in the sidebar footer to browse local git commit history with a merge graph and explain commits.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.codewiki,
    title: 'CodeWiki (Project Wiki Generator)',
    description: 'Show the CodeWiki button in the sidebar footer to draft an agent thread that generates a navigable Markdown wiki in .codewiki/.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.visualizations,
    title: 'Visualizations (CodeCity 3D)',
    description: 'Show the Visualizations button in the sidebar footer to open interactive repository visualizations such as 3D CodeCity.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.agentreview,
    title: 'AgentReview (AI PR Review)',
    description: 'Show the AgentReview button in the sidebar footer to draft, curate, and publish GitHub pull request reviews with an agent.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.refactor,
    title: 'Refactor Catalog',
    description: 'Show the Refactor tab in the right inspector for catalog-driven refactoring strategies that draft an agent thread.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.smells,
    title: 'Code Smells',
    description: 'Show the Smells tab in the right inspector to detect code smells (STATIC, LSP, and LLM detectors) and send findings to an agent thread.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.visualDiagrams,
    title: 'Visual Explanations (Mermaid Diagrams)',
    description: 'Show the Explain visually button in PRGrok, CommitGrok, and CodeGrok to generate Mermaid diagrams alongside explanations.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.narration,
    title: 'Voice Narration (Kokoro TTS)',
    description: 'Show the Narrate button, voice controls, and speak pills in PRGrok, CommitGrok, and CodeGrok for spoken walkthroughs.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
  {
    key: CODEGROK_KEYS.queueThread,
    title: 'Queue Agent Thread',
    description: 'Enable queueing multiple file and line commands (Alt+Q, selection bar, and context menu) to send together in a single agent thread turn.',
    category: CODEGROK_CATEGORY,
    type: 'boolean',
    default: true,
  },
];

export const CODEGROK_FEATURE_KEYS = CODEGROK_SCHEMA
  .map(item => item.key)
  .filter(key => key !== CODEGROK_MASTER_KEY);

const CODEGROK_KEY_SET = new Set(CODEGROK_SCHEMA.map(item => item.key));

export function isCodeGrokSettingKey(key) {
  return CODEGROK_KEY_SET.has(key);
}

/**
 * Evaluates one boolean CodeGrok setting key, defaulting to true when unset.
 */
export function isCodeGrokSettingTrue(settings, key) {
  if (!settings || settings[key] === undefined || settings[key] === null) return true;
  const val = settings[key];
  if (typeof val === 'boolean') return val;
  if (val === 'false') return false;
  if (val === 'true') return true;
  return Boolean(val);
}

/**
 * Evaluates whether a CodeGrok feature is effectively enabled (master switch
 * AND the individual feature toggle must both be true).
 */
export function isCodeGrokFeatureEnabled(settings, key) {
  if (!isCodeGrokSettingTrue(settings, CODEGROK_MASTER_KEY)) return false;
  if (!key || key === CODEGROK_MASTER_KEY) return true;
  return isCodeGrokSettingTrue(settings, key);
}

/**
 * Summarizes enabled feature counts for the CodeGrok settings header.
 */
export function countEnabledCodeGrokFeatures(settings) {
  const masterOn = isCodeGrokSettingTrue(settings, CODEGROK_MASTER_KEY);
  const total = CODEGROK_FEATURE_KEYS.length;
  let individualOn = 0;
  for (const key of CODEGROK_FEATURE_KEYS) {
    if (isCodeGrokSettingTrue(settings, key)) individualOn++;
  }
  return {
    masterOn,
    individualOn,
    enabled: masterOn ? individualOn : 0,
    total,
  };
}
