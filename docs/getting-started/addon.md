# The Home Assistant add-on

Duotronic LCARS runs as a Home Assistant add-on (Home Assistant OS or Supervised).
It connects to Home Assistant through the Supervisor, so there is no host or
token to enter.

## Install

1. **Settings → Add-ons → Add-on Store → ⋮ → Repositories**, and add
   `https://github.com/adejong5/dlcars`.
2. Install **Duotronic Core** from the new repository entry and start it.
3. Open **Duotronic Core** in Home Assistant's sidebar. It shows your site file's
   state and problems, sets up and pairs consoles, and lists your pages
   with their addresses for consoles ([The Core](core.md)).

## Your site

The site file is `/addon_configs/<repository>_dlcars/site.yaml` (the
Core shows the exact path). The add-on writes a starter there on first
start. Edit it with the Studio Code Server, Samba share or SSH add-on; each
save updates the Core and every console within a few seconds, and any
problem is listed in the Core with its line.

To build it with an AI agent, see
[Building a site with an AI agent](with-an-agent.md#with-the-add-on).

## Consoles

Pages in the sidebar sit behind Home Assistant's login, which old console
browsers can't run. Consoles use the add-on's **console port** instead:
set one under **Settings → Add-ons → Duotronic LCARS → Configuration → Network**
and restart the add-on. The Core's **Pages** tab then lists each page's
address. On the console port, `/` shows a console its own status instead of
the Core.

Each console pairs once: the first time it opens a page it shows a
four-character code, which you approve, with a name for the console, on
the Core's **Consoles** tab. Turn on the **HTTPS** option too, with a
certificate in Home Assistant's `/ssl` folder (from the Let's Encrypt
add-on, say), or the console's cookie crosses your network in the clear.
[Connecting consoles](consoles.md) has the steps, setting up a browser or
Kiosk Satellite, and what to do when a console doesn't connect.

## Options

**Theme** on the Configuration tab: `classic` (the default),
`lower-decks`, `lower-decks-padd` or `nemesis-blue`, one of the
`ha-lcars-*` themes, which match the
[HA-LCARS](https://github.com/th3jesta/ha-lcars) theme of the same name, or
HA-LCARS's `lcards-*` accent themes. See [Themes](../design/themes.md).

The add-on's own documentation is [`addon/DOCS.md`](../../addon/DOCS.md);
releasing it is in [Releasing](../development/releasing.md).
