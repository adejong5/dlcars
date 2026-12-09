package render

import "testing"

// A theme's colours come through its sheets' :root rules, with var()
// references followed: the chart colours of the base theme and of an
// HA-LCARS theme.
func TestThemeVars(t *testing.T) {
	base := ThemeVars("")
	if base["--orange"] == "" || base["--chart-1-color"] != base["--orange"] {
		t.Errorf("base: --orange %q, --chart-1-color %q", base["--orange"], base["--chart-1-color"])
	}
	ha := ThemeVars("ha-lcars-default")
	if ha["--lcars-ui-primary"] != "#ffbbaa" {
		t.Errorf("ha-lcars-default: --lcars-ui-primary %q", ha["--lcars-ui-primary"])
	}
	for k, v := range ha {
		if len(v) > 4 && v[:4] == "var(" {
			t.Errorf("%s still refers: %q", k, v)
		}
	}
}

func TestResolveVars(t *testing.T) {
	vars := map[string]string{"--a": "#123", "--b": "var(--a)"}
	for in, want := range map[string]string{"var(--b)": "#123", "var(--x, #456)": "#456", "var(--x, var(--a))": "#123", "red": "red"} {
		if got := resolveVars(in, vars, 0); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
