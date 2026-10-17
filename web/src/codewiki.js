// web/src/codewiki.js
// CodeWiki: the footer's CodeWiki button opens a draft thread in the Agent bar
// with the CodeWiki prompt already in the composer. The user chooses a harness
// and model and sends it; the agent then writes a Markdown wiki of the project
// into .codewiki/, which can be opened and followed like any other file. The
// prompt lives in prgrok/prompts/codewiki.prompt.md (served by codewiki.go).
import { api } from './state.js';
import { showToast } from './ui.js';
import { draftThread } from './thread.js';

async function codeWiki() {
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

export function initCodeWiki() {
  document.getElementById('btn-codewiki')?.addEventListener('click', codeWiki);
}
