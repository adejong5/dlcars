<!-- Copied from docs/getting-started/source.md by tools/sitedocs; edit that file, not this one. -->

# Running it from source

Run Duotronic LCARS from a clone of the repository to build sites on your
own computer: with mock data before you connect anything, with an
[AI agent](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/with-an-agent.md), or to work on Duotronic LCARS itself. To
serve consoles day to day, the [app](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/app.md) or a [container](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/running.md)
is less to look after.

## What you need

- [Go](https://go.dev/dl/), the version in `go.mod` or newer.
- Git.

## 1. Clone it

```sh
git clone https://github.com/adejong5/dlcars
cd dlcars
cp .env.example .env
```

`.env` holds your settings, and `site/` your site files. Git ignores
both, so they stay yours.

## 2. Try it with mock data

```sh
SITE=examples/site.yaml go run ./cmd/dlcars
```

Open the admin port, `https://localhost:8443/`: the server pairs
consoles, so the Core is there, over HTTPS with a certificate the server
made, which the browser warns about once ([Signing in](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/core.md#signing-in)).
Sign in with the admin key it made on its first start: `cat
data/admin-key` shows it (the log says where it is, never the key). Signed
in, open
`https://localhost:8443/site/ops`: the example site, every kind of section,
with fabricated values. `.env` starts with `MOCK=true`, so nothing
connects to Home Assistant. Mock data is all you need to lay out pages;
`MOCK_FROZEN=true` keeps its values still, for screenshots.

## 3. Add your site

```sh
mkdir -p site
cp examples/site.yaml site/home.yaml
go run ./cmd/dlcars
```

With no `SITE` set, the server serves every `.yaml` file in `site/`, each a
site named after its file: `home.yaml` is at
`https://localhost:8443/home/ops` on the admin port, or
`http://localhost:8080/home/ops` for a paired console. The Core, at
`https://localhost:8443/`, shows each site loaded and any problem with its line
([The Duotronic Core](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/core.md)). Pages reload within a few seconds of each
save.

## 4. Connect to Home Assistant

In Home Assistant, add a user for Duotronic LCARS without administrator
rights (**Settings → People → Add person**, allowed to log in). Log in as
it, open its profile, then **Security**, and under **Long-lived access
tokens** create one. In `.env`, set:

```sh
HA_HOST=192.168.1.100:8123
HA_TOKEN=…
MOCK=false
```

If Home Assistant is served over HTTPS, add `HA_SSL=true`. Restart the
server, and the pages show your real values.

> [!CAUTION]
> **Use a user's token, not an administrator's**
>
> An administrator's token can do anything in Home Assistant, and so could
> anyone who takes over this server. Duotronic LCARS needs one only for
> LCARdS's alerts aimed at single consoles:
> [Home Assistant's token](settings.md#home-assistants-token) lists what it
> adds.

## Commands

With Home Assistant connected, the other commands help write site files:

```sh
go run ./cmd/dlcars entities -domain light   # Home Assistant's lights
go run ./cmd/dlcars check                    # check the site files, and their entities
```

[Settings](settings.md#commands) lists them all.

## Serving consoles from a clone

Consoles can open the server's pages on your network,
`http://<computer>:8080/home/ops`. Each pairs first: it shows a code,
which you approve on the Core's **Consoles** tab, on the admin port
(`https://<computer>:8443/`).
[Connecting consoles](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/consoles.md) has the rest. To choose the admin key
yourself, set `ADMIN_KEY` in `.env` (`openssl rand -hex 16` makes one).

`go build -o dlcars ./cmd/dlcars` builds the server as one file, to run as a
service on another machine; it reads `.env` from the folder it runs in.

## Next

- [Your first site](first-site.md): put your entities on a page.
- [Building a site with an AI agent](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/with-an-agent.md).
- [Settings](settings.md): every setting.
