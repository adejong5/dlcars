# Contributing to Duotronic LCARS

Thanks for wanting to help. Duotronic LCARS is a hobby project, and most
people who use it aren't developers. You don't need to write code to
contribute, and if you do send code, an AI assistant is welcome to help you.

## Ways to help

- **Report a bug:** [open an issue](https://github.com/adejong5/dlcars/issues/new).
  A security problem is reported privately instead: see [SECURITY.md](SECURITY.md).
  Say what you did, what you expected and what happened, and include your
  Duotronic LCARS version, how you run it (the Home Assistant app or a
  container), the console's browser, and the part of your site file
  involved. Replace your own entity ids, names and addresses with made-up
  ones first.
- **Suggest a feature:** open an issue and describe what you want your
  consoles to do. You don't need to know how it would be built.
- **Fix something yourself:** send a pull request, as described below.

## Start with an issue

Every pull request should point to an issue that describes the bug or the
feature. The issue is where we agree on the problem before anyone looks at
code.

- Open the issue first, or find an existing one.
- In your pull request, write `Fixes #123` (the issue's number).

## Using AI

AI assistants are welcome, and you don't have to say whether you used one.
What we ask is that you can explain, in your own words, what the problem is
as you saw it, and how your change fixes it. If we ask questions on the pull
request, answer them yourself, even briefly.

If you use an AI coding assistant, point it at [`AGENTS.md`](AGENTS.md).

## Branches and releases

All work happens on `main`: branch from it, and target it with your pull
request. Releases are tags on `main` (`vX.Y.Z`); there are no release
branches. [Releasing](docs/development/releasing.md) describes how a tag
becomes the container images and the Home Assistant app.

## What a pull request needs

1. **A linked issue** (see above).
2. **One change.** A fix and an unrelated tidy-up are two pull requests.
3. **A test** that fails without your change and passes with it.
4. **A screenshot** if the change is something you can see on a page.
5. **No personal data.** Examples, docs and tests use made-up entities
   (`sensor.demo_temperature`, `light.bridge`) and documentation addresses
   (`192.168.1.100`). Never include a real site file, entity id, area, host
   name, IP address or token.
6. **Credit for anything you didn't write.** Code, text, images or fonts from
   another project need a license that allows it, and an entry in
   [`LICENSE.md`](LICENSE.md). Ask in the issue first when you're unsure.
7. **The checks passing** (below).

## Setting up

You need [Go](https://go.dev/) (the version in `go.mod`) and Git. Node.js is
needed only for the documentation site and the browser layout check.

```sh
git clone https://github.com/<your-account>/dlcars.git
cd dlcars
SITE=examples/site.yaml MOCK=true go run ./cmd/dlcars   # http://localhost:8080/site/ops
```

`MOCK=true` makes up entity states, so you don't need Home Assistant.
[Architecture](docs/development/architecture.md) explains the packages and
how a request flows, and the [decision records](decisions/README.md) explain
why things are the way they are.

## Checks

Run these before you open a pull request:

```sh
gofmt -l .               # must print nothing
go vet ./...
go test ./...
go run ./tools/cssgen    # fails on CSS too new for old browsers
```

- **Site file settings** are described once, in `internal/site/reference.go`.
  After changing a setting, or a doc the agent skill copies, run
  `go run ./tools/sitedocs`.
- **Stylesheets and page markup:** follow
  [Stylesheets](docs/development/css.md) and run `tools/oldcheck`, which
  compares every page's layout in Chrome 103 with a current Chromium.
- **Documentation:** `cd docs && npm ci && npm run build` checks the links. A
  new page needs an entry in `docs/.vitepress/config.mts`.

## Be kind

Everyone here is a volunteer, and many are new to GitHub. Be patient and
friendly in issues and pull requests.
