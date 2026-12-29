<!-- Copied from docs/design/spec-check.md by tools/sitedocs; edit that file, not this one. -->

# Checking a design against the spec

The [LCARS specification](https://github.com/adejong5/lcars-spec) writes
down how an LCARS screen is built, as numbered rules that say *must*,
*should* or *may*, and a conformance checklist of its musts. Duotronic
LCARS follows a pinned commit of it. The server keeps most of the rules
itself: the frame, the shapes, the type, the motion, the alerts, and the
question a control asks before it acts. The rest are up to the site file.

<!-- generated: spec-statement -->
> **Duotronic LCARS follows [lcars-spec](https://github.com/adejong5/lcars-spec), Console level, as of 29 December 2026 ([`cf899ac`](https://github.com/adejong5/lcars-spec/tree/cf899ac9207a8cd7c08d6d08f48d4af08943ef76)). Classic look, in each of its themes. Except L4 and T2.**
>
> [What it doesn't meet](spec-check.md#what-it-doesnt-meet) says why; [what the site file decides](spec-check.md#what-the-site-file-decides) is up to each dashboard.
<!-- end generated -->

This page never restates a rule: each links to the spec, at the commit
Duotronic LCARS is checked against, and says only how Duotronic LCARS
meets it. It is generated from the spec's
[rules index and checklist](https://github.com/adejong5/dlcars/tree/main/third_party/lcars-spec)
and Duotronic LCARS's own mapping,
[`internal/spec/conformance.yaml`](https://github.com/adejong5/dlcars/blob/main/internal/spec/conformance.yaml)
([decision 0030](https://github.com/adejong5/dlcars/blob/main/decisions/0030-lcars-spec-is-the-design-authority.md)).

## What the site file decides

Go through these with a page's screenshot at its `screen` size, and its
site file, before calling the page done. For each rule, a page either
meets it, is fixed to meet it, or leaves it for a reason worth writing
down (the user wants it that way, or the site file can't express it).
[`dlcars check`](../site-file/README.md#design-warnings) warns about some
of them.

<!-- generated: spec-site -->

### Must

The spec's own check, from its [conformance checklist](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/conformance.md), for each *must* a site file decides.

| Check | Rule | In the site file |
|---|---|---|
| The whole screen goes to an alert only for something that concerns everyone | [**A1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a1-the-size-of-the-sign-matches-the-size-of-the-trouble) | Show one part's trouble on the part, with an item's `max`, `segments` or an animation `while` it holds; raise an alert only from automations, for the house as a whole, never for a low battery. Settings: `max`, `segments`, `animations`. [Animations](../site-file/items.md#animations) · [Alerts](../site-file/alerts.md) |
| An alert shows its name in words | [**A3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a3-an-alert-says-what-it-is-in-words) | The overlay shows LCARdS's alert symbol, which names the alert; the site file's overlay text gives its cause. Settings: `alert_overlay`. [The overlay](../site-file/alerts.md#the-overlay) |
| A pill or button shows its current state with color, visibility or animation, and not with text | [**B2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/components/README.md#showing-the-state) | A button shows its name, and its state only by its color, unless the site file asks for the state as text. Settings: `show_state`, `state_content`. [What a button shows](../site-file/controls.md#what-a-button-shows) |
| Controls sit in a framed group of their own or in the sidebar, and each has a name | [**B4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/components/README.md#control-or-readout) | Controls are drawn only in `controls` sections, the quick controls and the sidebar, each with its name; keep entity buttons, which only show a state, out of the sidebar. Settings: `sidebar`, `quick_actions`. [Entity buttons](../site-file/pages.md#entity-buttons) · [The sidebar](../site-file/pages.md#the-sidebar) |
| Everything that is pressed by finger has a touch area of at least 8 mm each way | [**B5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/components/README.md#size-to-press) | Each control at least 8 mm each way on the console; the sidebar's blocks share its height down to 44 px each, so on a small, sharp screen give it fewer pages or a larger `screen`. Settings: `screen`, `sidebar`. [Touch size](spec-check.md#touch-size) · [Screen size](../site-file/pages.md#screen-size) |
| A part tied to a real state takes that state's color, by the same rule on every screen | [**C5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c5-parts-that-show-a-state-take-its-color) | Controls and two-state cells take the theme's on and off colors on every page, and a control, cell or readout whose entity is unavailable or unknown takes the theme's unavailable colors, never a positional, state or level color; a control's `color` for `unavailable` wins. A site file that gives one control its own `color` should give every control of its kind the same, as a preset does. Settings: `color`, `preset`. [Colors](../site-file/controls.md#colors) · [Presets](../site-file/presets.md) |
| Levels can be told apart at a glance as low, medium and high, and change in flat steps | [**C6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c6-levels-read-as-low-medium-and-high-at-a-glance) | Every theme's three level colors are told apart and read in order, from cool to hot or from dark to light, and a meter's segments, a readout's chip and the component library's pill gauge change between them in flat steps. The site file's `segments` replace them, and should be three colors in a clear order too. Settings: `segments`. [Meter and readout colors](../site-file/items.md#meter-and-readout-colors) · [Themes](https://lcars.duotronic.dev/design/themes) |
| Every state and level on a readout is also shown by a word, a number, a shape or a place | [**C7**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c7-on-a-readout-color-is-never-the-only-sign) | A cell or readout shows the state as a word or the value as a number beside its color; give a two-state entity `states` words rather than a color alone. Settings: `states`. [Readouts of any state](../site-file/items.md#readouts-of-any-state) |
| The text of every control that is active and can be used has a contrast of at least 4.5:1 | [**C8**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c8-usable-controls-have-a-contrast-of-at-least-45-to-1) | Every theme's controls, on and off, reach 4.5:1. On the frame's and sidebars' fills (page, home and site blocks, sidebar links, labels and entity buttons, status pills, a palette color given without its text) the server gives the text the theme's own color where that reaches 4.5:1, else black or white, whichever contrasts more; the fills keep the theme's colors. A site file's own `color` and `text_color` must reach it too, state by state; `dlcars check` warns where it can work them out. *Not met:* Text on black isn't checked: a weather section's "No alerts" is gray on black, 3.82:1. Settings: `color`, `text_color`. [Colors](../site-file/controls.md#colors) · [Contrast](spec-check.md#contrast) · [`dlcars check` warns](../site-file/README.md#design-warnings) |
| Controls that can be used keep their contrast in every alert | [**C9**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c9-an-alert-recolors-the-whole-theme) | LCARdS's transform recolors the theme; the server then gives the text on each control's, sidebar block's, pill's and palette color's alert fill the alert's own text color where that reaches 4.5:1, else black or white, whichever contrasts more. A site file's fixed colors don't change in an alert, so C8's warning covers them. Settings: `color`, `text_color`. [Alerts](../site-file/alerts.md) · [Colors](../site-file/controls.md#colors) |
| Readings and controls of one system are in separate groups | [**I2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/information.md#i2-readings-and-controls-of-one-system-share-a-screen) | A `readouts` section beside the `controls` section of the same system, on the same page. [Sections](../site-file/sections.md) |
| If a color marks a system, it is not the only sign of it | [**I4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/information.md#i4-a-color-keeps-its-meaning-across-screens) | A color that marks a system marks it on every page, and its name says it too; never an alert or level color. Settings: `color`. [Colors](../site-file/colors.md) |
| Everything that acts is drawn as a control, and nothing else is | [**I5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/information.md#i5-what-can-be-changed-is-a-control-and-what-cannot-is-a-readout) | What the reader should change is a control; everything else an item. [Which entities](../site-file/controls.md#which-entities) |
| A strobe is on small parts only, and is no faster than 10 Hz | [**M3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m3-a-strobe-is-fast-and-small) | An item's strobe runs at 5 Hz; the site file decides which items strobe, and they should be small. Settings: `animations`. [Animations](../site-file/items.md#animations) |
| Nothing flashes more than three times a second, except small parts within the size limit, and never a large red area | [**M5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m5-fast-flashing-has-a-size-limit) | Only a strobe and a storm's lightning on a weather planet flash fast, both small; the site file decides how many items strobe at once. Settings: `animations`. [Animations](../site-file/items.md#animations) |
| An action that is dangerous or hard to undo asks first | [**N2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/interaction.md#n2-a-dangerous-action-asks-first) | `confirmation: true` on the `tap_action` of every control that is hard to undo or affects safety; the answer button names the call by itself (UNLOCK FRONT DOOR). `dlcars check` warns about locks, alarm panels and garage doors without it. Settings: `tap_action.confirmation`. [Asking first](../site-file/controls.md#asking-first) · [`dlcars check` warns](../site-file/README.md#design-warnings) |
| Everything that acts is drawn as a control, and nothing else is | [**P1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#p1-a-control-never-looks-like-a-readout) | Controls are drawn as buttons and items never are; but an entity button, which only shows a state, looks like a control: keep it out of the sidebar. Settings: `sidebar`. [Entity buttons](../site-file/pages.md#entity-buttons) |
| The smallest text that carries information can be read from where the screen is used | [**P2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#p2-a-screen-can-be-read-from-where-it-is-used) | Text is sized for the page's screen; choose a `screen` that suits the console and the distance it is read from. Settings: `screen`. [Screen size](../site-file/pages.md#screen-size) |
| Alert and level colors are not used as decoration, and alert colors mean the same everywhere | [**P3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#p3-color-is-assigned-by-role) | No `red`, `mars` or alert color as a section's, button's or label's color for looks. `dlcars check` warns about `mars`, `red` or a level's variable on a section, a label or a page link. Settings: `color`. [Colors](../site-file/colors.md) · [`dlcars check` warns](../site-file/README.md#design-warnings) |
| Numbers in a column line up on the right, with the same number of decimal places | [**T6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t6-numbers-line-up-on-the-right) | Values in columns are right-aligned, in digits of one width; give a column's items the same `float_precision`. Settings: `float_precision`. [How values show](../site-file/items.md#how-values-show) |
| A name that does not fit is shortened, not shrunk | [**T8**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t8-long-labels-are-shortened-never-shrunk) | A name that doesn't fit keeps its size and ends in an ellipsis; give it a `short_name` first. Settings: `short_name`. [Short names](../site-file/controls.md#short-names) |
| Nobody is meant to rely on the screen as a smoke alarm | [**U6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/sound.md#u6-an-alert-sounds-when-it-starts-and-then-lets-people-think) | A console sounds once when an alert starts and once when it clears; a smoke alarm stays a smoke alarm. [Sound](../site-file/alerts.md#sound) |
| Text shown in capitals is stored in its normal case | [**X5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/accessibility.md#x5-text-is-stored-in-normal-case-and-drawn-in-capitals) | Names, `states` words, titles and alert texts written the way they're said; the screen draws them in capitals. `dlcars check` warns about a name, a title or a `states` word all in capitals. Settings: `name`, `states`, `title`. [Short names](../site-file/controls.md#short-names) · [`dlcars check` warns](../site-file/README.md#design-warnings) |
| There is a banner, and one part is clearly the largest, unless the screen is a tile wall | [**Y1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/layouts/README.md#regions) | Every page has its frame and its banner; give one section clearly the most room. Settings: `columns`. [Column widths](../site-file/pages.md#column-widths) |
| In the sidebar, blocks that open screens and blocks that switch things are in separate groups | [**Y4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/layouts/README.md#the-sidebar) | In the sidebar and its panels, the page links first, then a filler block (`{ name: 47-0251 }`), then the controls. `dlcars check` warns where a link and a control touch. Settings: `sidebar`, `panels`. [The sidebar](../site-file/pages.md#the-sidebar) · [`dlcars check` warns](../site-file/README.md#design-warnings) |

### Should

Miss one only for a reason.

| Rule | In the site file |
|---|---|
| [**A2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a2-red-means-act-now-and-yellow-means-be-ready) Red means act now, and yellow means be ready | The automations that raise each alert; a comment in the site file for what blue, gray and black mean there. [Alerts](../site-file/alerts.md) |
| [**B3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/components/README.md#groups-of-controls) Groups of controls | A `controls` section is drawn in a bezel, its title on the top piece; put controls that belong together in one, a group per bezel piece. Settings: `groups`. [Controls sections](../site-file/sections.md#controls-sections) |
| [**C2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c2-the-accent-is-rare) The accent is rare | Leave the accent to what is on, selected or needs attention; don't give it to a section, button or label for looks. Settings: `color`. [Colors](../site-file/colors.md) |
| [**C3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c3-data-stands-apart-from-the-frame) Data stands apart from the frame | Values on black take the theme's data color, of another family than its frame; a site file's own `color` on an item can break it. Settings: `color`. [Colors](../site-file/colors.md) |
| [**I1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/information.md#i1-a-set-of-screens-is-sorted-by-place-or-by-system) A set of screens is sorted by place or by system | Page titles that read as one list, by place or by system; the other order sorts the sections inside a page. Settings: `pages`. [How many pages](../site-file/pages.md#how-many-pages) |
| [**I3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/information.md#i3-the-most-used-comes-first) The most used comes first | The one to four controls used most as the page's `quick_actions`; the most important reading in the widest column. `dlcars check` warns about more than four. Settings: `quick_actions`, `columns`. [Column widths](../site-file/pages.md#column-widths) · [`dlcars check` warns](../site-file/README.md#design-warnings) |
| [**I6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/information.md#i6-a-screen-is-mostly-parts-with-a-little-black-between) A screen is mostly parts, with a little black between | Fill the page's columns so black shows only as gaps; count it on the screenshot. Settings: `columns`. [Column widths](../site-file/pages.md#column-widths) |
| [**I7**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/information.md#i7-an-empty-area-is-filled-in-this-order) An empty area is filled in this order | Fill an empty area with more readings first, and a `cascade` last; not with larger sections. [Data cascade](../site-file/sections.md#data-cascade) |
| [**K2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/looks.md#k2-a-screen-keeps-to-one-look) A screen keeps to one look | Every page draws the classic look; LCARdS's Picard slider presets bring the Picard look into it, so a page should use them in a Picard theme only, or not at all. Settings: `preset`. [Presets](../site-file/sliders.md#presets) |
| [**K3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/looks.md#k3-a-screen-is-dense-in-either-look) A screen is dense, in either look | Count the blocks, pills and bars on the screenshot, and the largest empty area. [Designing dashboards](dashboards.md) |
| [**L7**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l7-colors-come-from-one-named-palette) Colors come from one named palette | The theme's colors come from its palette; a site file's `color` should be one of the palette's names rather than a code. Settings: `color`. [Colors](../site-file/colors.md) |
| [**L8**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l8-many-small-parts-surround-one-large-one) Many small parts surround one large one | One wide column for the main section, and cells, meters and readouts in narrow columns around it. Settings: `columns`. [Column widths](../site-file/pages.md#column-widths) |
| [**M1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m1-at-rest-only-small-parts-move) At rest, only small parts move | Animations play only `while` something needs a look; at most one cascade on a page. Settings: `animations`. [Animations](../site-file/items.md#animations) |
| [**N3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/interaction.md#n3-every-screen-can-be-reached-from-every-other) Every screen can be reached from every other | The sidebar is on every page, the current page's block lit; link every page from it. Loading warns about a page no button links to. Settings: `sidebar`. [The sidebar](../site-file/pages.md#the-sidebar) |
| [**N4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/interaction.md#n4-a-large-set-is-split-by-the-job-of-the-console) A large set is split by the job of the console | More pages than the sidebar holds become several sites, one per console's job. [Connecting consoles](https://lcars.duotronic.dev/getting-started/consoles) |
| [**P4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#p4-motion-is-kept-for-what-needs-attention) Motion is kept for what needs attention | Animations only `while` a condition needs attention. Settings: `animations`. [Animations](../site-file/items.md#animations) |
| [**P5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#p5-one-screen-does-one-job) One screen does one job | One system or question per page, fitting its `screen`; split a page that does two jobs. [How many pages](../site-file/pages.md#how-many-pages) |
| [**T5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t5-text-is-never-smaller-than-its-reader-can-see) Text is never smaller than its reader can see | A `screen` whose text the console's readers can see from where they stand. Settings: `screen`. [Screen size](../site-file/pages.md#screen-size) |

<!-- end generated -->

## Contrast

The contrast of two colors is (L1 + 0.05) / (L2 + 0.05), L1 the lighter
one's relative luminance. A color's relative luminance, from its red, green
and blue as 0 to 1:

1. Each channel c becomes c / 12.92 if c ≤ 0.04045, otherwise
   ((c + 0.055) / 1.055)^2.4.
2. L = 0.2126 R + 0.7152 G + 0.0722 B.

White is 1 and black 0. Black text on `#FF9966` is 10:1; white on it is
2.1:1. When neither black nor white reaches 4.5:1 on a color, the color is
too close to middle gray for text: pick a lighter or darker one.

## Touch size

A console's pixels per millimeter are its diagonal in pixels divided by
its diagonal in millimeters (inches × 25.4). A control needs 8 mm × that,
in pixels, each way.

| Console | Pixels per mm | 8 mm |
|---|---|---|
| 10.1" 1280x800 tablet | 5.9 | 48 px |
| 7" 1024x600 display | 6.7 | 54 px |
| 15.6" 1920x1080 screen | 5.6 | 45 px |

Measure each control on the screenshot at the page's `screen` size. The
sidebar's blocks share its height down to 44 px each; on a small, sharp
screen, fewer pages give each block more.

## Reporting

Give the user each rule as met, fixed, or left with its reason. A rule
left because the site file can't express it is a feature request for
Duotronic LCARS.

## What the server keeps

Every page meets these whatever its site file says. The proof is the test
that fails if it stops.

<!-- generated: spec-server -->

| Rule | | How | Proof |
|---|---|---|---|
| [**A4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a4-an-alert-does-not-hide-the-way-to-act-on-it) An alert does not hide the way to act on it | must | A tap, or a timer, puts the overlay away on that screen only; the band leaves the controls free to press, and the colors stay until the alert ends. | `TestAlertOverlay` (`internal/server`) |
| [**A5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a5-an-alert-shows-on-every-screen) An alert shows on every screen | must | Every page of a site that follows LCARdS's alert mode changes when the mode does, and a page opened during an alert shows it from the start, whatever LCARdS's auto switch says. | `TestAlertFollow` (`internal/server`) |
| [**A6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a6-a-missing-value-shows-dashes) A missing value shows dashes | must | A missing or unavailable value shows `----` in place of the number, never zero or the last value, beside its name and followed by its unit, in cells, readouts, bars and meters alike; a weather section's alert whose entity is unknown or unavailable shows `----` in the unavailable color, never "No alerts". | `TestMissingValueKeepsNameAndUnit` (`internal/view`) |
| [**B1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/components/README.md#states) States | must | A control is drawn on, off or unavailable in the theme's colors (or the site file's, state by state), and brightens or darkens while pressed. | `TestButtonColors` (`internal/server`); *not verified:* An unavailable control still sends its call when pressed. |
| [**C1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c1-a-theme-fills-these-roles) A theme fills these roles | must | Every theme sets the frame, sidebar, accent, data, text, on, off, unavailable and level colors, and LCARdS's transform makes the alert colors from them. | no test |
| [**C4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c4-on-off-and-unavailable-look-different) On, off and unavailable look different | must | On takes the accent, off a dim color, and unavailable a darker one with its own text color, in every theme. | `TestButtonColors` (`internal/server`) |
| [**C10**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c10-there-are-five-alerts) There are five alerts | must | A site that follows LCARdS's alert mode has all five alerts and the normal state, in LCARdS's colors. | `TestAlertFollow` (`internal/server`) |
| [**G1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g1-two-measures-set-the-frame) Two measures set the frame | should | The frame is sized from its bar width and bar height for each screen size; its curves follow from them. | no test |
| [**G2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g2-the-outer-curve-is-a-third-to-two-thirds-of-the-bar-width) The outer curve is a third to two thirds of the bar width | must | The elbows' curves are circular, the outer one 0.56 to 0.67 of the bar width at each screen size. | no test |
| [**G3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g3-the-inner-curve-is-about-half-the-outer-curve) The inner curve is about half the outer curve | should | The inner curve is 0.38 to 0.43 of the outer one at each screen size. *Not met:* The inner curve is a little under half the outer one. | no test |
| [**G5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g5-matching-elbows-match-exactly) Matching elbows match exactly | should | The upper and lower elbows share one outer and one inner curve. | no test |
| [**G6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g6-a-cap-is-half-a-circle) A cap is half a circle | must | The free ends of pills, bars' tracks and fills, readouts and a meter's segments are rounded by 100vmax, which the browser draws as a half circle of half the part's height at any size; a meter's segments are boxes, not a stretched drawing. | `TestCapsAreHalfCircles` (`internal/render`) |
| [**G7**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g7-the-frame-keeps-its-size) The frame keeps its size | should | Each page has a fixed screen size, and the frame's sizes are set for it; the content area takes the rest. | `TestResolveCSS` (`internal/render`) |
| [**G8**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g8-the-look-decides-how-thick-the-frame-is) The look decides how thick the frame is | should | The bars are 16 to 28 px thick, by screen size, for the classic look. | no test; *not verified:* Not compared with the looks' share of the screen. |
| [**G9**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g9-an-elbow-is-two-to-nine-times-as-wide-as-its-bar-is-high) An elbow is two to nine times as wide as its bar is high | should | An elbow's bar width is 7.5 to 9 times its bar height at each screen size. | no test |
| [**K1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/looks.md#k1-a-theme-changes-color-a-look-changes-more) A theme changes color, a look changes more | should | A theme sets colors and nothing else. | `TestThemesHaveTheirSheets` (`internal/render`) |
| [**K4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/looks.md#k4-there-are-two-looks) There are two looks | should | Duotronic LCARS draws the classic look; its Picard themes are colors on it. | no test |
| [**K5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/looks.md#k5-the-look-sets-how-many-colors-a-frame-has) The look sets how many colors a frame has | should | Each theme sets the frame's colors. | no test; *not verified:* Whether every Picard theme keeps its frame to a few dark tones. |
| [**L1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l1-the-background-is-black) The background is black | must | Every page is drawn on black, and sections have no colored panels. | no test |
| [**L2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l2-elbows-make-the-frame) Elbows make the frame | must | Every page's frame has an upper and a lower elbow. | no test |
| [**L3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l3-black-gaps-part-the-pieces) Black gaps part the pieces | must | Black gaps part every block, segment and pill. | no test |
| [**L5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l5-free-ends-are-round-joined-ends-are-square) Free ends are round, joined ends are square | should | An end beside another pill in its row is square, a free end round. | `TestPillCorners` (`internal/server`) |
| [**L6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l6-text-is-condensed-capitals) Text is condensed capitals | must | Names, labels, titles and state words are drawn in capitals, in Antonio, which every page loads. | `TestStateWordsDrawnInCapitals` (`internal/server`) |
| [**M2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m2-a-blink-stays-readable-while-dim) A blink stays readable while dim | must | An item's blink fades to 30% and back, at 0.4 Hz, and so does a weather alert's beacon. *Not met:* The component library's .blink classes, which no site file reaches, cut to nothing and back. | `TestRenderTileAnimations` (`internal/view`) |
| [**M4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m4-a-pulse-gets-brighter) A pulse gets brighter | should | An item's pulse rises to 140% brightness and grows by 15%, at 0.4 Hz. *Not met:* The component library's .pulse classes, which no site file reaches, dim to 55% instead. | no test |
| [**M6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m6-numbers-change-at-once) Numbers change at once | must | A value is swapped whole when it changes; a bar's fill glides to its place in 0.7 to 1 s. | no test |
| [**M7**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m7-decorative-data-moves-slowly-or-in-small-pieces) Decorative data moves slowly or in small pieces | should | A data cascade's cells change color on a six-second cycle. | `TestCascadePhase` (`internal/server`) |
| [**M8**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m8-a-screen-builds-outward-from-its-elbows-once) A screen builds outward from its elbows, once | must | A page has no opening animation. | no test |
| [**M9**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m9-a-press-shows-at-once) A press shows at once | must | Every pressable part, buttons, pills, page blocks, the home block and panels' links and controls, darkens the moment it is pressed, with no fade, over any hover brightening. *Not met:* It returns the moment it is let go, not over 120 to 150 milliseconds. | `TestPressShows` (`internal/render`) |
| [**M10**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m10-an-alert-changes-the-whole-screen-in-one-step) An alert changes the whole screen in one step | should | An alert recolors the whole page at once, by swapping its theme's variables. | `TestAlertFollow` (`internal/server`) |
| [**M11**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m11-a-calmer-screen-keeps-every-reading) A calmer screen keeps every reading | must | No reading is shown by motion alone. A device set to reduce motion stills items' animations (unless marked essential), the weather planet and the alert symbol. *Not met:* The data cascade keeps cycling when a device asks for less motion. | no test |
| [**N1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/interaction.md#n1-a-press-is-answered-at-once) A press is answered at once | must | A control shows the press at once, and the server answers with its new state. | `TestSiteCellsAndActions` (`internal/server`) |
| [**N5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/interaction.md#n5-a-slider-follows-the-finger) A slider follows the finger | should | A slider sends where the finger is, at most five times a second, and the server redraws it there. | `TestSliderSets` (`internal/server`); *not verified:* Whether the fill follows the finger while it moves, for an entity other than a light. |
| [**N6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/interaction.md#n6-the-main-action-is-a-single-press) The main action is a single press | must | A control acts on one press, unless it asks first. | `TestSiteCellsAndActions` (`internal/server`) |
| [**S1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/spacing.md#s1-two-gap-sizes-narrow-and-wide) Two gap sizes, narrow and wide | should | Two gaps, 0.25 rem and 0.5 rem. | no test |
| [**S2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/spacing.md#s2-content-clears-the-inner-curve) Content clears the inner curve | must | The content area starts beyond the elbows' inner curves. | no test; *not verified:* Not measured at every screen size. |
| [**S3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/spacing.md#s3-one-part-takes-what-is-left) One part takes what is left | should | The sidebar's closing block takes the height that is left. | `TestManyPages` (`internal/server`) |
| [**S4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/spacing.md#s4-things-read-together-line-up) Things read together line up | should | A readout stack's rows share one set of column widths. | `TestReadoutValueWidth` (`internal/server`) |
| [**T3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t3-text-is-sized-to-its-block-or-button) Text is sized to its block or button | should | Text in blocks and buttons is sized by the stylesheets for each screen size. | no test; *not verified:* Not measured against the cap heights. |
| [**T4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t4-a-screen-has-one-large-title) A screen has one large title | should | The banner, top right, is the largest text on a page. | no test |
| [**T7**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t7-text-sits-on-the-right) Text sits on the right | should | The banner is at the top right, and text in blocks is right-aligned. | no test; *not verified:* Not checked for every kind of button. |
| [**T9**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t9-units-keep-their-written-case) Units keep their written case | must | Units are drawn in their own case, after a value or a state word, in cells, readouts' end caps, bars, meters, gauges, weather pills and charts' axes; no stylesheet draws an element that holds a unit in capitals. | `TestUnitsKeepTheirCase` (`internal/render`) |
| [**T10**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t10-text-in-a-bar-is-sized-by-its-job) Text in a bar is sized by its job | should | Section titles sit in a break in their bar, on black; labels on bars are smaller. | no test; *not verified:* Not measured against the bar heights. |
| [**T11**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t11-a-screen-uses-four-text-sizes-at-most) A screen uses four text sizes at most | should | The stylesheets use a title, a large, a small and a tiny size. | no test; *not verified:* Not counted on every kind of section. |
| [**U1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/sound.md#u1-sounds-are-short-clean-and-few) Sounds are short, clean and few | must | A console plays only LCARdS's alert sounds, one for each alert and its all-clear. | `TestAlertSound` (`internal/server`) |
| [**U2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/sound.md#u2-a-sound-is-never-the-only-sign) A sound is never the only sign | must | Every sound comes with the alert it announces, on the screen. | `TestAlertSound` (`internal/server`) |
| [**U4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/sound.md#u4-these-events-have-sounds) These events have sounds | may | A console plays the alert sounds only; presses and pages are silent. | no test |
| [**U5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/sound.md#u5-dragging-hovering-and-changing-values-are-silent) Dragging, hovering and changing values are silent | must | Sliders, presses and changing values make no sound. | no test |
| [**X6**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/accessibility.md#x6-the-current-control-and-page-stand-out) The current control and page stand out | must | The current page's sidebar block is lit, and a control brightens under the finger. | `TestCustomSidebar` (`internal/server`); *not verified:* A control a keyboard moves to isn't marked; on a touch console, the current control is the one under the finger. |
| [**Y2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/layouts/README.md#the-frame-stays) The frame stays | should | Every page of a site has the same frame, banner and sidebar; only the content changes. | no test |
| [**Y3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/layouts/README.md#larger-and-smaller-screens) Larger and smaller screens | should | Each page is laid out for its own screen size, with the frame's parts at fixed sizes for it. | `TestResolveCSS` (`internal/render`) |
| [**Y5**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/layouts/README.md#frames-inside-the-frame) Frames inside the frame | should | Only `controls` sections are framed in a bezel; the others are headed by a text bar. | no test |

<!-- end generated -->

## What it doesn't meet

The rules Duotronic LCARS breaks, and those it keeps only in part. A
*must* it breaks is named in the statement above. One it keeps in part
misses only what the spec's check doesn't ask: a *should* within the rule,
or a part of the server that no site file reaches.

<!-- generated: spec-breaks -->

| Rule | | Why |
|---|---|---|
| [**A7**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a7-a-screen-that-has-lost-its-source-says-so) A screen that has lost its source says so | should | A page whose stream from the server is lost says nothing; it keeps the last values until the stream comes back. |
| [**A8**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/alerts.md#a8-an-old-value-is-marked) An old value is marked | should | A value that hasn't changed for a long time is drawn like any other. |
| [**C8**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/color.md#c8-usable-controls-have-a-contrast-of-at-least-45-to-1) Usable controls have a contrast of at least 4.5 to 1 | must | In part: Text on black isn't checked: a weather section's "No alerts" is gray on black, 3.82:1. |
| [**G3**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g3-the-inner-curve-is-about-half-the-outer-curve) The inner curve is about half the outer curve | should | In part: The inner curve is a little under half the outer one. |
| [**L4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/principles.md#l4-color-is-flat) Color is flat | must | Every part is drawn in flat color, and charts' areas are flat too; but a weather section's planet is a shaded satellite picture of the real sky, kept as it is. |
| [**M2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m2-a-blink-stays-readable-while-dim) A blink stays readable while dim | must | In part: The component library's .blink classes, which no site file reaches, cut to nothing and back. |
| [**M4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m4-a-pulse-gets-brighter) A pulse gets brighter | should | In part: The component library's .pulse classes, which no site file reaches, dim to 55% instead. |
| [**M9**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m9-a-press-shows-at-once) A press shows at once | must | In part: It returns the moment it is let go, not over 120 to 150 milliseconds. |
| [**M11**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/motion.md#m11-a-calmer-screen-keeps-every-reading) A calmer screen keeps every reading | must | In part: The data cascade keeps cycling when a device asks for less motion. |
| [**T2**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t2-the-typeface-is-a-condensed-sans) The typeface is a condensed sans | must | Text is set in Antonio, which the server serves and every page waits for, hidden, before drawing text; if it can't load, in a condensed face of the console's system (Arial Narrow, Avenir Next Condensed, Roboto Condensed, Bahnschrift Condensed, Liberation Sans Narrow …), asking the browser's sans serif for its condensed face last. But that last fallback is of normal width on a system with none of them, and ChromeOS's fonts weren't checked. internal/render:TestFontStacksAreCondensed keeps every stack the same. |

These don't apply to a dashboard Duotronic LCARS draws:

| Rule | Why |
|---|---|
| [**G4**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/geometry.md#g4-a-thin-band-keeps-its-width-round-the-bend) A thin band keeps its width round the bend | No elbow Duotronic LCARS draws has two equally thin parts. *Not verified:* A bezel's thin pieces weren't measured. |
| [**T1**](https://github.com/adejong5/lcars-spec/blob/cf899ac9207a8cd7c08d6d08f48d4af08943ef76/spec/typography.md#t1-a-text-height-is-its-cap-height) A text height is its cap height | It says how the spec measures text, and asks nothing of a screen. |

<!-- end generated -->
