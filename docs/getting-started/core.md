# The Duotronic Core

The Core is Duotronic LCARS's own set of pages, for whoever runs it. It shows
whether each site file loaded and what is wrong with it, gives the address
of every page, and pairs consoles and moves them between pages. It has no
editor: you edit the [site files](../site-file/README.md) as usual, and the
Core shows the result within a few seconds, without being reloaded.

## Opening it

- **The Home Assistant app:** open **Duotronic Core** in Home Assistant's
  sidebar. It sits behind Home Assistant's login, so there is nothing
  else to set up. It isn't on the console port: there, `/` takes a
  paired console to its page, and `/_/status` is its own
  [status](#what-a-console-sees).
- **Running it yourself:** open the admin port, `https://<server>:8443/`
  (`ADMIN_PORT`), and sign in with the admin key
  ([Signing in](#signing-in)). The consoles' port has no Core while
  consoles pair. With `PAIRING=false` there is no admin port and no
  sign-in: the Core is on the consoles' port, open to anyone who can
  reach it.

## Signing in

Running it yourself, the Core is on a port of its own, the admin port
(`ADMIN_PORT`, default 8443), behind the admin key: `ADMIN_KEY`, or the
key the server made on its first start, in `admin-key` beside the paired
consoles (`data/admin-key`; the log says where, never the key). Anyone
with the key can pair a console of their own and press every button, so
the admin port serves only HTTPS: the key, and the session after it,
never cross the network readable.

The admin port's certificate is one of these:

| | Browsers | Set up |
|---|---|---|
| The server's own, made on its first start and kept in `data/` beside the admin key (`admin-cert.pem`) | Warn that no authority vouches for it, once per browser, or again from time to time | Nothing |
| Yours, the one the consoles' port serves (`TLS_CERT`, `TLS_KEY`) | Open it without a warning at the certificate's name | [Setting up HTTPS](consoles.md#setting-up-https) |

With the server's own certificate, the log gives its fingerprint at start
(`admin port: … sha256=…`). The first time you open the admin port, compare
it with the one your browser shows for the certificate before you accept
it: a match means you reached the server, not someone in between. It
lasts 825 days, the longest Apple's devices accept; a start in its last
30 days makes a new one, with a new fingerprint in the log, and browsers
warn again. The
warning is the price of needing no setup: the connection is encrypted all
the same, but only a certificate from an authority, or one you compare
once, proves whose it is.

In a container, publish the admin port too (`compose.yaml` does,
[Running it in a container](running.md)). A reverse proxy in front of
the admin port has to connect to it over HTTPS, trusting the server's
certificate or using yours.

The browser stays signed in for 30 days, or until you sign out on the
**Consoles** tab; changing `ADMIN_KEY` signs everyone out. After 3 wrong
keys in a minute from one device, or 6 from all of them, sign-in waits
until the minute is over.

**LCARS**, the top-left panel, opens the first tab. **Consoles**, **Pages**
and **Components** are blocks down the sidebar. Every Core page except `/` is
under `/_/`, and every site's pages under `/<site>/`, so any site name but
`healthz` is free.

## LCARS: the site files

![The LCARS tab after a change that didn't load: the problem with its line, then the systems and where to edit](../img/core-lcars.webp)

- **Sites** names each site, its file and how many pages it has; a site's
  name opens its first page. When a change to a file doesn't load, its site
  turns red and lists each problem with its line, here an `entity` setting
  misspelled. That site's consoles keep showing the last version that
  loaded until you fix it and save; the other sites aren't affected.
- Below a site, in gold, are the entities Home Assistant doesn't have or
  that don't fit where they're used, which show `----` on the consoles.
  With `MOCK` data, entity ids aren't checked.
- **Systems** shows the connection to Home Assistant, the address consoles
  use with how many are paired or waiting, and the number of pages and sites.
- **Editing** says where the files are and how to edit them.

`/healthz` gives the same state as JSON, for monitoring. With pairing,
the consoles' port answers it with only `ok`.

## Consoles

![The Consoles tab: the address, HTTPS certificate and pairing; a code to approve; one console waiting and one paired](../img/core-consoles.webp)

- **Setup:** the address consoles open, HTTPS with its certificate's name,
  issuer and expiry (gold when it expires soon, red once it has), and
  whether pairing is on. In the app, until you set a console port, this
  says how.
- **Pair a console:** a console that isn't paired shows a four-character
  code. Enter it with a name for the console and, with more than one site,
  the site it shows, and approve it: the console opens its site's first
  page within a few seconds. **Waiting** lists the codes consoles
  are showing now, with their address and browser, so you can tell which
  is which.
- **Paired consoles:** each with the page it shows, when it was paired,
  when it was last seen and from where. Choosing another page under
  **Shows**, of its site or another, sends the console there within a
  second ([Which site and page](consoles.md#which-site-and-page)).
  **Revoke** unpairs one, and it shows a new code.

Choosing between HTTP and HTTPS, and what to do when a console doesn't
connect, are in [Connecting consoles](consoles.md).

## Pages

![The Pages tab: each page with its address for consoles and its screen size](../img/core-pages.webp)

Every site's pages, with the address a console opens and the `screen` size
each is laid out for. A page's title opens it in your browser. If a site
file's last change didn't load, this lists the pages of the version before
it, which its consoles are showing. A paired console sees only its own
site's.

## Components

The component demo: everything the theme draws, from text bars and pill
gauges to bezels, toggles and side panels, with made-up values in the
server's default theme. Use it to see what a part looks like before you use it;
[Components](../design/components.md) describes each one.

## What a console sees

![A paired console's status: Home Assistant, the site, the console's name, the connection and the time](../img/core-status.webp)

On the console port of the app, or on a server that pairs consoles, a console's
LCARS panel opens its own status (`/_/status`) instead of the Core: Home
Assistant's connection, its site, the console's name and when it was
paired, HTTP or HTTPS, and the time. Open it on a console that misbehaves. A console has the
**Pages** and **Components** tabs too, but not **Consoles**.
