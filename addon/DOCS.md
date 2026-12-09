# Duotronic LCARS

Star Trek LCARS dashboards for Home Assistant, served as plain HTML that old
wall tablets, smart displays and Raspberry Pis can show.

## Getting started

1. Start the add-on and open **Duotronic Core** in Home Assistant's
   sidebar. Its tabs: **LCARS** (the top-left panel), your site file's
   state; **Consoles**,
   setting up and pairing consoles; **Pages**, your pages and their
   addresses; **Components**, the component demo.
2. On first start the add-on writes a starter site file. Edit it (below);
   the Core and every open page update a few seconds after each save.
3. Turn on the **console port** (below) and point each console's browser at
   its page's address, which the Core's **Pages** tab lists.

## Your site file

Your dashboards are one YAML file:
`/addon_configs/<repository>_dlcars/site.yaml`. The Core shows the exact
path. Open it with any of:

- the **Studio Code Server** add-on (it can complete and check settings as you
  type: the file's first line points it at the schema);
- the **Samba share** add-on, in the `addon_configs` share;
- the **Terminal & SSH** add-on, under `/addon_configs`.

The format is described in the
[site file reference](https://adejong5.github.io/dlcars/site-file/).
A change with a mistake doesn't load: the Core lists each problem with its
line, and consoles keep showing the last version that loaded. With the
file loaded, the Core also lists any entity Home Assistant doesn't have.

### With an AI agent

An AI coding agent can write the file with you. On the computer you run the
agent on, open the `addon_configs` Samba share, clone
[the repository](https://github.com/adejong5/dlcars), and in its `.env` set
`SITE` to the site file in the share, plus `HA_HOST` and `HA_TOKEN` so the
agent can list your entities. The agent then edits the add-on's file
directly, and the Core shows each change. See
[Building a site with an AI agent](https://adejong5.github.io/dlcars/getting-started/with-an-agent).

## Consoles

Old console browsers can't open pages through the sidebar: they can't run
Home Assistant's login. The add-on serves the same pages on a **console
port**, which is off until you set it:

1. **Settings → Add-ons → Duotronic LCARS → Configuration → Network.**
2. Enter a port, for example `8080`, and save.
3. Restart the add-on. The Core's **Pages** tab lists each page's address, such as
   `http://homeassistant.local:8080/security`.

### Pairing

The first time a console opens a page, it shows a four-character code
instead. Open **Duotronic Core** in the sidebar, then the **Consoles** tab, enter the code
and a name for the console, and approve it: the console opens its page
within a few seconds, and keeps working from then on. **Consoles** also
lists the paired consoles; revoking one makes it show a new code.

With the **Pair consoles** option off, anyone who reaches the console port
can open the pages and press their buttons.

### HTTPS

Without HTTPS, anyone on your network can read a console's cookie and use
it. To serve the console port over HTTPS:

1. Get a certificate for the name your consoles will use, such as
   `kiosk.example.com`, into Home Assistant's `/ssl` folder. The
   **Let's Encrypt** add-on does this; for a name that only resolves inside
   your network, use its DNS challenge.
2. Make the name resolve to Home Assistant on your network (a DNS record or
   your router's local DNS).
3. Turn on the **HTTPS** option. If the files aren't `fullchain.pem` and
   `privkey.pem`, set their names. Restart the add-on.
4. Point the consoles at `https://kiosk.example.com:8080/<page>`.

The add-on reads the certificate again when it's renewed. Old devices may
not trust Let's Encrypt's root: Android before 7.1.1 doesn't have it, so
those consoles need it installed, or a certificate from another authority.

### Browsers and kiosk apps

[Connecting consoles](https://adejong5.github.io/dlcars/getting-started/consoles)
covers setting up a browser or Kiosk Satellite, and what to do when a
console doesn't connect.

## Options

- **Theme:** the colour theme for every page: `classic` (the
  default), `lower-decks`, `lower-decks-padd` or `nemesis-blue`, an
  `ha-lcars-*` theme, matching the HA-LCARS theme of that name (pick the one
  Home Assistant uses and the consoles match it), or an `lcards-*` theme,
  HA-LCARS's accent themes for LCARdS. The themes are shown at
  <https://adejong5.github.io/dlcars/design/themes>.

- **Pair consoles:** on by default; see [Pairing](#pairing).
- **HTTPS**, **Certificate file**, **Key file:** see [HTTPS](#https).
- **Home Assistant token:** see [Connection](#connection).

## Connection

The add-on connects to Home Assistant through the Supervisor: there is no
host or token to enter, and the token never leaves the Supervisor. That
access is nearly an administrator's. To narrow it, create a Home Assistant
user without administrator rights, make a long-lived access token on its
profile page, and enter it as the **Home Assistant token**: the add-on then
reads states and presses buttons as that user. Whichever it uses, the
consoles can press only the buttons your site file defines, and never see
the token.
