<!-- Copied from docs/site-file/alerts.md by tools/sitedocs; edit that file, not this one. -->

# Alerts

**A site's pages follow [LCARdS](https://github.com/snootched/LCARdS)'s
alert mode: when Home Assistant goes to red alert, so do the consoles.** The
pages recolor as LCARdS's dashboards do, with LCARdS's own color transform,
within a second of the change.

```yaml
title: BRIDGE
alert: follow      # the default; ignore keeps the theme's colors
```

| `alert` | The site's pages |
|---|---|
| `follow` (the default) | Recolor for a red, yellow, blue, gray or black alert, and back when it clears |
| `ignore` | Keep the theme's colors whatever the alert mode |

## What it needs

LCARdS keeps the alert mode in a Home Assistant helper,
`input_select.lcards_alert_mode`. Create it, with LCARdS's other helpers, in
**LCARdS Config → Helpers**. Without it, or without LCARdS, the pages keep
the theme's colors.

Raise and clear alerts the way LCARdS does: its actions (`lcards.red_alert`,
`lcards.clear_alert`, `lcards.set_alert_mode` and the others, without
targeting) from an automation, a script or a dashboard, or by setting the
helper. A [control](controls.md) can raise one from a console:

```yaml
controls:
  red_alert:
    name: Red alert
    entity: input_select.lcards_alert_mode
    state_classification: { active: [red_alert] }   # lit during a red alert
    tap_action:
      action: perform-action
      perform_action: lcards.red_alert
  all_clear:
    name: All clear
    entity: input_select.lcards_alert_mode
    state_classification: { active: [green_alert] }
    tap_action:
      action: perform-action
      perform_action: lcards.clear_alert
```

## How the pages change

| Mode | Colors |
|---|---|
| `green_alert` | The theme's own (normal) |
| `red_alert` | Shifted toward red, more saturated and slightly darker |
| `yellow_alert` | Shifted toward amber, more saturated |
| `blue_alert` | Shifted toward deep blue, more saturated |
| `gray_alert` | Grayscale |
| `black_alert` | Grayscale and much darker, with the contrast raised |

- **Every theme color changes:** the frame, the sidebar, the readouts,
  charts and sliders, and any [color](colors.md) the site file gives as a
  palette name or a theme variable. A color it gives as a hex value, a CSS
  color, or an HA-LCARS or LCARdS named color (`var(--lcars-orange)`,
  `var(--lcards-blue-light)`) stays as it is.
- **Control text stays readable.** Where the alert's own text color would
  read under 4.5:1 on a control's new color, it is black or white instead,
  whichever reads better: on and off controls, the sidebar's blocks and
  links, the confirmation's buttons, and a control or sidebar button the
  site file colors with a palette name. A `text_color` the site file sets
  is kept as it is.
- **The Alert Mode Lab's tuning applies.** Colors saved with LCARdS's Alert
  Mode Lab (its `input_number.lcards_alert_lab_*` helpers) recolor the
  consoles too.
- **A page opened during an alert** follows LCARdS's
  `input_boolean.lcards_alert_mode_auto_switch`: with it on, the page shows
  the alert from the start; with it off (LCARdS's default), it keeps the
  theme's colors until the alert mode next changes. A page the server
  reloads itself, after a change to the site file or when a console is
  moved, keeps what it showed.

## The overlay

**During an alert a page also shows LCARdS's alert symbol over it, as
LCARdS's alert overlay card does, until it is dismissed.** By default a tap
outside the symbol hides it on that screen; the alert stays up, the colors
stay shifted, and the symbol shows again when the alert mode changes. A
page the server reloads itself keeps it hidden.

`alert_overlay` takes the alert overlay card's settings, so the same
settings work on a console and on an LCARdS dashboard:

```yaml
alert_overlay:
  dismiss_mode: auto-reset   # clear the alert everywhere after a minute
  auto_dismiss_seconds: 60
  conditions:
    yellow_alert:
      display: band          # a band across the page, which stays usable
      dismiss_mode: dismiss
    blue_alert:
      alert_button:
        text:
          sub_text:
            content: "{{ states('input_text.lcards_alert_message') }}"
```

`alert_overlay: false` turns it off: the pages only change color.

<!-- generated: alert-overlay -->
| Setting | Required | Meaning |
|---|---|---|
| `dismiss_mode` |  | What a dismiss does: `dismiss` (the default) hides the alert on this screen until the mode changes; `reset` also clears it everywhere (back to green alert); `auto-dismiss` and `auto-reset` do the same after `auto_dismiss_seconds`, or at a tap. |
| `auto_dismiss_seconds` |  | Seconds before an auto mode dismisses the alert, at least 1. Without it, an auto mode waits for a tap. |
| `display` |  | `overlay` (the default): the symbol over the page, dimmed, which a tap anywhere outside the symbol dismisses. `band`: a band of dashes across the page with the symbol in the middle, which leaves the page usable; a tap on the symbol dismisses it. |
| `band` |  | The band's `position`, `height` and `emblem` ([The band](alerts.md#the-band)). |
| `alert_button` |  | The symbol's text: `text: { alert_text: { content: … }, sub_text: { content: … } }`. Their defaults are `Alert` and `Condition: red` (and so on), and the symbol draws them in capitals; either may be a template, such as `{{ states('input_text.lcards_alert_message') }}`, LCARdS's alert message helper. |
| `conditions` |  | A condition's own settings, by its mode (`red_alert`, `yellow_alert`, `blue_alert`, `gray_alert`, `black_alert`): any of the settings above but `conditions`, over the overlay's. |
<!-- end generated -->

- **The symbol** is LCARdS's alert symbol in each condition's colors, its
  bars sweeping toward the middle as they do in LCARdS. A device set to
  reduce motion shows it still.
- **The message:** `sub_text` set to LCARdS's template
  `{{ states('input_text.lcards_alert_message') }}` shows the
  `input_text.lcards_alert_message` helper, so an automation can set the
  words when it raises the alert; while the helper is empty, the symbol
  shows the condition (`CONDITION: BLUE`). It updates when the helper
  changes. Either text may be any template, as a [theme](pages.md#themes)
  may: Jinja2, `[[[ … ]]]` or tokens, reading the site's
  [variables](pages.md#variables). While its result is empty, `unknown` or
  `unavailable`, or before it has one, the symbol shows its default text; a
  template that fails keeps its last result, and the Core shows why.
- **A reset** (`reset`, `auto-reset`) sets `input_select.lcards_alert_mode`
  back to `green_alert`, so every console and dashboard clears.
- **Not on the consoles:** LCARdS's screen effects (`layers`), a card of
  your own (`content`), the symbol's size and `position`, and the band's
  dash and animation settings. The consoles dim the page behind the symbol
  and draw it at LCARdS's default size, 60% of the screen's width and 50% of
  its height. The check names any of these it finds.

### The band

`display: band` draws a band of dashes across the page in the condition's
color, with the symbol in the middle. The page under it stays usable; a tap
on the symbol dismisses it.

<!-- generated: alert-band -->
| Setting | Required | Meaning |
|---|---|---|
| `position` |  | Where the band's middle is: `top`, `center` (the default), `bottom`, or a percentage of the screen's height (`75%`). At the top or bottom, the symbol is kept 16px from the edge. |
| `height` |  | The dashes' height in px (`48px`); 32px by default. The symbol is four times as tall. |
| `emblem` |  | `false` leaves the symbol out: just the dashes, which only the timer or a change of mode clears. |
<!-- end generated -->

## Alerts aimed at consoles

**LCARdS's alert actions can aim at single consoles, by the console's name
or by the Home Assistant user it stands for**, as they aim at single
browsers running LCARdS:

```yaml
action: lcards.red_alert
data:
  target_device_names: [Bridge]   # the console's name on the Consoles tab
---
action: lcards.set_alert_mode
data:
  mode: yellow_alert
  target_user_names: [Captain]    # every console that stands for Captain
```

- **Each paired console is an LCARdS device.** The server registers it in
  LCARdS's device list under its name, so it shows in the LCARdS Config
  panel with the browsers, and `target_device_names` finds it. The name
  comes from the Consoles tab: a name changed in LCARdS's panel goes back to
  it, as a kiosk named with `?lcards_device=` does.
- **A console can stand for a Home Assistant user,** chosen when it is
  approved or later under **User** on the Consoles tab
  ([Connecting consoles](https://lcars.duotronic.dev/getting-started/consoles#pairing)). Actions
  aimed at the user (`target_user_ids`, `target_user_names`) reach it. It
  is only a label: the console doesn't sign in as the user.
- **The alert holds on that console until the helper next changes,** as it
  does in a browser running LCARdS: the next alert for everyone, or a
  clear, replaces it. A targeted `lcards.clear_alert` clears it on that
  console, and so does a `reset` dismiss of its overlay; neither touches
  the other consoles. A restart of the server forgets it.
- **What it needs:** pairing on, LCARdS's integration in Home Assistant,
  and a token from a Home Assistant administrator. Home Assistant passes
  LCARdS's events, and lists its users, only to an administrator's
  connections; the server logs it when its token can't. An administrator's
  token can do anything in Home Assistant, so use one only if you aim
  alerts: [Home Assistant's token](../getting-started/settings.md#home-assistants-token).
- Without pairing there are no consoles to aim at: such browsers follow
  only the helper.

## Clearing one console

**The Consoles tab shows the alert each paired console shows, and clears
it on one console:** its **Clear** button does what `lcards.clear_alert`
aimed at that console does. The console goes back to normal colors until
the alert mode next changes; the other consoles, LCARdS's dashboards and
`input_select.lcards_alert_mode` keep the alert. An alert aimed at the
console alone is marked *(this console)*.

## Sound

**A console plays LCARdS's alert sound when its alert mode changes,** as a
browser running LCARdS does: its red alert klaxon at red alert, its
all-clear chime when the alert clears. LCARdS's sound settings decide it,
in **LCARdS Config → Sounds**:

- **Whether:** LCARdS's sounds are off until they are turned on
  (`input_boolean.lcards_sound_enabled`), and its alert sounds can be
  turned off on their own (`input_boolean.lcards_sound_alerts`).
- **Which sound:** the sound scheme (`input_select.lcards_sound_scheme`)
  and the per-event overrides, which can pick any of LCARdS's sounds or a
  file of the user's under `/local/` (Home Assistant's `www` folder). A
  file whose name contains `%` plays only in a browser running LCARdS:
  rename it to play on consoles.
- **How loud:** `input_number.lcards_sound_volume`.
- **For one console:** a console is an LCARdS device, and stands for its
  [user](#alerts-aimed-at-consoles). Settings LCARdS keeps for the device
  or the user (a scheme, a volume, sounds off, overrides) apply to it as
  they do in a browser, the device's over the user's over everyone's.

The sound files come from Home Assistant, passed on by the server, so a
console that can't reach Home Assistant still plays them. A sound picked
from Home Assistant's media library plays only in browsers running
LCARdS; a console stays silent for it.

> [!NOTE]
> **Tap the console once**
>
> Most browsers play sound only after a tap on the page. A console that
> blocks the sound says so on the Consoles tab: *sound blocked*. Tap its
> screen once after it loads, or let it play sound unprompted: in Chrome and
> on a Chromebook, `chrome://settings/content/sound` and the site's
> **Sound** and **Autoplay** permissions, or the kiosk's command line flag
> `--autoplay-policy=no-user-gesture-required`.

A browser that can't play the file (no MP3, or no audio at all) shows *no
sound* on the Consoles tab.

Screen transitions of LCARdS's aren't part of this.

A console is no smoke alarm: a browser that blocks sound, a console
that's asleep or a lost connection keeps it quiet. Keep the alarms that
wake people, and let the consoles' alerts add to them.
