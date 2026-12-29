package view

import "testing"

func TestRenderTileFormatted(t *testing.T) {
	hot := func(raw string) bool { f, ok := Num(raw); return ok && f >= 85 }
	sp := TileSpec{Label: "CPU", Unit: "%", Format: Round, Animations: []Animation{{Preset: "blink", While: hot}}}

	tile := RenderTile(sp, "90.4", true)
	if !tile.OK || tile.Value != "90%" {
		t.Fatalf("value = %q ok=%v, want 90%%", tile.Value, tile.OK)
	}
	if tile.Anim != "anim-blink" || tile.AnimStyle != "" {
		t.Fatalf("anim = %q %q, want anim-blink", tile.Anim, tile.AnimStyle)
	}
	if tile.Label != "CPU" {
		t.Fatalf("label = %q", tile.Label)
	}

	calm := RenderTile(sp, "12", true)
	if calm.Value != "12%" || calm.Anim != "" {
		t.Fatalf("calm tile = %+v", calm)
	}
}

func TestRenderTileUnavailable(t *testing.T) {
	sp := TileSpec{Label: "CPU", Unit: "%", Format: Round}
	for _, raw := range []string{"", "unknown", "unavailable"} {
		tile := RenderTile(sp, raw, true)
		if tile.OK || tile.Value != Placeholder+"%" {
			t.Fatalf("RenderTile(%q) = %+v, want placeholder and unit", raw, tile)
		}
	}
	// unknown entity (not in store)
	if tile := RenderTile(sp, "90", false); tile.OK || tile.Value != Placeholder+"%" {
		t.Fatalf("unknown entity = %+v, want placeholder and unit", tile)
	}
}

// Two-state entities (binary sensors, switches shown read-only) report on/off
// so the cell is colored like a toggle; other states don't; a missing one,
// of any kind, is unavailable, as a toggle is.
func TestRenderTileLit(t *testing.T) {
	words := map[string]string{"on": "Motion", "off": "Clear"}
	motion := TileSpec{Label: "Hall", Format: Map(words), States: words}
	if tl := RenderTile(motion, "on", true); tl.Lit != "on" || tl.Value != "Motion" || !tl.Word {
		t.Fatalf("on: %+v", tl)
	}
	if tl := RenderTile(motion, "off", true); tl.Lit != "off" {
		t.Fatalf("off: %+v", tl)
	}
	for _, raw := range []string{"heat_cool", "42"} {
		if tl := RenderTile(motion, raw, true); tl.Lit != "" {
			t.Fatalf("%q lit as %q", raw, tl.Lit)
		}
	}
	for _, raw := range []string{"unavailable", "unknown", ""} {
		if tl := RenderTile(motion, raw, true); tl.Lit != "unavailable" {
			t.Fatalf("%q lit as %q, want unavailable", raw, tl.Lit)
		}
	}
	if tl := RenderTile(TileSpec{Label: "Hull"}, "", false); tl.Lit != "unavailable" {
		t.Fatalf("missing entity lit as %q, want unavailable", tl.Lit)
	}
}

func TestRenderTilePassthrough(t *testing.T) {
	// no Format → raw value (e.g. a switch state) shown as-is
	tile := RenderTile(TileSpec{Label: "Spare"}, "on", true)
	if tile.Value != "on" || !tile.OK {
		t.Fatalf("passthrough = %+v", tile)
	}
}

// The first animation whose condition holds plays, with its timing; one
// without a condition always does, and an unavailable value can match.
func TestRenderTileAnimations(t *testing.T) {
	sp := TileSpec{Animations: []Animation{
		{Preset: "strobe", Duration: 300, Essential: true, While: func(raw string) bool { return raw == "on" }},
		{Preset: "pulse", While: func(raw string) bool { return raw == "unavailable" }},
	}}
	if tl := RenderTile(sp, "on", true); tl.Anim != "anim-strobe anim-essential" || tl.AnimStyle != "-webkit-animation-duration:300ms;animation-duration:300ms" {
		t.Fatalf("on: %+v", tl)
	}
	if tl := RenderTile(sp, "off", true); tl.Anim != "" {
		t.Fatalf("off: %+v", tl)
	}
	if tl := RenderTile(sp, "unavailable", true); tl.Anim != "anim-pulse" || tl.Value != Placeholder {
		t.Fatalf("unavailable: %+v", tl)
	}
	if tl := RenderTile(TileSpec{Animations: []Animation{{Preset: "blink"}}}, "12", true); tl.Anim != "anim-blink" {
		t.Fatalf("always: %+v", tl)
	}
}

// A value that is one of the item's state words is a Word, its unit apart
// to keep its own case; the page draws the word in capitals. A number with
// its unit, or a state with no word, isn't one.
func TestRenderTileWord(t *testing.T) {
	sp := TileSpec{Unit: " Mb/s", Format: Map(map[string]string{"off": "Offline"}), States: map[string]string{"off": "Offline"}}
	if tl := RenderTile(sp, "off", true); !tl.Word || tl.Value != "Offline" || tl.Unit != " Mb/s" {
		t.Errorf("word: %+v", tl)
	}
	for _, raw := range []string{"12.4", "standby"} {
		if tl := RenderTile(sp, raw, true); tl.Word {
			t.Errorf("%s: %+v", raw, tl)
		}
	}
}
