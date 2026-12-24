<!-- Copied from docs/design/components.md by tools/sitedocs; edit that file, not this one. -->

# Components

What each part of a Duotronic LCARS page looks like, and how to get it. The
component demo at `/_/components` shows every component live, with its template code;
[the design language](lcars.md#3-components) describes each one in detail.

## In the site file

| Component | Picture | How to get it |
|---|---|---|
| Status pillbox | ![Status pillbox](https://github.com/adejong5/dlcars/blob/main/docs/img/status-pillbox.png) | a `cells` section |
| Bar chart | ![Bar chart](https://github.com/adejong5/dlcars/blob/main/docs/img/barchart.png) | a `bars` section |
| Level meters | ![Meter row](https://github.com/adejong5/dlcars/blob/main/docs/img/meter-row.png) | a `meters` section |
| Readout stack | ![Readout stack](https://github.com/adejong5/dlcars/blob/main/docs/img/readoutstack.png) | a `readouts` section |
| Data cascade | ![Data cascade](https://github.com/adejong5/dlcars/blob/main/docs/img/datacascade.png) | a `cascade` section |
| Control cluster | ![Control cluster](https://github.com/adejong5/dlcars/blob/main/docs/img/control-cluster.png) | a `controls` section |
| History chart | ![History chart](https://github.com/adejong5/dlcars/blob/main/docs/img/chart.png) | a [`chart`](../site-file/charts.md) section |
| Gauge and donut | ![Gauge and donut](https://github.com/adejong5/dlcars/blob/main/docs/img/value-charts.png) | a [`chart`](../site-file/charts.md) section with `chart_type: gauge`, `pie` or `donut` |
| Sliders | ![Sliders](https://github.com/adejong5/dlcars/blob/main/docs/img/sliders.png) | a [`slider`](../site-file/sliders.md) section |
| Pictures | ![A picture in the bracket frame, and one in the image frame](https://github.com/adejong5/dlcars/blob/main/docs/img/pictures.png) | a [`picture`](../site-file/pictures.md) section: the image alone, or with `frame: bracket` or `frame: picture` |
| Weather | ![A weather section](https://github.com/adejong5/dlcars/blob/main/docs/img/weather.png) | a [`weather`](../site-file/weather.md) section |
| Quick controls | ![Quick controls](https://github.com/adejong5/dlcars/blob/main/docs/img/quick-controls.png) | a page's `quick_actions` |
| Text bar | ![Text bar](https://github.com/adejong5/dlcars/blob/main/docs/img/lcarsbar.png) | a section's `heading` |
| Side panels | ![Side panels](https://github.com/adejong5/dlcars/blob/main/docs/img/side-panels.png) | the site's pages, one panel each |
| Animations | ![Animations](https://github.com/adejong5/dlcars/blob/main/docs/img/animations.png) | an item's [`animations`](../site-file/items.md#animations): LCARdS's `blink`, `strobe` and `pulse` |

See [Sections](../site-file/sections.md) and
[Controls](../site-file/controls.md).

## In the component library only

These are in the component library and the demo at `/_/components`, but not yet
available in the site file:

| Component | Picture |
|---|---|
| Pill gauge | ![Pill gauge](https://github.com/adejong5/dlcars/blob/main/docs/img/pillgauge.png) |
| Accordion | ![Accordion](https://github.com/adejong5/dlcars/blob/main/docs/img/accordion.png) |
| Gallery | ![Gallery](https://github.com/adejong5/dlcars/blob/main/docs/img/gallery.png) |
