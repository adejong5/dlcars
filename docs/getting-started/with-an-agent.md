# Building a site with an AI agent

An AI coding agent can design and write your site files with you: it lists
your Home Assistant entities, proposes pages, writes the YAML, checks it, and
looks at the result. Duotronic LCARS ships a skill for this.

## In a clone of the repository

Clone the repository, set up `.env` ([Running Duotronic LCARS](running.md)), and
start your agent in the clone. [`AGENTS.md`](../../AGENTS.md) tells any agent
(Claude Code, Codex, Cursor, Gemini CLI and others that read it) where the
site files go and to follow the skill. Then ask, for example:

> Build me a security page and a climate page for the hallway tablet.

With several sets of consoles, ask for a site each: the agent writes one
file per site in the folder `SITE` names.

The agent uses:

- `go run ./cmd/dlcars entities -json` to find your real entity ids, with
  `HA_HOST` and `HA_TOKEN` from `.env`. It never needs to see the token.
- `go run ./cmd/dlcars check` to check each change, including entity ids
  Home Assistant doesn't have.
- `go run ./cmd/dlcars` to serve the pages, which refresh on each save.

An agent with a Home Assistant MCP server connected can read your entities
and areas through it instead.

## With the app

The app's site files are in its config folder on the Home Assistant host.
To let an agent work on them:

1. Open the **Samba share** app's `addon_configs` share on the computer
   that runs the agent (for example, mounted at `/mnt/ha/addon_configs`).
2. Clone the repository there and set, in its `.env`:

   ```sh
   SITE=/mnt/ha/addon_configs/<repository>_dlcars/sites
   HA_HOST=homeassistant.local:8123
   HA_TOKEN=…
   ```

3. Start the agent in the clone. It edits the app's files over the share;
   the app picks each change up within a few seconds and the Core in the
   sidebar shows the result.

`dlcars check` and `entities` run in the clone against the same Home
Assistant. You don't need to run the server in the clone.

## The Claude Code plugin

For Claude Code, the plugin adds the skill everywhere, two commands
(`/dlcars:site` to design a site step by step, `/dlcars:check` to check
one), and a hook that checks each site file Claude writes and makes it fix
any problem straight away:

```
/plugin marketplace add adejong5/dlcars
/plugin install dlcars@dlcars
```

The hook needs the `dlcars` command: a clone with Go (it runs
`go run ./cmd/dlcars`), or the binary on your PATH.

## Your data

Your site files, entity ids and token stay on your machine: `site/` and
`.env` are ignored by git, and the skill tells agents never to copy them into
the repository. What you share with the agent's provider is governed by that
agent's own settings.
