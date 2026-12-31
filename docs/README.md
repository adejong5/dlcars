<img src="../internal/render/static/logo.svg" alt="The Duotronic LCARS logo: the Daystrom Institute's emblem" width="96">

# Duotronic LCARS documentation

*For the consoles that can't handle modern isolinear uplinks.*

Duotronic LCARS makes Star Trek LCARS dashboards for Home Assistant, built to
run on old hardware: wall tablets, smart displays and Raspberry Pis whose
browsers can't run the modern Home Assistant frontend. A small Go server,
installed as a Home Assistant app or run on its own, draws every page and
sends the browser plain 2017-era HTML and CSS, kept live with htmx 1.x.
Each site is one YAML file of pages, and one server serves as many sites as
you have files: live readouts, charts and buttons that control your home, in
themes of its own or matching
[HA-LCARS](https://github.com/th3jesta/ha-lcars) and
[LCARdS](https://github.com/snootched/LCARdS), with LCARdS's alerts.

![Seven Duotronic LCARS pages for a connected house, each in its own theme: charts, arrays of pills, panels, sliders with a red alert over them, the weather over Starfleet HQ from orbit, a security camera's picture, and lighting controls on a portrait tablet](img/showcase.gif)

## Getting started

- [Overview](getting-started/README.md): the parts, and which way to run
  it
- Install: [the Home Assistant app](getting-started/app.md),
  [in a container](getting-started/running.md) or
  [from source](getting-started/source.md)
- [Your first site](getting-started/first-site.md)
- [Connecting consoles](getting-started/consoles.md): HTTP or HTTPS, pairing,
  browsers and Kiosk Satellite, and what to do when a console doesn't connect
- [The Core](getting-started/core.md): the server's own pages, for the
  site files' problems, each page's address, and pairing and moving consoles
- [Building a site with an AI agent](getting-started/with-an-agent.md): the
  skill, `AGENTS.md` and the Claude Code plugin
- [Settings](getting-started/settings.md): every setting and command

## The site file

Your dashboards: each site is one YAML file of pages, and one server serves
as many sites as you have files.

- [Overview](site-file/README.md): where it lives, live reload, checking
- [Pages](site-file/pages.md)
- [Sections](site-file/sections.md)
- [Items](site-file/items.md)
- [Charts](site-file/charts.md): history, timelines, pies, donuts and gauges
- [Sliders](site-file/sliders.md): set a light's brightness, a cover's position, a volume
- [Controls](site-file/controls.md)
- [Presets](site-file/presets.md)
- [Colors](site-file/colors.md)
- [Alerts](site-file/alerts.md): follow LCARdS's alert mode

## Design

- [Designing dashboards](design/dashboards.md): structuring a page, and which
  component suits which entity
- [Components](design/components.md): what each part looks like and how to get
  it
- [Themes](design/themes.md): the color themes, and writing your own
- [The LCARS design language](design/lcars.md): Duotronic LCARS's layouts,
  components, palette and animations, the LCARS specification it follows,
  and layout strategies

## Development

- [Architecture](development/architecture.md): packages, request flow, Home
  Assistant data, conventions
- [Stylesheets](development/css.md): the old-browser CSS rules
- [Releasing](development/releasing.md): the images, CI, the app folder
  and this documentation's website
- [Decision records](../decisions/README.md): why Duotronic LCARS is built the way it
  is

> [!NOTE]
> **Found something missing or inaccurate in these docs?**
>
> [Open an Issue](../CONTRIBUTING.md) and help us improve!