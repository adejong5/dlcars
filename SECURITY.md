# Security

## Reporting a vulnerability

Report it privately: on the repository's **Security** tab, choose
**Report a vulnerability**
(<https://github.com/adejong5/dlcars/security/advisories/new>). Please don't
open an issue or a pull request for it, or describe it anywhere public,
until a fix is released.

Say what an attacker could do, what they need first (a network position, a
paired console, an option set), and the steps that show it. A setup that
reproduces it is the most useful part.

## What happens next

- You get a reply within 7 days.
- The fix is worked out in a private security advisory, with you in it if
  you like.
- It ships in a release whose notes put it first, with anything you need to
  do. The advisory is published with it, with a CVE where one applies, and
  credits you unless you'd rather not.

## Supported versions

The latest release gets security fixes, as a new patch release; earlier
releases don't. A beta is fixed in the next beta or in the release. A fix
may change behavior that 1.x otherwise keeps, as
[Upgrades and compatibility](https://lcars.duotronic.dev/getting-started/compatibility#security-fixes)
describes.

## Scope

In scope: the server and its two ports, console pairing and console tokens,
the Core and its admin login, HTTPS, reading files from the site folder, the
Home Assistant apps and the published images, and the LCARdS and slider code
as Duotronic LCARS bundles it (report it here; the bundled copy is updated).

These are by design, and not vulnerabilities on their own:

- **The site files and templates are trusted**, as are whoever can edit them
  and whoever can set the Home Assistant states a template reads: a template
  can change what a console draws
  ([Templates in drawings](https://lcars.duotronic.dev/site-file/templates#templates-in-drawings)).
- **Without pairing, anyone who reaches the console port can use the
  pages**, and the docs say so
  ([Without pairing](https://lcars.duotronic.dev/getting-started/consoles#without-pairing)).
  Over plain HTTP, someone who watches the network can copy a console's
  cookie ([Over plain HTTP](https://lcars.duotronic.dev/getting-started/consoles#over-plain-http)).
- **The development settings** (`DEV`, `DEBUG_API`, `MOCK` and those
  starting with `MOCK_`) are for development and trials, not for a server
  others can reach.
- **Whoever administers Home Assistant or the host** already controls the
  server.

A problem in Home Assistant itself goes to
[Home Assistant](https://www.home-assistant.io/security/).
