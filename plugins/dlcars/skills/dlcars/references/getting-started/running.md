<!-- Copied from docs/getting-started/running.md by tools/sitedocs; edit that file, not this one. -->

# Running Duotronic LCARS

Duotronic LCARS is one small server. Run it from source while you build a site, or
as a container on the machine that serves your consoles. To run it inside
Home Assistant instead, see [the app](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/app.md).

## From source

Needs Go (the version in `go.mod`).

```sh
git clone https://github.com/adejong5/dlcars
cd dlcars
cp .env.example .env
go run ./cmd/dlcars        # serves on :8080
```

With no changes to `.env`, it runs in **mock mode**: no Home Assistant, just
fabricated data, which is all you need to lay out pages. To see the example
site:

```sh
SITE=examples/site.yaml go run ./cmd/dlcars    # then open http://localhost:8080/site/ops
```

## Connecting to Home Assistant

Create a long-lived access token in Home Assistant (your profile →
**Security** → **Long-lived access tokens**) and set, in `.env`:
the token of an administrator lets LCARdS's alerts aim at single consoles
([Alerts](../site-file/alerts.md#alerts-aimed-at-consoles)); any user's
token serves the pages.

```sh
# your Home Assistant host:port, and the token
HA_HOST=192.168.1.100:8123
HA_TOKEN=…
MOCK=false
# if Home Assistant is served over https:
# HA_SSL=true
```

Put comments on their own lines: Docker's `--env-file` reads anything after
the `=` as the value.

`.env` is ignored by git; keep the token there and nowhere else.

## As a container

The image `ghcr.io/adejong5/dlcars` holds only the server (a `scratch`
image of about 10 MB) and runs on amd64, arm64 and 32-bit ARM (v7 and v6, so
an old Raspberry Pi can host it). Your site files are mounted in at run
time, never built into the image.

In a folder with your `.env` (see [Connecting to Home
Assistant](#connecting-to-home-assistant)) and your site files in `site/`
(`site/home.yaml`, say), take [`compose.yaml`](https://github.com/adejong5/dlcars/blob/main/compose.yaml) from the
repository and start it:

```sh
docker compose up -d
```

Or without Compose:

```sh
docker run -d --name dlcars --restart unless-stopped -p 8080:8080 \
  --env-file .env \
  -e SITE=/site \
  -v "$PWD/site:/site:ro" \
  ghcr.io/adejong5/dlcars
```

The server runs as an unprivileged user, so the site files must be readable
by others (`chmod o+r site/*.yaml`). Edits reload live, just as they do from
source, and a file added to the folder is a new site. The `site` folder is
mounted rather than the files themselves, so editors that save by replacing
a file still reload.

To build the image from a clone instead: `docker compose up -d --build`, or
`docker build -t dlcars .`.

## Settings

| Variable | Meaning |
|---|---|
| `SITE` | The [site files](../site-file/README.md): a folder, each `.yaml` file in it a site named after the file, or one file (default the folder `site/`; in the app, `sites/` in its own folder, `/addon_configs/<repository>_dlcars/sites` on the host) |
| `HA_HOST`, `HA_TOKEN` | Home Assistant host:port and long-lived access token |
| `HA_SSL` | Connect to Home Assistant over `wss://` (default false) |
| `MOCK` | Serve fabricated data instead of connecting (default true, except in the app) |
| `MOCK_FROZEN` | With `MOCK`, keep the fabricated values still: every run shows the same dashboard, for screenshots and visual tests |
| `MOCK_SOUNDS` | With `MOCK`, a folder of LCARdS's sound files (`src/assets/sounds` in its repository), so [alert sounds](../site-file/alerts.md#sound) play without Home Assistant |
| `PORT` | HTTP port (default 8080) |
| `TLS_CERT`, `TLS_KEY` | Serve HTTPS with this certificate chain and key (PEM files), read again when they change |
| `PAIRING` | Consoles [pair](#pairing-consoles) before they see a page (default false; the app's **Pair consoles** option, default on) |
| `ADMIN_KEY` | The admin key: sign in with it to approve consoles and see the Core (at least 16 characters; `openssl rand -hex 16` makes one). Required with `PAIRING`, except in the app, where the sidebar is the admin's |
| `DEVICES` | Where paired consoles are kept (default `data/devices.json`; app `/data/devices.json`) |
| `THEME` | `classic` (the default), `lower-decks`, `lower-decks-padd`, `nemesis-blue`, or an HA-LCARS theme such as `ha-lcars-nemesis-blue` or `lcards-picard-red-accent`: see [Themes](https://github.com/adejong5/dlcars/blob/main/docs/design/themes.md) |
| `DEV` | Verbose logging |
| `DEBUG_API` | Expose the JSON debug API (`/_/api/*`); defaults to `DEV`. Leave it off on any instance others can reach. |
| `ADDON` | Reach Home Assistant through the Supervisor; detected automatically in the app |

In the app, its Configuration tab's options (the theme) apply wherever
these aren't set.

## Pairing consoles

With `PAIRING=true`, a browser that isn't paired sees only a
four-character code. Open `/_/consoles` on the server and sign in with
`ADMIN_KEY`, then enter the code, a name for the console and, with more
than one site, the site it shows, and approve it: the console opens its
site's first page within a few seconds and keeps a cookie that lets it in
from then on. The same page lists the paired consoles with the page each
shows, and moves a console to another page; revoking one makes it show a
new code. A browser you sign in on can be a paired console too. Your browser stays signed in for 30 days, or
until you sign out on that page; changing `ADMIN_KEY` signs everyone out. Paired consoles are
kept in `DEVICES`: in a container, mount a folder there
(`- ./data:/data` with `DEVICES=/data/devices.json`) so they survive
updates.

Serve HTTPS as well (`TLS_CERT`, `TLS_KEY`), or the cookies, and the admin
key as you sign in, cross the network in the clear
([ADR 0014](https://github.com/adejong5/dlcars/blob/main/decisions/0014-console-pairing-and-https.md)).

The **Core**, at `/`, is the server's own pages: each site file's
problems, each page's address, and the consoles. With `PAIRING`, it is the
admin's: sign in as above. A paired console's `/` takes it to its page
instead. [The Core](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/core.md) shows each tab.

## Commands

`dlcars` with no command runs the server. The other commands help write a
site file; they use the same settings.

| Command | Does |
|---|---|
| `dlcars check [file or folder]` | [Checks the site files](../site-file/README.md#checking), and their entities against Home Assistant |
| `dlcars entities [search]` | Lists Home Assistant's entities: id, state, name, area. `-domain`, `-area` and a search narrow it; `-json` for agents |
| `dlcars schema` | Prints the site file's [JSON Schema](../site-file/README.md#editor-support) |

From source, run them as `go run ./cmd/dlcars check`; in the container,
`docker compose run --rm dlcars check`, or
`docker run --rm --env-file .env -v "$PWD/site:/site:ro" ghcr.io/adejong5/dlcars check /site`.

## More than one site

One server serves every site file in its folder: `site/bridge.yaml` is the
site `bridge`, its pages at `/bridge/<page>`, and `site/kitchen.yaml` is
`kitchen`. Each has its own pages, panels and controls, and loads on its
own, so a mistake in one leaves the others serving. A file added to the
folder is a new site, without a restart. Name the files with lower-case
letters, digits and `-`: the name is part of every page's address.

With `PAIRING`, each console is paired for one site and opens only its
pages; the server remembers the page each console is on, and the Consoles
page can move it to another
([Connecting consoles](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/consoles.md#which-site-and-page)).

Sites share the server's settings: its theme, its Home Assistant
connection and its paired consoles. For a different theme, run a second
server with its own `SITE`, `PORT` and `DEVICES`.

## Consoles

Point each console's browser at a page, for example `http://<server>:8080/bridge/ops`,
or once it is paired, at the server alone: `/` takes it to its page.
Each page is laid out for its console's size, its
[`screen`](../site-file/pages.md#screen-size) (default 1920×1080), and scaled
to fit any other window. Without
`PAIRING`, anyone who reaches the port can open the pages and press their
buttons, so serve it only on a network you trust.
[Connecting consoles](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/consoles.md) covers HTTP or HTTPS, pairing, browsers
and Kiosk Satellite.
