# Design decisions

Architecture Decision Records (ADRs) for this project. Each file captures one
significant decision: the context that forced it, the choice made, the
consequences, and the alternatives that were rejected and why. When a later
decision changes an earlier one, add a new ADR that supersedes it rather than
rewriting the old one.

**Status legend:** `Accepted` (decided and in effect) · `Proposed` (a
provisional default we agreed to start with but expect to revisit) ·
`Superseded by NNNN`.

| # | Decision | Status |
|---|---|---|
| [0001](0001-old-hardware-is-a-primary-constraint.md) | Old-hardware browser support is a primary constraint | Accepted |
| [0002](0002-server-side-rendering.md) | Render dashboards on the server | Accepted |
| [0003](0003-htmx-for-partial-updates.md) | Use htmx (1.x) for partial updates | Accepted |
| [0004](0004-server-stack-go.md) | Server stack: Go (net/http + html/template) | Accepted |
| [0005](0005-server-side-ha-and-deployment.md) | Server-side HA connection; one binary for container and app | Accepted |
| [0006](0006-live-updates.md) | Live updates: SSE primary, infrequent polling fallback | Accepted |
| [0007](0007-compat-css-is-the-source.md) | Hand-written old-browser CSS is the source | Accepted |
| [0008](0008-site-file.md) | Dashboards are a site file, not code | Accepted; one site per server superseded by [0020](0020-several-sites-and-console-places.md) |
| [0009](0009-addon-core-and-console-port.md) | The app: the Core in the sidebar, consoles on an opt-in port | Accepted; the console port's lack of a login superseded by [0014](0014-console-pairing-and-https.md) |
| [0010](0010-docs-website-vitepress.md) | The documentation website: VitePress over the docs folder | Accepted |
| [0011](0011-ha-lcars-themes.md) | HA-LCARS themes: generated role colors, one hand-written mapping | Accepted |
| [0012](0012-history-charts.md) | History charts drawn by the server, following LCARdS | Accepted; drawing superseded by [0013](0013-echarts-in-quickjs.md) |
| [0013](0013-echarts-in-quickjs.md) | Charts drawn by ECharts and LCARdS's chart code, in QuickJS | Accepted |
| [0014](0014-console-pairing-and-https.md) | Consoles pair with a code; the console port serves HTTPS | Accepted; the standalone admin's HTTP Basic login superseded by [0015](0015-server-routes-under-underscore.md); the admin key and console tokens over plain HTTP by [0023](0023-admin-port-always-https.md) |
| [0015](0015-server-routes-under-underscore.md) | The Core in tabs, the server's routes under `/_/`, and an admin sign-in | Accepted; pages at `/<slug>` superseded by [0020](0020-several-sites-and-console-places.md); sign-in on the consoles' port by [0023](0023-admin-port-always-https.md) |
| [0016](0016-fixed-size-dashboards.md) | Each dashboard has a fixed screen size; the server resolves the stylesheets for it | Accepted |
| [0017](0017-lcards-sliders-in-quickjs.md) | Sliders drawn and set by LCARdS's slider card, in QuickJS | Accepted |
| [0018](0018-our-own-lcars-stylesheet.md) | Our own LCARS stylesheet, written from a design specification | Accepted |
| [0019](0019-settings-follow-ha-ha-lcars-and-lcards.md) | Site file settings follow Home Assistant, HA-LCARS and LCARdS | Accepted |
| [0020](0020-several-sites-and-console-places.md) | Several sites on one server; each console belongs to one and has a place in it | Accepted |
| [0021](0021-follow-lcards-alert-mode.md) | Sites follow LCARdS's alert mode, recolored by LCARdS's own transform | Accepted; a page opened during an alert superseded by [0031](0031-alert-shows-on-open.md) |
| [0022](0022-item-animations-follow-lcards.md) | An item's animations are LCARdS's, drawn in CSS | Accepted |
| [0023](0023-admin-port-always-https.md) | The admin on a port of its own, always HTTPS; consoles' tokens swapped daily over plain HTTP | Accepted |
| [0024](0024-scripts-only-from-files.md) | Pages run scripts only from the server's own files | Accepted |
| [0025](0025-pictures-from-the-site-folder.md) | Pictures show image files the server holds, served by content | Accepted |
| [0026](0026-theme-in-the-site-file.md) | The site file chooses the theme; THEME is the default | Accepted; how its templates run superseded by [0027](0027-templates-are-states.md) |
| [0027](0027-templates-are-states.md) | Templates run on the server, each result a state of its own | Accepted |
| [0028](0028-templated-entities-are-mirrors.md) | A templated entity is a mirror state; a press acts on the entity drawn | Accepted |
| [0029](0029-compatibility-promise.md) | What 1.x keeps working, and how a setting is retired | Accepted |
| [0030](0030-lcars-spec-is-the-design-authority.md) | The LCARS specification is the authority on design; Duotronic LCARS owns only its side of each rule | Accepted |
| [0031](0031-alert-shows-on-open.md) | A page opened during an alert shows it | Accepted |

Related: [the documentation](../docs/README.md), including
[designing dashboards](../docs/design/dashboards.md),
[the LCARS design language](../docs/design/lcars.md) and
[checking a design against the spec](../docs/design/spec-check.md).
