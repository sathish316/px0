# CodeWiki

CodeWiki has a coding harness write a wiki of your project: Markdown pages in a **`.codewiki/`** folder at the project root, which you then read in px0 like any other files. It is a port of the `codewiki` skill's prompt, without the HTML rendering.

## Using it

1. Click the **CodeWiki** button in the sidebar footer (right of the CodeGrok button).
2. The Agent bar opens a new thread with the CodeWiki prompt already in the message box. **Nothing runs yet.** Read or edit the prompt if you like.
3. Choose a **harness and model** in the thread's dropdowns and press **Send**. The agent explores the repository and writes the files. You can watch it work in the thread.
4. When it finishes, open `.codewiki/README.md` in the file explorer (reindex with the explorer's refresh button if the folder is not there yet) and follow the links. Markdown pages render, with their Mermaid diagrams.

If `.codewiki/` already exists the same prompt updates it, keeping manual additions.

## What it writes

```
.codewiki/
├── README.md                    index with a link to every page and a reading order
├── 1-project-overview.md        purpose, stack, features, structure, getting started
├── 2-architecture-overview.md   C4 context, container and component diagrams, modules, patterns, decisions
├── 3-workflow-overview.md       core workflows as sequence diagrams, data flow, state, error handling
├── 4-boundary-interfaces.md     APIs, integrations, webhooks, queues, CLI
├── 5-database-overview.md       only if the project has a database: ERD, entities, access patterns
└── 6-deep-dive/                 one page per major module (typically 3 to 10)
```

Pages link to each other with relative links, and the agent checks its own diagrams and file references at the end.

## The prompt

The prompt is [`prgrok/prompts/codewiki.prompt.md`](../../prgrok/prompts/codewiki.prompt.md), embedded in the binary and served by [`codewiki.go`](../../codewiki.go). Its first line becomes the thread's title. In dev mode (`start-dev.sh`), or with `PX0_PRGROK_PROMPTS` set to a folder holding your own copy, it is re-read on every click, so you can tailor it. Because it is a plain thread, the harness's usual permissions and the Agent bar's queue work as for any other thread.
