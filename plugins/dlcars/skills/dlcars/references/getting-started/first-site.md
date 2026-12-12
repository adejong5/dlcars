<!-- Copied from docs/getting-started/first-site.md by tools/sitedocs; edit that file, not this one. -->

# Your first site

A site is one YAML file: your pages, what each shows, and the buttons on
them. One server can serve several, each a file of its own. This walks
through writing one by hand, however you run Duotronic LCARS; an AI agent
can also [build it with you](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/with-an-agent.md). The full format is in the
[site file reference](../site-file/README.md).

## 1. Find your site file

| Running it | Your site file | Its first page |
|---|---|---|
| [The app](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/app.md) | `sites/home.yaml` in the app's folder, a starter written on first start. Open it with the Studio Code Server, Samba share or SSH app. | The Core's **Pages** tab lists it |
| [A container](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/running.md) | `site/home.yaml`, copied from the example as you set it up | `http://<machine>:8080/home/ops` |
| [From source](source.md) | `site/home.yaml` in the clone: `cp examples/site.yaml site/home.yaml` | `http://localhost:8080/home/ops` |

The site is named after its file, `home`, and each page after its `slug`,
so a page's address is `/home/<slug>`. Open the page beside your editor:
it reloads within a few seconds of each save.

The example has every kind of section to copy from; the app's starter has
one small page to replace. [`examples/site.yaml`](../examples/site.yaml)
is the example, for the app too.

## 2. Name it and plan the pages

Set `site:` to the name the pages show, such as your installation's; the
file's name stays the site's address. Decide on a few pages ([as many as
fit](../site-file/pages.md#how-many-pages) the sidebar), each answering one
question: security, climate, network, maintenance.
[Designing dashboards](../design/dashboards.md) covers how to group things;
[layout strategies](../design/lcars.md#4-layout-strategies) compares
grouping by area and by function.

## 3. Put in your entities

Every item and control names a Home Assistant entity id, such as
`binary_sensor.front_door`. Home Assistant lists them under **Settings →
Devices & services → Entities**. Running it from source or in a container,
the `entities` command lists them too:

```sh
dlcars entities                  # everything: id, state, name, area
dlcars entities -domain light    # just the lights
dlcars entities -area kitchen    # one area
dlcars entities temp             # ids or names containing "temp"
```

(From source, `dlcars` is `go run ./cmd/dlcars`; in a container,
`docker compose run --rm dlcars`.) Use the real ids: a wrong id shows
`----`, and the Core lists every entity Home Assistant doesn't have.

- Sensors and anything you only read go in a section's `items`.
- Lights, switches and locks you want to press become `controls`.

For completion and checking as you type, keep the
[schema line](../site-file/README.md#editor-support) at the top of the
file (the app's starter has it).

## 4. Save and look

Each save reloads the page. If a change has a mistake, the page keeps
showing the last version that loaded, and the Core's first tab lists each
problem with its line:

```
home.yaml:22: unknown preset "openned" (did you mean "opened"?)
```

`dlcars check` prints the same list, and with Home Assistant connected also
warns about entity ids it doesn't have. `/healthz` has it as JSON, under
the site's `errors` in `sites`.

> [!NOTE]
> **Lay it out with mock data**
>
> From source or in a container, `MOCK=true` in `.env` shows fabricated
> values instead of Home Assistant's: enough to lay out pages before
> anything is connected. Set `MOCK=false` to see your real values.

## 5. Add more sites

For consoles that show other pages, a kitchen tablet beside a hallway
display, say, add a file for each beside `home.yaml`: `kitchen.yaml` is the
site `kitchen`, its pages at `/kitchen/<page>`. Name the files with
lower-case letters, digits and `-`: the name is part of every page's
address. Each site loads on its own, so a mistake in one leaves the others
serving, and a new file needs no restart.

With pairing, each console is paired for one site and opens only its pages
([Which site and page](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/consoles.md#which-site-and-page)). Sites share the
server's [settings](settings.md#several-sites-one-server); each can choose
its own [theme](../site-file/pages.md#themes).

## Next

[Connecting consoles](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/consoles.md): put the pages on your screens.
