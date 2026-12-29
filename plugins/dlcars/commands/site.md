---
description: Design and write Duotronic LCARS dashboards with you, step by step
argument-hint: "[what the consoles are for]"
---

Use the `dlcars` skill to design the user's Duotronic LCARS site with them and then build it. Their brief: $ARGUMENTS

Follow the skill's Workflow. In Claude Code:

1. **Find out the goal** with the AskUserQuestion tool: up to four short questions per call (which consoles and where, what each is for, which rooms or systems), each with two to four options and your recommendation first. Skip what the brief already answers.
2. **Get the entities** with `dlcars entities -json` (or `go run ./cmd/dlcars entities -json` in a clone), narrowed with `-domain`, `-area` or a search, or with Home Assistant tools if connected. If Home Assistant isn't configured, ask the user to set `HA_HOST` and `HA_TOKEN` in `.env`; never read the token back.
3. **Propose** with AskUserQuestion: one question, one or two site plans as options, each option's `preview` a sketch of the pages and their sections in a text box, and its description naming the entities each section shows. Put your recommendation first.
4. **Build**: write the site file (a `.yaml` file in the folder `SITE` names, default `site/`, such as `site/home.yaml`); the plugin's hook checks it after each edit, so fix everything it reports.
5. **Show it**: start the server if it isn't running and, with a browser tool, screenshot each page at its `screen` size (default 1920×1080).
6. **Check it against the spec**: go through "What the site file decides" in the skill's `references/design/spec-check.md` with each screenshot and the site file, fix what misses, and fix every warning that cites a rule (lcars-spec N2).

Hand it over with the page URLs, any placeholder entities to replace, each spec rule as met, fixed or left with its reason, and two or three ideas for later.
