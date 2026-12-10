<!-- Copied from docs/getting-started/settings.md by tools/sitedocs; edit that file, not this one. -->

# Settings

Running it [in a container](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/running.md) or [from source](source.md),
Duotronic LCARS reads its settings from the environment and from `.env` in
the folder it runs in; the environment wins. The [app](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/app.md) sets most of
them itself, and takes the rest from its **Configuration** tab.

| Setting | Meaning | In the app |
|---|---|---|
| `HA_HOST`, `HA_TOKEN` | Home Assistant's host:port, and a long-lived access token. An administrator's token also lets LCARdS's alerts [aim at single consoles](../site-file/alerts.md#alerts-aimed-at-consoles). | Through the Supervisor; **Home Assistant token** to use a user's token instead |
| `HA_SSL` | Connect to Home Assistant over `wss://` (default false) | — |
| `MOCK` | Serve fabricated data instead of connecting (default true) | Off |
| `MOCK_FROZEN` | With `MOCK`, keep the fabricated values still: every run shows the same dashboard, for screenshots and visual tests | — |
| `MOCK_SOUNDS` | With `MOCK`, a folder of LCARdS's sound files (`src/assets/sounds` in its repository), so [alert sounds](../site-file/alerts.md#sound) play without Home Assistant | — |
| `SITE` | The [site files](../site-file/README.md): a folder, each `.yaml` file in it a site named after the file, or one file (default the folder `site/`) | `sites/` in the app's folder |
| `PORT` | The port consoles open (default 8080) | The **console port**, under **Network** |
| `TLS_CERT`, `TLS_KEY` | Serve HTTPS with this certificate chain and key (PEM files), read again when they change | **HTTPS**, **Certificate file**, **Key file** |
| `PAIRING` | Consoles [pair](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/consoles.md#pairing) before they see a page (default true). `false` lets anyone who reaches the port open the pages and press their buttons. | **Pair consoles** (default on) |
| `ADMIN_KEY` | The admin key: sign in with it to approve consoles and see the Core (at least 16 characters; `openssl rand -hex 16` makes one). Without it, the server makes one on its first start, logs it once, and keeps it in `admin-key` beside `DEVICES`. | Home Assistant's login |
| `DEVICES` | Where paired consoles are kept (default `data/devices.json`), with the admin key the server made | In the app's data |
| `THEME` | `classic` (the default), `lower-decks`, `lower-decks-padd`, `nemesis-blue`, or an HA-LCARS theme such as `ha-lcars-nemesis-blue` or `lcards-picard-red-accent`: see [Themes](https://github.com/adejong5/dlcars/blob/main/docs/design/themes.md) | **Theme** |
| `DEV` | Verbose logging (default false) | — |
| `DEBUG_API` | Expose the JSON debug API (`/_/api/*`), which reads every state and calls any service (with pairing, only for the signed-in admin); defaults to `DEV`, so off. Leave it off on any server others can reach. | — |
| `ADDON` | Reach Home Assistant through the Supervisor; detected in the app | On |

Put comments in `.env` on their own lines: Docker's `--env-file` reads
anything after the `=` as the value. [`.env.example`](https://github.com/adejong5/dlcars/blob/main/.env.example)
has each setting with a comment.

## Commands

`dlcars` with no command runs the server. The others help write site files,
with the same settings:

| Command | Does |
|---|---|
| `dlcars check [file or folder]` | [Checks the site files](../site-file/README.md#checking), and their entities against Home Assistant |
| `dlcars entities [search]` | Lists Home Assistant's entities: id, state, name, area. `-domain`, `-area` and a search narrow it; `-json` for agents |
| `dlcars schema` | Prints the site file's [JSON Schema](../site-file/README.md#editor-support) |

| Running it | Run a command as |
|---|---|
| From source | `go run ./cmd/dlcars check` |
| In a container | `docker compose run --rm dlcars check` |
| The app | The Core lists each site file's problems, and entities Home Assistant doesn't have. To run the commands, use a clone [beside the app](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/with-an-agent.md#with-the-app). |

## Several sites, one server

Every site in the folder shares the server's settings: its theme, its Home
Assistant connection and its paired consoles. For a site with another
theme, run a second server with its own `SITE`, `PORT` and `DEVICES`.
