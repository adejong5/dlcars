---
description: Check a Duotronic LCARS site file (a path, or YAML pasted after the command) and explain every problem
argument-hint: "[site.yaml, or paste YAML]"
---

Use the `dlcars` skill to check this site file: $ARGUMENTS

1. If the argument is a path, check that file. If it is YAML, save it to a temporary `.yaml` file first. With no argument, check the site files in `SITE` (default the folder `site/`).
2. Run `dlcars check <file>` (in a clone of the repository: `go run ./cmd/dlcars check <file>`). Without the command, compare each setting with the skill's `references/site-file/` pages and `site.schema.json`, and say that entities weren't checked.
3. Explain each problem and warning in plain words at its line, and why (look the setting up in `references/site-file/`).
4. Give the corrected YAML and check it again, until it loads with no warnings you can't explain. Edit the user's file only if they ask.
