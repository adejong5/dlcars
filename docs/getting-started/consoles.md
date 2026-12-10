# Connecting consoles

A console is any browser that shows a Duotronic LCARS page: a wall tablet, an old
phone, a smart display, a Raspberry Pi. It connects to Duotronic LCARS directly,
not through Home Assistant, so three choices are made here: the address it
opens, whether that address is HTTP or HTTPS, and whether it pairs first.

| | The app | A container or from source |
|---|---|---|
| The consoles' port | The **console port**, off until set under **Network** | `PORT` (default 8080) |
| Pairing | **Pair consoles**, on by default | On unless `PAIRING=false` |
| Approving a console | The **Consoles** tab of the Core in the sidebar | `/_/consoles`, signed in with the admin key |
| HTTPS | **HTTPS**, with a certificate in `/ssl` | `TLS_CERT` and `TLS_KEY`, or a reverse proxy named in `TRUSTED_PROXIES` |

In short: pick the address (below), set up HTTPS if anyone else uses your
network, open the address on the console, and approve the code it shows.
Running it yourself, approving needs the admin key, which is typed in only
over HTTPS or on the server's own machine unless you allow otherwise
([Signing in](core.md#signing-in)).

## The address

A page's address is `<scheme>://<host>:<port>/<site>/<page>`, where
`<site>` is the site file's name (`bridge` for `bridge.yaml`) and `<page>`
the page's `slug`. A paired console needs only `<scheme>://<host>:<port>/`:
it goes on to its page ([Which site and page](#which-site-and-page)). The
Core's **Pages** tab lists every page's address, and its **Consoles** tab
shows the address, HTTPS and pairing at a glance.

- **The app** serves consoles on its **console port**, which is off
  until you set one under **Settings → Apps → Duotronic Core → Configuration →
  Network** (for example `8080`) and restart the app. The page in Home
  Assistant's sidebar is the Core, which needs Home Assistant's login, so
  don't point a console at that one.
- On the consoles' port, `/_/status` (the LCARS block on every page) is a
  console's own status: Home Assistant's connection, its site, and the
  console's name. Open it on a console that misbehaves.
- **Running it yourself**, consoles use `PORT` (default `8080`).

`<host>` is a name or address the console can reach: Home Assistant's IP
address, `homeassistant.local`, or, for HTTPS, the name on the certificate.
A console's pairing belongs to the host it opened, so pick the host before
you pair: a console that moves from an IP address to a name pairs again.

## HTTP or HTTPS

| | HTTP | HTTPS |
|---|---|---|
| Address | `http://192.168.1.100:8080/` | `https://kiosk.example.com:8080/` |
| Setup | None | A DNS name, a certificate for it, and a DNS record on your network |
| The pairing cookie | Readable by anyone who can watch your network, who can then use it as the console until its token is next swapped ([Over plain HTTP](#over-plain-http)) | Encrypted, and the browser sends it only over HTTPS |
| Signing in with the admin key | Only from the server's own machine, unless `ALLOW_PLAIN_ADMIN=true` ([Signing in](core.md#signing-in)) | From anywhere |
| Old devices | Any browser | The device must trust the certificate's authority and speak TLS 1.2 |

HTTP is fine for a network only you use. Use HTTPS with pairing anywhere
else: pairing without it keeps out a stranger who opens the address, but not
one who listens
([ADR 0014](../../decisions/0014-console-pairing-and-https.md),
[ADR 0023](../../decisions/0023-no-admin-key-over-plain-http.md)).

### Setting up HTTPS

1. **Choose a name** in a domain you own, such as `kiosk.example.com`.
2. **Get a certificate** for it. In Home Assistant, the **Let's Encrypt**
   app writes one to the `/ssl` folder. For a name that only resolves
   inside your network, use its DNS challenge, which never needs your
   network reachable from the internet.
3. **Point the name at the server** on your network: a record in your
   router's or your network's DNS, pointing at Home Assistant's (or the
   server's) IP address.
4. **Turn HTTPS on.**
   - App: turn on the **HTTPS** option. If the certificate's files in
     `/ssl` aren't `fullchain.pem` and `privkey.pem`, set **Certificate
     file** and **Key file** to match the Let's Encrypt app's. Restart the
     app; its log shows `https=true`.
   - Running it yourself: set `TLS_CERT` and `TLS_KEY` to the certificate
     chain and key (PEM files).
5. **Open the consoles at the name**, `https://kiosk.example.com:8080/`.
   The Core's **Pages** tab gives the addresses with the certificate's
   name, and its **Consoles** tab shows the certificate and when it
   expires.

Duotronic LCARS reads the certificate again when it's renewed; nothing needs a
restart. The console port serves one or the other: with HTTPS on, `http://`
on that port fails, and with it off, `https://` fails.

Let's Encrypt needs a device that trusts its ISRG Root X1. Android before
7.1.1 doesn't; on those, install the root yourself or use a certificate from
another authority.

### Behind a reverse proxy

If a reverse proxy you already run serves HTTPS and passes requests on to
Duotronic LCARS over plain HTTP, the server sees every request come from
the proxy, over HTTP. Tell it which addresses are proxies:

- Set `TRUSTED_PROXIES` (the app's **Trusted proxies**) to the proxy's
  address as Duotronic LCARS sees it, or a range such as `172.18.0.0/16`;
  several are separated by commas.
- Have the proxy send `X-Forwarded-For` (the browser's address) and
  `X-Forwarded-Proto` (`https`). Most proxies do by default.
- The live updates are a stream that stays open: the proxy must not
  buffer it or close it after a short timeout.

From those addresses, and only those, the server takes the browser's
address and HTTPS from the headers: consoles then pair and are listed with
their own addresses, cookies are sent only over HTTPS, and the admin can
sign in. Anyone else sending the same headers is ignored. Name only the
proxy: a range that holds other machines lets them claim to be anyone.
Without a proxy named, every console has the proxy's address, and only 3
codes can wait from one address at a time.

### Over plain HTTP

Without HTTPS, anyone who can watch your network can copy a console's
cookie. So over plain HTTP the server swaps each console's token for a new
one once a day, the first time the console is used that day, and the
cookie lasts a month from the last day the console was used:

- A copy made before the swap stops working once the console uses its new
  token (2 minutes later, for requests already on their way), and the log
  says `a console's old cookie was used after it was swapped`, with the
  console's name and the address that used it.
- If the copy is used first and gets the new token, it is the console's
  own cookie that stops working: the console shows a code instead of its
  page. Revoke the console on the **Consoles** tab and pair it again.
- Someone who keeps listening gets each new token too. Only HTTPS stops
  that.

Over HTTPS the token stays the same, and the cookie lasts as long as the
browser keeps it.

## Pairing

With pairing on (the default; the app's **Pair consoles** option, or
`PAIRING`), a browser that isn't paired sees a
four-character code instead of the page. Approve the code, with a name for
the console and, with more than one site, the site it shows:

- **App:** open **Duotronic Core** in Home Assistant's sidebar, then the
  **Consoles** tab.
- **Running it yourself:** open `/_/consoles` on the console port and sign
  in with the admin key: `ADMIN_KEY`, or the key the server made on its
  first start, in `data/admin-key`. Over plain HTTP that works only on the
  server's own machine, unless `ALLOW_PLAIN_ADMIN=true`:
  [Signing in](core.md#signing-in) has where you can sign in, for how
  long, and why.

The console opens its site's first page within a few seconds and keeps a
cookie that lets it in from then on. **Consoles** lists the paired
consoles; revoking one makes it show a new code. The server keeps them in
`DEVICES`; in a container, that is the `data/` folder
([Running it in a container](running.md#1-make-its-folder)), so they
survive updates.

With [LCARdS](https://github.com/snootched/LCARdS) in Home Assistant, each
paired console is also an LCARdS device under its name, and you can choose
a Home Assistant **User** it stands for, when you approve it or later: then
LCARdS's alerts aimed at the console, or at the user, reach it
([Alerts aimed at consoles](../site-file/alerts.md#alerts-aimed-at-consoles)).
Under **Alert**, the tab shows the alert each console shows; **Clear**
clears it on that console alone
([Clearing one console](../site-file/alerts.md#clearing-one-console)).
It also says when a console's browser blocked an alert's
[sound](../site-file/alerts.md#sound), which it plays only after a tap.

Each browser pairs on its own. Two apps on one tablet, such as Chrome and a
kiosk app, keep separate cookies, so each shows its own code. Approve only
codes you can see on the console in front of you: a code in the list that
you can't account for is someone else's browser, and it expires in 15
minutes.

Up to 20 codes wait at once, at most 3 from one address; a fourth from
the same address replaces its oldest, and takes that one's age. A code is
safe from other addresses' new ones for 5 minutes, so a browser asking
again and again can't push out the code on the console in front of you.
When the list is full, a new console says so and gets its code within 5
minutes, and the server logs the address with the most codes. Only a page
loading shows a code: another site's image or script can't start one. Behind a reverse
proxy, name it in `TRUSTED_PROXIES` so each console has its own address
([Behind a reverse proxy](#behind-a-reverse-proxy)).

## Which site and page

A paired console belongs to one site and opens only its pages: another
site's address sends it back to its own. Within its site it goes where its
sidebar and buttons take it, and the server remembers the page it is on, so
`/` brings it back there after a restart. Point a kiosk at the server's
address alone.

To change what a console shows from elsewhere, choose a page for it under
**Shows** on the **Consoles** tab: a console with a page open goes there
within a second, and one without goes there the next time it opens `/`.
The list has every site's pages, so this also moves a console to another
site.

A browser signed in with the admin key that is also a paired console is
both: it opens every site's pages, and the page it opens, of any site,
becomes its place, so it can be moved like any other console.

## Without pairing

Without pairing, any browser opens any site's pages, and nothing is
remembered: point each console at its page's whole address.

> [!CAUTION]
> **Anyone who reaches the port presses the buttons**
>
> With pairing off, anyone who reaches the console port can open the pages
> and press their buttons, and with `DEBUG_API` call any Home Assistant
> service. Leave pairing off only on a network you trust. The server logs
> a warning when it starts this way, and the Core shows it.

The port then answers only to IP addresses, `localhost`, names without a
dot, and local names (`.local`, `.lan`, `.home.arpa`, `.internal`). That
keeps out a web page that points a name of its own at the server (DNS
rebinding). To reach it by another name, such as through a reverse proxy,
add the name to `ALLOWED_HOSTS` (the app's **Allowed host names**), or `*`
for any.

## With a browser

Open the server's address and approve the code it shows. For a wall console,
use the browser's full-screen or kiosk mode, set the address as its start
page, and keep its cookies: a browser that clears cookies on exit, or a
private window, pairs again on every start.

## With Kiosk Satellite

[Kiosk Satellite](https://github.com/jxlarrea/kiosk-satellite) is an
Android kiosk app built around Home Assistant. It shows Duotronic LCARS as a
**custom page on another server**:

1. In **Settings → Home Assistant**, set the **URL** to Home Assistant
   itself, such as `http://homeassistant.local:8123`, not to Duotronic LCARS.
   Kiosk Satellite takes any address on the same scheme, host and port as
   this URL for a file in Home Assistant's `www` folder.
2. In **Settings → Home Assistant → Custom Pages**, tap **Add page**. Give it
   a name, and in **Path or URL** replace the `/local/` already there with
   Duotronic LCARS's address, such as `https://kiosk.example.com:8080/`.
3. Tap **Save & Validate**. Kiosk Satellite fetches the page once to check
   it; Duotronic LCARS answers with its pairing page, which is enough. That check
   leaves a code in the waiting list that no console shows; ignore it.
4. Pick the page as the **Default dashboard** under **Settings →
   Navigation**.
5. The kiosk shows a code. Approve it as above, and the kiosk opens its
   site's page within a few seconds.

Leave **Share Home Assistant connection** off: Duotronic LCARS doesn't use it, and
with it on, every page on the Duotronic LCARS server gets the kiosk's access to Home
Assistant.

## When it doesn't connect

| What you see | Why | Fix |
|---|---|---|
| `ERR_SSL_PROTOCOL_ERROR`, or "wrong version number" | The address is `https://`, but the port serves HTTP | Turn HTTPS on and restart, or use `http://` |
| "Client sent an HTTP request to an HTTPS server." | The address is `http://`, but the port serves HTTPS | Use `https://` |
| A certificate name warning | The address uses an IP address or another name than the certificate's | Use the certificate's name |
| The name doesn't resolve | No DNS record on your network, or the device asks a DNS server outside it (Android's **Private DNS**, for example) | Add the record, or set the device to use your network's DNS |
| A page's address opens another page | The console is paired for another site, and goes back to its own | Choose the page for it under **Shows** on the **Consoles** tab |
| A console stays on its status page | Its site has no pages, or it was paired before there were several sites | Add pages, or choose a page for it under **Shows** |
| A new code every time the console starts | The browser doesn't keep cookies | Turn off clearing cookies on exit and private browsing |
| Over plain HTTP, a paired console shows a code again, and the log says its old cookie was used | Its cookie was copied, and the copy got the console's new token first ([Over plain HTTP](#over-plain-http)) | Revoke the console, pair it again, and set up HTTPS |
| Sign-in says it isn't allowed over plain HTTP | The admin key would cross the network readable | Use HTTPS, a reverse proxy named in `TRUSTED_PROXIES`, or `ALLOW_PLAIN_ADMIN=true` ([Signing in](core.md#signing-in)) |
| Through a reverse proxy, sign-in is refused, or every console has the same address | The proxy isn't in `TRUSTED_PROXIES`, or doesn't send `X-Forwarded-Proto: https` | [Behind a reverse proxy](#behind-a-reverse-proxy) |
| Kiosk Satellite: "Enter a path under /local/ or an http or https URL." | Its Home Assistant URL is the Duotronic LCARS address, or the field still starts with `/local/` | Set its URL to Home Assistant's; enter the whole address alone |
| Kiosk Satellite: "Could not reach the server." | The address has no port (so 443), the name doesn't resolve on the tablet, or the tablet doesn't trust the certificate | Add the port; open the address in Chrome on the tablet to see which |
| The app stops at start, logging `HTTPS … no such file or directory` | The certificate's files have other names | Set **Certificate file** and **Key file** |
