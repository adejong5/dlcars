# 0010 — The documentation website: VitePress over the docs folder

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

The documentation lives in `docs/` as Markdown written to read on GitHub:
each folder's index is a `README.md`, pages link to each other as relative
`.md` files, and parts of it are generated (`tools/sitedocs`). A website
adds search, navigation and a stable address for people setting up
consoles, but the Markdown must keep working on GitHub, and in the agent
skill that copies it, unchanged.

## Decision

`docs/` is also a **VitePress** site (`docs/.vitepress/`, `docs/package.json`),
built and published to GitHub Pages by `.github/workflows/docs.yml`.

- **The Markdown isn't changed for the site.** The config adapts GitHub's
  conventions: `rewrites` serves each `README.md` as its folder's index (and
  a link rule points links at it), headings get GitHub's anchors
  (`github-slugger`), and links to files outside `docs/` or that aren't
  Markdown go to the file on GitHub.
- **The default theme**, recolored with the classic LCARS palette and the
  dashboards' Antonio font, with its local search. The sidebar is an LCARS
  column, one block per group of pages, under a top elbow: one small
  component (`docs/.vitepress/theme/LcarsElbow.vue`) in the layout's
  `layout-bottom` slot, and CSS over the default layout. On narrow screens
  the elbow drops away and the slide-out menu keeps the blocks.
- **CI builds the site** on every change, so a link to a missing page fails
  the build.

## Consequences

- Node and npm are needed only for the website, and only in `docs/`; the
  server, its tests and the image don't use them.
- `docs/package-lock.json` has to be kept current.
- The site needs JavaScript and a current browser to navigate and search.
  That suits people reading documentation; the dashboards' old-browser rule
  ([0001](0001-old-hardware-is-a-primary-constraint.md)) is about the
  consoles.
- A new page needs an entry in the sidebar (`docs/.vitepress/config.mts`).

## Alternatives considered

- **Hugo.** A single Go binary with no Node, and plain HTML output. Rejected
  because Hugo expects `_index.md` where these docs have `README.md`, so it
  would need renamed files, a content adapter or a generated copy of the
  tree, plus link render hooks for `.md` links, and search, navigation and
  dark mode would come from a third-party theme that has to track Hugo's
  releases.
- **GitHub's own Markdown view only.** No setup, but no search or
  navigation, and no address that reads as documentation.
