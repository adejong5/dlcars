<!-- Copied from docs/design/lcars.md by tools/sitedocs; edit that file, not this one. -->

# LCARS — dashboard design language

LCARS ("Library Computer Access/Retrieval System") is the fictional Star
Trek computer interface. Its design language is written down in the
[LCARS specification](https://github.com/adejong5/lcars-spec), which
Duotronic LCARS follows. This page covers what is Duotronic LCARS's own:
its layouts, its components, its palette and animations, and how to sort a
home onto pages. For how to build them, see
[Designing dashboards](dashboards.md) and the
[site file reference](../site-file/README.md).

<!-- generated: spec-statement -->
> **Duotronic LCARS follows [lcars-spec](https://github.com/adejong5/lcars-spec), Console level, as of 29 December 2026 ([`cf899ac`](https://github.com/adejong5/lcars-spec/tree/cf899ac9207a8cd7c08d6d08f48d4af08943ef76)). Classic look, in each of its themes. Except L4 and T2.**
>
> [What it doesn't meet](spec-check.md#what-it-doesnt-meet) says why; [what the site file decides](spec-check.md#what-the-site-file-decides) is up to each dashboard.
<!-- end generated -->

---

## 1. The specification

The rules of the look are the spec's, and Duotronic LCARS doesn't restate
them. Its chapters on the design language:

<!-- generated: spec-pages -->

- [Principles](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md): what makes a screen LCARS: the black background, the elbows, flat color, condensed capitals.
- [Color](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md): the roles a theme fills, states, levels, contrast and the five alerts.
- [Typography](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md): the typeface, text sizes, numbers and long labels.
- [Motion](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md): blink, strobe and pulse, flashing limits, presses and the calmer form.
- [Layouts](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/layouts/README.md): regions, the sidebar and the layouts a screen starts from.
- [Components](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/components/README.md): the parts of a screen, and the rules for every control.
- [Conformance](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/conformance.md): the checklist of musts, and how a design says it follows the spec.

<!-- end generated -->

[Checking a design against the spec](spec-check.md) says, rule by rule,
which ones the server keeps and which a site file decides.

---

## 2. Dashboard layouts

A layout is the fixed chrome of a screen — the frame that identifies the page,
carries navigation, and bounds the content area.

### Standard

The workhorse. A tall **sidebar** runs down the left edge, split into
stacked colored **blocks**; its top bends through an elbow into a
pair of **horizontal header bars** that run across the page. The banner (site
and page identity) sits top-right in large type. Content occupies the large
black region right of the sidebar and below the header bars.

- Sidebar blocks double as **page-to-page navigation**; the current page's
  block is lit in a highlight color.
- The area under the banner holds a short row of **quick controls** for the
  current page's system.
- A second elbow closes the frame at the bottom of the sidebar.

In service, sized to exactly fill a wall-mounted console with no scrolling:

![Standard layout in service](https://github.com/adejong5/dlcars/blob/main/docs/img/layout-standard.webp)

### PADD

![PADD layout](https://github.com/adejong5/dlcars/blob/main/docs/img/layout-padd.webp)

The handheld variant — a Standard-like frame proportioned for a tablet held
in portrait. The sidebar narrows, the header compresses, and content flows in
a single column. Use for touch devices carried around rather than mounted.

---

## 3. Components

Duotronic LCARS's pieces that fill a layout's content area. Each entry
notes what kind of data it presents: **read-only** (display only),
**control** (touching it acts on the real system), or **structure**
(organizes other components).

### Structure and navigation

#### Text bar — structure

![Text bar](https://github.com/adejong5/dlcars/blob/main/docs/img/lcarsbar.webp)

The section heading: a rounded end cap, the title in large type on black, a
long colored bar, and a closing end cap, with even gaps between the pieces.
It divides a page the way a heading divides a document. The title can also sit
at the far end of the bar for right-aligned emphasis:

![Text bar, title at the end](https://github.com/adejong5/dlcars/blob/main/docs/img/text-bar-end.webp)

#### Bezel (elbow frame) — structure

![Bezel](https://github.com/adejong5/dlcars/blob/main/docs/img/bezel.webp)

The signature elbow frame: a colored bar along the top or bottom edge that
bends into one or both side bars, wrapping a black content area. A top piece
and bottom piece stack to box a group; middle pieces are inserted between
them for additional sub-groups, each separated by the narrow gap. The frame's
color is the group's **category color**.

House rule: **primary sectioning uses bezels, secondary sectioning uses
bars.** Bezels are reserved for the page's top-level groups — especially
control clusters — while text bars carry the rhythm inside and between them.

#### Sidebar blocks — navigation

![Sidebar blocks](https://github.com/adejong5/dlcars/blob/main/docs/img/side-panels.webp)

The stacked colored blocks of the Standard sidebar. Each named block links
to a sibling page; the current page's block is lit. Unused positions stay as
short inert filler blocks so the column keeps its classic rhythm.

#### Button row — navigation / control

![Button row](https://github.com/adejong5/dlcars/blob/main/docs/img/navbuttons.webp)

Stadium buttons two to a row (one to a row on a screen under 1300px wide),
colored by position. In the page
header it carries the page's **quick controls** — the one or two actions you
would reach for first on this screen, acting on this page's own system (not
links to other pages):

![Quick controls](https://github.com/adejong5/dlcars/blob/main/docs/img/quick-controls.webp)

### Read-only displays

#### Status pillbox — read-only

![Status pillbox](https://github.com/adejong5/dlcars/blob/main/docs/img/status-pillbox.webp)

A grid of stadium pills, each carrying a label and a short state word or
number. The workhorse for boards of like sensors — motion by room, doors,
presence. Pills are tinted by position from the theme palette; a two-state
sensor instead takes the toggle colors (lit when on, dim when off), and a
state that demands attention animates its value. Columns are separated
by the narrow gap, rows by the wide gap.

#### Readout stack — read-only

![Readout stack](https://github.com/adejong5/dlcars/blob/main/docs/img/readoutstack.webp)

Instrument lines: each row is a rounded start cap, the entity's name on a
colored block, its value in large type on black, a small color-coded chip,
and a rounded end cap carrying the unit. All rows in a stack share the same
column widths so values align vertically. The value is as wide as the
stack's widest word or number, and the name takes the rest, so a row
fills its section. In a section too narrow for both, the name keeps
enough room to read and the value ends in an ellipsis, as does a value
wider than any the site names (a zone's name).
The value and chip take a color graded by level — cool for low, warm for
mid, alert for high.

#### Bar chart — read-only

![Bar chart](https://github.com/adejong5/dlcars/blob/main/docs/img/barchart.webp)

A handful of comparable magnitudes as horizontal bars — label left, track
with a filled portion center, value right. Each bar can carry its own scale,
unit, and color. Good for at-a-glance comparison: throughput, humidity,
battery levels.

#### Level meter — read-only

![Level meter](https://github.com/adejong5/dlcars/blob/main/docs/img/levelmeter.webp)

A vertical segmented gauge, VU-meter style: a stack of pill segments lights
from the bottom up, each lit segment colored by its height in the scale
(cool → warm → alert). Best for a single value with a meaningful range —
temperature, capacity, load. Meters sit side by side in a labeled row:

![Meter row](https://github.com/adejong5/dlcars/blob/main/docs/img/meter-row.webp)

#### Pill gauge — read-only

![Pill gauge](https://github.com/adejong5/dlcars/blob/main/docs/img/pillgauge.webp)

A single value shown as one stadium pill whose fill sweeps from left to
right, revealing a cool-to-alert gradient up to the value's position. It is
the component library's, shown on the component demo page; no site file
setting draws it, and its gradient is against the spec's flat color
([What it doesn't meet](spec-check.md#what-it-doesnt-meet)).

#### Data cascade — read-only

![Data cascade](https://github.com/adejong5/dlcars/blob/main/docs/img/datacascade.webp)

The animated number grid: columns of short figures that flicker and cycle
color by row. The classic LCARS texture for "lots of telemetry at once" —
each cell can be a live value with per-cell threshold coloring, mixed freely
with decorative filler.

### Controls

Everything actionable is a stadium pill or button; pressing it acts on the
real system, and the shape immediately reflects the new state.

#### Toggle button — control

![Toggle button](https://github.com/adejong5/dlcars/blob/main/docs/img/toggle.webp)

A single large stadium button carrying a device name and its state. Lit in
the active accent color when on; a dim color when off. Used in the header's quick
controls and anywhere one action stands alone.

#### Control cluster — controls, framed

![Control cluster](https://github.com/adejong5/dlcars/blob/main/docs/img/control-cluster.webp)

The house pattern for banks of switches: a bezel boxes the group, the frame's
top piece carries the group title, and each sub-group of pill toggles gets its
own framed piece (here: interior and exterior lighting). Lit pills show the
active accent; unlit pills sit dim. The frame states, at a glance: *everything
inside this elbow is something you can touch.*

### Secondary and media

#### Accordion — structure

![Accordion](https://github.com/adejong5/dlcars/blob/main/docs/img/accordion.webp)

A collapsible drawer for detail that shouldn't compete for space —
diagnostics, maintenance readouts. A full-width bar as the handle; the body
unfolds beneath it.

#### Image frame — media

![Image frame](https://github.com/adejong5/dlcars/blob/main/docs/img/imageframe.webp)

A titled, bordered still image with the LCARS base blocks beneath — camera
snapshots, floor plans.

#### Gallery — media

![Gallery](https://github.com/adejong5/dlcars/blob/main/docs/img/gallery.webp)

A simple image grid with optional captions, for sets of stills.

### Vocabulary

#### Terms

The names Duotronic LCARS uses for the parts of a screen, in its docs, site file and
code, and the nearest name in [LCARdS](https://github.com/snootched/lcards)
and [HA-LCARS](https://github.com/th3jesta/ha-lcars).

**The frame**

| Term | What it is | In the code | LCARdS | HA-LCARS |
|---|---|---|---|---|
| **Frame** | The fixed shape of a page: the sidebar, two elbows and the bars, around the content | `.frame` | a frame of elbow cards | `header-*`, `middle-*`, `footer-*` cards |
| **Elbow** | A bar that bends 90° into the sidebar; the frame has an upper and a lower one | `--elbow-upper`, `--elbow-lower` | elbow (a "sweep" in its design guide) | none |
| **Bar width** | The thickness of the elbow's vertical part: the sidebar's width | `--bar-width` | `bar_width` | `input_number.lcars_vertical` |
| **Bar height** | The thickness of the elbow's horizontal part | `--bar-height` | `bar_height` | `input_number.lcars_horizontal` |
| **Outer curve**, **inner curve** | The radii of an elbow's outside and inside corners | `--outer-curve`, `--inner-curve` | `outer_curve`, `inner_curve` | none |
| **Divider** | The thin black line between the upper and lower elbows | `--divider` | none | none |
| **Bar row** | A horizontal bar split into colored segments, along each elbow | `.seg-row` | segmented bar | none |
| **Segment** | One colored piece of a bar row | `.seg`, `--upper-seg-N`, `--lower-seg-N` | segment, in its design guide; its elbow card's `segment` setting is the whole bar | none |
| **Sidebar** | The column down the left edge, below the lower elbow | `.sidebar` | sidebar | `middle-left` ("side bar") |
| **Block** | One colored piece of the sidebar: a page link (from 03), an inert filler, or the closing block (10, or the number after the last page link's) | `.block`, `--block-N-fill` | block | `button-small` |
| **Home block** | The "LCARS" block at the top of the sidebar | `.home`, `--home-fill` | none | none |
| **Site block** | The "01-SITE" block under it | `.site-block` | none | none |
| **Banner** | The site and page name, top right | `.banner` | header text | header text |
| **Quick controls** | The buttons under the banner | `.head-ctl` | none | none |
| **Panels** | Optional columns left of the sidebar, from the site file's `panels` | `.site-panel` | none | none |

**Components**

| Term | What it is | In the code | LCARdS | HA-LCARS |
|---|---|---|---|---|
| **Text bar** | A section heading: a long bar with the title, between end caps | `.text-bar`, `.tb-cap` | elbow with text on its bar | `header-*` card with an H1 |
| **End cap** | The rounded end of a bar | `.tb-cap`, `.tb-end` | cap | `button-capped-*` |
| **Pill** | A stadium-shaped button or status label | `.pill`, `.btn` | pill, lozenge | `button-lozenge-*` |
| **Button row** | A row of pills colored by position | `.btn-row` | none | none |
| **Bezel** | An elbow frame around a group of sections | `.bezel` | frame | `*-contained` |
| **Data cascade** | Columns of changing numbers | `.cascade` | number cascade | none |
| **Accordion** | A heading that opens to show more | `.accordion` | none | none |
| **Image frame** | A picture boxed by a bar and a title label | `.picture-frame` | none | none |
| **Bracket frame** | A picture between two brackets: elbows turning in at the top and the bottom, joined by columns of blocks | `.bracket-frame` | none | none |
| **Gaps** | The narrow gap parts the pieces of one thing; the wide gap parts rows; a gap line is a gap drawn as a black border | `--gap-narrow`, `--gap-wide`, `--gap-line` | `gap` | none |

Two names mean something else elsewhere: HA-LCARS's `button-bullet` is a
button rounded on one side, while Duotronic LCARS's bullets are a list's markers;
and LCARdS's "segmented" elbow is two elbows one inside the other: here
"segment" means only a piece of a bar row, so call that a double elbow.

#### Color palette

![Colors](https://github.com/adejong5/dlcars/blob/main/docs/img/colors.webp)

Every theme exposes a fixed set of **named colors** (the palette: `gold`,
`ice`, `mars` and the rest, [Colors](../site-file/colors.md)) and a set of
**roles**: which name plays the frame, the text, the active accent, the
alert, the levels. Components reference roles; a site file may reach for a
named color, but never an alert or level color for looks. The names are
the same in every theme; the role assignments are what a theme changes
([Themes](https://lcars.duotronic.dev/design/themes)), the level colors included, so long as they still
read from low to high at a glance.

#### Animations

![Animations](https://github.com/adejong5/dlcars/blob/main/docs/img/animations.webp)

A value that needs eyes on it moves. A site file's items take LCARdS's
**blink** (a fade to 30% and back), **strobe** and **pulse** (brighter and
a little larger) ([Items](../site-file/items.md#animations)), which a device
set to reduce motion stills unless an item marks one essential. The
component library, which no site file reaches, has its own **blink** (hard
on/off) and **pulse** (brightness breathing), each in three rates. Reserve
animations for conditions that need attention: an alarm, a failed system.

---

## 4. Layout strategies

How to organize a home onto pages. The spec's rule I1
([Should](spec-check.md#should)) names the two orders, by place (a page per floor, room or zone) and by
system (all lighting, all climate, all security), and when each suits. In
Duotronic LCARS:

- **A console people walk past** favors places; **a console for running
  the house** favors systems: a page per system, with the sidebar between
  them (Operations, Thermal, Network, Engineering).
- **The common hybrid:** pages by system, with sections in the order of
  places inside them: the lighting controls split interior and exterior,
  the temperature readouts ordered by deck.
- **Keep the read and act groups apart whatever the order.** Controls go in
  a `controls` section, framed by a bezel; readings in sections headed by a
  text bar, beside it.
- **Consoles with different jobs** can each have a site of their own
  ([Designing dashboards](dashboards.md)).
