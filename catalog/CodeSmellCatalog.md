<!--
  Code smell catalog. Same shape as RefactorCatalog.md:

    # Category            a group
    ## Smell name         one smell
    > One-line summary.   shown under the name

  Under a smell, these lines are read by px0 and removed from the text:

    Detector: STATIC | LSP | LLM     how it is detected (shown as a colored tag; GIT is not built yet)
    Key: some-key                    which built-in detector runs (STATIC and LSP only; LLM smells run an agent)
    Fix: text                        the refactoring suggested when you press Fix

  The rest is the text of the smell. {name:default} is a placeholder: the pane shows
  an editable box and the detector reads the value (for example a threshold).
  For LLM smells the text is the prompt sent to the agent. px0 fills in {{file}}, {{language}},
  {{content}} and {{package_files}} and appends the reply format, so keep the prompt short.
-->

# Bloaters

## Long method
> A function that does too much and needs scrolling to follow.

Detector: STATIC
Key: long-method
Fix: Extract Method. Split it into small functions that each do one thing and are named for it.

Flags functions longer than {max_lines:50} lines or with a cyclomatic complexity above {max_complexity:15}.

## Large class
> A class or struct with too many fields or methods.

Detector: STATIC
Key: large-class
Fix: Extract Class or Move Method. Group the fields and methods that belong together and move each group out.

Flags a class or struct with more than {max_fields:15} fields or {max_methods:20} methods. For Go, methods are counted across the whole package.

## God class
> A class that owns several unrelated responsibilities.

Detector: LLM
Fix: Extract Class and Move Method along the responsibility groups, so each new type changes for one reason only.

You are reviewing {{language}} code for the "God class" smell: a class, struct or module-level object that violates the single responsibility principle by doing too many unrelated things.

Look at the types in the file below. For each one, list the distinct responsibilities it carries (for example routing, caching, persistence, rendering, orchestration) and which of its fields and methods belong to each. Report a type only when it has three or more responsibilities that share little state. A large but cohesive type is not a God class. Methods of the same package may live in these other files: {{package_files}}.

File `{{file}}`:

{{content}}

# Excessive Coupling

## Feature envy
> A method that uses another object's data more than its own.

Detector: STATIC
Key: feature-envy
Fix: Move Method. Move the method to the type whose data it uses, or pass it only what it needs.

Flags a method that reads one other object's members at least {min_foreign:4} times and more than twice as often as its own.

## Law of Demeter
> Call chains that reach through several objects.

Detector: STATIC
Key: law-of-demeter
Fix: Hide Delegate. Add a method on the first object that does the work, so callers stop reaching through it.

Flags chains such as a.b().c().d() with more than {max_chain:3} member hops. Common fluent calls such as map, filter or join are not counted.

# Dispensables

## Duplicate code
> The same logic copied in several places.

Detector: STATIC
Key: duplicate-code
Fix: Extract Method. Move the repeated block into one function and call it from each place.

Flags blocks of at least {min_tokens:60} similar tokens that appear more than once in the file. Names and literals are ignored, so renamed copies are found.

## Dead code
> Functions, types and values that nothing uses.

Detector: LSP
Key: dead-code
Fix: Remove Dead Code. Delete each unused symbol, after checking it is not used by reflection, tests or an external caller.

Asks the language server for the references of each top-level symbol in the file and flags those with none.

## Misleading or redundant comments
> Comments that contradict the code or only repeat it.

Detector: LLM
Fix: Remove or rewrite each comment, so it says why the code does something and not what it already says.

You are reviewing {{language}} code for the "misleading or redundant comments" smell.

A comment is misleading when it no longer matches the code beside it, for example it says "retries 3 times" above a loop that runs 5 times. A comment is redundant when it only restates the code, for example "increment i" above `i++`. Ignore license headers, doc comments that explain a public API, TODOs and comments that explain why.

File `{{file}}`:

{{content}}
