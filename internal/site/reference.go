package site

import (
	"bytes"
	"reflect"
	"strconv"

	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/render"
)

// The reference: one description per setting. The JSON Schema (SchemaJSON)
// and the tables in docs/site-file/ (Reference, UpdateGenerated) are both
// built from these lists together with the loader's own rules (sectionFields,
// itemFields, the id patterns, the palette and the built-in presets), so the
// three can't disagree. go run ./tools/sitedocs rewrites the generated files;
// a test fails when they are stale.

// setting is one key of a mapping in the site file.
type setting struct {
	name     string
	required bool
	doc      string         // Markdown, for the docs tables
	schema   map[string]any // its JSON Schema (description added from doc)
}

var (
	tStr     = map[string]any{"type": "string"}
	tStrList = map[string]any{"type": "array", "items": tStr}
	tNumber  = map[string]any{"type": "number"}
	tColor   = map[string]any{"$ref": "#/definitions/color"}
	tCtlRef  = map[string]any{"type": "string", "pattern": idRe.String()}
	// tTheme is a theme: a name, a template, or an entity.
	tTheme = map[string]any{"anyOf": []any{
		map[string]any{"type": "string", "enum": render.Themes()},
		map[string]any{"type": "string", "pattern": `^\[\[\[[\s\S]*\]\]\]$`},
		map[string]any{"type": "string", "pattern": `\{\{[\s\S]*\}\}|\{%[\s\S]*%\}|\{#[\s\S]*#\}`},
		map[string]any{"type": "string", "pattern": `(^|[^{])\{(states|entity|variables)\.[^{}]+\}`},
		map[string]any{"type": "object", "required": []string{"entity"}, "additionalProperties": false,
			"properties": map[string]any{"entity": map[string]any{"type": "string", "pattern": entityRe.String(),
				"description": "An entity whose state is a theme's name, such as an input_select of theme names."}}},
	}}
	// tTemplate is a setting written as a template ([Templates](templates.md)):
	// [[[ … ]]], Jinja2, or text with a token.
	tTemplate = map[string]any{"type": "string", "pattern": `^\s*\[\[\[[\s\S]*\]\]\]\s*$|\{\{[\s\S]*\}\}|\{%[\s\S]*%\}|\{#[\s\S]*#\}|(^|[^{])\{(states|entity|variables)\.[^{}]+\}`}
	// tColorT is a color, or a template that gives one.
	tColorT = orTemplate(tColor)
	// tCtlPlace is a control in a place: its id, or its id with how it
	// looks there.
	tCtlPlace = map[string]any{"oneOf": []any{tCtlRef, map[string]any{"$ref": "#/definitions/control_place"}}}
	// tVariables are variables: names and their values or templates.
	tVariables = map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": varName.String()}}
	tCtlColor  = map[string]any{"anyOf": []any{tColorT, map[string]any{"type": "object", "additionalProperties": false, "minProperties": 1,
		"properties": map[string]any{"active": tColorT, "inactive": tColorT, "unavailable": tColorT}}}}
	tBool = map[string]any{"type": "boolean"}
	tDur  = map[string]any{"type": "string", "pattern": `^\d+(\.\d+)?\s*[a-zA-Z]+$`}
	// tLength is a box's height or width: pixels, or a CSS length.
	tLength       = map[string]any{"oneOf": []any{map[string]any{"type": "number", "exclusiveMinimum": 0, "maximum": 30720}, map[string]any{"type": "string", "pattern": `^\d+(\.\d+)?(px|rem|em|vh)$`}}}
	tStateContent = map[string]any{"oneOf": []any{
		map[string]any{"type": "string", "pattern": idRe.String()},
		map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string", "pattern": idRe.String()}}}}
)

func tEnum(vals []string) map[string]any { return map[string]any{"enum": vals} }

// without is settings less the named ones.
func without(settings []setting, names ...string) []setting {
	var out []setting
	for _, s := range settings {
		if !contains(names, s.name) {
			out = append(out, s)
		}
	}
	return out
}

var topSettings = []setting{
	{"title", false, "The installation's name, as a Home Assistant dashboard's `title`: shown in the frame and in default banners. A [template](templates.md#page-level-texts) shows its result, live.", orTemplate(tStr)},
	{"alert", false, "Whether the pages follow LCARdS's alert mode (`input_select.lcards_alert_mode`): `follow` (the default) recolors them for a red, yellow, blue, gray or black alert; `ignore` keeps the theme's colors ([Alerts](alerts.md)).",
		map[string]any{"type": "string", "enum": []string{string(AlertFollow), string(AlertIgnore)}}},
	{"alert_overlay", false, "How the pages show an alert, with LCARdS's alert overlay card's settings: the alert symbol over the page, or in a band across it ([The overlay](alerts.md#the-overlay)). `false` turns it off.",
		map[string]any{"oneOf": []any{map[string]any{"enum": []any{false}}, map[string]any{"$ref": "#/definitions/alert_overlay"}}}},
	{"theme", false, "The pages' theme ([Themes](pages.md#themes)): a theme's name, `{ entity }` for an entity whose state is one, or a template that returns one: `[[[ … ]]]`, Jinja2 (`{{ … }}`), or text with tokens such as `{states.input_select.lcars_theme.state}`. Default: the server's default theme (`THEME`, the app's **Default theme**).", tTheme},
	{"variables", false, "Values the templates read as `variables.name` (`{variables.name}` in a token): any value, or a template whose result is the value ([Variables](pages.md#variables)).", tVariables},
	{"presets", false, "Your own [presets](presets.md): named sets of item settings.",
		map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": idRe.String()},
			"additionalProperties": map[string]any{"$ref": "#/definitions/preset"}}},
	{"controls", false, "The [controls](controls.md): buttons, by id, for pages and controls sections to use.",
		map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": idRe.String()},
			"additionalProperties": map[string]any{"$ref": "#/definitions/control"}}},
	{"panels", false, "Columns left of every page's sidebar, left to right: each a list of [sections](sections.md), or a second sidebar of `buttons` ([Panels](pages.md#panels)).",
		map[string]any{"type": "array", "items": map[string]any{"$ref": "#/definitions/panel"}}},
	{"sidebar", false, "The frame's sidebar, top to bottom, in place of a block for each page: buttons, as a sidebar panel's ([The sidebar](pages.md#the-sidebar)).",
		map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/button"}}},
	{"pages", false, "The [pages](pages.md), in nav order. Without `sidebar`, each has a block in the sidebar, and a site has as many as fit ([How many pages](pages.md#how-many-pages)).",
		map[string]any{"type": "array", "items": map[string]any{"$ref": "#/definitions/page"}}},
}

var pageSettings = []setting{
	{"path", true, "The page's address in its site, as a Home Assistant view's `path` (`/home/climate` in the site `home`). Lower-case letters, digits and `-`; not " + reservedList() + ".",
		map[string]any{"type": "string", "pattern": slugRe.String(), "not": map[string]any{"enum": reservedSlugs()}}},
	{"title", true, "Shown on the page's sidebar block and in its banner. A [template](templates.md#page-level-texts) shows its result, live.", orTemplate(tStr)},
	{"banner", false, "The large banner text. Default: the site name and title, drawn in capitals, `EXAMPLE • CLIMATE`. A [template](templates.md#page-level-texts) shows its result, live.", orTemplate(tStr)},
	{"screen", false, fmt.Sprintf("The console size the page is laid out for, in pixels: `1280x800`, from `%v` to `%v`. "+
		"In a window of another size the page is scaled to fit. Default: `%v`. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly.", MinScreen, MaxScreen, DefaultScreen),
		orTemplate(map[string]any{"type": "string", "pattern": screenRe.String()})},
	{"theme", false, "The page's theme, in place of the site's: a theme's name, `{ entity }` or a template ([Themes](pages.md#themes)).", tTheme},
	{"variables", false, "The page's own [variables](pages.md#variables), over its site's of the same names.", tVariables},
	{"quick_actions", false, "Control ids for the quick-action buttons under the banner ([Controls](controls.md)), or `{ control, show_name, show_state, state_content }` ([What a button shows](controls.md#what-a-button-shows)). Keep it to one or two.",
		map[string]any{"type": "array", "items": tCtlPlace}},
	{"columns", true, "Columns left to right; each is a list of [sections](sections.md) top to bottom, or `{ width, sections }` ([Column widths](pages.md#column-widths)).",
		map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"oneOf": []any{
			map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/section"}},
			map[string]any{"type": "object", "required": []string{"sections"}, "additionalProperties": false, "properties": map[string]any{
				"width": map[string]any{"description": "The least the column takes on its row before it wraps below: a number of pixels, or a length in px, rem, em or vh; default 400. A template reloads the page: use one sparingly.",
					"anyOf": []any{tLength, tTemplate}},
				"sections": map[string]any{"description": "Its sections, top to bottom.", "type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/section"}}}},
		}}}},
}

// orTemplate is t, or a template that gives one.
func orTemplate(t map[string]any) map[string]any {
	return map[string]any{"anyOf": []any{t, tTemplate}}
}

// buttonSettings are a sidebar's buttons' settings, a panel's or the
// frame's.
// tNavigate is a tap_action that links to a page: a panel button's or a
// picture's.
var tNavigate = map[string]any{"type": "object", "additionalProperties": false, "required": []string{"action"}, "properties": map[string]any{
	"action":          tEnum([]string{"navigate", "none"}),
	"navigation_path": orTemplate(map[string]any{"type": "string", "pattern": `^/[a-z0-9][a-z0-9-]*$`})}}

var buttonSettings = []setting{
	{"control", false, "A [control](controls.md) id: the button presses it and shows its name, and its state if the control says so.", tCtlRef},
	{"tap_action", false, "A link to a page, as Home Assistant's and LCARdS's: `{ action: navigate, navigation_path: /climate }`. The button is lit on that page. A `navigation_path` [template](templates.md#layout-settings) swaps the button, live.", tNavigate},
	{"entity", false, "An entity whose state the button shows, as a control button shows its own; pressing it does nothing ([Entity buttons](pages.md#entity-buttons)). Or a [template](templates.md#an-entity-written-as-a-template) that names one.",
		orTemplate(map[string]any{"type": "string", "pattern": entityRe.String()})},
	{"states", false, "An entity button: words for its states, as an item's: `{ on: Motion, off: Clear }`; default the state, its `_` as spaces.",
		map[string]any{"type": "object", "additionalProperties": tStr}},
	{"name", false, "The button's text; for a page link, default the page's title, and for an entity button the entity's friendly name. A button with no control, page link or entity shows only its name. A [template](templates.md) shows its result, live.", orTemplate(tStr)},
	{"short_name", false, "A page link's, label's or entity button's short form, shown in place of its name whenever it is set, for a name too long for its place; screen readers still get the name ([Short names](controls.md#short-names)). A control button shows its control's. A [template](templates.md) shows its result, live.", orTemplate(tStr)},
	{"color", false, "A page link or label's [color](colors.md); default the sidebar blocks' colors in turn. A control button: its colors here, as the control's `color`; default the control's. An entity button: its colors, as a control's `color`; off, default the sidebar blocks' colors in turn.", tCtlColor},
	{"text_color", false, "A page link or label's text [color](colors.md); default the theme's. A control or entity button: its text colors, as a control's `text_color`; default the control's.", tCtlColor},
	{"show_name", false, "A control or entity button: `false` hides its name here; default the control's ([What a button shows](controls.md#what-a-button-shows)), and an entity button's shown.", tBool},
	{"show_state", false, "A control or entity button: `true` shows its state here, `false` hides it; default the control's, and an entity button's shown.", tBool},
	{"state_content", false, "A control or entity button: what its state shows here; default the control's, and an entity button's state.", tStateContent},
}

// sectionKindDocs say what each section kind shows.
var sectionKindDocs = map[string]string{
	KindCells:    "labeled state pills",
	KindBars:     "horizontal bar rows",
	KindMeters:   "segmented vertical meters",
	KindReadouts: "a stacked readout panel",
	KindCascade:  "a data cascade, 3 cells per column",
	KindControls: "a bezel of toggle pills",
	KindChart:    "a [chart](charts.md) of its sources",
	KindSlider:   "an LCARdS [slider](sliders.md) that shows and sets an entity's value",
	KindPicture:  "an image file, bare or in a frame ([Pictures](pictures.md))",
	KindWeather:  "a weather entity's conditions over a planet, as a sensor scan ([Weather](weather.md))",
}

var sectionSettings = []setting{
	{"type", true, "What the section shows: " + strings.Join(quoteAll(SectionKinds), ", ") + ". A card copied from LCARdS may keep its own: `custom:lcards-chart` is `chart`, `custom:lcards-slider` is `slider`.",
		map[string]any{"enum": append(append([]string{}, SectionKinds...), "custom:lcards-chart", "custom:lcards-slider")}},
	{"heading", false, "The section's title: a text bar, or for `controls` the bezel's top piece, and for a `picture` in the image frame the frame's title. A [template](templates.md#page-level-texts) shows its result, live (in a picture's frame, the result when the page loads).", orTemplate(tStr)},
	{"items", false, "Every type but `controls`, `chart`, `slider` and `picture`: the readouts, each naming an entity ([Items](items.md)).",
		map[string]any{"type": "array", "minItems": 1}},
	{"groups", false, "`controls`: lists of control ids, one list per bezel piece (below); an id may be `{ control, show_name, show_state, state_content }` ([What a button shows](controls.md#what-a-button-shows)).",
		map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "array", "minItems": 1, "items": tCtlPlace}}},
	{"columns", false, "`cells` and `controls`: the pill grid's columns, as Home Assistant's grid card's: `1` for wide rows, `2` (the default) or `3` for a dense array. Which ends of each pill are rounded: [Pill corners](sections.md#pill-corners).",
		map[string]any{"enum": []int{1, 2, 3}}},
	{"color", false, "`controls`: the bezel [color](colors.md); `readouts`: the readout shell color. A [template](templates.md#page-level-texts) shows its result, live.", tColorT},
}

// chartSettings are a chart section's own settings ([Charts](charts.md)),
// LCARdS's chart card's.
var chartSettings = []setting{
	{"chart_type", false, "What the chart draws: " + strings.Join(quoteAll(chart.Types), ", ") + "; default `line`.", tEnum(chart.Types)},
	{"graph_span", false, "How much time it shows, up to now: `30min`, `6h`, `2d`, `1w`; default `24h`.", tDur},
	{"refresh", false, "How often the chart is drawn again: `30s`, `2min`, `0.5s`; any time more than nothing, up to `1d`. A chart over time is drawn again this often (default about a pixel's worth of its `graph_span`, from 15 seconds to 5 minutes); a pie, donut or gauge, drawn again as its entities change, at most this often (default at once). A [template](templates.md#where-they-go) takes effect at its next drawing. A short one costs the server a drawing, and each console showing the chart a redraw, that often ([Refresh](charts.md#refresh)).", orTemplate(tDur)},
	{"height", false, "The chart's height, axes and legend included: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default `12rem`. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly.", orTemplate(tLength)},
	{"yaxis", false, "The value axes, each `{ id, show, opposite, min, max, decimals }`; sources pick one with `yaxis_id`, or use the first. One axis needs no `id`. `opposite: true` puts an axis on the right ([Value axes](charts.md#value-axes)). `min` and `max` may be templates.",
		map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": false,
			"properties": map[string]any{"id": tStr, "show": tBool, "opposite": tBool, "min": orTemplate(tNumber), "max": orTemplate(tNumber),
				"decimals": map[string]any{"type": "integer", "minimum": 0, "maximum": 6}}}}},
	{"state_bands", false, "Shade an entity's states behind the series, each `{ entity, attribute, states, min_duration, color, opacity, label }`; default its active states at 0.2 ([State bands](charts.md#state-bands)).",
		map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"entity"},
			"properties": map[string]any{"entity": tStr, "attribute": tStr,
				"states":       map[string]any{"oneOf": []any{tStr, tStrList}},
				"min_duration": tDur,
				"color":        map[string]any{"oneOf": []any{tColor, map[string]any{"type": "object", "additionalProperties": tColor}}},
				"opacity":      map[string]any{"type": "number", "minimum": 0, "maximum": 1},
				"label":        tBool}}}},
	{"style", false, "How it looks: [below](#style).", map[string]any{"$ref": "#/definitions/chart_style"}},
	{"sources", true, "What it shows: [below](#sources).", map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/source"}}},
}

// sliderSettings are a slider section's own settings ([Sliders](sliders.md)),
// LCARdS's slider card's.
var sliderSettings = []setting{
	{"entity", true, "The entity it shows and sets: a light's brightness, a cover's position, a fan's speed, a climate's or water heater's temperature, a media player's volume, a humidifier's humidity, a valve's position, an `input_number` or a `number`. Any other number, a sensor's say, it only shows. Or a [template](templates.md#an-entity-written-as-a-template) that names one.",
		orTemplate(map[string]any{"type": "string", "pattern": entityRe.String()})},
	{"preset", false, "LCARdS's look for it: " + strings.Join(quoteAll(SliderPresets), ", ") + " ([Presets](sliders.md#presets)).", tEnum(SliderPresets)},
	{"component", false, "The drawing, when no preset sets it: " + strings.Join(quoteAll(SliderComponents), ", ") + "; default `default`.", tEnum(SliderComponents)},
	{"height", false, "The slider's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default `5rem`, `3rem` for a row of pills, `14rem` for a ring and `18rem` for an upright slider. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly.", orTemplate(tLength)},
	{"refresh", false, "The shortest gap between the slider's redraws as its entity, or one its settings read, changes: `1s`, `30s`; any time more than nothing, up to `1d`; default none, a redraw for each change. The latest change shows once the gap ends; dragging the slider draws it as often as before. A [template](templates.md#where-they-go) takes effect at the next redraw.", orTemplate(tDur)},
	{"width", false, "The slider's width, in the same units as `height`; default its column's, or `8rem` for an upright slider. It never grows past its column. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly.", orTemplate(tLength)},
	{"control", false, "What it sets and how: [below](#control).", map[string]any{"$ref": "#/definitions/slider_control"}},
	{"style", false, "LCARdS's slider style, as its card takes it: the track, pills, gauge, ring, borders, colors, ranges and markers. Duotronic LCARS passes it to LCARdS, which checks it. A marker or band can follow another entity: [Markers that follow other entities](sliders.md#markers-that-follow-other-entities). Its Jinja2 is rendered by Home Assistant ([Templates](templates.md#templates-in-drawings)).", map[string]any{"type": "object"}},
	{"text", false, "LCARdS's text fields: the name and value labels, where they go and how they look, and fields of your own. Its Jinja2 is rendered by Home Assistant ([Templates](templates.md#templates-in-drawings)).", map[string]any{"type": "object"}},
	{"ranges_attribute", false, "The attribute LCARdS compares with a style's `above`, `below` and `between` ranges; default the state. `brightness_pct` is a light's brightness, 0–100.", tStr},
	{"state_attribute", false, "The attribute whose value picks a style's state color, before the state.", tStr},
}

// pictureSettings are a picture section's own settings ([Pictures](pictures.md)),
// Home Assistant's picture card's where it has them.
var pictureSettings = []setting{
	{"image", false, "The image: a file in the `" + ImageDir + "` folder beside the site file, like `deck-plan.svg` or `plans/deck.svg`, or in Home Assistant's `www` folder, like `/local/deck-plan.svg`. SVG, PNG, JPEG, GIF or WebP, up to 4 MB.", tStr},
	{"image_entity", false, "Instead of `image`, an `image`, `camera` or `person` entity whose picture it shows, as Home Assistant does: an image entity's and a person's when it changes, a camera's every 10 seconds.", map[string]any{"type": "string", "pattern": `^(image|camera|person)\.[a-z0-9_]+$`}},
	{"alt_text", false, "What the image shows, for a screen reader; without it the picture is decoration.", tStr},
	{"frame", false, "What is drawn round it: `none` (the default), `picture` (the image frame, the `heading` its title) or `bracket` (a bracket on each side).", tEnum(PictureFrames)},
	{"height", false, "The picture's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; the image fits it as `fit_mode` says. Default the image's own shape at the picture's width. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly.", orTemplate(tLength)},
	{"width", false, "The picture's width, in the same units as `height`; default its column's. It never grows past its column. A [template](templates.md#layout-settings) reloads the pages it lays out: use one sparingly.", orTemplate(tLength)},
	{"fit_mode", false, "With a `height`, as Home Assistant's picture cards take it: `contain` shows the whole image (the default), `cover` fills the box and crops the image, `fill` stretches the image to the box.", tEnum(PictureFits)},
	{"inline", false, "`true` draws an SVG from the `" + ImageDir + "` folder in the page, where it takes the theme's colors: `currentColor` and `var(--…)` in its styles ([Theme colors](#theme-colors)). Up to 256 KB.", tBool},
	{"tap_action", false, "A press opens a page, as Home Assistant's: `{ action: navigate, navigation_path: /engineering }`; or `{ action: none }`, the default. A `navigation_path` [template](templates.md#layout-settings) swaps the link, live.", tNavigate},
}

// weatherSettings are a weather section's own settings ([Weather](weather.md)).
var weatherSettings = []setting{
	{"entity", true, "The `weather` entity whose conditions it shows, like `weather.home`.",
		map[string]any{"type": "string", "pattern": `^weather\.[a-z0-9_]+$`}},
	{"show", false, "The parts it shows, of " + strings.Join(quoteAll(WeatherParts), ", ") + "; default all of them, `alert` when it has one. They show in that order, whatever order they are written in.",
		map[string]any{"type": "array", "minItems": 1, "uniqueItems": true, "items": tEnum(WeatherParts)}},
	{"condition", false, "How the condition shows: `icon` draws it on the planet (clouds, rain, snow, lightning …), `word` writes it under the planet, `both` (the default) does both.", tEnum(WeatherConditions)},
	{"layout", false, "How it is laid out ([Layouts](#layouts)): `scan` (the default) the planet with its readouts beside it, or below it in a narrow column; `compact` a small planet with the temperature and condition beside it, for a narrow column; `profile` the planet's edge seen from low orbit, with the temperature and humidity as gauges beside it; `frame` the planet between two LCARS brackets, the humidity on the left one's scale and the temperature on the right one's, between today's low and high.", tEnum(WeatherLayouts)},
	{"height", false, "The `profile` layout's picture's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default 3/8 of the picture's width. A taller picture shows more of the planet below its edge, up to as tall as it is wide ([Layouts](#layouts)).", tLength},
	{"animate", false, "Whether the clouds move over the planet, and a storm's lightning flashes ([Animation](#animation)); default `true`. `false` keeps the planet still, for the slowest consoles.", tBool},
	{"clouds", false, "The planet's clouds ([Clouds](#clouds)): `live` (the default) the whole Earth's, as weather satellites saw them a few hours ago, from a map the server fetches from Cloudy Marble; `conditions` clouds made up to look like the weather at the place, with nothing fetched.", tEnum(WeatherClouds)},
	{"alert", false, "The entity its alert follows, and how to read it: [below](#the-alert).", map[string]any{"$ref": "#/definitions/weather_alert"}},
	{"latitude", false, "With `longitude`, the place the planet is turned to, with a reticle on it, in degrees, north positive; default Home Assistant's home ([The planet's view](#the-planets-view)).", map[string]any{"type": "number", "minimum": -90, "maximum": 90}},
	{"longitude", false, "With `latitude`, east positive.", map[string]any{"type": "number", "minimum": -180, "maximum": 180}},
}

// weatherAlertSettings are a weather section's alert's settings.
var weatherAlertSettings = []setting{
	{"entity", true, "A sensor or binary sensor that says whether there is an alert: its state `off`, `none` or `0` is none, `unknown` or `unavailable` shows `----`, any other an alert.",
		map[string]any{"type": "string", "pattern": entityRe.String()}},
	{"severity_attribute", false, "The attribute that gives the alert's severity, or a path into one ([Alerts inside an attribute](#alerts-inside-an-attribute)); default its state. `minor`, `moderate`, `severe` or `extreme`, or Meteoalarm's `green`, `yellow`, `orange` or `red`, anywhere in it set the level; an alert whose severity names none is `moderate`.", tStr},
	{"title_attribute", false, "The attribute whose text names the alert, like `Wind Advisory`, shown beside its level, or a path into one; default none.", tStr},
}

// sliderControlSettings are a slider's control settings, LCARdS's.
var sliderControlSettings = []setting{
	{"min", false, "The low end; default the attribute's (0 for a percentage). May be a template.", orTemplate(tNumber)},
	{"max", false, "The high end; default the attribute's (100 for a percentage). May be a template.", orTemplate(tNumber)},
	{"step", false, "The step between values; default the attribute's. May be a template.", orTemplate(map[string]any{"type": "number", "exclusiveMinimum": 0})},
	{"attribute", false, "The attribute it shows and sets; default the domain's: a light's `brightness`, a cover's `current_position` … Also settable: a light's `color_temp_kelvin`, a cover's `current_tilt_position`, a climate's `target_temp_low`, `target_temp_high` and `humidity`. Any other attribute is shown, not set.", tStr},
	{"locked", false, "`true`: it only shows the value. Default `false` when it can set its attribute. May be a template.", orTemplate(tBool)},
	{"live_update", false, "The entity follows the slider while it is dragged, at most five times a second, not only when it is let go. Default `true` for a light, `false` for anything else.", tBool},
	{"invert_value", false, "`true` swaps the ends: the slider's low end sets the high value.", tBool},
}

// styleSettings are the part of LCARdS's chart style Duotronic LCARS takes.
var styleSettings = []setting{
	{"thresholds", false, "Lines across the chart at values, each `{ value, label, color, dash }`; default color the alert red. `value`, `label` and `color` may be templates.",
		map[string]any{"type": "array", "items": map[string]any{"type": "object", "required": []string{"value"}, "additionalProperties": false,
			"properties": map[string]any{"value": orTemplate(tNumber), "label": orTemplate(tStr), "color": tColorT, "dash": tBool}}}},
	{"zero_line", false, "`true` draws a dashed line at 0.", tBool},
	{"legend", false, "`{ show }`: each series' name, color and latest value; default shown when there are two or more, and on a pie, donut or polar area.",
		map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"show": tBool}}},
	{"gauge", false, "`gauge` and `radialBar`: `{ start_angle, end_angle, min, max }`, and for `radialBar` `{ hollow, total, percent }`. The arc runs clockwise from `start_angle` to `end_angle`, degrees from the top, -360–360; default `-135` to `135` on a gauge, `-90` to `90` on a radial bar. The range runs `min` to `max`; default 0 to 100. `hollow` is a radial bar's empty middle, percent of the radius, 0–95; default `65`. `total: true` shows the sum of the rings in the middle; `percent: true` shows each value as a percentage of the range, rounded ([Gauges](charts.md#gauges)).",
		map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"start_angle": map[string]any{"type": "number", "minimum": -360, "maximum": 360},
			"end_angle":   map[string]any{"type": "number", "minimum": -360, "maximum": 360},
			"min":         tNumber, "max": tNumber,
			"hollow": map[string]any{"type": "number", "minimum": 0, "maximum": 95},
			"total":  tBool, "percent": tBool}}},
	{"radar", false, "`radar`: `{ min, max }`, the scale every spoke shares; default 0 to just above the highest value.",
		map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"min": tNumber, "max": tNumber}}},
}

// sourceSettings are a chart source's settings, LCARdS's.
var sourceSettings = []setting{
	{"entity", true, "The Home Assistant entity id, like `sensor.outside_temp`, or a [template](templates.md#an-entity-written-as-a-template) that names one.",
		orTemplate(map[string]any{"type": "string", "pattern": entityRe.String()})},
	{"preset", false, "One [preset](presets.md) name, or a list applied in order; a preset's `name`, `unit`, `float_precision`, `color` and `states` apply.",
		map[string]any{"oneOf": []any{tStr, tStrList}}},
	{"name", false, "Its name in the legend and labels, drawn in capitals; default the entity's friendly name.", orTemplate(tStr)},
	{"unit", false, "Its unit; default the entity's.", orTemplate(tStr)},
	{"float_precision", false, "Decimal places, 0–6.", orTemplate(map[string]any{"type": "integer", "minimum": 0, "maximum": 6})},
	{"color", false, "Its [color](colors.md); default the next chart color; on a `rangeBar`, every active state's.", tColorT},
	{"type", false, "Draw it as " + strings.Join(quoteAll(chart.SeriesTypes), ", ") + "; default the chart's `chart_type`.", tEnum(chart.SeriesTypes)},
	{"curve", false, "The line: " + strings.Join(quoteAll(chart.Curves), ", ") + "; default `smooth`.", tEnum(chart.Curves)},
	{"stroke_width", false, "Line width, 0–20; default 2.", map[string]any{"type": "number", "minimum": 0, "maximum": 20}},
	{"stroke_dash", false, "Dash length, 0–20; default 0, a solid line.", map[string]any{"type": "number", "minimum": 0, "maximum": 20}},
	{"opacity", false, "Fill opacity, 0–1; default 0.7.", map[string]any{"type": "number", "minimum": 0, "maximum": 1}},
	{"statistics", false, "Plot long-term statistics: `{ type, period }`, type " + strings.Join(quoteAll(chart.StatTypes), ", ") +
		" (default `mean`), period " + strings.Join(quoteAll(chart.StatPeriods), ", ") + " (default `hour`).",
		map[string]any{"type": "object", "additionalProperties": false,
			"properties": map[string]any{"type": tEnum(chart.StatTypes), "period": tEnum(chart.StatPeriods)}}},
	{"group_by", false, "Combine readings into time buckets: `{ duration, func, fill }`, func " + strings.Join(quoteAll(chart.GroupFuncs), ", ") +
		" (default `avg`; `minmax`, `ohlc` and `box` are for `rangeArea`, `candlestick` and `boxPlot`), fill " + strings.Join(quoteAll(chart.GroupFills), ", ") + " (default `last`).",
		map[string]any{"type": "object", "required": []string{"duration"}, "additionalProperties": false,
			"properties": map[string]any{"duration": tDur, "func": tEnum(chart.GroupFuncs), "fill": tEnum(chart.GroupFills)}}},
	{"states", false, "`rangeBar`: the states to draw, a list of exact states and `active`, `inactive`, `unavailable`, `above:N`, `between:N:M`; default every state. A mapping gives the words on their bars too, drawn in capitals: `{ on: Open, off: Closed }`.",
		map[string]any{"oneOf": []any{tStr, tStrList, map[string]any{"type": "object", "additionalProperties": tStr}}}},
	{"min_duration", false, "`rangeBar`: states shorter than this join the one before, like `10min`.", tDur},
	{"yaxis_id", false, "Plot it on the `yaxis` with this `id`; default the first.", tStr},
	{"path", false, "`sunburst`: the rings it sits in, from the middle out, like `[Deck 1, Bridge]`.", tStrList},
	{"feeds", false, "`sankey`: the box it supplies, like `House` (a supply, drawn on the left).", tStr},
	{"part_of", false, "`sankey`: the box it is part of, like `Kitchen`.", tStr},
}

var itemSettings = []setting{
	{"entity", true, "The Home Assistant entity id, like `sensor.outside_temp`, or a [template](templates.md#an-entity-written-as-a-template) that names one.",
		orTemplate(map[string]any{"type": "string", "pattern": entityRe.String()})},
	{"preset", false, "One [preset](presets.md) name, or a list applied in order.",
		map[string]any{"oneOf": []any{tStr, tStrList}}},
	{"name", false, "The caption, as in Home Assistant and LCARdS.", tStr},
	{"short_name", false, "A short form shown in place of the name whenever it is set, for a name too long for its place; screen readers still get the name, or without one the entity's friendly name ([Short names](controls.md#short-names)).", tStr},
	{"unit", false, "Appended to the value; write `\" ms\"` for a space.", tStr},
	{"float_precision", false, "Decimal places, 0–6, as LCARdS's chart sources take them. On cells, unset shows the raw state.",
		orTemplate(map[string]any{"type": "integer", "minimum": 0, "maximum": 6})},
	{"min", false, "The bottom of the scale; default 0.", orTemplate(tNumber)},
	{"max", false, "The top of the scale. Required (directly or from a preset) on bars and meters; on a readout, it colors a number ([Readouts of any state](#readouts-of-any-state)).", orTemplate(tNumber)},
	{"segment_count", false, "Meter segments, 2–64; default 16.",
		orTemplate(map[string]any{"type": "integer", "minimum": 2, "maximum": 64})},
	{"segments", false, "Colors by value, as Home Assistant's gauge card takes them: a list of `{ from, color }`, each [color](colors.md) from its value up to the next one's; default the theme's level colors, spread from `min` to `max`.",
		map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "object", "required": []string{"from", "color"}, "additionalProperties": false,
			"properties": map[string]any{"from": orTemplate(tNumber), "color": tColorT}}}},
	{"color", false, "The bar's [color](colors.md).", tColorT},
	{"states", false, "Display words for states, written in their own case and drawn in capitals: `{ on: Open, off: Closed }`.",
		map[string]any{"type": "object", "additionalProperties": tStr}},
	{"animations", false, "LCARdS's [animations](items.md#animations), each played while its condition holds: `[{ trigger: on_entity_change, preset: blink, while: { state: \"on\" } }]`. They move the value; its colors stay.",
		map[string]any{"type": "array", "items": map[string]any{"$ref": "#/definitions/animation"}}},
	{"rounded", false, "Which ends of its pill are rounded: `both`, `none`, `left` or `right`. Default: an end beside another pill in its row is square, the others are rounded or square at random, and a pill alone is rounded at both ([Pill corners](sections.md#pill-corners)).",
		tEnum(PillRounded)},
}

// animationSettings are an item's animation's, LCARdS's.
var animationSettings = []setting{
	{"preset", true, "What it does, as LCARdS's preset of the name: `blink` (fades to 30% and back, 1.2 s each way), `strobe` (to nothing and back, 0.1 s each way) or `pulse` (grows a little and brightens, 1.2 s each way).",
		tEnum(AnimationPresets)},
	{"trigger", false, "When it plays: `on_load` (the default) always; `on_entity_change` while `while` holds.",
		tEnum([]string{"on_load", "on_entity_change"})},
	{"while", false, "With `on_entity_change`: the condition on the item's entity it plays while ([Animations](items.md#animations)), or a [template](templates.md) that gives true or false.",
		orTemplate(map[string]any{"$ref": "#/definitions/animation_while"})},
	{"duration", false, "Milliseconds each way; default the preset's.", map[string]any{"type": "number", "exclusiveMinimum": 0}},
	{"loop", false, "`true`, LCARdS's default: it loops while it plays.", map[string]any{"enum": []any{true}}},
	{"essential_motion", false, "`true` plays it even on a device set to reduce motion, which otherwise stills it, as in LCARdS. Only for motion that carries meaning.", tBool},
	{"entity", false, "The entity it watches: the item's own, the default.", tStr},
	{"enabled", false, "`false` keeps the entry but never plays it.", tBool},
	{"id", false, "A name for the entry.", tStr},
}

// whileSettings are LCARdS's while: state and not_state alone, the number
// bounds combined.
var whileSettings = []setting{
	{"state", false, "Play while the state is this text (`\"on\"`, `unavailable`).", tStr},
	{"not_state", false, "Play while the state is anything but this text.", tStr},
	{"above", false, "Play while the value is more than this.", tNumber},
	{"at_least", false, "Play while the value is this or more.", tNumber},
	{"below", false, "Play while the value is less than this.", tNumber},
	{"at_most", false, "Play while the value is this or less.", tNumber},
}

// overlaySettings are LCARdS's alert overlay card's settings the consoles
// take, for every condition or for one.
var overlaySettings = []setting{
	{"dismiss_mode", false, "What a dismiss does: `dismiss` (the default) hides the alert on this screen until the mode changes; `reset` also clears it everywhere (back to green alert); `auto-dismiss` and `auto-reset` do the same after `auto_dismiss_seconds`, or at a tap.",
		orTemplate(tEnum([]string{"dismiss", "reset", "auto-dismiss", "auto-reset"}))},
	{"auto_dismiss_seconds", false, "Seconds before an auto mode dismisses the alert, at least 1. Without it, an auto mode waits for a tap.",
		orTemplate(map[string]any{"type": "integer", "minimum": 1})},
	{"display", false, "`overlay` (the default): the symbol over the page, dimmed, which a tap anywhere outside the symbol dismisses. `band`: a band of dashes across the page with the symbol in the middle, which leaves the page usable; a tap on the symbol dismisses it.",
		orTemplate(tEnum([]string{"overlay", "band"}))},
	{"band", false, "The band's `position`, `height` and `emblem` ([The band](alerts.md#the-band)).", map[string]any{"$ref": "#/definitions/alert_band"}},
	{"alert_button", false, "The symbol's text: `text: { alert_text: { content: … }, sub_text: { content: … } }`. Their defaults are `Alert` and `Condition: red` (and so on), and the symbol draws them in capitals; either may be a template, such as `{{ states('input_text.lcards_alert_message') }}`, LCARdS's alert message helper.",
		map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"text": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
				"alert_text": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"content": tStr}},
				"sub_text":   map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"content": tStr}},
			}}}}},
}

// overlayCardSettings are the overlay's own: overlaySettings and its
// conditions.
var overlayCardSettings = append(append([]setting{}, overlaySettings...),
	setting{"conditions", false, "A condition's own settings, by its mode (`red_alert`, `yellow_alert`, `blue_alert`, `gray_alert`, `black_alert`): any of the settings above but `conditions`, over the overlay's.",
		map[string]any{"type": "object", "additionalProperties": false, "properties": func() map[string]any {
			p := map[string]any{}
			for _, m := range []string{"red_alert", "yellow_alert", "blue_alert", "gray_alert", "black_alert"} {
				p[m] = map[string]any{"$ref": "#/definitions/alert_condition"}
			}
			return p
		}()}})

var alertBandSettings = []setting{
	{"position", false, "Where the band's middle is: `top`, `center` (the default), `bottom`, or a percentage of the screen's height (`75%`). At the top or bottom, the symbol is kept 16px from the edge.",
		orTemplate(map[string]any{"type": "string", "pattern": `^(top|center|bottom|(100|[1-9]?[0-9])%)$`})},
	{"height", false, "The dashes' height in px (`48px`); 32px by default. The symbol is four times as tall.",
		orTemplate(map[string]any{"type": "string", "pattern": `^[1-9][0-9]{0,2}(px)?$`})},
	{"emblem", false, "`false` leaves the symbol out: just the dashes, which only the timer or a change of mode clears.", orTemplate(tBool)},
}

var controlSettings = []setting{
	{"name", true, "The button text, as in Home Assistant and LCARdS.", tStr},
	{"short_name", false, "A short form the button shows in place of the name whenever it is set, for a name too long for it; screen readers still get the name ([Short names](#short-names)).", tStr},
	{"entity", true, "The entity whose state lights it, and that a toggle acts on; or a [template](templates.md#an-entity-written-as-a-template) that names one.", orTemplate(map[string]any{"type": "string", "pattern": entityRe.String()})},
	{"tap_action", false, "What a press does, as Home Assistant's and LCARdS's `tap_action`: `toggle` (the default), `perform-action` or `none` ([Pressing](#pressing)). A `perform-action`'s settings may be [templates](#templates-in-an-action). `confirmation` asks before it acts ([Asking first](#asking-first)).",
		map[string]any{"$ref": "#/definitions/tap_action"}},
	{"state_classification", false, "When it is lit, as LCARdS's: `{ active, inactive, else }` ([Lit or not](#lit-or-not)); or `{ active: … }`, a [template](templates.md) that gives true or false.",
		map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"active": map[string]any{"anyOf": []any{tStrList, tTemplate}}, "inactive": tStrList, "else": tEnum([]string{"active", "inactive"})}}},
	{"show_name", false, "`false` hides the name, as Home Assistant's button card; default `true` ([What a button shows](#what-a-button-shows)).", tBool},
	{"show_state", false, "`true` shows the state after the name, as Home Assistant's button card; default `false`, or `true` with `state_content`.", tBool},
	{"state_content", false, "What the state shows, as Home Assistant's tile card: `state` (ON or OFF) or an attribute's name, such as `brightness`, or a list of them; default `state`.", tStateContent},
	{"color", false, "Its [color](colors.md) when lit, as Home Assistant's tile card's `color`; or its colors in each state, as LCARdS's state map: `{ active: red, inactive: gray, unavailable: black }`. Default the theme's ([Colors](#colors)).", tCtlColor},
	{"text_color", false, "Its text [color](colors.md): one color for every state, or `{ active, inactive, unavailable }`, as LCARdS's. Default the theme's.", tCtlColor},
}

// placeSettings are a control's settings in a place: a page's controls or
// a controls section's group.
var placeSettings = []setting{
	{"control", true, "The [control](controls.md) id.", tCtlRef},
	{"show_name", false, "`false` hides its name here; default the control's.", tBool},
	{"show_state", false, "`true` shows its state here, `false` hides it; default the control's.", tBool},
	{"state_content", false, "What its state shows here; default the control's.", tStateContent},
	{"color", false, "Its colors here, as the control's `color`; default the control's.", tCtlColor},
	{"text_color", false, "Its text colors here, as the control's `text_color`; default the control's.", tCtlColor},
	{"rounded", false, "In a controls section: which ends of its pill are rounded, `both`, `none`, `left` or `right`; default as a cell's ([Pill corners](sections.md#pill-corners)). Not in a page's `quick_actions`, which are rounded at both ends.", tEnum(PillRounded)},
}

// SchemaJSON returns the site file's JSON Schema (draft-07, which YAML editor
// extensions support), indented, with a trailing newline.
func SchemaJSON() []byte {
	itemProps := props(itemSettings)
	itemDef := func(names []string) map[string]any {
		p := map[string]any{"entity": itemProps["entity"], "preset": itemProps["preset"]}
		for _, n := range names {
			p[n] = itemProps[n]
		}
		return map[string]any{"type": "object", "required": []string{"entity"}, "properties": p, "additionalProperties": false}
	}
	presetProps := map[string]any{}
	for name, p := range itemProps {
		if name != "entity" && name != "preset" {
			presetProps[name] = p
		}
	}

	defs := map[string]any{
		"page":          object(pageSettings),
		"control":       object(controlSettings),
		"control_place": object(placeSettings),
		"tap_action": map[string]any{
			"description": "What pressing the control does.",
			"type":        "object", "additionalProperties": false, "required": []string{"action"},
			"properties": map[string]any{
				"action":         tEnum([]string{"toggle", "perform-action", "none"}),
				"perform_action": orTemplate(map[string]any{"type": "string", "pattern": `^[a-z0-9_]+\.[a-z0-9_]+$`, "description": "perform-action: the action, domain.action"}),
				"data":           map[string]any{"type": "object", "description": "perform-action: the action's data; any value may be a template, worked out at the press"},
				"target": map[string]any{"type": "object", "additionalProperties": false, "description": "perform-action: what it acts on; any id may be a template, worked out at the press",
					"properties": map[string]any{"entity_id": map[string]any{"oneOf": []any{tStr, tStrList}}, "device_id": map[string]any{"oneOf": []any{tStr, tStrList}},
						"area_id": map[string]any{"oneOf": []any{tStr, tStrList}}, "floor_id": map[string]any{"oneOf": []any{tStr, tStrList}}, "label_id": map[string]any{"oneOf": []any{tStr, tStrList}}}},
				"confirmation": map[string]any{"description": "Ask before acting, as Home Assistant's: true, or { text, exemptions: [{ user }] }",
					"oneOf": []any{tBool, map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
						"text": map[string]any{"type": "string", "minLength": 1, "description": "the question; by default it names the action"},
						"exemptions": map[string]any{"type": "array", "minItems": 1, "description": "the Home Assistant users not asked",
							"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"user"},
								"properties": map[string]any{"user": map[string]any{"type": "string", "minLength": 1, "description": "a Home Assistant user's id"}}}},
					}}}},
			}},
		"button": object(buttonSettings),
		"panel": map[string]any{
			"description": "A list of sections, or a sidebar: a mapping with buttons.",
			"oneOf": []any{
				map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/section"}},
				map[string]any{"type": "object", "required": []string{"buttons"}, "additionalProperties": false,
					"properties": map[string]any{"buttons": map[string]any{
						"description": "The sidebar's buttons, top to bottom.",
						"type":        "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/button"}}}},
			}},
		"preset": map[string]any{"type": "object", "properties": presetProps, "additionalProperties": false,
			"description": "Item settings, applied wherever the preset is used; settings that don't apply to an item's section kind are ignored."},
		"color": map[string]any{
			"description": "A palette name, var(--name) or #hex.",
			"anyOf": []any{
				map[string]any{"enum": Palette},
				map[string]any{"type": "string", "pattern": cssVarRe.String()},
				map[string]any{"type": "string", "pattern": hexRe.String()},
			}},
	}

	// A section: the shared settings, then per kind the settings it takes and
	// the item settings its items take.
	// style is a chart's or a slider's (below); height is shared, and so is
	// width
	section := object(append(append(append(append([]setting{}, sectionSettings...), without(chartSettings, "style")...),
		without(sliderSettings, "style", "height")...), without(pictureSettings, "height", "width")...))
	for k, v := range props(without(weatherSettings, "entity")) {
		section["properties"].(map[string]any)[k] = v
	}
	section["additionalProperties"] = true                    // narrowed per kind below
	section["required"] = object(sectionSettings)["required"] // a chart's are in the per-kind part
	defs["source"] = object(sourceSettings)
	defs["chart_style"] = object(styleSettings)
	defs["slider_control"] = object(sliderControlSettings)
	defs["weather_alert"] = object(weatherAlertSettings)
	defs["alert_overlay"] = object(overlayCardSettings)
	defs["alert_condition"] = object(overlaySettings)
	defs["alert_band"] = object(alertBandSettings)
	defs["animation"] = object(animationSettings)
	defs["animation_while"] = object(whileSettings)
	var perKind []any
	for _, k := range SectionKinds {
		allowed := map[string]any{"type": true}
		for _, f := range sectionFields[k] {
			allowed[f] = true
		}
		then := map[string]any{"properties": allowed, "additionalProperties": false}
		switch k {
		case KindControls:
			then["required"] = []string{"groups"}
		case KindChart:
			then["required"] = []string{"sources"}
			allowed["style"] = map[string]any{"$ref": "#/definitions/chart_style"}
		case KindSlider:
			then["required"] = []string{"entity"}
			allowed["style"] = map[string]any{"type": "object"}
		case KindPicture:
			then["oneOf"] = []any{map[string]any{"required": []string{"image"}}, map[string]any{"required": []string{"image_entity"}}}
		case KindWeather:
			then["required"] = []string{"entity"}
			allowed["entity"] = props(weatherSettings)["entity"]
		default:
			defs["item_"+k] = itemDef(itemFields[k])
			allowed["items"] = map[string]any{"items": map[string]any{"$ref": "#/definitions/item_" + k}}
			then["required"] = []string{"items"}
		}
		perKind = append(perKind, map[string]any{
			"if":   map[string]any{"properties": map[string]any{"type": map[string]any{"enum": sectionTypeNames(k)}}, "required": []string{"type"}},
			"then": then,
		})
	}
	section["allOf"] = perKind
	defs["section"] = section

	root := object(topSettings)
	// Any setting, and any item of a list, may be a structural template
	// (structure.go): the site is built from its result.
	defs["template"] = tTemplate
	allowTemplates(root, map[uintptr]bool{})
	for _, d := range defs {
		allowTemplates(d, map[uintptr]bool{})
	}
	root["$schema"] = "http://json-schema.org/draft-07/schema#"
	root["$id"] = "https://raw.githubusercontent.com/adejong5/dlcars/main/docs/site-file/site.schema.json"
	root["title"] = "Duotronic LCARS site file"
	root["definitions"] = defs

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		panic(err) // static data
	}
	return buf.Bytes()
}

// allowTemplates lets every setting under schema v, and every item of
// its lists, be a template too (withTemplate). seen are the schemas done,
// by their maps: many settings share one.
func allowTemplates(v any, seen map[uintptr]bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	ptr := reflect.ValueOf(m).Pointer()
	if seen[ptr] {
		return
	}
	seen[ptr] = true
	if ps, ok := m["properties"].(map[string]any); ok {
		for k, p := range ps {
			allowTemplates(p, seen)
			ps[k] = withTemplate(p)
		}
	}
	if it, ok := m["items"]; ok {
		allowTemplates(it, seen)
		m["items"] = withTemplate(it)
	}
	for _, k := range []string{"anyOf", "oneOf", "allOf"} {
		if xs, ok := m[k].([]any); ok {
			for _, x := range xs {
				allowTemplates(x, seen)
			}
		}
	}
	for _, k := range []string{"then", "additionalProperties"} {
		allowTemplates(m[k], seen)
	}
}

// withTemplate is schema p, or a template; p itself when it takes one.
func withTemplate(p any) any {
	m, ok := p.(map[string]any)
	if !ok || takesTemplate(m) {
		return p
	}
	out := map[string]any{"anyOf": []any{m, map[string]any{"$ref": "#/definitions/template"}}}
	if d, ok := m["description"]; ok {
		out["description"] = d
	}
	return out
}

// takesTemplate reports whether schema m takes a template: it is one, or
// one of its choices is.
func takesTemplate(m map[string]any) bool {
	if reflect.ValueOf(m).Pointer() == reflect.ValueOf(tTemplate).Pointer() {
		return true
	}
	if r, ok := m["$ref"].(string); ok && r == "#/definitions/template" {
		return true
	}
	for _, k := range []string{"anyOf", "oneOf"} {
		if xs, ok := m[k].([]any); ok {
			for _, x := range xs {
				if xm, ok := x.(map[string]any); ok && takesTemplate(xm) {
					return true
				}
			}
		}
	}
	return false
}

// sectionTypeNames are the types that make a section of a kind: its own,
// and the LCARdS card's.
func sectionTypeNames(kind string) []string {
	names := []string{kind}
	for card, k := range lcardsTypes {
		if k == kind {
			names = append(names, card)
		}
	}
	return names
}

func object(ss []setting) map[string]any {
	o := map[string]any{"type": "object", "properties": props(ss), "additionalProperties": false}
	var req []string
	for _, s := range ss {
		if s.required {
			req = append(req, s.name)
		}
	}
	if req != nil {
		o["required"] = req
	}
	return o
}

func props(ss []setting) map[string]any {
	p := map[string]any{}
	for _, s := range ss {
		sc := map[string]any{"description": plain(s.doc)}
		for k, v := range s.schema {
			sc[k] = v
		}
		p[s.name] = sc
	}
	return p
}

// plain strips Markdown links and code marks for schema descriptions, which
// editors show as plain text.
func plain(md string) string {
	var b strings.Builder
	for i := 0; i < len(md); i++ {
		switch c := md[i]; c {
		case '`':
		case '[':
			if end := strings.Index(md[i:], "]("); end > 0 {
				if close := strings.IndexByte(md[i+end:], ')'); close > 0 {
					b.WriteString(md[i+1 : i+end])
					i += end + close
					continue
				}
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Reference returns the generated docs tables, by name: top, pages, buttons, sections,
// section-kinds, items, controls, presets, palette, chart-section and
// chart-items.
func Reference() map[string]string {
	ref := map[string]string{
		"top":      settingsTable(topSettings),
		"pages":    settingsTable(pageSettings),
		"buttons":  settingsTable(buttonSettings),
		"sections": settingsTable(sectionSettings),
		"controls": "| Setting | Required | Meaning |\n|---|---|---|\n" +
			"| (the id) | yes | Lower-case letters, digits and `_`. |\n" +
			strings.SplitN(settingsTable(controlSettings), "\n", 3)[2],
	}

	var b strings.Builder
	b.WriteString("| `type` | Shows | Settings |\n|---|---|---|\n")
	for _, k := range SectionKinds {
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", k, sectionKindDocs[k], strings.Join(quoteAll(sectionFields[k]), ", "))
	}
	ref["section-kinds"] = b.String()

	itemKinds := []string{KindCells, KindCascade, KindBars, KindMeters, KindReadouts}
	b.Reset()
	b.WriteString("| Setting | " + strings.Join(itemKinds, " | ") + " | Meaning |\n|---" + strings.Repeat("|---", len(itemKinds)) + "|---|\n")
	for _, s := range itemSettings {
		b.WriteString("| `" + s.name + "` |")
		for _, k := range itemKinds {
			mark := " "
			if s.name == "entity" || s.name == "preset" || contains(itemFields[k], s.name) {
				mark = " ✓ "
			}
			b.WriteString(mark + "|")
		}
		fmt.Fprintf(&b, " %s |\n", s.doc)
	}
	ref["items"] = b.String()

	// A chart's own settings, for the charts page.
	ref["chart-section"] = settingsTable(chartSettings)
	ref["chart-style"] = settingsTable(styleSettings)
	ref["chart-sources"] = settingsTable(sourceSettings)
	ref["slider-section"] = settingsTable(sliderSettings)
	ref["slider-control"] = settingsTable(sliderControlSettings)
	ref["picture-section"] = settingsTable(pictureSettings)
	ref["weather-section"] = settingsTable(weatherSettings)
	ref["weather-alert"] = settingsTable(weatherAlertSettings)
	ref["alert-overlay"] = settingsTable(overlayCardSettings)
	ref["alert-band"] = settingsTable(alertBandSettings)
	ref["animation"] = settingsTable(animationSettings)
	ref["animation-while"] = settingsTable(whileSettings)

	b.Reset()
	b.WriteString("| Preset | Settings |\n|---|---|\n")
	for _, name := range builtinPresets.Keys {
		fmt.Fprintf(&b, "| `%s` | `%s` |\n", name, presetSummary(builtinPresets.Vals[name]))
	}
	ref["presets"] = b.String()

	b.Reset()
	for i, c := range Palette {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("`" + c + "`")
	}
	ref["palette"] = b.String() + "\n"
	return ref
}

func settingsTable(ss []setting) string {
	var b strings.Builder
	b.WriteString("| Setting | Required | Meaning |\n|---|---|---|\n")
	for _, s := range ss {
		req := ""
		if s.required {
			req = "yes"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", s.name, req, s.doc)
	}
	return b.String()
}

// presetSummary writes a preset's settings in flow YAML, in reference order.
func presetSummary(it itemYAML) string {
	var parts []string
	add := func(k, v string) { parts = append(parts, k+": "+v) }
	num := func(f float64) string { return fmt.Sprint(f) }
	if it.Min != nil {
		add("min", num(*it.Min))
	}
	if it.Max != nil {
		add("max", num(*it.Max))
	}
	if it.Unit != nil {
		add("unit", fmt.Sprintf("%q", *it.Unit))
	}
	if it.FloatPrecision != nil {
		add("float_precision", fmt.Sprint(*it.FloatPrecision))
	}
	if it.SegmentCount != nil {
		add("segment_count", fmt.Sprint(*it.SegmentCount))
	}
	if it.Color != nil {
		add("color", *it.Color)
	}
	if len(it.States) > 0 {
		var ks []string
		for k := range it.States {
			ks = append(ks, k)
		}
		sort.Sort(sort.Reverse(sort.StringSlice(ks))) // on before off
		var kv []string
		for _, k := range ks {
			kv = append(kv, k+": "+it.States[k])
		}
		add("states", "{ "+strings.Join(kv, ", ")+" }")
	}
	for _, a := range it.Animations {
		x := []string{}
		if a.Trigger != "" {
			x = append(x, "trigger: "+a.Trigger)
		}
		x = append(x, "preset: "+a.Preset)
		if w := a.While; w != nil && w.State != nil {
			x = append(x, "while: { state: "+strconv.Quote(*w.State)+" }")
		}
		add("animations", "[{ "+strings.Join(x, ", ")+" }]")
	}
	return strings.Join(parts, ", ")
}

// Generated regions in Markdown look like
//
//	<!-- generated: items -->
//	…
//	<!-- end generated -->
//
// UpdateGenerated replaces each region's body with the named reference table.
func UpdateGenerated(doc string) (string, error) {
	ref := Reference()
	const open, end = "<!-- generated: ", "<!-- end generated -->"
	var out strings.Builder
	rest := doc
	for {
		i := strings.Index(rest, open)
		if i < 0 {
			out.WriteString(rest)
			return out.String(), nil
		}
		nl := strings.IndexByte(rest[i:], '\n')
		if nl < 0 {
			return "", fmt.Errorf("unterminated generated marker")
		}
		header := rest[i : i+nl+1]
		name := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(header), open)), "-->")
		name = strings.TrimSpace(name)
		table, ok := ref[name]
		if !ok {
			return "", fmt.Errorf("unknown generated region %q", name)
		}
		j := strings.Index(rest[i+nl+1:], end)
		if j < 0 {
			return "", fmt.Errorf("generated region %q has no %q", name, end)
		}
		out.WriteString(rest[:i])
		out.WriteString(header)
		out.WriteString(table)
		rest = rest[i+nl+1+j:]
	}
}

func reservedSlugs() []string {
	var s []string
	for k := range reserved {
		s = append(s, k)
	}
	sort.Strings(s)
	return s
}

func reservedList() string {
	return strings.Join(quoteAll(reservedSlugs()), ", ")
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = "`" + s + "`"
	}
	return out
}

// SchemaPath is where the schema is committed, relative to the repository.
const SchemaPath = "docs/site-file/site.schema.json"

// referenceDocs are the Markdown files with generated regions.
var referenceDocs = []string{
	"docs/site-file/README.md", "docs/site-file/pages.md", "docs/site-file/sections.md", "docs/site-file/items.md",
	"docs/site-file/controls.md", "docs/site-file/presets.md", "docs/site-file/colors.md", "docs/site-file/charts.md", "docs/site-file/sliders.md", "docs/site-file/pictures.md", "docs/site-file/alerts.md",
	"docs/site-file/weather.md",
}

// WriteReference regenerates the schema and the docs' generated regions under
// repo, calling write for each file whose content differs, and returns those
// paths. With a write that only records, it reports what is stale.
func WriteReference(repo string, write func(path string, data []byte) error) ([]string, error) {
	want := map[string][]byte{SchemaPath: SchemaJSON()}
	for _, p := range referenceDocs {
		old, err := os.ReadFile(filepath.Join(repo, p))
		if err != nil {
			return nil, err
		}
		doc, err := UpdateGenerated(string(old))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		want[p] = []byte(doc)
	}
	var changed []string
	for _, p := range append([]string{SchemaPath}, referenceDocs...) {
		path := filepath.Join(repo, p)
		old, err := os.ReadFile(path)
		if err == nil && bytes.Equal(old, want[p]) {
			continue
		}
		if err := write(path, want[p]); err != nil {
			return changed, err
		}
		changed = append(changed, p)
	}
	return changed, nil
}
