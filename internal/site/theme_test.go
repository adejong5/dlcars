package site

import (
	"reflect"
	"strings"
	"testing"
)

// themeSite is a site file with theme (a site-level setting line, or "")
// and two pages, the second with pageTheme ("" for none).
func themeSite(theme, pageTheme string) string {
	s := ""
	if theme != "" {
		s += "theme: " + theme + "\n"
	}
	s += `pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items: [{ entity: light.bridge }]
  - path: b
    title: B
`
	if pageTheme != "" {
		s += "    theme: " + pageTheme + "\n"
	}
	return s + `    columns:
      - - type: cells
          items: [{ entity: light.bridge }]
`
}

// A site's theme is each page's, unless the page has its own: a name, an
// entity, or a template, which names the entities it reads.
func TestTheme(t *testing.T) {
	for _, tc := range []struct {
		name, theme, page string
		site, a, b        Theme
	}{
		{"none", "", "", Theme{}, Theme{}, Theme{}},
		{"the site's", "nemesis-blue", "", Theme{Name: "nemesis-blue"}, Theme{Name: "nemesis-blue"}, Theme{Name: "nemesis-blue"}},
		{"a page's own", "nemesis-blue", "classic", Theme{Name: "nemesis-blue"}, Theme{Name: "nemesis-blue"}, Theme{Name: "classic"}},
		{"a page's alone", "", "ha-lcars-modern", Theme{}, Theme{}, Theme{Name: "ha-lcars-modern"}},
		{"an entity", "{ entity: input_select.lcars_theme }", "",
			Theme{Entity: "input_select.lcars_theme", Reads: []string{"input_select.lcars_theme"}},
			Theme{Entity: "input_select.lcars_theme", Reads: []string{"input_select.lcars_theme"}},
			Theme{Entity: "input_select.lcars_theme", Reads: []string{"input_select.lcars_theme"}}},
		{"a template", "", `"[[[ return states['sun.sun'].state === 'below_horizon' ? states[\"input_select.night\"].state : 'classic' ]]]"`,
			Theme{}, Theme{},
			Theme{Template: Template{Syntax: SyntaxJS, Source: `return states['sun.sun'].state === 'below_horizon' ? states["input_select.night"].state : 'classic'`, Line: 9},
				Reads: []string{"input_select.night", "sun.sun"}}},
		{"Jinja2", "", `"{{ states('input_select.lcars_theme') }}"`,
			Theme{}, Theme{},
			Theme{Template: Template{Syntax: SyntaxJinja, Source: "{{ states('input_select.lcars_theme') }}", Line: 9},
				Reads: []string{"input_select.lcars_theme"}}},
		{"a token", "", `"nemesis-{states.input_select.shade.state}"`,
			Theme{}, Theme{},
			Theme{Template: Template{Syntax: SyntaxToken, Source: "nemesis-{states.input_select.shade.state}", Line: 9},
				Reads: []string{"input_select.shade"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := Parse("t.yaml", []byte(themeSite(tc.theme, tc.page)))
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range []struct {
				what      string
				got, want Theme
			}{{"site", st.Theme, tc.site}, {"page a", st.Pages[0].Theme, tc.a}, {"page b", st.Pages[1].Theme, tc.b}} {
				if c.got.IsZero() != (c.got.Line == 0) {
					t.Errorf("%s: line %d", c.what, c.got.Line)
				}
				c.got.Line = 0
				if !reflect.DeepEqual(c.got, c.want) {
					t.Errorf("%s: got %+v, want %+v", c.what, c.got, c.want)
				}
			}
		})
	}
}

// A theme that can't be one is an error at its line, and says what to
// write.
func TestThemeProblems(t *testing.T) {
	for _, tc := range []struct{ name, theme, page, want string }{
		{"an unknown name", "nemesis-red", "", `theme "nemesis-red": there's no such theme. The themes are classic, `},
		{"an unknown name on a page", "", "Classic", `page "b": theme "Classic": there's no such theme`},
		{"empty", `""`, "", `theme: give a theme's name: classic, `},
		{"an empty template", `"[[[ ]]]"`, "", `the template is empty`},
		{"an entity that isn't one", "{ entity: lcars_theme }", "", `entity "lcars_theme" is not an entity id`},
		{"no entity", "{ entity: '' }", "", `give the entity whose state is a theme's name`},
		{"another setting", "{ state: classic }", "", `unknown setting "state" in theme`},
		{"a list", "[classic]", "", `write a theme's name, { entity: … }, or a template`},
		{"a token without an entity", `"{states.state}"`, "", `{states.state} names no entity`},
		{"a token of no entity", `"{entity.state}"`, "", `{entity.state}: there is no entity here`},
		{"a token of another field", `"{states.input_select.x.last_changed}"`, "", `a token reads a state or an attribute`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse("t.yaml", []byte(themeSite(tc.theme, tc.page)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

// A state or a template's result names a theme in any case, with spaces
// around it.
func TestThemeName(t *testing.T) {
	for v, want := range map[string]string{"nemesis-blue": "nemesis-blue", " Nemesis-Blue\n": "nemesis-blue", "LCARS Modern": "", "": "", "unavailable": ""} {
		if got := ThemeName(v); got != want {
			t.Errorf("ThemeName(%q) = %q, want %q", v, got, want)
		}
	}
}

// The check warns of a theme's entity Home Assistant doesn't have, a
// select's options that aren't themes, and an entity's state that isn't
// one; once for a site's theme its pages share.
func TestCheckThemes(t *testing.T) {
	for _, tc := range []struct {
		name, theme, page string
		states            map[string]string
		options           map[string][]string
		want              []string
	}{
		{"a select of themes", "{ entity: input_select.lcars_theme }", "",
			map[string]string{"input_select.lcars_theme": "classic"},
			map[string][]string{"input_select.lcars_theme": {"classic", "Nemesis-Blue"}}, nil},
		{"a select with other options", "{ entity: input_select.lcars_theme }", "",
			map[string]string{"input_select.lcars_theme": "classic"},
			map[string][]string{"input_select.lcars_theme": {"classic", "LCARS Modern", "night"}},
			[]string{`:1: theme: input_select.lcars_theme's options "LCARS Modern", "night" are not themes' names`}},
		{"missing", "", "{ entity: input_select.lcars_theme }", map[string]string{}, nil,
			[]string{":9: theme: input_select.lcars_theme is not in Home Assistant"}},
		{"not a select", "{ entity: sensor.demo_mode }", "",
			map[string]string{"sensor.demo_mode": "night"}, nil,
			[]string{`:1: theme: sensor.demo_mode is "night", not a theme's name`}},
		{"a template's entity", `"[[[ return states['sun.sun'].state === 'above_horizon' ? 'classic' : 'nemesis-blue' ]]]"`, "",
			map[string]string{}, nil, []string{":1: theme: the template reads sun.sun, which is not in Home Assistant"}},
		{"a name", "nemesis-blue", "", map[string]string{}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := Parse("t.yaml", []byte(themeSite(tc.theme, tc.page)))
			if err != nil {
				t.Fatal(err)
			}
			got := Format("", "", CheckThemes(st, tc.states, tc.options))
			if len(got) != len(tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			for i, w := range tc.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("got %q, want %q", got[i], w)
				}
			}
		})
	}
}
