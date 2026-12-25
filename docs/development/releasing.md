# Releasing

A release publishes two sets of images to the GitHub container registry,
both built from the one `Dockerfile`:

| Image | Target | Platforms | Used by |
|---|---|---|---|
| `ghcr.io/adejong5/dlcars` | default (unprivileged) | amd64, arm64, arm/v7, arm/v6, as one multi-arch tag | `compose.yaml`, `docker run` |
| `ghcr.io/adejong5/{arch}-dlcars` | `addon` (root) | aarch64, amd64, armv7, one image each | the Home Assistant app |

The Dockerfile's build stage runs on the build machine and cross-compiles
with Go (`GOARCH`, and `GOARM` from the platform's variant), so no emulation
is needed.

1. Bump `version` in `addon/config.yaml`, and the beta app's (see
   [A beta](#a-beta)).
2. In `CHANGELOG.md`, rename `## Unreleased` to `## X.Y.Z` and put the date
   under it as `_YYYY-MM-DD_`, then run `go run ./tools/changelog`
   ([The changelog](#the-changelog)).
3. Tag the repository `vX.Y.Z` and push the tag. The release workflow
   (`.github/workflows/release.yml`) checks that the tag matches the app's
   `version` and that the app's changelog has the version's heading, then
   pushes the standalone image as `X.Y.Z`, `X.Y` and `latest`, and each app
   image as `X.Y.Z` and `latest`.

The Supervisor installs the app image tagged with `addon/config.yaml`'s
`version`, so the two must match; the workflow stops before publishing if
they don't.

## A beta

A beta is installed as its own app, **Duotronic Core (beta)**, from the
`addon-beta` folder: beside the stable app, with its own config folder and
paired consoles, so no one on the stable app is offered it. It uses the
same images.

1. Set `version` in `addon-beta/config.yaml` to the beta's, `X.Y.Z-beta.N`,
   and run `go run ./tools/changelog`: the beta app's changelog shows
   `## Unreleased` under the beta's version.
   The rest of the folder follows `addon/`: a test (`TestBetaApp` in
   `internal/config`) fails when its options, ports, translations or
   documentation drift.
2. Push main, and once CI passes, tag `vX.Y.Z-beta.N` and push the tag. The
   workflow checks the tag against `addon-beta/config.yaml`, and pushes
   each image as `X.Y.Z-beta.N` only: never `latest` or `X.Y`, so
   `compose.yaml` keeps pulling the last release.
3. Make the GitHub release a pre-release (`gh release create --prerelease`).

The stable app's `version` changes only at the release itself. At the
release, set the beta app's `version` to the release's too, so whoever
tries the beta gets the release; the next beta moves it on.

New packages on the registry start private: after the first release, make
`dlcars` and each `{arch}-dlcars` package public (the package's settings
on GitHub), or pulls fail.

## What the repository protects

- **Releases are immutable**: once published, a release's tag and assets
  can't change. Write it as a draft (`gh release create --draft`), upload
  its screenshots, then publish it.
- **Version tags (`v*`) can't be deleted or moved.** A tag pushed by
  mistake stays: fix it with the next version.
- **Main can't be force-pushed or deleted.**
- **Every action is pinned to a commit SHA**; GitHub refuses a workflow
  that uses one by tag.
- **Each image has a signed build provenance attestation**, pushed beside
  it: `gh attestation verify oci://ghcr.io/adejong5/dlcars:X.Y.Z -R adejong5/dlcars`.

How to report a vulnerability, and what happens next, is in
[SECURITY.md](https://github.com/adejong5/dlcars/blob/main/SECURITY.md).

## The changelog

`CHANGELOG.md` holds every release, newest first, under an `## Unreleased`
section that pull requests add to (one brief line each, under **Upgrading**,
**What's new** or **Fixed**). Betas have no entries of their own.
The documentation website shows it as Getting started → Changelog.

`go run ./tools/changelog` writes the apps' copies, which Home Assistant
shows on the app's Changelog tab and in its update dialog:

- `addon/CHANGELOG.md`: the releases.
- `addon-beta/CHANGELOG.md`: the same, and while the beta app's version is a
  beta, `## Unreleased` under that version's heading.

The update dialog shows the file from the new version's heading down to the
installed version's, so a release's heading is its bare version, `## X.Y.Z`,
with the date on the line under it. The tool refuses anything else, and a
test fails when the copies are stale.

The GitHub release notes start with the highlights and their screenshots,
then the entry's sections, then a link to the documentation.

## Checks

`.github/workflows/ci.yml` runs on every push to `main` and every pull
request:

- **go:** `gofmt`, `go mod tidy -diff`, `go vet`, `go test -race` (which
  includes the staleness tests for generated files) and `tools/cssgen`.
- **lint:** `golangci-lint` with the settings in `.golangci.yml`; with it
  installed, `golangci-lint run ./...` runs the same checks.
- **image:** builds the standalone image for every release platform, without
  pushing.
- **docs:** builds the documentation website, which fails on a link to a page
  that doesn't exist.

`.github/workflows/vuln.yml` runs `govulncheck` on the same events and
every week: it fails on a known vulnerability, in the Go standard library
or a module, in code the server can reach.

The layout check in `tools/oldcheck` needs browsers; run it by hand when
changing the stylesheets or the page markup.

## The documentation website

`docs/` is also a [VitePress](https://vitepress.dev) site, published to
GitHub Pages by `.github/workflows/docs.yml` on each push to `main` that
changes it, at <https://lcars.duotronic.dev/> (the custom domain is set in
the repository's Pages settings). The pages stay plain Markdown that reads the same on GitHub: the
config (`docs/.vitepress/config.mts`) serves each `README.md` as its folder's
index, gives headings GitHub's anchors, and sends links to files outside
`docs/` to the file on GitHub. New pages need an entry in its sidebar.

An info block is one of GitHub's alerts whose first line is its heading in
bold. The site draws it as a dark gray LCARS block behind a bar in the alert's
color, and GitHub shows the alert:

| Alert | Bar | For |
|---|---|---|
| `[!NOTE]` | cyan | something worth knowing |
| `[!TIP]` | green | an easier or better way |
| `[!IMPORTANT]` | violet | something needed to succeed |
| `[!WARNING]` | yellow, pulsing | something that can go wrong |
| `[!CAUTION]` | red, pulsing faster | a risk to security or the house |

The bars of warnings and cautions pulse, except for readers who ask for less
motion.

```md
> [!NOTE]
> **Tap the console once**
>
> Most browsers play sound only after a tap on the page.
```

To preview it:

```sh
cd docs
npm ci
npm run dev       # http://localhost:5173/dlcars/
npm run build     # to docs/.vitepress/dist; fails on a dead link
```

Pages needs turning on once, with **GitHub Actions** as the source
(the repository's Settings → Pages).

## The app folder

| File | Shown |
|---|---|
| `config.yaml` | The manifest: ingress, the console port, the config folder map, options. |
| `translations/en.yaml` | Labels for the options and the console port. |
| `README.md` | The app store listing. |
| `DOCS.md` | The app's Documentation tab. |
| `CHANGELOG.md` | The app's Changelog tab and update dialog; written by `go run ./tools/changelog`. |

`addon-beta/` holds the same files for the beta app ([A beta](#a-beta)).

How the app fits together is in
[ADR 0005](../../decisions/0005-server-side-ha-and-deployment.md) and
[ADR 0009](../../decisions/0009-addon-core-and-console-port.md).
