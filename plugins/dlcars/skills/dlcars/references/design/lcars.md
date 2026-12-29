<!-- Copied from docs/design/lcars.md by tools/sitedocs; edit that file, not this one. -->

# LCARS — dashboard design language

This document describes how an LCARS dashboard is put together: the layouts,
the components that fill them, and the strategies for organizing real systems
onto screens. It is deliberately **implementation-agnostic** — everything here
is described graphically and physically, so it applies whether the dashboard
is rendered by Duotronic LCARS or built in any other technology. For how
Duotronic LCARS builds dashboards, see [Designing dashboards](dashboards.md) and the
[site file reference](../site-file/README.md).

---

## 1. What LCARS is

LCARS ("Library Computer Access/Retrieval System") is the fictional Star Trek
computer interface. Visually it is defined by a few strong conventions, and a
good dashboard leans into all of them:

- **Framing elbows.** Content sits inside rounded "elbow" frames — a thick
  colored bar runs along an edge and bends 90° into a side bar. The bend is
  the signature shape.
- **Flat, saturated color blocks.** No gradients on the chrome, no drop
  shadows. Color is used categorically — a color *means* something — and is
  drawn from a fixed, named palette per theme. Themes change which palette
  color plays which role; the roles themselves are constant.
- **Dense, labeled readouts.** Numbers everywhere, in tight columns, often
  with cryptic alphanumeric tags. Information density is part of the
  aesthetic.
- **Rounded pill shapes.** Controls are stadium-shaped pills; bars end in
  half-round caps; meters are built from discrete segments. Straight cuts
  between segments are separated by thin black gaps at two fixed widths — a
  narrow gap between the parts of a component, a wider gap between rows of
  controls.
- **Black is the canvas.** The background is pure black; every shape floats
  on it. Text sits either directly on black or as black-on-color inside a
  filled shape.

The job of a dashboard is to take live home/ship telemetry and present it in
this idiom: grouped into framed regions, color-coded by meaning, with the
things you can *act on* clearly distinct from the things you only *read*.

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

The pieces that fill a layout's content area. Each entry notes what kind of
data it presents: **read-only** (display only), **control** (touching it acts
on the real system), or **structure** (organizes other components).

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
right, revealing a cool-to-alert gradient up to the value's position. A
softer, larger-format alternative to the level meter when one number deserves
its own shape.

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

Every theme exposes a fixed set of **named colors** (the decorative
vocabulary) and a set of **roles** — which name plays the frame, the text,
the active accent, the alert, the gauge gradient. Components reference roles;
authors may reach for a named color deliberately, as decoration. The names
are immutable across themes; the role assignments are what a theme changes.

#### Animations

![Animations](https://github.com/adejong5/dlcars/blob/main/docs/img/animations.webp)

A value that needs eyes on it moves. A site file's items take LCARdS's
**blink**, **strobe** and **pulse** ([Items](../site-file/items.md#animations));
the component library has **blink** (hard on/off) and **pulse** (brightness
breathing), each in three rates. Reserve them for conditions that genuinely
need attention — an alarm, a failed system. A dashboard that always blinks
draws no one's eye.

---

## 4. Layout strategies

How to organize a real home or ship onto pages. Two base strategies, usually
mixed.

### Area layout

Sort every entity by physical location, and make each area a group: a page
(or bezel) per floor, room, or zone. Each area group mixes data kinds — the
kitchen group holds its temperature, its motion, its lights.

- **Reads naturally for people moving through the space** — "show me the
  kitchen" is one glance.
- Suits **presence-centric** screens: occupancy boards, per-room comfort.
- Weakness: like controls scatter — turning off *all* lights means visiting
  every area group.

### Functional layout

Group by system, regardless of location: all lighting together, all HVAC
together, all security, all network. Each page owns one function, pairing
that function's telemetry (read-only sections) with its switches (a control
cluster) on the same screen.

- **Reads naturally for operating a system** — the thermal page shows every
  temperature *and* the switches that change them.
- Suits **wall consoles and kiosk screens** dedicated to running the house:
  one page per subsystem, sidebar navigation between them (Operations /
  Thermal / Network / Engineering).
- Weakness: answering "what is happening in the galley" spans pages.

### Choosing and mixing

- **Match the strategy to the question the screen answers.** A hallway
  console people walk past favors areas; an engineering console favors
  functions.
- The common hybrid: functional pages, with **area-ordered groups inside
  them** — the lighting cluster splits interior/exterior, the temperature
  row orders rooms by deck.
- **Keep the read/act distinction stronger than the grouping.** Whatever the
  strategy, actionable pills belong inside bezel-framed clusters and
  read-only data in bar-headed sections, so the hand always knows where it's
  allowed.
- **One screen, one job, no scrolling.** Size each page to its console; if a
  page needs to scroll on its intended mount, it holds too much — split it.
- **Color before position.** A category color (security red, network blue)
  carried consistently across pages does more wayfinding than any amount of
  layout.
