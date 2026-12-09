package main

import (
	"strings"
	"testing"
)

const fixture = `(DO NOT USE/MODIFY)=== LCARS variables: &lcars-variables
  lcars-sky: "#aaaaff"
  lcars-gray: "#666688" # a comment
  lcars-text-dark: "#000000"
  lcars-text-light: "#FFFFFF"

LCARS Demo:
  <<: *lcars-variables
  lcars-ui-primary: var(--lcars-sky)
  lcars-ui-primary-text: var(--lcars-text-light)
  lcars-ui-quaternary: "#30374AFF"
  modes:
    light:
      lcars-ui-primary-text: var(--lcars-text-light)
    dark:
      lcars-ui-primary-text: var(--lcars-text-dark)

LCARS Demo (Red Alert):
  lcars-ui-primary: var(--lcars-gray)
`

func TestParseAndResolve(t *testing.T) {
	palette, themes := parse(strings.ReplaceAll(fixture, "\n", "\r\n"))
	if palette["lcars-gray"] != "#666688" || len(themes) != 2 {
		t.Fatalf("palette %v, themes %v", palette, themes)
	}
	d := themes["LCARS Demo"]
	env := map[string]string{}
	for _, m := range []map[string]string{palette, d.base, d.dark} {
		for k, v := range m {
			env[k] = v
		}
	}
	for tok, want := range map[string]string{
		"lcars-ui-primary":      "#aaaaff",
		"lcars-ui-primary-text": "#000000", // the dark mode wins
		"lcars-ui-quaternary":   "#30374a", // 8-digit hex, opaque
	} {
		if got, err := resolve("var(--"+tok+")", env); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %s", tok, got, err, want)
		}
	}
	if _, err := resolve("var(--lcars-nothing)", env); err == nil {
		t.Error("an undefined token resolved")
	}
	if _, err := hex("#11223380"); err == nil {
		t.Error("a translucent colour was accepted")
	}
}

func TestTextOn(t *testing.T) {
	if got := TextOn("#aaaaff", "#000000"); got != "#000000" {
		t.Errorf("black on a light fill: got %s", got)
	}
	// HA-LCARS's black on a near-black red doesn't read: white does.
	if got := TextOn("#360000", "#000000"); got != "#ffffff" {
		t.Errorf("text on #360000: got %s", got)
	}
}

func TestSlug(t *testing.T) {
	for name, want := range map[string]string{
		"LCARS Lower Decks I":              "ha-lcars-lower-decks-i",
		"LCARS Picard [LCARdS Red Accent]": "lcards-picard-red-accent",
		"LCARS 25C":                        "ha-lcars-25c",
	} {
		if got := Slug(name); got != want {
			t.Errorf("Slug(%q) = %s, want %s", name, got, want)
		}
	}
}
