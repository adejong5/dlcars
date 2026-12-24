<!-- Copied from docs/site-file/pictures.md by tools/sitedocs; edit that file, not this one. -->

# Pictures

A `picture` section shows an image file: a deck plan, a floor plan, a logo,
a schematic; or an entity's picture, such as a camera's. With no `heading` and no `frame`, it is the image alone, with
nothing drawn round it.

```yaml
- type: picture
  image: deck-plan.svg
  alt_text: Deck plan
- heading: Main engineering
  type: picture
  image: plans/engineering.png
  frame: bracket
  height: 18rem
```

Its settings are Home Assistant's picture card's where it has them (`type:
picture`, `image`, `image_entity`, `alt_text`, `tap_action`), so a picture card copied from a dashboard
showing a file in Home Assistant's `www` folder (`image: /local/deck.svg`)
works as it is.

<!-- generated: picture-section -->
| Setting | Required | Meaning |
|---|---|---|
| `image` |  | The image: a file in the `images` folder beside the site file, like `deck-plan.svg` or `plans/deck.svg`, or in Home Assistant's `www` folder, like `/local/deck-plan.svg`. SVG, PNG, JPEG, GIF or WebP, up to 4 MB. |
| `image_entity` |  | Instead of `image`, an `image`, `camera` or `person` entity whose picture it shows, as Home Assistant does: an image entity's and a person's when it changes, a camera's every 10 seconds. |
| `alt_text` |  | What the image shows, for a screen reader; without it the picture is decoration. |
| `frame` |  | What is drawn round it: `none` (the default), `picture` (the image frame, the `heading` its title) or `bracket` (a bracket on each side). |
| `height` |  | The picture's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; the image fits it as `fit_mode` says. Default the image's own shape at the picture's width. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly. |
| `width` |  | The picture's width, in the same units as `height`; default its column's. It never grows past its column. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly. |
| `fit_mode` |  | With a `height`, as Home Assistant's picture cards take it: `contain` shows the whole image (the default), `cover` fills the box and crops the image, `fill` stretches the image to the box. |
| `inline` |  | `true` draws an SVG from the `images` folder in the page, where it takes the theme's colors: `currentColor` and `var(--…)` in its styles ([Theme colors](#theme-colors)). Up to 256 KB. |
| `tap_action` |  | A press opens a page, as Home Assistant's: `{ action: navigate, navigation_path: /engineering }`; or `{ action: none }`, the default. A `navigation_path` [template](templates.md#layout-settings) swaps the link, live. |
<!-- end generated -->

## Image files

An image is a file in one of two folders.

- **The `images` folder beside the site files:** with the sites in
  `sites/`, `sites/images/deck-plan.svg` is `image: deck-plan.svg`, and
  `sites/images/plans/deck.svg` is `image: plans/deck.svg`. In the Home
  Assistant app, it is `images` in the app's configuration folder,
  `/addon_configs/<repository>_dlcars/sites/images/`. Every site in the
  folder shares it. Replacing an image reloads the pages that show it, as
  editing the site file does. A file a picture names that isn't there is an
  error, and the site keeps serving its last good version until the file
  arrives.
- **Home Assistant's `www` folder,** as its own dashboards show it:
  `/config/www/plans/deck.svg` is `image: /local/plans/deck.svg`. The
  server fetches the file from Home Assistant when the site loads, and
  serves it to the consoles, so a console needn't reach Home Assistant. It
  asks Home Assistant every minute whether the file changed, and when it
  has, the pages showing it reload. A file Home Assistant doesn't serve is
  a warning in the Core and in `check`, as a missing entity is, and the picture is
  empty until it arrives; when Home Assistant can't be reached, the last
  copy keeps showing.

An image from another site (`https://…`) is an error: a console may not
reach it, and the server shows only what it can check.

- **Types:** SVG, PNG, JPEG, GIF and WebP, up to 4 MB. SVG stays sharp at
  every size, and is usually the smallest. Safari before 14 (iPads before
  iOS 14) doesn't show WebP, so `check` warns about it: use PNG or JPEG for
  an older console.
- **Size:** a console holds a photo in memory whole, four bytes a pixel,
  whatever size it shows it at. `check` warns about an image wider or
  taller than 1920 px: scale it to about the size it is shown at.

The server serves each image at an address made from its content, so a
console's browser keeps it and asks again only when the file changes.

## Size

Without a `height`, a picture is as wide as its column and as tall as its
image's shape makes it. `width` makes it narrower:

```yaml
- type: picture
  image: insignia.svg
  width: 8rem
```

With a `height`, the picture is a box of that height, and `fit_mode` says how
the image fills it: `contain` shows all of it, with black where the shapes
differ (the default), `cover` fills the box and crops the image, and `fill`
stretches the image to the box.

```yaml
- heading: Approach
  type: picture
  image: approach.jpg
  height: 12rem
  fit_mode: cover
```

## Frames

`frame` draws round the picture:

| `frame` | Looks like |
|---|---|
| `none` | The image alone: the default. A `heading` is a text bar above it, as on every section. |
| `picture` | The image frame: a bar along the left and the top, the `heading` as its title, the image in a thin rounded border, and blocks along the bottom. |
| `bracket` | A bracket on each side: an elbow at the top and the bottom, turning in over the image, joined by two columns of blocks. A `heading` is a text bar above it. |

The frames take their colors from the theme, and an
[alert](alerts.md) recolors them with the rest of the page. [Components](../design/components.md)
shows both.

## Theme colors

An SVG shown as an image keeps the colors it was drawn in. With
`inline: true`, the page draws the SVG itself, and it takes the page's
colors as the frames do: the theme's, and an [alert](alerts.md)'s while one
is on.

```yaml
- heading: Main engineering
  type: picture
  image: engineering.svg
  inline: true
  frame: bracket
```

In the SVG, paint with the page's color variables, in a `style` attribute or
a `<style>` element (an attribute such as `fill="var(--orange)"` isn't
read):

```xml
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 200">
  <style>.hull { fill: none; stroke: currentColor; stroke-width: 3; }</style>
  <path class="hull" d="M20 100 Q60 30 200 40 L360 70 Q390 100 360 130 L200 160 Q60 170 20 100 Z"/>
  <circle cx="300" cy="100" r="18" style="fill: var(--bracket-elbow)"/>
  <text x="200" y="105" text-anchor="middle" style="fill: var(--bracket-2)">MAIN ENGINEERING</text>
</svg>
```

- `currentColor` is the theme's text on black.
- `var(--name)` is any of the theme's colors: a palette name
  (`var(--orange)`, [Colors](colors.md)), or a part of the look, such as
  the bracket frame's `--bracket-elbow` and `--bracket-1` to `--bracket-3`,
  or `--active-color`.
- Text is in the page's LCARS font unless the SVG sets another.

An inline SVG is part of the page, so the server rebuilds it from what a
drawing needs: shapes, text, gradients, patterns, masks, filters, its own
styles and references within it. It leaves out scripts, event handlers
(`onclick`), links and files from elsewhere, `<foreignObject>` and
animations, and `check` warns about each; an editor's own notes (Inkscape's
and the like) go without a word. Its styles may use `var()`, `calc()`,
colors (`rgb()`, `hsl()`), transforms and `url(#…)` references within the
drawing, and no other CSS function. Its ids and classes are renamed, so
two drawings on a page keep to themselves; a class name may hold letters,
digits, `-` and `_`. It must have a `viewBox`, or a
width and height in pixels, and be at most 256 KB, as every page that
shows it carries it; `check` warns from 64 KB. Only an SVG in the `images` folder is drawn inline, which
`check` sees as the site loads.

## Entity pictures

`image_entity` shows an entity's picture instead of a file: an `image`
entity's (a doorbell's snapshot, a weather map), a `camera`'s latest frame
or a `person`'s photo, as Home Assistant's picture entity card does.

```yaml
- heading: Front door
  type: picture
  image_entity: camera.front_door
  frame: picture
  height: 12rem
  fit_mode: cover
```

The server fetches the picture from Home Assistant, so a console needs to
reach only the server. An image entity's picture and a person's show anew
when the entity changes; a camera's shows a new still every 10 seconds (a
console doesn't play a camera's stream), asked for at the size the
picture shows it, up to 1280 px wide, which Home Assistant scales down
to. A camera picture needs the page's script, as a chart does. A
console's browser doesn't keep the stills, so a
console left on all day doesn't fill its storage with them. While the entity is unavailable
the picture is empty. A person's photo shows if Home Assistant holds it
(one uploaded in its person settings); one from elsewhere doesn't.

## Pressing

`tap_action` makes the picture a link to a page, as a panel button's:

```yaml
- type: picture
  image: deck-plan.svg
  tap_action:
    action: navigate
    navigation_path: /engineering
```

`navigation_path` is a page's `path` after a `/`. `action: none`, the
default, makes a press do nothing; a picture doesn't call services.

## Alt text

`alt_text` says what the image shows, for a screen reader. A picture without
it is decoration, which a screen reader passes over.
