# Getting started

Duotronic LCARS puts LCARS dashboards on old screens: wall tablets, smart
displays, Raspberry Pis. Their browsers can't run Home Assistant's own
frontend, so a small server draws the pages instead and sends them plain
HTML they can show.

## The parts

| Part | What it is |
|---|---|
| **The server** | One small program. It connects to Home Assistant, draws the pages, and serves them to the consoles. |
| **Site files** | Your dashboards, one YAML file per site: its pages, what each shows, and its buttons. `bridge.yaml` is the site `bridge`, its pages at `/bridge/<page>`. The server reloads a file when you save it. |
| **Consoles** | The screens. Each opens a page's address in its browser, and with pairing on, is approved once before it sees one. |
| **The Duotronic Core** | The server's own pages, for you: whether each site file loaded and what is wrong with it, every page's address, and the consoles. |

## Choose how to run it

| | [Home Assistant app](app.md) | [Container](running.md) | [From source](source.md) |
|---|---|---|---|
| **Runs on** | Home Assistant OS or Supervised | Any machine with Docker: a server, a NAS, a Raspberry Pi | A computer with Go |
| **Connecting to Home Assistant** | Automatic | A long-lived access token | A long-lived access token |
| **Site files** | In the app's folder, edited with the Studio Code Server, Samba share or SSH app | A folder next to `compose.yaml` | `site/` in the clone |
| **The Duotronic Core** | In Home Assistant's sidebar | `https://<server>:8443/` | `https://localhost:8443/` |
| **Suits** | Most people: nothing else to run | Home Assistant Container or Core, or a separate machine for the consoles | Building sites on your computer, with an AI agent, or working on Duotronic LCARS |

All three serve the same pages from the same site files. In a container or
from source, it can also show
[fabricated data](source.md#2-try-it-with-mock-data) instead of Home
Assistant's, to lay out pages before anything is connected.

## The steps

1. **Install** it the way you chose above. Each page goes from nothing to a
   running server with a site loaded.
2. **Write your site:** [Your first site](first-site.md) puts your
   entities on a page. An AI agent can [build it with you](with-an-agent.md).
3. **Connect the consoles:** [Connecting consoles](consoles.md) covers each
   console's address, HTTPS, pairing, browsers and kiosk apps.

[The Duotronic Core](core.md) shows each of the Core's tabs, and
[Settings](settings.md) lists every setting and command.
[Upgrades and compatibility](compatibility.md) says what an upgrade keeps
working, and the [Changelog](changelog.md) what each release changed.
