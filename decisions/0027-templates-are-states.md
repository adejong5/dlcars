# 0027 — Templates run on the server, each result a state of its own

- **Status:** Accepted
- **Date:** 2026-12-13
- **Builds on:** [0001](0001-old-hardware-is-a-primary-constraint.md),
  [0006](0006-live-updates.md), [0017](0017-lcards-sliders-in-quickjs.md),
  [0026](0026-theme-in-the-site-file.md)
- **Supersedes:** how [0026](0026-theme-in-the-site-file.md)'s templates
  run (the entities they name, and a run per change of their states)

## Context

Templates came to the site file one setting at a time, each with its own
machinery: a theme's ran in a QuickJS engine of its own, on the entities
its text names; a slider's run inside LCARdS's card, which learns the
entities it asks for as it draws; the alert overlay's message helper is
one Jinja2 string recognized by its text. A theme template that builds an
id (`states['input_select.' + x]`) got nothing. The plan (#85) is for any
setting to take a template, so they need one way to run, to know what they
read, to fail, and to reach the pages.

## Decision

- **One resolver runs every template** (`internal/tpl`): JavaScript
  (`[[[ … ]]]`) in a QuickJS engine of its own, run as LCARdS runs its
  cards' templates (`entity`, `config`, `hass`, `states`, `user`,
  `variables`, `theme`), and LCARdS's tokens (`{states.sensor.x.state}`,
  `{entity.attributes.unit}`) in Go, as their raw values.
- **Each template's result is a state**, `tpl.<hash>` of its syntax, text
  and entity, set only when it changes. The server's source has them among
  Home Assistant's states (`Resolver.Source`), so the pages follow a template
  as they follow an entity: the index, the streams' filter and the shared
  fragments need no new kind of key. Templates with the same key share one
  run and one result, across pages and sites.
- **A template's states are looked up from Go as it runs**
  (`dlcarsState`), so one that builds an id gets it, in one run. What it
  read of each is noted: its state, attributes by name (past 32, all of
  it), or all of it. It runs again when that part of one changes, when an
  entity it asked for that Home Assistant didn't have comes, each minute
  when it read the clock, and at most once a minute when it listed every
  state, as Home Assistant runs its own templates.
- **Variables, as LCARdS's cards have them**, at the top of the site file
  and on a page (over the site's): a value, or a template whose result is
  the value. A variable's template runs as a template of its own, once
  however many read it, before them, and they follow its result as they
  follow a state. A template's key includes the variables it reads, so the
  same text on two pages with other variables is two templates. A
  variable's template reads no variables, so they can't loop.
- **A template that fails keeps the value it gave last**, with the error in
  its state's `error` attribute for its consumer to show (the Core, for a
  theme). One that runs past its 1 second limit isn't run again for a
  minute, whatever its states do.
- **Runs are the resolver's, in the background**: a request waits only for
  a template's first result.

## Consequences

- A theme template follows the entities it reads, whatever builds their
  ids, and a change to something it doesn't read runs it no more.
- A template that lists every state (`Object.keys(states)`) costs in
  proportion to the install: it fetches every state in one call, without
  attributes, which come when read. Over 2,000 entities that is some 25
  ms on a desktop processor (`BenchmarkEvery`); a Raspberry Pi 3, some
  ten times slower, should stay well within the 1 second limit, though
  that is not measured.
- A change of a template's result costs one state change, whatever reads
  it: its pages' fragments are rendered once and shared, as for an entity.
- The resolver's results aren't Home Assistant's: `All` lists Home
  Assistant's alone, and the code that needs the source itself (history,
  files, LCARdS's events, the mock's ranges) uses it directly.
- Slider templates still run inside LCARdS's card, which learns what they
  read (0017). Moving their Jinja2 and the other settings onto the
  resolver follows #85's build order.

## Alternatives considered

- **A run per request, keyed by the states the text names**, as themes
  were: it misses built ids, and runs a template again for an attribute it
  doesn't read.
- **Learning by drawing twice**, as sliders do: a lookup from Go gives the
  same in one run.
- **A results store of its own, with its own fan-out to the pages**: every
  consumer would need a second kind of key. As states, results need none.
