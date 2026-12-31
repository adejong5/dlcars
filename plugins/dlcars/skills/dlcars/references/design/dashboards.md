<!-- Copied from docs/design/dashboards.md by tools/sitedocs; edit that file, not this one. -->

# Designing dashboards

How to design a Duotronic LCARS page: structuring information, picking a
component for each kind of data, and deciding what is a read-only display and
what is a control. The visual vocabulary is the
[LCARS specification](spec-check.md)'s, with Duotronic LCARS's own parts in
[the LCARS design language](lcars.md); this page applies them to its
[site file](../site-file/README.md).

## The information hierarchy

Design a page in two tiers: the **page frame** (tier 1) and the **sections**
inside its body (tier 2).

```
the page frame                    ← TIER 1: chrome, the same on every page
├─ banner                         ← identity: site / page name
├─ quick controls (under banner)  ← quick controls for THIS page's system
├─ sidebar (03, 04, …)            ← page-to-page navigation (sibling pages)
└─ main                           ← TIER 2: columns of sections
   ├─ section "Group A"           …bar-headed readouts
   ├─ section "Group B"           …a bezel-framed control cluster
   └─ …
```

### Tier 1: the page frame

One per page, drawn automatically. The `banner` answers "where am I". Two
parts of the frame are easy to confuse, so be deliberate:

- **The left panel column is navigation.** It links to the site's *sibling
  pages*, with the current page lit. This is the only place page-to-page
  navigation belongs.
- **The first page is set apart.** The site block (01, with the site's
  name) at the top of the sidebar opens the first page, away from the
  numbered page blocks below it. Make the first page the one to come back
  to: an overview of the whole site, or its primary page.
- **The buttons under the banner are for the current page, not
  navigation.** A page's `quick_actions` are its **quick controls**: the one or
  two actions you would reach for first on this screen (arm the alarm,
  exterior lights, run a speed test). They act on the page's own system; they
  are *not* links to other pages. Keep it to a few buttons; the long tail of
  controls belongs in the page body.
- **Panels are the same on every page.** The site's
  [`panels`](../site-file/pages.md#panels) draw the extended layout: columns
  left of the sidebar, of sections or of sidebar buttons. Give them what
  should be in view whatever page is up (alerts, the crew count, the
  controls reached for most), and leave a page's own system to the page.

### Tier 2: sections

The rule for these dashboards: **primary sectioning uses bezels; secondary
sectioning uses bars.** Read-only sections are headed by a text bar; a
`controls` section is boxed in an elbow-framed bezel. Don't nest frames; a
cluster that needs more than a couple of sub-groups should probably be two
sections.

The emphasis a frame carries comes from restraint. Prefer a handful of
well-chosen bezels per page over boxing every stray readout, and let bars
carry the rhythm between them.

**Color carries meaning.** Give each category one color (`mars` for
security and warnings, `ice` for network) and use it for that category's
bezels on every page. The inner area stays black.

## Choosing a component from the entity

The single most important design decision is **read-only vs. actionable**,
and it follows almost entirely from the entity's domain (the part before the
dot in `switch.foo`).

> A value is **read-only** if Home Assistant exposes no service that changes
> it. It is **actionable** if there is a service that sets, toggles or
> invokes it *and* the user should be able to trigger that from this screen.

Read-only entities must never be rendered as buttons: a button that can't do
anything is a lie. Conversely, an actionable entity rendered as plain text
wastes the control.

### Read-only: display in a section

| Domain | Typical meaning | Suggested section type |
|---|---|---|
| `sensor.*` | Numeric or text telemetry (temperature, power, speed, counts) | `cascade` for many values; `meters` or `bars` for a highlighted one; a [`chart`](../site-file/charts.md) for how it moved, or a pie, donut or gauge to compare values now |
| `binary_sensor.*` | On/off you can't set (motion, door, presence) | `cells` with `states` or a preset (`motion`, `opened`); a `rangeBar` chart (a timeline) for when |
| `weather.*` | Forecast | `cells`, `cascade` |
| `device_tracker.*`, `person.*` | Home/away | `cells` |
| `sun.*`, `update.*`, diagnostic sensors | State | `cells` (`update` preset), `cascade` |

### Actionable: make it a control

| Domain | Service | As a control |
|---|---|---|
| `switch.*` | `turn_on` / `turn_off` | toggle |
| `light.*` | `turn_on` / `turn_off` | toggle (pill toggles in a `controls` section) |
| `fan.*` | `turn_on` / `turn_off` | toggle |
| `lock.*` | `lock` / `unlock` | toggle; lit while locked, or while open with `state_classification: { inactive: [locked], else: active }` |
| `cover.*`, `valve.*` | `open_*` / `close_*` | toggle |
| `climate.*` | `turn_on` / `turn_off` | toggle; lit in LCARdS's active modes (`heat`, `cool`, `auto` …) |
| `input_boolean.*` | `turn_on` / `turn_off` | toggle |
| `script.*`, `scene.*`, `button.*` | `turn_on`, `press` | `tap_action: { action: perform-action, … }` (a scene or button also toggles) |

A value to set, such as a light's brightness, a cover's position, a fan's
speed, a volume, a temperature or an `input_number`, is a
[`slider`](../site-file/sliders.md) section; a light can have both, a toggle
and a slider. A control's `tap_action` and `state_classification` are
Home Assistant's and LCARdS's ([Controls](../site-file/controls.md)).

### Patterns

- **Reflect state in the control.** A toggle looks different when its
  entity is on vs off (gold vs gray), and keeps up with changes made
  elsewhere. Two-state sensors use the same colors, so lit always means on.
- **Mixed cluster.** A subsystem often has both: read-only cells for its
  sensors and toggles for its switches. Put them side by side on the same
  page, the toggles in a `controls` section.
- **High-level controls go up top.** The page's primary actions go in its
  quick controls; the rest go in the body.
- **One main display, the rest narrow.** One section should be clearly
  the largest, and it should usually be a chart or a set of meters: give
  its column a `width` well above the others'. Readouts and pills (cells
  and controls) are read at a glance, so they stay in narrow columns
  around it: the default 400px for readouts and pills two across, down to
  250px for pills or buttons one across. On a 1920x1080 screen,
  `width: 700` fits beside two default columns.
- **One screen, one job, no scrolling.** Every page fills its console (its
  [`screen`](../site-file/pages.md#screen-size)) without scrolling. If it
  doesn't fit, split it.

For organizing a whole home onto pages (by area or by function), see
[layout strategies](lcars.md#4-layout-strategies).

Consoles with different jobs, a hallway display and a kitchen tablet, say,
can each have a site: its own file with its own pages, panels and screen
size. A console's sidebar lists only its own site's pages, so each site
answers its consoles' questions in a few pages, as many as its sidebar
holds.
