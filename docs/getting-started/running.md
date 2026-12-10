# Running it in a container

The image `ghcr.io/adejong5/dlcars` holds only the server, about 10 MB, and
runs on amd64, arm64 and 32-bit ARM (v7 and v6, so an old Raspberry Pi can
host it). Use it with Home Assistant Container or Core, which have no apps,
or to serve the consoles from another machine. Your site files and paired
consoles live in folders beside it, never in the image.

## What you need

- A machine on the consoles' network with Docker and Docker Compose.
- Home Assistant reachable from that machine, and a Home Assistant user
  without administrator rights to make a token for.

## 1. Make its folder

```sh
mkdir dlcars && cd dlcars
curl -fsSLO https://raw.githubusercontent.com/adejong5/dlcars/main/compose.yaml
curl -fsSL https://raw.githubusercontent.com/adejong5/dlcars/main/.env.example -o .env
mkdir -p site data
sudo chown 65534:65534 data
```

| In the folder | Holds |
|---|---|
| `compose.yaml` | How the container runs: its port, and the folders below mounted in |
| `.env` | Your settings, the token among them |
| `site/` | Your site files, read only by the server |
| `data/` | The paired consoles and the admin key, kept across updates. The server runs as the unprivileged user 65534, which must own it. |

## 2. Connect to Home Assistant

In Home Assistant, add a user for Duotronic LCARS without administrator
rights (**Settings → People → Add person**, allowed to log in). Log in as
it, open its profile, then **Security**, and under **Long-lived access
tokens** create one. In `.env`, set:

```sh
HA_HOST=192.168.1.100:8123
HA_TOKEN=…
MOCK=false
```

`HA_HOST` is Home Assistant's address and port as this machine reaches it.
If Home Assistant is served over HTTPS, add `HA_SSL=true`. Keep the token
in `.env` and nowhere else.

> [!CAUTION]
> **Use a user's token, not an administrator's**
>
> An administrator's token can do anything in Home Assistant, and so could
> anyone who takes over this server. Duotronic LCARS needs one only for
> LCARdS's alerts aimed at single consoles:
> [Home Assistant's token](settings.md#home-assistants-token) lists what it
> adds.

## 3. Add a site

Start from the example, which shows every kind of section:

```sh
curl -fsSL https://raw.githubusercontent.com/adejong5/dlcars/main/examples/site.yaml -o site/home.yaml
chmod o+r site/*.yaml
```

The file is the site `home`, its pages at `/home/<page>`. Each file you add
to `site/` is another site. The server reads the files as user 65534, so
keep them readable by others.

## 4. Start it

```sh
docker compose up -d
docker compose logs
```

The log shows each site loaded (`site loaded site=home`), the server
listening on 8080, and, on the first start, that it made an admin key:

```
level=WARN msg="pairing consoles: made an admin key; …" file=/data/admin-key
```

The log never shows the key itself. It's in `data/admin-key`:

```sh
sudo cat data/admin-key
```

Open `http://<machine>:8080/`. The admin key is typed in only over HTTPS,
so over plain HTTP the sign-in page says it isn't allowed, and how to
allow it ([Signing in](core.md#signing-in)). Either:

- **Serve HTTPS** (below, or a reverse proxy named in `TRUSTED_PROXIES`),
  and open `https://<name>:8080/`; or
- **On a network only you use**, add `ALLOW_PLAIN_ADMIN=true` to `.env`
  and `docker compose up -d` again. Anyone who can watch your network can
  then read the key as you sign in.

Signed in, the Core shows your site, its pages and their addresses
([The Duotronic Core](core.md)). To choose your own key, set `ADMIN_KEY`
in `.env` to a random one of at least 16 characters
(`openssl rand -hex 16` makes one).

Consoles pair before they see a page: each shows a code the first time,
which you approve on the Core's **Consoles** tab. `PAIRING=false` turns
that off, and lets anyone who reaches the port open the pages and press
their buttons.

Edit the files in `site/` and the Core and the consoles update within a few
seconds. A change with a mistake doesn't load: the Core lists each problem
with its line, and the consoles keep the last version that loaded.

> [!NOTE]
> **Serve HTTPS before you pair consoles**
>
> Over plain HTTP, each console's cookie, and with `ALLOW_PLAIN_ADMIN` the
> admin key as you sign in, cross your network readable by anyone watching
> it. Put a certificate chain and key in `certs/` (readable by user 65534),
> and uncomment `TLS_CERT`, `TLS_KEY` and the `certs` volume in
> `compose.yaml`. [Setting up HTTPS](consoles.md#setting-up-https) covers
> getting a certificate; [Behind a reverse
> proxy](consoles.md#behind-a-reverse-proxy) covers using one you already
> run.

## Commands

The image's other commands help write the site files. Run them with the same
settings:

```sh
docker compose run --rm dlcars check            # check every site file, and its entities
docker compose run --rm dlcars entities light   # list Home Assistant's entities
```

[Settings](settings.md#commands) lists them all.

## Updating

```sh
docker compose pull
docker compose up -d
```

Your site files, settings and paired consoles stay in the folder. Each
release's notes say what changed, and what to change in your site files
if anything.

## Without Compose

The same, with `docker run`:

```sh
docker run -d --name dlcars --restart unless-stopped -p 8080:8080 \
  --env-file .env \
  -e SITE=/site -e DEVICES=/data/devices.json \
  -v "$PWD/site:/site:ro" -v "$PWD/data:/data" \
  ghcr.io/adejong5/dlcars
```

To build the image from a clone of the repository instead:
`docker compose up -d --build`.

## Next

- [Your first site](first-site.md): put your entities on a page.
- [Connecting consoles](consoles.md): set up each console.
- [Settings](settings.md): every setting, such as the theme.
