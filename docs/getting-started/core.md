# The Duotronic Core

The Core is Duotronic LCARS's own set of pages, for whoever runs it. It shows
whether each site file loaded and what is wrong with it, gives the address
of every page, and pairs consoles and moves them between pages. It has no
editor: you edit the [site files](../site-file/README.md) as usual, and the
Core shows the result within a few seconds, without being reloaded.

## Opening it

- **The Home Assistant app:** open **Duotronic Core** in Home Assistant's
  sidebar. It sits behind Home Assistant's login, and it isn't on the
  console port: there, `/` takes a paired console to its page, and
  `/_/status` is its own [status](#what-a-console-sees).
- **Running it yourself:** open `/` on the server, for example
  `http://localhost:8080/`, and sign in with the admin key (`ADMIN_KEY`, or
  the key the server made, in `data/admin-key`). With `PAIRING=false`,
  anyone who can reach the port can open it. The browser stays signed in for 30 days over HTTPS, or
  over plain HTTP until it closes (at most 12 hours), or until you sign out
  on the **Consoles** tab; changing `ADMIN_KEY` signs everyone out.

**LCARS**, the top-left panel, opens the first tab. **Consoles**, **Pages**
and **Components** are blocks down the sidebar. Every Core page except `/` is
under `/_/`, and every site's pages under `/<site>/`, so any site name but
`healthz` is free.

## LCARS: the site files

![The LCARS tab after a change that didn't load: the problem with its line, then the systems and where to edit](../img/core-lcars.png)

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

![The Consoles tab: the address, HTTPS certificate and pairing; a code to approve; one console waiting and one paired](../img/core-consoles.png)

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

![The Pages tab: each page with its address for consoles and its screen size](../img/core-pages.png)

Every site's pages, with the address a console opens and the `screen` size
each is laid out for. A page's title opens it in your browser. If a site
file's last change didn't load, this lists the pages of the version before
it, which its consoles are showing. A paired console sees only its own
site's.

## Components

The component demo: everything the theme draws, from text bars and pill
gauges to bezels, toggles and side panels, with made-up values in the
server's theme. Use it to see what a part looks like before you use it;
[Components](../design/components.md) describes each one.

## What a console sees

![A paired console's status: Home Assistant, the site, the console's name, the connection and the time](../img/core-status.png)

On the console port of the app, or on a server that pairs consoles, a console's
LCARS panel opens its own status (`/_/status`) instead of the Core: Home
Assistant's connection, its site, the console's name and when it was
paired, HTTP or HTTPS, and the time. Open it on a console that misbehaves. A console has the
**Pages** and **Components** tabs too, but not **Consoles**.
