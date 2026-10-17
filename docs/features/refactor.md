# Refactor

The **Refactor** tab in the right inspector lists refactoring strategies from a catalog you own and edit. Choosing one opens an **unsent** thread, so you pick the harness and model and press Send.

## Using it

1. Select some lines in a file, or just open the file.
2. Open the Refactor tab. The header shows the target: `path:lines` for a selection, or the file path for the whole file.
3. Click a strategy (its radio button). Threads opens with the strategy prompt and the target already in the composer, anchored to the file and lines.
4. Choose a harness and model, then press Send.

Strategies with placeholders such as `{max_lines:40}` show a text box with the default filled in. Edit it before clicking the strategy; click again to rebuild the draft after changing a value.

The filter box at the top narrows the list as you type. Every space-separated word must match the strategy or its category, by letters in order for names and summaries or by exact text for the prompt. A category name alone keeps that whole category.

Use the pencil icon to open the catalog in your editor and the reload icon to re-read it after editing. When the tabs do not fit the header, the extra ones move into the `»` menu.

## The catalog

`~/.px0/data/catalog/RefactorCatalog.md` (or `$XDG_CONFIG_HOME/px0/data/catalog/`). It is created from the bundled [`catalog/RefactorCatalog.md`](../../catalog/RefactorCatalog.md) the first time it is needed, by `start-dev.sh`, `start-ide-dev.sh`, `install-ide.sh`, or the server itself. An existing file is never overwritten.

```markdown
# Category            <- H1: a group
## Strategy name      <- H2: one refactoring
> One-line summary.   <- optional; shown under the name
The prompt sent to the agent. {name:default} becomes an editable box.
```

The editor opens through `$PX0_EDITOR` if set (command plus args, path appended), else the OS default for text files (`open -t`, `xdg-open`, `start`).
