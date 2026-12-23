> [!WARNING]
> This is the beta of Duotronic Core: the next version, before its release,
> for trying out. Expect rough edges. It installs beside the stable app,
> with its own site folder (`/addon_configs/<repository>_dlcars_beta/`) and
> its own paired consoles; only one of the two can have the console port.
> Report problems at <https://github.com/adejong5/dlcars/issues>.

# Duotronic LCARS

Star Trek LCARS dashboards for Home Assistant, served as plain HTML that old
wall tablets, smart displays and Raspberry Pis can show. The full guide is
at <https://lcars.duotronic.dev/getting-started/app>.

## Getting started

1. **Open Duotronic Core** in Home Assistant's sidebar (turn on **Show in
   sidebar** on the **Info** tab if it isn't there). Its first tab shows
   your site files and any problems in them; **Consoles** pairs and moves
   consoles; **Pages** lists every page's address.
2. **Edit your site.** On first start the app writes a starter,
   `sites/home.yaml` (below). Each save updates the Core and the consoles
   within a few seconds.
3. **Turn on the console port** (below) and open it on each console.

## Your sites

Each site is one YAML file in `/addon_configs/<repository>_dlcars_beta/sites/`
(the Core shows the exact path), named after its file: `home.yaml` is the
site `home`, its pages at `/home/<page>`. Add a file for each set of
consoles that shows its own pages. Open them with the **Studio Code
Server** app (which completes and checks settings as you type), the
**Samba share** app's `addon_configs` share, or the **Terminal & SSH** app.

A change with a mistake doesn't load: the Core lists each problem with its
line, and the consoles keep the last version that loaded. The format is in
the [site file reference](https://lcars.duotronic.dev/site-file/);
[Your first site](https://lcars.duotronic.dev/getting-started/first-site)
walks through one, and an AI agent can
[build one with you](https://lcars.duotronic.dev/getting-started/with-an-agent#with-the-app).

If the app's folder has a `site.yaml` and `sites/` has no site files, the
app moves it to `sites/home.yaml`.

## The console port

Old console browsers can't run Home Assistant's login, so they open the
pages on the app's **console port**, which is off until you set it:

1. On the **Configuration** tab, under **Network**, enter a port, such as
   `8080`, and save.
2. Restart the app. The Core's **Pages** tab lists each page's address,
   such as `http://homeassistant.local:8080/home/security`.

With **Pair consoles** on (the default), a console shows a four-character
code the first time it opens the port. Approve it on the Core's
**Consoles** tab, with a name and the site it shows; the console then
opens its page, and comes back to it on the port's `/`.

Turn on **HTTPS** too, with a certificate in `/ssl` (from the **Let's
Encrypt** app, say): without it, anyone on your network can read a
console's cookie and use it.
[Connecting consoles](https://lcars.duotronic.dev/getting-started/consoles)
has the steps, setting up browsers and Kiosk Satellite, and what to do when
a console doesn't connect.

## Options

- **Default theme:** the color theme for pages whose site file chooses
  none (a site file's `theme`), and for the Core: `classic` (the default),
  `lower-decks`, `lower-decks-padd` or `nemesis-blue`, an `ha-lcars-*`
  theme matching the HA-LCARS theme of that name, or an `lcards-*` accent
  theme. See <https://lcars.duotronic.dev/design/themes>.
- **Pair consoles:** on by default. Off, anyone who reaches the console
  port sees the pages and presses their buttons.
- **Live clouds:** optional. Weather sections' planets show the whole
  Earth's clouds, a map the server fetches from `clouds.duotronic.dev`
  every few hours while a site has a weather section with live clouds.
  `off` fetches none, for every site; or give a mirror's address.
- **HTTPS**, **Certificate file**, **Key file:** serve the console port
  over HTTPS, with this certificate chain and key from `/ssl`.
- **Allowed host names:** optional, with pairing off: host names the
  console port answers to besides IP addresses and local names such as
  `homeassistant.local`, separated by commas.
- **Trusted proxies:** optional: the addresses of reverse proxies in front
  of the console port that serve HTTPS, separated by commas. From them, the
  server takes the browser's address and HTTPS from `X-Forwarded-For` and
  `X-Forwarded-Proto`.
- **Home Assistant token:** see below.

## Connection

The app connects to Home Assistant through the Supervisor: there is no
host or token to enter. That access is an administrator's: consoles can
press only the buttons your site files define, but the app itself could do
anything in Home Assistant.

Unless you aim LCARdS's alerts at single consoles, narrow it: create a Home
Assistant user without administrator rights, make a long-lived access token
on its profile page, and enter it as the **Home Assistant token**. The app
then reads states and presses buttons as that user, and alerts aimed at
single consoles stop reaching them; alerts for everyone still do.
