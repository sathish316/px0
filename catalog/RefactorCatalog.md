# Structure & Size

## Extract Method
> Break a long function into smaller, well-named ones.

Split this code into smaller functions of at most {max_lines:40} lines each. Give each a name that describes its single responsibility. Preserve behavior and public signatures.

## Replace If-Else with Guard Clauses
> Flatten nested if-else using early returns.

Replace nested if-else blocks with guard clauses and early returns. Preserve behavior.

# Readability & Naming

## Clarify Names
> Rename vague identifiers so intent is obvious.

Rename unclear variables, functions, and parameters to descriptive names that follow the file's existing conventions. Keep the {scope:local} scope and don't change public APIs unless asked.

## Replace Magic Values
> Turn unexplained literals into named constants.

Replace unexplained numbers and strings with well-named constants. Place them at {location:top of file} and leave obvious values like 0, 1, and "" alone.
