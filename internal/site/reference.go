package site

import (
	"bytes"

	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/adejong5/dlcars/internal/chart"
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
	tColour  = map[string]any{"$ref": "#/definitions/colour"}
	tCtlRef  = map[string]any{"type": "string", "pattern": idRe.String()}
	tBool    = map[string]any{"type": "boolean"}
	tDur     = map[string]any{"type": "string", "pattern": `^\d+(\.\d+)?\s*[a-zA-Z]+$`}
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
	{"site", false, "The installation's name, shown in the frame and in default banners.", tStr},
	{"presets", false, "Your own [presets](presets.md): named sets of item settings.",
		map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": idRe.String()},
			"additionalProperties": map[string]any{"$ref": "#/definitions/preset"}}},
	{"controls", false, "The [controls](controls.md): buttons, by id, for pages and controls sections to use.",
		map[string]any{"type": "object", "propertyNames": map[string]any{"pattern": idRe.String()},
			"additionalProperties": map[string]any{"$ref": "#/definitions/control"}}},
	{"panels", false, "Columns left of every page's sidebar, left to right: each a list of [sections](sections.md), or a second sidebar of `buttons` ([Panels](pages.md#panels)).",
		map[string]any{"type": "array", "items": map[string]any{"$ref": "#/definitions/panel"}}},
	{"pages", false, fmt.Sprintf("The [pages](pages.md), in nav order; at most %d.", MaxPages),
		map[string]any{"type": "array", "maxItems": MaxPages, "items": map[string]any{"$ref": "#/definitions/page"}}},
}

var pageSettings = []setting{
	{"slug", true, "The page's URL path (`/climate`). Lower-case letters, digits and `-`; not " + reservedList() + ".",
		map[string]any{"type": "string", "pattern": slugRe.String(), "not": map[string]any{"enum": reservedSlugs()}}},
	{"title", true, "Shown on the page's sidebar block and as the page heading.", tStr},
	{"banner", false, "The large banner text. Default: the site name and title in capitals, `EXAMPLE • CLIMATE`.", tStr},
	{"screen", false, fmt.Sprintf("The console size the page is laid out for, in pixels: `1280x800`, from `%v` to `%v`. "+
		"In a window of another size the page is scaled to fit. Default: `%v`.", MinScreen, MaxScreen, DefaultScreen),
		map[string]any{"type": "string", "pattern": screenRe.String()}},
	{"controls", false, "Control ids for the quick-action buttons under the banner ([Controls](controls.md)). Keep it to one or two.",
		map[string]any{"type": "array", "items": tCtlRef}},
	{"columns", true, "Columns left to right; each is a list of [sections](sections.md) top to bottom.",
		map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/section"}}}},
}

// buttonSettings are a sidebar panel's buttons' settings.
var buttonSettings = []setting{
	{"control", false, "A [control](controls.md) id: the button switches it and shows its label and state.", tCtlRef},
	{"page", false, "A page's slug: the button links to it, and is lit on it.",
		map[string]any{"type": "string", "pattern": slugRe.String()}},
	{"label", false, "The button's text; for a page link, default the page's title. A button with no control or page shows only its label, and shares the panel's spare height with the other labels.", tStr},
	{"color", false, "A page link or label's [colour](colours.md); default the sidebar blocks' colours in turn.", tColour},
}

// sectionKindDocs say what each section kind shows.
var sectionKindDocs = map[string]string{
	KindCells:    "labelled state pills",
	KindBars:     "horizontal bar rows",
	KindMeters:   "segmented vertical meters",
	KindReadouts: "a stacked readout panel",
	KindCascade:  "a data cascade, 3 cells per column",
	KindControls: "a bezel of toggle pills",
	KindChart:    "a [chart](charts.md) of its sources",
	KindSlider:   "an LCARdS [slider](sliders.md) that shows and sets an entity's value",
}

var sectionSettings = []setting{
	{"kind", true, "What the section shows: " + strings.Join(quoteAll(SectionKinds), ", ") + ".",
		map[string]any{"enum": SectionKinds}},
	{"heading", false, "The section's title: a text bar, or for `controls` the bezel's top piece.", tStr},
	{"items", false, "Every kind but `controls` and `chart`: the readouts, each naming an entity ([Items](items.md)).",
		map[string]any{"type": "array", "minItems": 1}},
	{"groups", false, "`controls`: lists of control ids, one list per bezel piece (below).",
		map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "array", "minItems": 1, "items": tCtlRef}}},
	{"pill_cols", false, "`cells` and `controls`: the pill grid, `1` for wide rows or `3` for a dense array; default 2 across.",
		map[string]any{"enum": []int{1, 3}}},
	{"color", false, "`controls`: the bezel [colour](colours.md); `readouts`: the readout shell colour.", tColour},
}

// chartSettings are a chart section's own settings ([Charts](charts.md)),
// LCARdS's chart card's.
var chartSettings = []setting{
	{"chart_type", false, "What the chart draws: " + strings.Join(quoteAll(chart.Types), ", ") + "; default `line`.", tEnum(chart.Types)},
	{"graph_span", false, "How much time it shows, up to now: `30min`, `6h`, `2d`, `1w`; default `24h`.", tDur},
	{"height", false, "The chart's height, axes and legend included: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default `12rem`.",
		map[string]any{"oneOf": []any{map[string]any{"type": "number", "exclusiveMinimum": 0}, map[string]any{"type": "string", "pattern": `^\d+(\.\d+)?(px|rem|em|vh)$`}}}},
	{"yaxis", false, "The value axes, each `{ id, show, opposite, min, max, decimals }`; sources pick one with `yaxis_id`, or use the first. One axis needs no `id`. `opposite: true` puts an axis on the right ([Value axes](charts.md#value-axes)).",
		map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": false,
			"properties": map[string]any{"id": tStr, "show": tBool, "opposite": tBool, "min": tNumber, "max": tNumber,
				"decimals": map[string]any{"type": "integer", "minimum": 0, "maximum": 6}}}}},
	{"state_bands", false, "Shade an entity's states behind the series, each `{ entity, attribute, states, min_duration, color, opacity, label }`; default its active states at 0.2 ([State bands](charts.md#state-bands)).",
		map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"entity"},
			"properties": map[string]any{"entity": tStr, "attribute": tStr,
				"states":       map[string]any{"oneOf": []any{tStr, tStrList}},
				"min_duration": tDur,
				"color":        map[string]any{"oneOf": []any{tColour, map[string]any{"type": "object", "additionalProperties": tColour}}},
				"opacity":      map[string]any{"type": "number", "minimum": 0, "maximum": 1},
				"label":        tBool}}}},
	{"style", false, "How it looks: [below](#style).", map[string]any{"$ref": "#/definitions/chart_style"}},
	{"sources", true, "What it shows: [below](#sources).", map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"$ref": "#/definitions/source"}}},
}

// sliderSettings are a slider section's own settings ([Sliders](sliders.md)),
// LCARdS's slider card's.
var sliderSettings = []setting{
	{"entity", true, "The entity it shows and sets: a light's brightness, a cover's position, a fan's speed, a climate's or water heater's temperature, a media player's volume, a humidifier's humidity, a valve's position, an `input_number` or a `number`. Any other number, a sensor's say, it only shows.",
		map[string]any{"type": "string", "pattern": entityRe.String()}},
	{"preset", false, "LCARdS's look for it: " + strings.Join(quoteAll(SliderPresets), ", ") + " ([Presets](sliders.md#presets)).", tEnum(SliderPresets)},
	{"component", false, "The drawing, when no preset sets it: " + strings.Join(quoteAll(SliderComponents), ", ") + "; default `default`.", tEnum(SliderComponents)},
	{"height", false, "The slider's height: a number of pixels, or a length in `px`, `rem`, `em` or `vh`; default `5rem`, or `14rem` for a ring and `18rem` for an upright slider. It fills its column's width.",
		map[string]any{"oneOf": []any{map[string]any{"type": "number", "exclusiveMinimum": 0}, map[string]any{"type": "string", "pattern": `^\d+(\.\d+)?(px|rem|em|vh)$`}}}},
	{"control", false, "What it sets and how: [below](#control).", map[string]any{"$ref": "#/definitions/slider_control"}},
	{"style", false, "LCARdS's slider style, as its card takes it: the track, pills, gauge, ring, borders, colours, ranges and markers. Duotronic LCARS passes it to LCARdS, which checks it.", map[string]any{"type": "object"}},
	{"text", false, "LCARdS's text fields: the name and value labels, where they go and how they look, and fields of your own.", map[string]any{"type": "object"}},
	{"ranges_attribute", false, "The attribute LCARdS compares with a style's `above`, `below` and `between` ranges; default the state. `brightness_pct` is a light's brightness, 0–100.", tStr},
	{"state_attribute", false, "The attribute whose value picks a style's state colour, before the state.", tStr},
}

// sliderControlSettings are a slider's control settings, LCARdS's.
var sliderControlSettings = []setting{
	{"min", false, "The low end; default the attribute's (0 for a percentage).", tNumber},
	{"max", false, "The high end; default the attribute's (100 for a percentage).", tNumber},
	{"step", false, "The step between values; default the attribute's.", map[string]any{"type": "number", "exclusiveMinimum": 0}},
	{"attribute", false, "The attribute it shows and sets; default the domain's: a light's `brightness`, a cover's `current_position` … Also settable: a light's `color_temp_kelvin`, a cover's `current_tilt_position`, a climate's `target_temp_low`, `target_temp_high` and `humidity`. Any other attribute is shown, not set.", tStr},
	{"locked", false, "`true`: it only shows the value. Default `false` when it can set its attribute.", tBool},
	{"live_update", false, "The entity follows the slider while it is dragged, at most five times a second, not only when it is let go. Default `true` for a light, `false` for anything else.", tBool},
	{"invert_value", false, "`true` swaps the ends: the slider's low end sets the high value.", tBool},
}

// styleSettings are the part of LCARdS's chart style Duotronic LCARS takes.
var styleSettings = []setting{
	{"thresholds", false, "Lines across the chart at values, each `{ value, label, color, dash }`; default colour the alert red.",
		map[string]any{"type": "array", "items": map[string]any{"type": "object", "required": []string{"value"}, "additionalProperties": false,
			"properties": map[string]any{"value": tNumber, "label": tStr, "color": tColour, "dash": tBool}}}},
	{"zero_line", false, "`true` draws a dashed line at 0.", tBool},
	{"legend", false, "`{ show }`: each series' name, colour and latest value; default shown when there are two or more, and on a pie, donut or polar area.",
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
	{"entity", true, "The Home Assistant entity id, like `sensor.outside_temp`.",
		map[string]any{"type": "string", "pattern": entityRe.String()}},
	{"preset", false, "One [preset](presets.md) name, or a list applied in order; a preset's `label` and `decimals` are a source's `name` and `float_precision`.",
		map[string]any{"oneOf": []any{tStr, tStrList}}},
	{"name", false, "Its name in the legend and labels; default the entity's friendly name.", tStr},
	{"unit", false, "Its unit; default the entity's.", tStr},
	{"float_precision", false, "Decimal places, 0–6.", map[string]any{"type": "integer", "minimum": 0, "maximum": 6}},
	{"color", false, "Its [colour](colours.md); default the next chart colour; on a `rangeBar`, every active state's.", tColour},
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
	{"states", false, "`rangeBar`: the states to draw, a list of exact states and `active`, `inactive`, `unavailable`, `above:N`, `between:N:M`; default every state. A mapping gives the words on their bars too: `{ on: OPEN, off: CLOSED }`.",
		map[string]any{"oneOf": []any{tStr, tStrList, map[string]any{"type": "object", "additionalProperties": tStr}}}},
	{"min_duration", false, "`rangeBar`: states shorter than this join the one before, like `10min`.", tDur},
	{"yaxis_id", false, "Plot it on the `yaxis` with this `id`; default the first.", tStr},
	{"path", false, "`sunburst`: the rings it sits in, from the middle out, like `[Deck 1, Bridge]`.", tStrList},
	{"feeds", false, "`sankey`: the box it supplies, like `House` (a supply, drawn on the left).", tStr},
	{"part_of", false, "`sankey`: the box it is part of, like `Kitchen`.", tStr},
}

var itemSettings = []setting{
	{"entity", true, "The Home Assistant entity id, like `sensor.outside_temp`.",
		map[string]any{"type": "string", "pattern": entityRe.String()}},
	{"preset", false, "One [preset](presets.md) name, or a list applied in order.",
		map[string]any{"oneOf": []any{tStr, tStrList}}},
	{"label", false, "The caption.", tStr},
	{"unit", false, "Appended to the value; write `\" ms\"` for a space.", tStr},
	{"decimals", false, "Decimal places, 0–6. On cells, unset shows the raw state.",
		map[string]any{"type": "integer", "minimum": 0, "maximum": 6}},
	{"min", false, "The bottom of the scale; default 0.", tNumber},
	{"max", false, "The top of the scale. Required (directly or from a preset) on bars, meters and readouts.", tNumber},
	{"segments", false, "Meter segments, 2–64; default 16.",
		map[string]any{"type": "integer", "minimum": 2, "maximum": 64}},
	{"color", false, "The bar's [colour](colours.md).", tColour},
	{"stops", false, "[Colours](colours.md) from low to high; default the theme's level colours.",
		map[string]any{"type": "array", "minItems": 1, "items": tColour}},
	{"states", false, "Display words for states: `{ on: OPEN, off: CLOSED }`.",
		map[string]any{"type": "object", "additionalProperties": tStr}},
	{"alert_states", false, "States shown as an alert: `[on]`.", tStrList},
	{"alert_at", false, "Alert when the value is at or above this.", tNumber},
	{"alert_below", false, "Alert when the value is below this.", tNumber},
}

var controlSettings = []setting{
	{"label", true, "The button text.", tStr},
	{"entity", true, "The entity it acts on.", map[string]any{"type": "string", "pattern": entityRe.String()}},
	{"domain", false, "The service domain; default the entity's (`light` for `light.porch`).", tStr},
	{"on", false, "The service that turns it on; default `turn_on`.", tStr},
	{"off", false, "The service that turns it off; default `turn_off`.", tStr},
	{"active_states", false, "The control is on only in these states.", tStrList},
	{"inactive_states", false, "The control is on except in these states (not with `active_states`).", tStrList},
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
		"page":    object(pageSettings),
		"control": object(controlSettings),
		"button":  object(buttonSettings),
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
		"colour": map[string]any{
			"description": "A palette name, var(--name) or #hex.",
			"anyOf": []any{
				map[string]any{"enum": Palette},
				map[string]any{"type": "string", "pattern": cssVarRe.String()},
				map[string]any{"type": "string", "pattern": hexRe.String()},
			}},
	}

	// A section: the shared settings, then per kind the settings it takes and
	// the item settings its items take.
	// style is a chart's or a slider's (below); height is shared
	section := object(append(append(append([]setting{}, sectionSettings...), without(chartSettings, "style")...), without(sliderSettings, "style", "height")...))
	section["additionalProperties"] = true                    // narrowed per kind below
	section["required"] = object(sectionSettings)["required"] // a chart's are in the per-kind part
	defs["source"] = object(sourceSettings)
	defs["chart_style"] = object(styleSettings)
	defs["slider_control"] = object(sliderControlSettings)
	var perKind []any
	for _, k := range SectionKinds {
		allowed := map[string]any{"kind": true}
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
		default:
			defs["item_"+k] = itemDef(itemFields[k])
			allowed["items"] = map[string]any{"items": map[string]any{"$ref": "#/definitions/item_" + k}}
			then["required"] = []string{"items"}
		}
		perKind = append(perKind, map[string]any{
			"if":   map[string]any{"properties": map[string]any{"kind": map[string]any{"const": k}}, "required": []string{"kind"}},
			"then": then,
		})
	}
	section["allOf"] = perKind
	defs["section"] = section

	root := object(topSettings)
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
	b.WriteString("| `kind` | Shows | Settings |\n|---|---|---|\n")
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
	if it.Decimals != nil {
		add("decimals", fmt.Sprint(*it.Decimals))
	}
	if it.Segments != nil {
		add("segments", fmt.Sprint(*it.Segments))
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
	if len(it.AlertStates) > 0 {
		add("alert_states", "["+strings.Join(it.AlertStates, ", ")+"]")
	}
	if it.AlertAt != nil {
		add("alert_at", num(*it.AlertAt))
	}
	if it.AlertBelow != nil {
		add("alert_below", num(*it.AlertBelow))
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
	"docs/site-file/controls.md", "docs/site-file/presets.md", "docs/site-file/colours.md", "docs/site-file/charts.md", "docs/site-file/sliders.md",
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
