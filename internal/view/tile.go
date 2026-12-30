package view

import (
	"fmt"
	"strings"
)

// Tile is a single labeled readout — a data-cascade cell or a status pill.
type Tile struct {
	Label     string // static label text
	Short     string // its short form, drawn in place of Label; "" none
	Value     string // formatted value (+unit), or Placeholder (+unit) when unavailable; a Word without its unit
	Unit      string // a Word's unit, drawn after it in its own case; "" otherwise
	Anim      string // the value's animation classes (anim-blink …), or ""
	AnimStyle string // its inline animation timing, or ""
	Lit       string // "on" or "off" for a two-state entity, "unavailable" for a missing one (colored like a toggle); "" otherwise
	Word      bool   // Value is one of the item's state words, drawn in capitals
	OK        bool   // false when the state is missing/unavailable
	// Waiting: a text shows a Jinja2 template's own text, for want of a result: dimmed.
	Waiting bool
}

// TileSpec describes how to present one entity as a Tile.
type TileSpec struct {
	Label  string
	Short  string // its short form, drawn in place of Label; "" none
	Unit   string
	Format Formatter // nil → raw value passthrough
	// States are the item's words for states, which Format writes: a
	// value that is one is a Word.
	States map[string]string
	// Animations are the item's, in order: the first whose condition
	// holds plays.
	Animations []Animation
}

// Animation is one of an item's animations, as LCARdS's: a preset the
// stylesheet draws (anim-blink, anim-strobe, anim-pulse), played while
// While holds. It changes no colors.
type Animation struct {
	Preset    string                // blink, strobe or pulse
	Duration  int                   // ms each way; 0 = the preset's
	Essential bool                  // plays even when the device asks for less motion
	While     func(raw string) bool // nil = always
}

// animate is the classes and inline timing of the first of anims whose
// condition holds for raw.
func animate(anims []Animation, raw string) (class, style string) {
	for _, a := range anims {
		if a.While != nil && !a.While(raw) {
			continue
		}
		class = "anim-" + a.Preset
		if a.Essential {
			class += " anim-essential"
		}
		if a.Duration > 0 {
			style = fmt.Sprintf("-webkit-animation-duration:%[1]dms;animation-duration:%[1]dms", a.Duration)
		}
		return class, style
	}
	return "", ""
}

// RenderTile builds a Tile from a raw state string. known is whether the entity
// exists in the store. Pure: callers pass the raw string, so this needs no HA
// access. Works for non-numeric states too (e.g. switch on/off, climate mode).
func RenderTile(sp TileSpec, raw string, known bool) Tile {
	anim, animStyle := animate(sp.Animations, raw)
	if !known {
		return Tile{Label: sp.Label, Short: sp.Short, Value: Placeholder + sp.Unit, Lit: "unavailable", OK: false}
	}
	if unavailable(raw) {
		return Tile{Label: sp.Label, Short: sp.Short, Value: Placeholder + sp.Unit, Anim: anim, AnimStyle: animStyle, Lit: "unavailable", OK: false}
	}
	val := raw
	if sp.Format != nil {
		val = sp.Format(raw)
	}
	_, word := sp.States[strings.TrimSpace(raw)]
	unit := ""
	if word {
		unit = sp.Unit
	} else {
		val += sp.Unit
	}

	lit := ""
	switch strings.TrimSpace(raw) {
	case "on", "off":
		lit = strings.TrimSpace(raw)
	}
	return Tile{Label: sp.Label, Short: sp.Short, Value: val, Unit: unit, Anim: anim, AnimStyle: animStyle, Lit: lit, Word: word, OK: true}
}
