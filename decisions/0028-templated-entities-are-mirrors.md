# 0028 — A templated entity is a mirror state

- **Status:** Accepted
- **Date:** 2026-12-16
- **Builds on:** [0027](0027-templates-are-states.md)

## Context

#85's steps 5 and 6 let an item's, a control's, an entity button's and a
slider's `entity` be a template, and a control's `perform-action` take
templates in `perform_action`, `data` and `target`. An element's entity is
what the index maps its changes by, what its stream follows, what its
other templates read as `entity`, and what a press or a slider's move acts
on. A template's result (0027) is a text, the entity's id: following the
id alone would leave every one of those to look the entity up again, and
to follow a key that changes.

## Decision

- **A templated entity is a state of its own, its mirror**:
  `tpl.entity_<hash>`, a copy of the entity its template names (its state,
  attributes and last update), with the entity's id in the `dlcars_entity`
  attribute (not `entity_id`, which a group's attributes have). The
  resolver runs it as a template of its own (`site.SyntaxEntity`), after
  the template it mirrors, and again when that template's result changes.
  A change of the entity is copied into it without a run, as soon as the
  resolver takes the change: it takes changes before each template it
  runs, so the copy waits at most for the template running, not for every
  template due. The element's entity is the mirror, so the index,
  the streams' filter, the shared fragments and the page's wait for first
  results need nothing new. A template whose entity is a mirror runs after
  it, and reads, as `entity`, the entity it names (a Jinja2 template is
  sent its id).
- **A result that isn't an entity id keeps the entity it named last**, with
  an `error` attribute the Core shows; before a good one the mirror is
  `unavailable`, as an entity Home Assistant doesn't have.
- **A press acts on the entity its button was drawn with.** A templated
  control's button and slider send, with a press or a move, the entity
  they were drawn with. The server takes it if the mirror named it on a
  button or slider drawn in the last minute, and otherwise the entity the
  mirror names now, so a request can't steer a press to an entity the
  template never named. A toggle takes its action from that entity's
  domain; a slider is drawn with, and sets, the entity itself, since
  LCARdS's slider looks by its domain.
- **An action's templates run with the control's**, so each always has a
  current result, which a press reads: it waits up to a second for a
  first one, and up to 2 seconds while one has a run coming for a change
  (`Resolver.Pending`, which runs them first). A Jinja2 template's new
  result comes from Home Assistant a moment after the change; rendering
  each at the press would cost every press a round trip. Their changes
  draw nothing. A `data` result that reads as JSON is
  that value, any other is text, as Home Assistant's scripts take a
  template's result. A result an action can't take presses nothing and is
  logged. A press logs its action, its target and its data's keys; the
  values only at the debug level, since they may hold a lock's code.

## Consequences

- A mirror copies its entity's every change, as its element follows it;
  the templates whose entity it is run only when what they read of it
  changes, as before.
- `dlcars check` can't look a templated entity up; its template's errors
  show in the Core as any template's do.
- A chart source's entity, an animation's entity and a picture's
  `image_entity` take no template yet; nor does a slider's `style` or
  `text` move onto the resolver (#85's step 4).
