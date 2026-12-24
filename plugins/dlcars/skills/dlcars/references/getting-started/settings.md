<!-- Copied from docs/getting-started/settings.md by tools/sitedocs; edit that file, not this one. -->

# Settings

Running it [in a container](https://lcars.duotronic.dev/getting-started/running) or [from source](source.md),
Duotronic LCARS reads its settings from the environment and from `.env` in
the folder it runs in; the environment wins. The [app](https://lcars.duotronic.dev/getting-started/app) sets most of
them itself, and takes the rest from its **Configuration** tab.

| Setting | Meaning | In the app |
|---|---|---|
| `HA_HOST`, `HA_TOKEN` | Home Assistant's host:port, and a long-lived access token: a user's without administrator rights ([Home Assistant's token](#home-assistants-token)). | Through the Supervisor; **Home Assistant token** to use a user's token instead |
| `HA_SSL` | Connect to Home Assistant over `wss://` (default false) | — |
| `MOCK` | Serve fabricated data instead of connecting (default true) | Off |
| `MOCK_FROZEN` | With `MOCK`, keep the fabricated values still: every run shows the same dashboard, for screenshots and visual tests | — |
| `MOCK_SOUNDS` | With `MOCK`, a folder of LCARdS's sound files (`src/assets/sounds` in its repository), so [alert sounds](../site-file/alerts.md#sound) play without Home Assistant | — |
| `SITE` | The [site files](../site-file/README.md): a folder, each `.yaml` file in it a site named after the file, or one file (default the folder `site/`) | `sites/` in the app's folder |
| `PORT` | The port consoles open (default 8080) | The **console port**, under **Network** |
| `TLS_CERT`, `TLS_KEY` | Serve HTTPS with this certificate chain and key (PEM files), read again when they change | **HTTPS**, **Certificate file**, **Key file** |
| `TRUSTED_PROXIES` | The addresses of reverse proxies in front of the console port, or ranges such as `172.18.0.0/16`, separated by commas. From them, and only them, `X-Forwarded-For` is taken as the browser's address and `X-Forwarded-Proto: https` as HTTPS ([Behind a reverse proxy](https://lcars.duotronic.dev/getting-started/consoles#behind-a-reverse-proxy)). | **Trusted proxies** |
| `PAIRING` | Consoles [pair](https://lcars.duotronic.dev/getting-started/consoles#pairing) before they see a page (default true). `false` lets anyone who reaches the port open the pages and press their buttons. | **Pair consoles** (default on) |
| `ALLOWED_HOSTS` | With pairing off, the host names the console port answers to besides IP addresses, `localhost`, names without a dot and local names (`.local`, `.lan`, `.home.arpa`, `.internal`): names separated by commas, or `*` for any. Other names get 403, so a web page elsewhere can't reach the port through a name of its own ([Without pairing](https://lcars.duotronic.dev/getting-started/consoles#without-pairing)). | **Allowed host names** |
| `ADMIN_KEY` | The admin key: sign in with it to approve consoles and see the Core (at least 16 characters, and random: it needn't be remembered, so make one with `openssl rand -hex 16`; the server warns about one that looks easy to guess). Without it, the server makes one on its first start and keeps it in `admin-key` in `DATA`; the log names the file, never the key. | Home Assistant's login |
| `ADMIN_PORT` | With pairing, the admin port: the Core, signing in and approving consoles, always over HTTPS, with `TLS_CERT`'s certificate or else one the server makes and keeps in `DATA` (default 8443; [Signing in](https://lcars.duotronic.dev/getting-started/core#signing-in)) | The sidebar |
| `DATA` | The server's own folder (default `data/`): the paired consoles (`devices.json`), and the admin key and certificate it made | The app's data |
| `THEME` | The default theme, for pages whose site file chooses none ([Themes](../site-file/pages.md#themes)) and for the Core: `classic` (the default), `lower-decks`, `lower-decks-padd`, `nemesis-blue`, or an HA-LCARS theme such as `ha-lcars-nemesis-blue` or `lcards-picard-red-accent`: see [Themes](https://lcars.duotronic.dev/design/themes) | **Default theme** |
| `CLOUDS_URL` | Where weather sections' [live clouds](../site-file/weather.md#clouds) come from (default `https://clouds.duotronic.dev/images`, Cloudy Marble's maps), such as a mirror of it; `off` fetches none, and every weather section draws clouds that look like the local weather. | **Live clouds** |
| `DEV` | Verbose logging (default false) | — |
| `DEBUG_API` | Expose the JSON debug API (`/_/api/*`), which reads every state and calls any service (with pairing, only for the signed-in admin); off unless set; `DEV` doesn't turn it on. Leave it off on any server others can reach. | — |
| `ADDON` | Reach Home Assistant through the Supervisor; detected in the app | On |

Put comments in `.env` on their own lines: Docker's `--env-file` reads
anything after the `=` as the value. [`.env.example`](https://github.com/adejong5/dlcars/blob/main/.env.example)
has each setting with a comment.

## Home Assistant's token

**Give Duotronic LCARS a Home Assistant user of its own, without
administrator rights.** Its token serves every page, control, slider and
chart. An administrator's token adds four things, all for LCARdS's alerts
aimed at one console or one user
([Alerts aimed at consoles](../site-file/alerts.md#alerts-aimed-at-consoles)):

1. **LCARdS's events** (`lcards_event`), which carry the aimed alerts. Home
   Assistant sends events other than state changes only to administrators.
2. **Home Assistant's list of users**, to show on the Consoles tab and to
   aim an alert at a user.
3. **A user's own LCARdS settings**, such as their alert sounds.
4. **Forgetting a console's LCARdS record** when it is revoked.

> [!CAUTION]
> **An administrator's token can do anything in Home Assistant**
>
> It can change Home Assistant's settings, add users and integrations, and
> on Home Assistant OS install apps that reach the host itself. A bug in
> Duotronic LCARS, or someone who takes over the machine it runs on, would
> have the same power. A user's token still controls every entity, but not
> Home Assistant itself. Use an administrator's only if you aim alerts at
> single consoles.

The Core's **Systems** table says which kind of token the server has.

In the app, Duotronic LCARS reaches Home Assistant through the Supervisor,
whose access is an administrator's. To narrow it, enter a user's token as
the **Home Assistant token** option.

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
| The app | The Core lists each site file's problems, and entities Home Assistant doesn't have. To run the commands, use a clone [beside the app](https://lcars.duotronic.dev/getting-started/with-an-agent#with-the-app). |

## Several sites, one server

Every site in the folder shares the server's settings: its Home Assistant
connection, its paired consoles and its default theme. Each site file can
choose its own theme, and each page its own
([Themes](../site-file/pages.md#themes)).
