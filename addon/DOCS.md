# Duotronic LCARS

Star Trek LCARS dashboards for Home Assistant, served as plain HTML that old
wall tablets, smart displays and Raspberry Pis can show.

## Getting started

1. Start the app and open **Duotronic Core** in Home Assistant's
   sidebar. Its tabs: **LCARS** (the top-left panel), your site files'
   state; **Consoles**,
   setting up, pairing and moving consoles; **Pages**, your pages and their
   addresses; **Components**, the component demo.
2. On first start the app writes a starter site, `sites/home.yaml`. Edit
   it, or add more (below); the Core and every open page update a few
   seconds after each save.
3. Turn on the **console port** (below) and point each console's browser at
   it; once paired, a console goes on to its page.

## Your sites

Each site is one YAML file in `/addon_configs/<repository>_dlcars/sites/`,
named after its file: `home.yaml` is the site `home`, its pages at
`/home/<page>`. Add a file for each set of consoles that shows its own
pages: `bridge.yaml`, `kitchen.yaml`. Name files with lower-case letters,
digits and `-`. The Core shows the exact path. Open them with any of:

- the **Studio Code Server** app (it can complete and check settings as you
  type: the file's first line points it at the schema);
- the **Samba share** app, in the `addon_configs` share;
- the **Terminal & SSH** app, under `/addon_configs`.

The format is described in the
[site file reference](https://adejong5.github.io/dlcars/site-file/).
A change with a mistake doesn't load: the Core lists each problem with its
line, and that site's consoles keep showing the last version that loaded.
With a file loaded, the Core also lists any entity Home Assistant doesn't
have.

If the app's folder has a `site.yaml` and `sites/` has no site files, the
app moves it into `sites/` as `home.yaml` on start, so its pages are at
`/home/<page>`.

### With an AI agent

An AI coding agent can write the files with you. On the computer you run the
agent on, open the `addon_configs` Samba share, clone
[the repository](https://github.com/adejong5/dlcars), and in its `.env` set
`SITE` to the `sites` folder in the share, plus `HA_HOST` and `HA_TOKEN` so the
agent can list your entities. The agent then edits the app's files
directly, and the Core shows each change. See
[Building a site with an AI agent](https://adejong5.github.io/dlcars/getting-started/with-an-agent).

## Consoles

Old console browsers can't open pages through the sidebar: they can't run
Home Assistant's login. The app serves the same pages on a **console
port**, which is off until you set it:

1. **Settings → Apps → Duotronic Core → Configuration → Network.**
2. Enter a port, for example `8080`, and save.
3. Restart the app. Point consoles at the port, such as
   `http://homeassistant.local:8080/`; the Core's **Pages** tab lists each
   page's own address, such as `http://homeassistant.local:8080/home/security`.

### Pairing

The first time a console opens the port, it shows a four-character code
instead. Open **Duotronic Core** in the sidebar, then the **Consoles** tab, enter the code,
a name for the console and the site it shows, and approve it: the console
opens its site's first page within a few seconds, and keeps working from
then on. It opens only its own site's pages, and comes back to the page it
was on. **Consoles** also lists the paired consoles with the page each
shows: choose another page, of any site, and the console goes there.
Revoking one makes it show a new code.

With the **Pair consoles** option off, anyone who reaches the console port
can open the pages and press their buttons.

### HTTPS

Without HTTPS, anyone on your network can read a console's cookie and use
it. To serve the console port over HTTPS:

1. Get a certificate for the name your consoles will use, such as
   `kiosk.example.com`, into Home Assistant's `/ssl` folder. The
   **Let's Encrypt** app does this; for a name that only resolves inside
   your network, use its DNS challenge.
2. Make the name resolve to Home Assistant on your network (a DNS record or
   your router's local DNS).
3. Turn on the **HTTPS** option. If the files aren't `fullchain.pem` and
   `privkey.pem`, set their names. Restart the app.
4. Point the consoles at `https://kiosk.example.com:8080/`.

The app reads the certificate again when it's renewed. Old devices may
not trust Let's Encrypt's root: Android before 7.1.1 doesn't have it, so
those consoles need it installed, or a certificate from another authority.

### Browsers and kiosk apps

[Connecting consoles](https://adejong5.github.io/dlcars/getting-started/consoles)
covers setting up a browser or Kiosk Satellite, and what to do when a
console doesn't connect.

## Options

- **Theme:** the color theme for every page: `classic` (the
  default), `lower-decks`, `lower-decks-padd` or `nemesis-blue`, an
  `ha-lcars-*` theme, matching the HA-LCARS theme of that name (pick the one
  Home Assistant uses and the consoles match it), or an `lcards-*` theme,
  HA-LCARS's accent themes for LCARdS. The themes are shown at
  <https://adejong5.github.io/dlcars/design/themes>.

- **Pair consoles:** on by default; see [Pairing](#pairing).
- **HTTPS**, **Certificate file**, **Key file:** see [HTTPS](#https).
- **Home Assistant token:** see [Connection](#connection).

## Connection

The app connects to Home Assistant through the Supervisor: there is no
host or token to enter, and the token never leaves the Supervisor. That
access is nearly an administrator's. To narrow it, create a Home Assistant
user without administrator rights, make a long-lived access token on its
profile page, and enter it as the **Home Assistant token**: the app then
reads states and presses buttons as that user. Whichever it uses, the
consoles can press only the buttons your site file defines, and never see
the token.
