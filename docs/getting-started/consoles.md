# Connecting consoles

A console is any browser that shows a Duotronic LCARS page: a wall tablet, an old
phone, a smart display, a Raspberry Pi. It connects to Duotronic LCARS directly,
not through Home Assistant, so three choices are made here: the address it
opens, whether that address is HTTP or HTTPS, and whether it pairs first.

## The address

A console opens `<scheme>://<host>:<port>/<page>`, where `<page>` is the
page's `slug` from the site file. The Core's **Pages** tab lists every
page's address, and its **Consoles** tab shows the address, HTTPS and
pairing at a glance.

- **The add-on** serves consoles on its **console port**, which is off
  until you set one under **Settings → Add-ons → Duotronic LCARS → Configuration →
  Network** (for example `8080`) and restart the add-on. The page in Home
  Assistant's sidebar is the Core, which needs Home Assistant's login, so
  don't point a console at that one.
- On the consoles' port, `/` is a console's own status: Home Assistant's
  connection, the site, and the console's name. Open it on a console that
  misbehaves.
- **Running it yourself**, consoles use `PORT` (default `8080`).

`<host>` is a name or address the console can reach: Home Assistant's IP
address, `homeassistant.local`, or, for HTTPS, the name on the certificate.
A console's pairing belongs to the host it opened, so pick the host before
you pair: a console that moves from an IP address to a name pairs again.

## HTTP or HTTPS

| | HTTP | HTTPS |
|---|---|---|
| Address | `http://192.168.1.100:8080/ops` | `https://kiosk.example.com:8080/ops` |
| Setup | None | A DNS name, a certificate for it, and a DNS record on your network |
| The pairing cookie | Readable by anyone who can watch your network, who can then use it as the console | Encrypted, and the browser sends it only over HTTPS |
| Old devices | Any browser | The device must trust the certificate's authority and speak TLS 1.2 |

HTTP is fine for a network only you use. Use HTTPS with pairing anywhere
else: pairing without it keeps out a stranger who opens the address, but not
one who listens
([ADR 0014](../../decisions/0014-console-pairing-and-https.md)).

### Setting up HTTPS

1. **Choose a name** in a domain you own, such as `kiosk.example.com`.
2. **Get a certificate** for it. In Home Assistant, the **Let's Encrypt**
   add-on writes one to the `/ssl` folder. For a name that only resolves
   inside your network, use its DNS challenge, which never needs your
   network reachable from the internet.
3. **Point the name at the server** on your network: a record in your
   router's or your network's DNS, pointing at Home Assistant's (or the
   server's) IP address.
4. **Turn HTTPS on.**
   - Add-on: turn on the **HTTPS** option. If the certificate's files in
     `/ssl` aren't `fullchain.pem` and `privkey.pem`, set **Certificate
     file** and **Key file** to match the Let's Encrypt add-on's. Restart the
     add-on; its log shows `https=true`.
   - Running it yourself: set `TLS_CERT` and `TLS_KEY` to the certificate
     chain and key (PEM files).
5. **Open the consoles at the name**, `https://kiosk.example.com:8080/<page>`.
   The Core's **Pages** tab gives the addresses with the certificate's
   name, and its **Consoles** tab shows the certificate and when it
   expires.

Duotronic LCARS reads the certificate again when it's renewed; nothing needs a
restart. The console port serves one or the other: with HTTPS on, `http://`
on that port fails, and with it off, `https://` fails.

Let's Encrypt needs a device that trusts its ISRG Root X1. Android before
7.1.1 doesn't; on those, install the root yourself or use a certificate from
another authority.

## Pairing

With pairing on (the add-on's **Pair consoles** option, on by default; or
`PAIRING=true` with an `ADMIN_KEY`), a browser that isn't paired sees a
four-character code instead of the page. Approve the code, with a name for
the console:

- **Add-on:** open **Duotronic Core** in Home Assistant's sidebar, then the
  **Consoles** tab.
- **Running it yourself:** open `/_/consoles` on the console port and sign
  in with `ADMIN_KEY`.

The console opens its page within a few seconds and keeps a cookie that
lets it in from then on. **Consoles** lists the paired consoles; revoking
one makes it show a new code.

Each browser pairs on its own. Two apps on one tablet, such as Chrome and a
kiosk app, keep separate cookies, so each shows its own code. Approve only
codes you can see on the console in front of you: a code in the list that
you can't account for is someone else's browser, and it expires in 15
minutes.

## With a browser

Open the page's address and approve the code it shows. For a wall console,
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
   the page's whole address, such as `https://kiosk.example.com:8080/ops`.
3. Tap **Save & Validate**. Kiosk Satellite fetches the page once to check
   it; Duotronic LCARS answers with its pairing page, which is enough. That check
   leaves a code in the waiting list that no console shows; ignore it.
4. Pick the page as the **Default dashboard** under **Settings →
   Navigation**.
5. The kiosk shows a code. Approve it as above, and the kiosk opens the
   page within a few seconds.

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
| A new code every time the console starts | The browser doesn't keep cookies | Turn off clearing cookies on exit and private browsing |
| Kiosk Satellite: "Enter a path under /local/ or an http or https URL." | Its Home Assistant URL is the Duotronic LCARS address, or the field still starts with `/local/` | Set its URL to Home Assistant's; enter the whole address alone |
| Kiosk Satellite: "Could not reach the server." | The address has no port (so 443), the name doesn't resolve on the tablet, or the tablet doesn't trust the certificate | Add the port; open the address in Chrome on the tablet to see which |
| The add-on stops at start, logging `HTTPS … no such file or directory` | The certificate's files have other names | Set **Certificate file** and **Key file** |
