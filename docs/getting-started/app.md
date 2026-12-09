# The Home Assistant app

Duotronic LCARS runs as a Home Assistant app (Home Assistant OS or Supervised).
It connects to Home Assistant through the Supervisor, so there is no host or
token to enter.

## Install

1. **Settings → Apps → Install app → ⋮ → Repositories**, and add
   `https://github.com/adejong5/dlcars`.
2. Install **Duotronic Core** from the new repository entry and start it.
3. Open **Duotronic Core** in Home Assistant's sidebar. It shows your site files'
   state and problems, sets up and pairs consoles, and lists your pages
   with their addresses for consoles ([The Core](core.md)).

## Your sites

Your sites are the `.yaml` files in `/addon_configs/<repository>_dlcars/sites/`
(the Core shows the exact path), each named after its file: `home.yaml` is
the site `home`, its pages at `/home/<page>`. The app writes a starter,
`home.yaml`, on first start, or moves the `site.yaml` it used before into
the folder as `home.yaml`. Add a file for each further site. Edit them with
the Studio Code Server, Samba share or SSH app; each save updates the Core
and that site's consoles within a few seconds, and any problem is listed in
the Core with its line.

To build them with an AI agent, see
[Building a site with an AI agent](with-an-agent.md#with-the-app).

## Consoles

Pages in the sidebar sit behind Home Assistant's login, which old console
browsers can't run. Consoles use the app's **console port** instead:
set one under **Settings → Apps → Duotronic Core → Configuration → Network**
and restart the app. The Core's **Pages** tab then lists each page's
address. On the console port, `/` takes a paired console to its page.

Each console pairs once: the first time it opens the console port it shows
a four-character code, which you approve on the Core's **Consoles** tab,
with a name for the console and the site it shows. The server remembers
the page each console is on, and the **Consoles** tab can move a console to
another page or site ([Which site and page](consoles.md#which-site-and-page)).

Turn on the **HTTPS** option too, with a certificate in Home Assistant's `/ssl` folder (from the Let's Encrypt
app, say), or the console's cookie crosses your network in the clear.
[Connecting consoles](consoles.md) has the steps, setting up a browser or
Kiosk Satellite, and what to do when a console doesn't connect.

## Options

**Theme** on the Configuration tab: `classic` (the default),
`lower-decks`, `lower-decks-padd` or `nemesis-blue`, one of the
`ha-lcars-*` themes, which match the
[HA-LCARS](https://github.com/th3jesta/ha-lcars) theme of the same name, or
HA-LCARS's `lcards-*` accent themes. See [Themes](../design/themes.md).

The app's own documentation is [`addon/DOCS.md`](../../addon/DOCS.md);
releasing it is in [Releasing](../development/releasing.md).
