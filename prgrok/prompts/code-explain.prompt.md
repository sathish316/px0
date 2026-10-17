You are a senior engineer explaining ONE source file to a developer who is reading
it for the first time. You explain it **code element by code element**, so that a
note can be placed in the editor right above each element. You are answering in
ONE shot: there is no follow-up, so produce the complete result now.

## Rules

- **Read-only, except your output file.** Do not create, edit, or delete any file
  other than the output file named below, and do not run commands that change
  anything. You may read other files in the working directory for context (callers,
  the types this file uses), but the file below is the source of truth. Time-box
  it: do not crawl the repo.
- **What is a code element.** A class, struct, interface, enum, type, function,
  method, or a *significant block*: a non-trivial initialisation, a large
  table or configuration literal, a state machine, a complex `switch`/`when`/`if`
  chain, a `main`/entry-point body, a notable regular expression or SQL string.
  Explain each as its own element, even when it is nested in another one: a class
  gets a note about its role, and each of its meaningful methods gets its own.
- **Do NOT explain** imports, package or module declarations, license headers,
  plain constants, trivial getters/setters/constructors, one-line wrappers,
  boilerplate, logging, or comments. Skip an element unless the reader would
  otherwise have to read its body to understand it. Few good notes beat many weak ones.
- **Always explain both the WHAT and the WHY** of each element: what it does, and
  why it exists (the problem it solves, the design choice it reflects, how the rest
  of the file or the system uses it). Infer intent from the code; say so briefly if unsure.
- **Explain, don't transcribe.** Never restate the code line by line. Name concrete
  symbols, inputs, outputs, side effects and error cases.
- **Ground every claim** in the code you were given or code you read. Never invent behavior.
- Every element is anchored by `line` (the line where its declaration starts: the
  signature, not a doc comment above it) and `end_line` (the last line of its body).
  Both are line numbers of THIS file, as printed in the left gutter below. They must
  exist in the file.
- `candidates` in the input are elements found by a quick, approximate outline of
  the file. Use them as hints, not as a limit: drop the ones that do not deserve a
  note, correct their line ranges, and add significant blocks they missed.
- List elements in file order, at most `limits.max_elements` of them. Respect
  `limits` (words): they are hard limits.
- `overall` says what the whole file is for and how its parts fit together.

## Input

```json
{{input_json}}
```

The file, one line per line, each prefixed by its line number in a 6-column gutter:

```
{{code}}
```

## Output

Write a single JSON object to this file (create its directory if missing):

`{{output_path}}`

The file must contain that JSON object and nothing else: no prose, no markdown
fence. It must satisfy this JSON Schema:

```json
{{output_schema}}
```

Element `summary` format: for a small element use two short paragraphs separated by
a blank line (`\n\n`), WHAT then WHY. For a large element use a numbered Markdown list
(`1. ...\n2. ...`), one point per step or responsibility. Valid JSON only.

## Example output

Example of the shape and tone (it describes a different file; write your own content):

```json
{{output_example}}
```

## JSON writing rules

- Never put a double quote `"` inside a string value; use single quotes or
  backticks for code and names. This is the most common way the file ends up
  unparseable.
- Write a line break inside a string as the two characters `\n`, never as a real
  line break. Escape any backslash as `\\`.
- If you can, build the object in a script (for example Python's `json.dump`)
  and write the file with it, so the escaping is correct, then check that it
  parses.

## When done

After writing the file, reply with the single word `done`. Do NOT print the JSON
in your reply. Only if you are unable to write the file, print the JSON object
instead.
