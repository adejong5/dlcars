package main

import (
	"strings"
	"testing"
)

func TestModernLeftovers(t *testing.T) {
	for _, tc := range []struct {
		css  string
		want string // a substring of the findings; "" for none
	}{
		{".a { width: clamp(1px, 2vw, 3px); }", "clamp("},
		{".a { margin: max(1px, 2px); }", "max("},
		{".a { inset: 0; }", "inset:"},
		{".a { display: flex; gap: 1rem; }", "gap:"},
		{".a { grid-gap: 1rem; }", ""},
		{".a { align-content: flex-end; }", "align-content without display: flex or grid in .a"},
		{"@media (max-width: 9px) { .b { align-content: center; } }", "in .b"},
		{".a { display: flex; flex-wrap: wrap; align-content: flex-end; }", ""},
		{".a { display: grid; align-content: start; }", ""},
		{"/* .a { align-content: flex-end; } */ .a { color: red; }", ""},
		{".a { rotate: 90deg; }", "rotate:"},
		{".a { -webkit-transform: rotate(90deg); transform: rotate(90deg); }", ""},
		{".a { aspect-ratio: 16 / 9; }", "aspect-ratio:"},
		{"@media (min-aspect-ratio: 16/9) { .a { color: red; } }", ""},
		{".a { width: fit-content; }", "fit-content without -moz-fit-content in .a"},
		{".a { width: -moz-fit-content; width: fit-content; }", ""},
		{".a { color: #ff000080; }", "colour with alpha in hex in .a"},
		{"#face .a { color: #fff; }", ""},
		{":is(.a, .b) { color: red; }", ":is("},
	} {
		got := strings.Join(modernLeftovers(tc.css), "; ")
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: found %q, want %q", tc.css, got, tc.want)
		}
	}
}
