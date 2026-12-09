# Duotronic LCARS plugin for Claude Code

A skill for designing, writing and checking [Duotronic LCARS](../../README.md) site
files, with:

- the site file reference, design guide and example site, in
  `skills/dlcars/references/` (copied from `docs/` by `tools/sitedocs`; edit
  the originals);
- `/dlcars:site` to design a site step by step, and `/dlcars:check` to
  check one;
- a hook that runs `dlcars check` on each site file Claude writes. It needs
  the `dlcars` command: the binary on PATH, or a clone of the repository
  with Go.

Install:

```
/plugin marketplace add adejong5/dlcars
/plugin install dlcars@dlcars
```

The skill also works without installing anything when an agent works in a
clone of the repository: [`AGENTS.md`](../../AGENTS.md) points it here.
