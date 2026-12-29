# 0030 — The LCARS specification is the authority on design; Duotronic LCARS owns only its side of each rule

- **Status:** Accepted
- **Date:** 2026-12-29
- **Builds on:** [0018](0018-our-own-lcars-stylesheet.md),
  [0022](0022-item-animations-follow-lcards.md)

## Context

The [LCARS specification](https://github.com/adejong5/lcars-spec) (MIT)
writes down how an LCARS screen is built: about a hundred numbered rules,
each saying *must*, *should* or *may*, and a conformance checklist of the
musts at two levels, Look and Console, with a form for saying that a design
follows it. Duotronic LCARS is one of its sources, and follows it.

The spec changes often: rules are added, retitled and reworded. Pages of
Duotronic LCARS's documentation that retell its rules in their own words
fall behind it, and then say something neither project means. A site
designer, or an agent writing a site file, needs to know which rules a site
file decides and how; a reader needs to know which rules Duotronic LCARS
keeps, and which it doesn't.

## Decision

- **The spec decides how the look works.** Duotronic LCARS doesn't keep a
  design language of its own beside it: its documentation describes its own
  layouts, components, palette and animations, and links the spec for the
  rest.
- **Duotronic LCARS pins one commit of the spec.**
  `go run ./tools/specsync [commit]` (by default the tip of the spec's
  main branch) is the only step that reads the spec from the network. It
  vendors into `third_party/lcars-spec/` the spec's license, its
  conformance checklist, and an index of its rules made from its pages
  (`rules.json`: each rule's id, title, page, anchor, strength and level,
  and the commit and its date). A rule's strength is *must* when the
  checklist cites it, and otherwise the strongest word of its statement;
  the tool notes where the two disagree. The server, `tools/sitedocs` and
  the tests read only the vendored files.
- **Duotronic LCARS owns only the mapping.**
  `internal/spec/conformance.yaml` says, for every rule in the index, how
  it is met: by the server (with the test that proves it, or none), by the
  site file (its settings and their documentation), by both, not met
  (`breaks`, with the reason), or not applicable to a dashboard the server
  draws. It never restates a rule.
- **Moving the pin surfaces new rules as decisions.** `go test` fails for
  every rule of the pinned index that the mapping doesn't have, and for
  every rule the mapping names that the index no longer has. Each is
  decided and written down before the pin moves.
- **A disagreement is fixed or recorded.** Where Duotronic LCARS doesn't
  meet a rule, it is either changed to meet it, or the mapping records it
  as `breaks`. The maintainer raises the rule with the spec, as an issue on
  its repository, where the rule itself seems wrong.
- **Generated documentation never restates a rule.**
  `go run ./tools/sitedocs` writes the tables of
  [Checking a design against the spec](../docs/design/spec-check.md) and the
  conformance statement, in the spec's own form, from the vendored files
  and the mapping: the spec's own check text from its checklist, each rule
  linked to the spec at the pinned commit (an address that never changes),
  and Duotronic LCARS's side from the mapping. The statement names every
  must the mapping marks `breaks`.
- **`dlcars check` cites the rule.** A warning about a rule a site file can
  be seen to miss ends with its id (`lcars-spec N2`), and looks only for a
  clear miss.

## Consequences

- The conformance statement is a public claim, kept true by the tests: a
  rule can't be left out, and the statement changes with the mapping.
- A rule's words, and the checklist's, are read where the spec keeps them;
  Duotronic LCARS's pages change only when its own side does, or when the
  pin moves.
- Moving the pin is a deliberate step, reviewed like any change: the new
  index and checklist, the mapping's new entries, and the regenerated pages.
- The mapping records what isn't verified as such, rather than claiming
  it.

## Alternatives considered

- **Keep retelling the rules in Duotronic LCARS's documentation.** Rejected:
  it drifts from the spec, and two wordings of one rule invite two
  meanings.
- **Read the spec from its repository when the docs are generated or the
  tests run.** Rejected: builds and tests would need the network, and the
  spec could change under a release without anyone deciding it.
- **Copy the spec's rule pages into the repository.** Rejected: only the
  index, the checklist and the license are needed to map and link the
  rules, and a copy of the prose is a second place to read them that falls
  behind.
