# The Home Assistant app

The app, **Duotronic Core**, runs Duotronic LCARS inside Home Assistant (Home
Assistant OS or Supervised). It connects to Home Assistant on its own, keeps
its site files in its own folder, and puts the Core in Home Assistant's
sidebar.

## What you need

- Home Assistant OS or Home Assistant Supervised, on an aarch64, amd64 or
  armv7 machine. With Home Assistant Container or Core, which have no apps,
  run [a container](running.md) instead.
- A way to edit files on Home Assistant: the **Studio Code Server**,
  **Samba share** or **Terminal & SSH** app.

## 1. Install the app

1. In Home Assistant, go to **Settings → Apps → Install app**, open the
   **⋮** menu, choose **Repositories**, and add
   `https://github.com/adejong5/dlcars`.
2. Find **Duotronic Core** in the list, install it, and start it.
3. Turn on **Show in sidebar** on its **Info** tab, if it isn't on.

The app connects to Home Assistant through the Supervisor: there is no
host or token to enter.

## 2. Open the Core

Open **Duotronic Core** in Home Assistant's sidebar. On first start the
app writes a starter site, `home.yaml`, and the Core's first tab shows it
loaded, with its pages. [The Duotronic Core](core.md) shows each tab.

## 3. Your sites

Your sites are the `.yaml` files in the app's folder,
`/addon_configs/<repository>_dlcars/sites/` on the Home Assistant host (the
Core's first tab shows the exact path). Each is named after its file:
`home.yaml` is the site `home`, its pages at `/home/<page>`. Add a file for
each further site, such as `kitchen.yaml`.

Open them with any of:

- the **Studio Code Server** app, which completes and checks settings as
  you type (the starter's first line points it at the schema);
- the **Samba share** app, in its `addon_configs` share;
- the **Terminal & SSH** app, under `/addon_configs`.

Each save updates the Core and that site's consoles within a few seconds.
A change with a mistake doesn't load: the Core lists each problem with its
line, and the consoles keep the last version that loaded.

If the app's folder has a `site.yaml` from before there were several sites,
and `sites/` has no site files, the app moves it to `sites/home.yaml`.

## 4. Turn on the console port

The Core in the sidebar sits behind Home Assistant's login, which old
console browsers can't run. Consoles open the same pages on the app's
**console port** instead, which is off until you set it:

1. Go to **Settings → Apps → Duotronic Core → Configuration**, and under
   **Network** enter a port, such as `8080`. Save.
2. Restart the app.
3. The Core's **Pages** tab now lists each page's address on that port,
   such as `http://homeassistant.local:8080/home/security`.

**Pair consoles** is on by default: the first time a console opens the
port, it shows a four-character code, which you approve on the Core's
**Consoles** tab. After that, the port's `/` takes the console to its page.

> [!NOTE]
> **Turn on HTTPS too**
>
> Over plain HTTP, anyone who can watch your network can read a console's
> cookie and use it as that console, until its token is swapped the next
> day ([Over plain HTTP](consoles.md#over-plain-http)). With a certificate in Home Assistant's
> `/ssl` folder (from the **Let's Encrypt** app, say), turn on the
> **HTTPS** option.
> [Setting up HTTPS](consoles.md#setting-up-https) has the steps.

[Connecting consoles](consoles.md) covers the rest: browsers, Kiosk
Satellite, moving consoles between pages, and what to do when one doesn't
connect.

## Options

On the app's **Configuration** tab:

| Option | Does |
|---|---|
| **Default theme** | The color theme for pages whose site file chooses none ([Themes](../site-file/pages.md#themes)), and for the Core: `classic` (the default), `lower-decks`, `lower-decks-padd` or `nemesis-blue`; an `ha-lcars-*` theme, matching the [HA-LCARS](https://github.com/th3jesta/ha-lcars) theme of that name; or an `lcards-*` accent theme. See [Themes](../design/themes.md). |
| **Pair consoles** | On (the default): each console is approved once. Off: anyone who reaches the console port sees the pages and presses their buttons. |
| **HTTPS**, **Certificate file**, **Key file** | Serve the console port over HTTPS, with this certificate chain and key from `/ssl` (default `fullchain.pem` and `privkey.pem`). |
| **Allowed host names** | Optional, with pairing off: host names the console port answers to besides IP addresses and local names ([Without pairing](consoles.md#without-pairing)). |
| **Trusted proxies** | Optional: the addresses of reverse proxies in front of the console port that serve HTTPS, separated by commas ([Behind a reverse proxy](consoles.md#behind-a-reverse-proxy)). |
| **Home Assistant token** | Optional: see below. |

### Home Assistant token

The app's own access to Home Assistant, through the Supervisor, is an
administrator's. Consoles can press only the buttons your site files
define, and never see it, but the app itself could do anything in Home
Assistant.

> [!TIP]
> **Narrow the app's access unless you aim alerts at single consoles**
>
> Add a Home Assistant user without administrator rights (**Settings →
> People → Add person**, allowed to log in), log in as it, create a
> long-lived access token on its profile page under **Security**, and enter
> it as the **Home Assistant token**. The app then reads states and presses
> buttons as that user. LCARdS's alerts aimed at single consoles stop
> reaching them; alerts raised for everyone still do.
> [Home Assistant's token](settings.md#home-assistants-token) lists what an
> administrator's token adds.

## Updating

Home Assistant offers each new version under **Settings → Updates**. Your
site files and paired consoles are kept.

### Trying a beta

The same repository has **Duotronic Core (beta)**, the next version before
its release. It installs beside the stable app, with its own site folder
(`/addon_configs/<repository>_dlcars_beta/sites/`), its own paired consoles
and its own entry in the sidebar; expect rough edges. Only one of the two
can have the console port: give the beta another, or turn the stable
app's off while you try it. Copy your site files across to see them in
the beta.

## Next

- [Your first site](first-site.md): put your entities on a page.
- [Connecting consoles](consoles.md): set up each console.
