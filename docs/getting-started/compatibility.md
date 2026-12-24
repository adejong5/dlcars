# Upgrades and compatibility

From version 1.0, an upgrade within the same major version (1.0 to 1.1,
1.1 to 1.7) keeps what you built working. Only a 2.0 may remove or change
it. The version number follows [semantic versioning](https://semver.org):
a patch release fixes, a minor release adds.

## What an upgrade keeps

- **Your site files.** Every setting on the [site file](../site-file/README.md)
  pages keeps its name, its meaning, its values and its default. A site
  file that loads without errors keeps loading, and shows the same thing.
  The site folder keeps its layout: each `.yaml` file a site named after
  it, pictures in the `images` folder beside them. An upgrade may add a
  warning, but a warning never stops a site from loading.
- **The app's options**, the theme names included.
- **The server's [settings](settings.md)**, in a container or from
  source, except the development settings below.
- **The commands** `dlcars check`, `dlcars entities` and `dlcars schema`,
  and their flags.
- **Page addresses:** `/<site>/` and `/<site>/<page>`, so a console's
  bookmark or kiosk start page keeps working, and `/healthz` for
  monitoring.
- **Paired consoles.** An upgrade never asks a console to pair again, and
  never loses its place.

## What can change in any release

- **Settings that belong to LCARdS.** A slider's `style`, `text`,
  `preset` and `component`, and a chart's `style` and its sources'
  LCARdS settings, are LCARdS's own ([Sliders](../site-file/sliders.md),
  [Charts](../site-file/charts.md)). Each release bundles one version of
  LCARdS, and these settings follow that version, so a card copied from
  LCARdS keeps working. When LCARdS changes one of them, the server
  converts the old form where it can, as for a deprecated setting below.
  Its release notes say which LCARdS it bundles, and name any change you
  need to make.
- **How a page looks.** The pages' HTML and drawing can improve, as long
  as your site file still means the same thing.
- **Addresses under `/_/`**, which are the server's own.
- **The Core's pages, and the log.**
- **Development settings:** `DEV`, `DEBUG_API`, `MOCK`, `MOCK_FROZEN`
  and `MOCK_SOUNDS`.
- **What a beta adds**, until a release ships it.

A site file that uses a setting new in 1.4 needn't load on 1.3: upgrade
the server before you use what a release adds.

## Security fixes

A security fix comes first. When keeping something would keep a hole
open, any release, a patch included, may change it: make a default
safer, refuse a value found to be unsafe, or ask consoles to pair again.
Its release notes say so first, with what to do.

## When a setting is replaced

A 1.x release doesn't remove a setting. When a better name or shape comes
along, the old one is **deprecated**:

1. It keeps working as it did, until 2.0.
2. `dlcars check` and the [Core](core.md) warn wherever a site file uses
   it, and name what replaces it.
3. Its page in these docs keeps it, marked deprecated.
4. The release's notes list it.

So a warning about a deprecated setting is a to-do for before 2.0, not an
emergency.

Before 1.0, a 0.x release or beta may rename a setting outright: the old
name is an error that names the new one, and the release's notes list
each rename.
