# CodeGrok

CodeGrok explains the file you are reading, **inside the editor**. It is the third Grok, after [PRGrok](prgrok.md) (pull requests) and [CommitGrok](commitgrok.md) (commits), and it uses the same agent run, saved results and narration.

Open a file, then click the CodeGrok button in the sidebar footer (right of the commit button). A control bar appears above the editor. It is not a separate mode: your tabs, caret, search and shortcuts stay as they are. Click the button again, or **Close**, to hide the bar and the notes.

## What it does

| Button | What it adds to the editor |
| :--- | :--- |
| **Code** | Nothing: the plain file. |
| **Explain CodeElements** | A note above every class, struct, interface, function, method and significant block (a state machine, a large table, a complex branch, an entry point), plus an overview of the file above line 1. Each note says what the element does and why it exists. Imports, constants, trivial getters and boilerplate get no note. |
| **Explain visually** | The same notes, shorter, with a Mermaid diagram on the elements where a picture helps: a flowchart for branching logic, a sequence diagram for a flow across calls, a class or ER diagram for a data model, a state diagram for a lifecycle. A diagram of how the file's parts connect can sit above line 1. |
| **Narrate** | Turns the current explanation into spoken talking points. Each note and diagram gets a **speak** pill; the note being spoken is highlighted and scrolled into view. It needs an Explain result first. |
| **Regenerate** | Runs the agent again. |

Pick the harness and model in the control bar (the same selection as the Agent bar); **Cancel** stops a run, and the run is a thread you can watch in the Agent bar. Narration uses the voice row described in [PRGrok](prgrok.md#narration-and-voices).

The notes are laid between the editor's rows. Scrolling, the caret, search, go to line and the Vim motions all account for their height, so the file reads normally with the notes in it. Diagram zoom and pan work in place; full screen is not offered inside the editor.

## Saved results

Results are saved in `~/.px0/cache/data/codegrok/<repo>/<file>/<content hash>/` (or under `$XDG_CACHE_HOME/px0/data/codegrok/`), one JSON file per action. The key is the repository, the file's path and a hash of its **content**: edit the file and its notes start fresh, while an unchanged file finds its old notes again (a different clone or branch included). Switching tabs with the bar open follows the new file; saved notes for it are one click away.

## How it is built

CodeGrok adds only what is specific to a file; the rest is the engine PRGrok and CommitGrok already use.

- **Server**: [`codegrok.go`](../../codegrok.go) reads the file, builds an approximate outline of its elements (the same outline as the symbol panel, with each element's line range worked out) that seeds the agent, validates the reply against the file's real line numbers, and keys the cache. `grokRun` and `grokResult` in [`prgrok.go`](../../prgrok.go) do the rest.
- **Prompts**: [`code-explain`](../../prgrok/prompts/code-explain.prompt.md) and [`code-visual`](../../prgrok/prompts/code-visual.prompt.md) are written for code elements rather than hunks. Narrate reuses the existing [narrate prompt](../../prgrok/prompts/narrate.prompt.md).
- **Web**: [`codegrok.js`](../../web/src/codegrok.js) builds the notes and diagrams from a result; [`grokview.js`](../../web/src/grokview.js) is the toolbar, run, saved results and voice; [`inline.js`](../../web/src/inline.js) lets the virtualized editor hold blocks between rows.
