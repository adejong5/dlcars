# Changelog

What changed in each release of Duotronic LCARS, newest first. **Upgrading**
lists what to change before you update; [Upgrades and
compatibility](https://lcars.duotronic.dev/getting-started/compatibility)
says what a release may change.

## Unreleased

### Upgrading
- Site file settings take Home Assistant's names. The old names are refused,
  with the new one in the message:
  - `site` is `title`
  - a page's `slug` is `path`, and its `controls` are `quick_actions`
  - `pill_cols` is `columns`
  - `fit` is `fit_mode`
  - an action's `service` and `service_data` are `perform_action` and
    `data`, and `call-service` is `perform-action`
- Standalone server: `DEVICES` (the paired consoles' file) is `DATA`, the
  folder that file is in. Set `DATA` and remove `DEVICES`.

### What's new
- [Upgrades and compatibility](https://lcars.duotronic.dev/getting-started/compatibility):
  what keeps working across 1.x releases.
- A logo, the Daystrom Institute's emblem: the pages' icon in browser tabs and
  the app's icon in Home Assistant.

---

Releases up to 0.6.0 are described in their
[release notes](https://github.com/adejong5/dlcars/releases).
