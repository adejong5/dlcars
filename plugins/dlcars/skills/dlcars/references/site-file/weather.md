<!-- Copied from docs/site-file/weather.md by tools/sitedocs; edit that file, not this one. -->

# Weather

A `weather` section shows a Home Assistant weather entity as a ship's
sensors would: the Earth from orbit over Home Assistant's home, with the
clouds as they are, the local conditions over the place, and readouts beside it. Star
Trek's consoles show no weather cards; they show planets from orbit.

```yaml
- heading: Atmosphere
  type: weather
  entity: weather.home
  alert:
    entity: binary_sensor.demo_weather_alert
    severity_attribute: severity
    title_attribute: event
```

![A weather section: the Earth from orbit under its real clouds, with a reticle on the place and a rain symbol beside it, RAIN under it, and readouts of the temperature, humidity, today's low and high, and a moderate alert](https://github.com/adejong5/dlcars/blob/main/docs/img/weather.webp)

It shows, top to bottom:

- **The planet**: the Earth over the place, with a reticle on it, as the
  sun lights it now: day, night with its cities' lights, and the line
  between them, under the whole Earth's clouds as satellites last saw them
  ([Clouds](#clouds)), as they are. With the condition shown as an `icon`,
  fog lays a veil round the place, and the condition's symbol is beside the
  reticle. The server draws the planet, from NASA's Blue Marble, and again
  every 10 minutes as the sun moves; a console only shows the pictures, the
  clouds moving over the planet ([Animation](#animation)).
- **The condition** in words under the planet, as Home Assistant's
  weather card names it: `partlycloudy` is PARTLY CLOUDY, `lightning-rainy`
  STORMS.
- **The temperature** and **humidity**, as readouts, the temperature in the
  entity's unit.
- **Today's low and high**, from the entity's forecast, with a marker where
  the temperature is between them.
- **The alert**: a beacon and a bar in the alert's color, its level and its
  title; NO ALERTS in gray while there is none, and `----` in the
  unavailable color while the alert entity is unknown or unavailable.

<!-- generated: weather-section -->
| Setting | Required | Meaning |
|---|---|---|
| `entity` | yes | The `weather` entity whose conditions it shows, like `weather.home`. |
| `show` |  | The parts it shows, of `temperature`, `humidity`, `high_low`, `condition`, `alert`; default all of them, `alert` when it has one. They show in that order, whatever order they are written in. |
| `condition` |  | How the condition shows: `icon` draws it on the planet (clouds, rain, snow, lightning …), `word` writes it under the planet, `both` (the default) does both. |
| `layout` |  | How it is laid out ([Layouts](#layouts)): `scan` (the default) the planet with its readouts beside it, or below it in a narrow column; `compact` a small planet with the temperature and condition beside it, for a narrow column; `profile` the planet's edge seen from low orbit, with the temperature and humidity as gauges beside it; `frame` the planet between two LCARS brackets, the humidity on the left one's scale and the temperature on the right one's, between today's low and high. |
| `height` |  | The `profile` layout's picture's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default 3/8 of the picture's width. A taller picture shows more of the planet below its edge, up to as tall as it is wide ([Layouts](#layouts)). |
| `animate` |  | Whether the clouds move over the planet, and a storm's lightning flashes ([Animation](#animation)); default `true`. `false` keeps the planet still, for the slowest consoles. |
| `clouds` |  | The planet's clouds ([Clouds](#clouds)): `live` (the default) the whole Earth's, as weather satellites saw them a few hours ago, from a map the server fetches from Cloudy Marble; `conditions` clouds made up to look like the weather at the place, with nothing fetched. |
| `alert` |  | The entity its alert follows, and how to read it: [below](#the-alert). |
| `latitude` |  | With `longitude`, the place the planet is turned to, with a reticle on it, in degrees, north positive; default Home Assistant's home ([The planet's view](#the-planets-view)). |
| `longitude` |  | With `latitude`, east positive. |
<!-- end generated -->

`show` picks the parts, and `condition` how the condition shows:

```yaml
- type: weather
  entity: weather.home
  show: [temperature, condition]
  condition: icon       # the planet only, no words
  latitude: 51.48       # centered here, not on Home Assistant's home
  longitude: 0
```

A missing or unavailable value shows `----`.

## Layouts

`layout` lays the same parts out four ways. The default, `scan`, is the
one above: the planet with its readouts beside it, or below it in a column
too narrow for both.

`compact` fits a narrow column, 300px or so: a small planet with the
temperature large beside it and the condition under that, then the
humidity and today's low and high in a row of pills, and the alert.

```yaml
- heading: Weather
  type: weather
  layout: compact
  entity: weather.home
```

![A compact weather section: a small planet under its real clouds, 64°F large beside it with RAIN under it, pills for the humidity, low and high, and a moderate alert](https://github.com/adejong5/dlcars/blob/main/docs/img/weather-compact.webp)

`profile` is the planet's edge seen from low orbit, as a sensor's
atmospheric profile: the place 50° in from the edge with its reticle and
condition, the atmosphere's layers over the horizon, and the alert in the
sky. Beside it stand two gauges: the temperature on a scale from today's
low to its high, and the humidity as a column of twelve segments. It wants
a wide column, 700px or so; in a narrower one the gauges go below it.

```yaml
- heading: Atmospheric profile
  type: weather
  layout: profile
  entity: weather.home
```

The picture is 3/8 as tall as it is wide. `height` makes it taller, showing
more of the planet below its edge, and the gauges beside it as tall; the
edge, the layers and the place stay the size the picture's width gives
them. The planet reaches as far down as
the picture is wide, and below that the picture is black.

```yaml
- heading: Atmospheric profile
  type: weather
  layout: profile
  entity: weather.home
  height: 20rem
```

![A profile weather section: the curve of the Earth over North America under its real clouds, with the atmosphere's layers above it, a reticle on the place and a rain symbol, LOCAL · RAIN under it, a moderate alert in the sky, and gauges for the temperature (64°F between 57 and 73) and humidity (65%)](https://github.com/adejong5/dlcars/blob/main/docs/img/weather-profile.webp)

`frame` sets the planet, its reticle and the condition's symbol between
two LCARS brackets, drawn as the [picture section's bracket
frame](pictures.md) draws them, each with a meter on its column. The
column is split in two: the outer half in pieces, cut by the scale's
ticks, the inner half the scale's colors. The left bracket is the
humidity, on a scale from 000 to 100 with the band lit up to it; the right
one is the temperature, on a scale a step past today's low and high with
the band lit between them. An oval inside each bracket marks the value,
and the scale's numbers on the band are lit too. Without
the humidity or the temperature, its bracket is plain; without today's
range, the temperature's scale is centered on it. The condition in words
and the alert go under the frame.

```yaml
- heading: Starfleet HQ
  type: weather
  layout: frame
  entity: weather.home
```

![A frame weather section: the Earth under its real clouds between two LCARS brackets, with a reticle and a rain symbol, the left bracket's scale 000 to 100 with a marker at 65, the right's 050 to 080 with today's 57 to 73 lit and a marker at 64, RAIN under it, and a moderate alert](https://github.com/adejong5/dlcars/blob/main/docs/img/weather-frame.webp)

## Animation

The clouds slide slowly east across the planet, about a quarter of its
width every 20 seconds, and in a storm (`lightning`, `lightning-rainy`)
lightning flashes in them near the place, each flash on its own beat. The
server draws the clouds apart from the planet, twice, a little apart in
time, every 10 minutes with the planet; the console slides each across in
turn, fading one in as the other fades out, so they never jump back. It
only moves and fades pictures, which even an old tablet leaves to its
graphics chip, with no script and nothing drawn again.

A browser that can't animate, or a device set to reduce motion, shows the
planet still, with its clouds. `animate: false` keeps it still everywhere,
and fetches one picture instead of three: for the slowest consoles.

```yaml
- heading: Atmosphere
  type: weather
  entity: weather.home
  animate: false
```

## Clouds

The planet's clouds are the whole Earth's, as weather satellites saw them
a few hours ago (`clouds: live`, the default): [Cloudy
Marble](https://clouds.duotronic.dev)'s map, made again every 3 hours from
the satellites' pictures. While a site has a weather section with live
clouds, the server fetches the map, once for every page and
console, and asks every 30 minutes whether there's a new one. Its pages
draw the new clouds when their sections next draw their planets.

The server fetches the map as finely as the sites' planets show it, 1024
or 2048 pixels wide: the `profile` layout's edge of the planet needs the
finer map, and a still planet (`animate: false`) a finer one than one whose
clouds move, which are drawn at half the size. The finer map is a bigger
download (about 1.8 MB every 3 hours, against 0.5 MB) and more of the
server's memory (about 3 MB kept, and 8 MB for a moment as each new map is
read, against 0.7 MB and 2 MB).

`clouds: conditions` draws clouds that look like the weather at the place
instead: as thick and as dark as it says there (clear, scattered,
overcast, a storm's), and scattered elsewhere. The server fetches no map while no section has live
clouds, so a site whose weather sections all set `conditions` contacts
nothing outside your network for them; so does the server setting
`CLOUDS_URL=off` ([Settings](../getting-started/settings.md)), for every
site. A section with live clouds draws
them the same way until the first map arrives, or while the server can't
reach `clouds.duotronic.dev`.

```yaml
- heading: Atmosphere
  type: weather
  entity: weather.home
  clouds: conditions
```

## The planet's view

The planet is turned to look down on the place from no further north or
south than the tropics (23.44°), so the poles, where the map is stretched,
stay near its edge. A place further from the equator is above or below the
planet's middle, with the reticle and the condition's symbol on it. The
`profile` layout always shows the place in its strip, 50° in from the
planet's edge.

## Today's high and low

Home Assistant keeps a weather entity's forecast out of its attributes,
so the server follows it as Home Assistant's own weather card does: it asks
for the daily forecast, or where the entity has none, its twice-daily or
hourly one, and Home Assistant sends it again whenever it changes. Today's
low and high are today's entry's, or of an hourly forecast the least and
most of today's hours, in Home Assistant's time zone. A forecast with
nothing for today leaves them `----`.

## The alert

Home Assistant has no weather alert entity of its own: each source of
alerts (the National Weather Service, Meteoalarm, a country's weather
service) has its own integration. The section's `alert` follows any
entity that says whether there is one, and reads its severity from its
state or an attribute.

<!-- generated: weather-alert -->
| Setting | Required | Meaning |
|---|---|---|
| `entity` | yes | A sensor or binary sensor that says whether there is an alert: its state `off`, `none` or `0` is none, `unknown` or `unavailable` shows `----`, any other an alert. |
| `severity_attribute` |  | The attribute that gives the alert's severity, or a path into one ([Alerts inside an attribute](#alerts-inside-an-attribute)); default its state. `minor`, `moderate`, `severe` or `extreme`, or Meteoalarm's `green`, `yellow`, `orange` or `red`, anywhere in it set the level; an alert whose severity names none is `moderate`. |
| `title_attribute` |  | The attribute whose text names the alert, like `Wind Advisory`, shown beside its level, or a path into one; default none. |
<!-- end generated -->

| Level | Severity | Color |
|---|---|---|
| Minor | `minor`, `green` | bluey |
| Moderate | `moderate`, `yellow`, or none named | gold |
| Severe | `severe`, `orange` | orange |
| Extreme | `extreme`, `red` | red, blinking |

### Alerts inside an attribute

Some integrations keep their alerts as a list in one attribute, each alert
with its own fields:

```yaml
state: 2
attributes:
  Alerts:
    - { Event: Wind Advisory, Severity: Moderate }
    - { Event: Winter Storm Watch, Severity: Severe }
```

`severity_attribute` and `title_attribute` then take a path into the
attribute: names and numbers separated by dots, a name reading a field and
a number a list's item, counting from 0. An attribute whose whole name
matches is read first.

```yaml
alert:
  entity: sensor.weather_alerts
  severity_attribute: Alerts.0.Severity
  title_attribute: Alerts.0.Event
```

A path that leads nowhere, such as to the first alert while there is none,
reads as nothing: no title, and the level from the state.

A [template](templates.md) helper in Home Assistant can turn any other
integration's alerts into an entity of this shape.

## Colors

The sensor's marks and the alert levels take the theme's colors, which a
theme may change:

| Variable | Default | What |
|---|---|---|
| `--wx-grid` | bluey | the ring of ticks round the planet |
| `--wx-orbit` | moonlit violet | the orbit |
| `--wx-mark` | gold | the reticle and the symbol's frame |
| `--wx-cloud`, `--wx-rain` | space white, ice | the symbol's clouds and rain; the condition's words are ice |
| `--wx-minor`, `--wx-moderate`, `--wx-severe`, `--wx-extreme` | bluey, gold, orange, red | the alert levels |
