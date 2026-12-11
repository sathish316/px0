# PRGrok

PRGrok lists your project's pull requests and explains one of them, hunk by hunk, with diagrams, and as a spoken walkthrough. Click the PR button in the sidebar footer (right of the skyscraper) to open it; click it again, or choose **Back to editor**, to return to your tabs.

It works on GitHub and Bitbucket projects. The host comes from the project's git remote.

| Host | Needs | Used for |
| :--- | :--- | :--- |
| GitHub | the [`gh`](https://cli.github.com) CLI, logged in | listing PRs and fetching a PR's diff |
| Bitbucket | the `twg` CLI, logged in | listing PRs and fetching a PR's diff |

PRGrok is independent of the PR review mode (`px0 <PR URL>`): nothing is checked out. It reads PRs through the CLIs and never edits your files.

## Browsing

The left pane shows 10 pull requests per page with **Prev** and **Next**, and a state filter (Open, Closed, All on GitHub). Click one to load its diff in the center pane.

Bitbucket projects get two filters instead:

- **Type** is a multiselect of Draft, Open, Merged and Declined, plus All. It defaults to Open and Draft (every open PR). "Open" means a non-draft open PR; a draft is an open PR flagged as a draft. Picking several types queries each one and merges the results by last update, so a page can hold more than 10 PRs.
- **Sort** is Latest first (the default) or Earliest first. PRs are ordered by number, which follows creation order, across the whole list rather than just the page on screen. Earliest first reads the list from the other end, so it makes a few more twg calls per page.
- **Author** lists the authors on the page you are looking at and defaults to All authors. It filters that page only; the choice stays when you change page.

## Reading a PR

The control bar has:

- **View**: **Entire PR** or **One file at a time** (with a file dropdown), and a **Side by side** or **Unified** layout. Side by side is the default and uses the full width.
- **Diff**: the plain diff.
- In **One file at a time**, **Prev file** and **Next file** buttons above and below the diff show the neighboring file paths. The first file disables Prev and the last disables Next. Navigation also updates the file dropdown and starts at the top of the selected file. The gh and twg diff commands fetch the full PR diff, which is reused when switching files.
- **Explain Hunks**: a note for the PR, each file and each hunk saying what changed and why, with extra notes for the elements of a busy hunk, placed above the lines they describe.
- **Explain visually**: the same overview plus up to three Mermaid diagrams (ER, sequence, architecture before/after, state, flowchart) with an explanation of each.
- **Narrate**: turns the current explanation into spoken talking points. It needs an Explain Hunks or Explain visually result first, and says so if there is none.
- **Regenerate**: runs the agent again for the current view.

Each of these is **one run of a coding harness**, for the **whole PR** whichever view is showing (the view only filters what you see). It runs as a thread, so you watch the agent work live in the Agent bar. Pick the harness and model with the dropdowns in the control bar (the same selection as the Agent bar). **Cancel** stops a run.

## Narration and voices

Narrate shows a voice row: minutes, accent, gender, voice, speed, **Download**, **Try**, and play, pause, previous, next and stop. Speech is generated in your browser with [Kokoro](https://huggingface.co/onnx-community/Kokoro-82M-v1.0-ONNX). The first **Download** (or first Play) fetches the 82M-parameter model (about 80 MB) through px0, which saves it in `~/.prgrok/cache/voicemodels/`. It is downloaded once: later sessions, other ports and other projects read it from disk. Delete that folder to fetch it again. Each narrated note gets a **speak** pill that plays just that note, and the note being spoken is highlighted.

## Saved results

Results are saved so that leaving a file and coming back, or reopening the PR, is instant and costs no agent run. They live in `~/.px0/cache/data/prgrok/` (or `$XDG_CACHE_HOME/px0/data/prgrok/`), one JSON file per PR and action. A new commit on the PR starts fresh results; **Regenerate** replaces a saved one.

## Prompts

The prompts, and the JSON each action takes in and must return, are plain files you can edit: [`prgrok/prompts/`](../../prgrok/prompts/README.md). In dev mode (`start-dev.sh`) they are re-read on every run.

The PR list pager provides `<<` (first page), `<` (previous), `>` (next), and `>>` (last). Page boundaries come from GitHub `gh api` Link headers or Bitbucket `twg` pagination metadata. When a CLI omits the total, the last-page action locates it using paginated CLI queries.
