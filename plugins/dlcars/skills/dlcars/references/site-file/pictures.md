<!-- Copied from docs/site-file/pictures.md by tools/sitedocs; edit that file, not this one. -->

# Pictures

A `picture` section shows an image file: a deck plan, a floor plan, a logo,
a schematic. With no `heading` and no `frame`, it is the image alone, with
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
picture`, `image`, `alt_text`), so a picture card copied from a dashboard
showing a file in Home Assistant's `www` folder (`image: /local/deck.svg`)
works as it is.

<!-- generated: picture-section -->
| Setting | Required | Meaning |
|---|---|---|
| `image` | yes | The image: a file in the `images` folder beside the site file, like `deck-plan.svg` or `plans/deck.svg`, or in Home Assistant's `www` folder, like `/local/deck-plan.svg`. SVG, PNG, JPEG, GIF or WebP, up to 4 MB. |
| `alt_text` |  | What the image shows, for a screen reader; without it the picture is decoration. |
| `frame` |  | What is drawn round it: `none` (the default), `picture` (the image frame, the `heading` its title) or `bracket` (a bracket on each side). |
| `height` |  | The picture's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; the image fits it as `fit` says. Default the image's own shape at the picture's width. |
| `width` |  | The picture's width, in the same units as `height`; default its column's. It never grows past its column. |
| `fit` |  | With a `height`: `contain` shows the whole image (the default), `cover` fills the box and crops the image, `fill` stretches the image to the box. |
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
  taller than 2560 px: scale it to about the size it is shown at.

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

With a `height`, the picture is a box of that height, and `fit` says how the
image fills it: `contain` shows all of it, with black where the shapes
differ (the default), `cover` fills the box and crops the image, and `fill`
stretches the image to the box.

```yaml
- heading: Approach
  type: picture
  image: approach.jpg
  height: 12rem
  fit: cover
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

## Alt text

`alt_text` says what the image shows, for a screen reader. A picture without
it is decoration, which a screen reader passes over.
