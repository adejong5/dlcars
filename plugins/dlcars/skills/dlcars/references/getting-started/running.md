<!-- Copied from docs/getting-started/running.md by tools/sitedocs; edit that file, not this one. -->

# Running Duotronic LCARS

Duotronic LCARS is one small server. Run it from source while you build a site, or
as a container on the machine that serves your consoles. To run it inside
Home Assistant instead, see [the add-on](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/addon.md).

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
SITE=examples/site.yaml go run ./cmd/dlcars    # then open http://localhost:8080/ops
```

## Connecting to Home Assistant

Create a long-lived access token in Home Assistant (your profile →
**Security** → **Long-lived access tokens**) and set, in `.env`:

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
an old Raspberry Pi can host it). Your site file is mounted in at run time,
never built into the image.

In a folder with your `.env` (see [Connecting to Home
Assistant](#connecting-to-home-assistant)) and your site file at
`site/site.yaml`, take [`compose.yaml`](https://github.com/adejong5/dlcars/blob/main/compose.yaml) from the
repository and start it:

```sh
docker compose up -d
```

Or without Compose:

```sh
docker run -d --name dlcars --restart unless-stopped -p 8080:8080 \
  --env-file .env \
  -e SITE=/site/site.yaml \
  -v "$PWD/site:/site:ro" \
  ghcr.io/adejong5/dlcars
```

The server runs as an unprivileged user, so the site file must be readable by
others (`chmod o+r site/site.yaml`). Edits to it reload live, just as they do
from source. The `site` folder is mounted rather than the file itself, so
editors that save by replacing the file still reload.

To build the image from a clone instead: `docker compose up -d --build`, or
`docker build -t dlcars .`.

## Settings

| Variable | Meaning |
|---|---|
| `SITE` | The [site file](../site-file/README.md) (default `site/site.yaml`; in the add-on, `site.yaml` in its own folder, `/addon_configs/<repository>_dlcars` on the host) |
| `HA_HOST`, `HA_TOKEN` | Home Assistant host:port and long-lived access token |
| `HA_SSL` | Connect to Home Assistant over `wss://` (default false) |
| `MOCK` | Serve fabricated data instead of connecting (default true, except in the add-on) |
| `MOCK_FROZEN` | With `MOCK`, keep the fabricated values still: every run shows the same dashboard, for screenshots and visual tests |
| `PORT` | HTTP port (default 8080) |
| `TLS_CERT`, `TLS_KEY` | Serve HTTPS with this certificate chain and key (PEM files), read again when they change |
| `PAIRING` | Consoles [pair](#pairing-consoles) before they see a page (default false; the add-on's **Pair consoles** option, default on) |
| `ADMIN_KEY` | The admin key: sign in with it to approve consoles and see the Core (at least 16 characters; `openssl rand -hex 16` makes one). Required with `PAIRING`, except in the add-on, where the sidebar is the admin's |
| `DEVICES` | Where paired consoles are kept (default `data/devices.json`; add-on `/data/devices.json`) |
| `THEME` | `classic` (the default), `lower-decks`, `lower-decks-padd`, `nemesis-blue`, or an HA-LCARS theme such as `ha-lcars-nemesis-blue` or `lcards-picard-red-accent`: see [Themes](https://github.com/adejong5/dlcars/blob/main/docs/design/themes.md) |
| `DEV` | Verbose logging |
| `DEBUG_API` | Expose the JSON debug API (`/_/api/*`); defaults to `DEV`. Leave it off on any instance others can reach. |
| `ADDON` | Reach Home Assistant through the Supervisor; detected automatically in the add-on |

In the add-on, its Configuration tab's options (the theme) apply wherever
these aren't set.

## Pairing consoles

With `PAIRING=true`, a browser that isn't paired sees only a
four-character code. Open `/_/consoles` on the server and sign in with
`ADMIN_KEY`, then enter the code and a name for the console, and approve it:
the console opens its page within a few seconds and keeps a cookie that
lets it in from then on. The same page lists the paired consoles; revoking
one makes it show a new code. Your browser stays signed in for 30 days, or
until you sign out on that page; changing `ADMIN_KEY` signs everyone out. Paired consoles are
kept in `DEVICES`: in a container, mount a folder there
(`- ./data:/data` with `DEVICES=/data/devices.json`) so they survive
updates.

Serve HTTPS as well (`TLS_CERT`, `TLS_KEY`), or the cookies, and the admin
key as you sign in, cross the network in the clear
([ADR 0014](https://github.com/adejong5/dlcars/blob/main/decisions/0014-console-pairing-and-https.md)).

The **Core**, at `/`, is the server's own pages: the site file's
problems, each page's address, and the consoles. With `PAIRING`, it is the
admin's: sign in as above, and a paired console sees its own status at `/`
instead. [The Core](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/core.md) shows each tab.

## Commands

`dlcars` with no command runs the server. The other commands help write a
site file; they use the same settings.

| Command | Does |
|---|---|
| `dlcars check [file]` | [Checks a site file](../site-file/README.md#checking), and its entities against Home Assistant |
| `dlcars entities [search]` | Lists Home Assistant's entities: id, state, name, area. `-domain`, `-area` and a search narrow it; `-json` for agents |
| `dlcars schema` | Prints the site file's [JSON Schema](../site-file/README.md#editor-support) |

From source, run them as `go run ./cmd/dlcars check`; in the container,
`docker compose run --rm dlcars check`, or
`docker run --rm --env-file .env -v "$PWD/site:/site:ro" ghcr.io/adejong5/dlcars check /site/site.yaml`.

## Consoles

Point each console's browser at a page, for example `http://<server>:8080/ops`.
Each page is laid out for its console's size, its
[`screen`](../site-file/pages.md#screen-size) (default 1920×1080), and scaled
to fit any other window. Without
`PAIRING`, anyone who reaches the port can open the pages and press their
buttons, so serve it only on a network you trust.
[Connecting consoles](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/consoles.md) covers HTTP or HTTPS, pairing, browsers
and Kiosk Satellite.
