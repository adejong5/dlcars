<!-- Copied from docs/getting-started/first-site.md by tools/sitedocs; edit that file, not this one. -->

# Your first site

A site is one YAML file: your pages, what each shows, and the buttons on
them. This walks through starting one by hand; an AI agent can also
[build it with you](https://github.com/adejong5/dlcars/blob/main/docs/getting-started/with-an-agent.md). The full format is in the
[site file reference](../site-file/README.md).

## 1. Start from the example

```sh
mkdir -p site
cp examples/site.yaml site/site.yaml
go run ./cmd/dlcars          # mock mode: fabricated data
```

Open `http://localhost:8080/ops`. `site/` is ignored by git, so your file
stays yours. To keep it somewhere else, set `SITE` to its path.

## 2. Name it and plan the pages

Set `site:` to your installation's name. Decide on a few pages (up to seven),
each answering one question: security, climate, network, maintenance.
[Designing dashboards](../design/dashboards.md) covers how to group things;
[layout strategies](../design/lcars.md#4-layout-strategies) compares
grouping by area and by function.

## 3. Put in your entities

Every item and control names a Home Assistant entity id, such as
`binary_sensor.front_door`. With Home Assistant configured in `.env`
([connecting](running.md#connecting-to-home-assistant)), list them:

```sh
go run ./cmd/dlcars entities                  # everything: id, state, name, area
go run ./cmd/dlcars entities -domain light    # just the lights
go run ./cmd/dlcars entities -area kitchen    # one area
go run ./cmd/dlcars entities temp             # ids or names containing "temp"
```

`-json` prints the same list as JSON, for an AI agent to read. In Home
Assistant itself, they're under **Settings → Devices & services →
Entities**. Use the real ids: a wrong id shows `----`.

- Sensors and anything you only read go in a section's `items`.
- Lights, switches and locks you want to press become `controls`.

For completion and checking as you type, add the
[schema line](../site-file/README.md#editor-support) to the top of the file.

## 4. Save and look

Keep the page open while you edit. Each save reloads it within a couple of
seconds. If a change has a mistake, the page keeps showing the last good
version and the server logs each problem with its line number:

```
site.yaml:22: unknown preset "openned" (did you mean "opened"?)
```

The same list is in `http://localhost:8080/healthz` under `site.errors`.
`go run ./cmd/dlcars check site/site.yaml` prints it too, and with Home
Assistant configured also warns about entity ids it doesn't have.

## 5. Connect to Home Assistant

When the layout looks right with mock data, [connect to Home
Assistant](running.md#connecting-to-home-assistant) to see your real values,
then point your consoles at the server.
