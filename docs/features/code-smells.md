# Code smells

The **Smells** tab in the right inspector lists code smells from a catalog you own and edit. Tick the ones you care about and press **Detect**: each one runs its detector on the open file and the Results box says yes or no, with details. **Fix** then opens an **unsent** thread holding the findings and the file, so you pick the harness and model and press Send.

## Using it

1. Open a file (Go and JavaScript have detectors).
2. Open the Smells tab. Tick smells one by one, or use **Select all** (it acts on the smells the filter box leaves visible).
3. Smells with a threshold, such as `max lines`, show a text box with the default filled in. Edit it before pressing Detect.
4. Press **Detect**. Results show **YES** (found, with a line and a reason per finding), **NO**, **N/A** (the detector cannot run here, with what to install) or **ERR**. Click a finding to jump to its line.
5. Press **Fix** (all findings) or the Fix button on one result. The thread is anchored to the whole file and starts with each smell's suggested refactoring.

The filter box matches category, smell name, summary and detector kind, by letters in order, so `lsp` or `dup` narrows the list.

## Detector kinds

Each smell carries a colored tag:

| Tag | How it decides | Needs |
|---|---|---|
| **STATIC** | Parses the file in-process (`go/parser` for Go, a small scanner for JavaScript). No model, milliseconds. | Nothing to install. |
| **LSP** | Asks the language server (Dead code: references of each top-level symbol). | gopls, or typescript-language-server with typescript. Without one the result is N/A and says what to install. |
| **LLM** | Starts an agent thread with the smell's prompt and the numbered file, and reads a JSON reply. | A coding harness selected in the Agent bar. The thread appears in the Threads tab. |

GIT detectors (smells found from history, such as shotgun surgery) are planned, not built.

The LLM reply contract, appended to every LLM prompt:

```json
{"present": true, "findings": [{"symbol": "Server", "line": 55, "end_line": 400, "message": "one sentence"}]}
```

## The catalog

`~/.px0/data/catalog/CodeSmellCatalog.md` (or `$XDG_CONFIG_HOME/px0/data/catalog/`), created from the bundled [`catalog/CodeSmellCatalog.md`](../../catalog/CodeSmellCatalog.md) the first time it is needed. An existing file is never overwritten. The pencil opens it in your editor and the reload icon re-reads it.

```markdown
# Category            <- H1: a group
## Smell name         <- H2: one smell
> One-line summary.
Detector: STATIC      <- STATIC, LSP or LLM
Key: long-method      <- which built-in detector runs (STATIC and LSP)
Fix: Extract Method.  <- shown to the agent when you press Fix
Text. {name:default} is an editable box whose value the detector reads.
```

For an LLM smell the text is the prompt. `{{file}}`, `{{language}}`, `{{content}}` and `{{package_files}}` are filled in by px0; `{name:default}` values are substituted too.

Built-in keys: `long-method`, `large-class`, `feature-envy`, `law-of-demeter`, `duplicate-code` (STATIC) and `dead-code` (LSP). Their placeholders are `max_lines`, `max_complexity`, `max_fields`, `max_methods`, `min_foreign`, `max_chain` and `min_tokens`.

## Limits

- Detection covers the open file. Duplicate code looks within the file; Large class counts a Go type's methods across its package.
- Dead code skips Go methods and exported Go names, which may be used through an interface or by other modules.
- The JavaScript scanner reads the token stream, not a full syntax tree. It handles strings, templates, regexes and comments but treats unusual syntax approximately.
