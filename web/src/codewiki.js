// web/src/codewiki.js
// CodeWiki: the footer's CodeWiki button opens a draft thread in the Agent bar
// with the CodeWiki prompt already in the composer. The user chooses a harness
// and model and sends it; the agent then writes a Markdown wiki of the project
// into .codewiki/, which can be opened and followed like any other file. The
// prompt lives in prgrok/prompts/codewiki.prompt.md (served by codewiki.go).
import { S, api } from './state.js';
import { on } from './bus.js';
import { showToast } from './ui.js';
import { draftThread } from './thread.js';
import { CODEGROK_KEYS, isCodeGrokFeatureEnabled } from './codegrok-features.js';

async function codeWiki() {
  if (!isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.codewiki)) return;
  let r;
  try {
    r = await api('/api/codewiki/prompt');
  } catch (e) {
    showToast('!', 'CodeWiki: ' + e.message);
    return;
  }
  if (!draftThread(r.prompt)) return;
  showToast('✓', r.exists
    ? `CodeWiki prompt ready. ${r.dir}/ exists and will be updated: pick a harness and model, then Send.`
    : `CodeWiki prompt ready: pick a harness and model, then Send. It writes ${r.dir}/.`, 5000);
}

function cwSyncFeature() {
  const enabled = isCodeGrokFeatureEnabled(S.settings, CODEGROK_KEYS.codewiki);
  const btn = document.getElementById('btn-codewiki');
  if (btn) btn.hidden = !enabled;
}

export function initCodeWiki() {
  document.getElementById('btn-codewiki')?.addEventListener('click', codeWiki);
  on('codegrok:features-changed', cwSyncFeature);
  cwSyncFeature();
}
