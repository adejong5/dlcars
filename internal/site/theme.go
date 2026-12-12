package site

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/adejong5/dlcars/internal/render"
	"go.yaml.in/yaml/v3"
)

// Theme is a site's or a page's theme: a theme's name, an entity whose
// state is one, or a template that returns one. The zero Theme is the
// server's default theme (THEME).
type Theme struct {
	Name     string   // a theme's name, one of render.Themes
	Entity   string   // an entity whose state is a theme's name
	Template string   // the JavaScript of a [[[ … ]]] template that returns a theme's name
	Reads    []string // the entities the theme follows: Entity, or those Template names; sorted
	Line     int      // its line in the site file
}

// IsZero reports whether t is the default theme.
func (t Theme) IsZero() bool { return t.Name == "" && t.Entity == "" && t.Template == "" }

// ThemeName is the theme a theme's state or template result names, or ""
// when it names none: the name, trimmed and in lower case, if it is one of
// render.Themes.
func ThemeName(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if render.KnownTheme(v) {
		return v
	}
	return ""
}

// themeYAML is a theme as the site file writes it: a name or a template,
// or { entity }.
type themeYAML struct {
	value  string // a name or a template
	entity string
	set    bool
	bad    string // what's wrong with its form; "": nothing
	line   int
}

func (t *themeYAML) UnmarshalYAML(n *yaml.Node) error {
	t.line, t.set = n.Line, true
	switch n.Kind {
	case yaml.ScalarNode:
		t.value = strings.TrimSpace(n.Value)
		return nil
	case yaml.MappingNode:
		var m struct {
			Entity string `yaml:"entity"`
		}
		if _, err := strictDecode(n, &m, "theme"); err != nil {
			return err
		}
		t.entity = strings.TrimSpace(m.Entity)
		if t.entity == "" {
			t.bad = "give the entity whose state is a theme's name: theme: { entity: input_select.lcars_theme }"
		}
		return nil
	}
	t.bad = "write a theme's name, { entity: … }, or a [[[ … ]]] template"
	return nil
}

// jsTemplate is a [[[ … ]]] template, its code in group 1.
var jsTemplate = regexp.MustCompile(`(?s)^\[\[\[(.*)\]\]\]$`)

// theme checks a site's or a page's theme setting; where names the
// setting's owner in problems ("" for the site).
func (b *builder) theme(t themeYAML, where string) Theme {
	if !t.set {
		return Theme{}
	}
	say := func(format string, a ...any) {
		if where != "" {
			format = where + ": " + format
		}
		b.add(t.line, format, a...)
	}
	switch {
	case t.bad != "":
		say("theme: %s", t.bad)
	case t.entity != "":
		if !entityRe.MatchString(t.entity) {
			say("theme: entity %q is not an entity id (domain.object_id), like input_select.lcars_theme", t.entity)
			return Theme{}
		}
		return Theme{Entity: t.entity, Reads: []string{t.entity}, Line: t.line}
	case jinjaTemplate.MatchString(t.value):
		say("theme: %q is a Jinja2 template, which needs Home Assistant to run it, and the theme is chosen on the server: write a [[[ … ]]] template, like [[[ return states['input_select.lcars_theme'].state ]]], or theme: { entity: … }", t.value)
	case jsTemplate.MatchString(t.value):
		code := strings.TrimSpace(jsTemplate.FindStringSubmatch(t.value)[1])
		if code == "" {
			say("theme: the template is empty: write [[[ return 'nemesis-blue' ]]] or a test of states['…']")
			return Theme{}
		}
		th := Theme{Template: code, Line: t.line}
		for _, m := range statesIndex.FindAllStringSubmatch(code, -1) {
			th.Reads = append(th.Reads, m[1])
		}
		sort.Strings(th.Reads)
		th.Reads = slices.Compact(th.Reads)
		return th
	case t.value == "":
		say("theme: give a theme's name: %s", strings.Join(render.Themes(), ", "))
	case ThemeName(t.value) != t.value:
		say("theme %q: there's no such theme. The themes are %s", t.value, strings.Join(render.Themes(), ", "))
	default:
		return Theme{Name: t.value, Line: t.line}
	}
	return Theme{}
}

// CheckThemes compares the themes of a loaded site with Home Assistant's
// current states (entity id → state) and the options of its selects (entity
// id → options), and returns warnings: entities the themes follow that Home
// Assistant doesn't have, a select with options that aren't themes' names,
// and another entity whose state isn't one.
func CheckThemes(s *Site, states map[string]string, options map[string][]string) []Problem {
	var ps []Problem
	seen := map[int]bool{} // a page shares its site's theme
	check := func(t Theme) {
		if len(t.Reads) == 0 || seen[t.Line] {
			return
		}
		seen[t.Line] = true
		for _, id := range t.Reads {
			if _, ok := states[id]; ok {
				continue
			}
			if t.Entity != "" {
				ps = append(ps, Problem{t.Line, fmt.Sprintf("theme: %s is not in Home Assistant: the pages show the default theme until it names one", id)})
			} else {
				ps = append(ps, Problem{t.Line, fmt.Sprintf("theme: the template reads %s, which is not in Home Assistant", id)})
			}
		}
		if t.Entity == "" {
			return
		}
		st, ok := states[t.Entity]
		if !ok {
			return
		}
		if opts, ok := options[t.Entity]; ok {
			var bad []string
			for _, o := range opts {
				if ThemeName(o) == "" {
					bad = append(bad, fmt.Sprintf("%q", o))
				}
			}
			if len(bad) > 0 {
				ps = append(ps, Problem{t.Line, fmt.Sprintf("theme: %s's options %s are not themes' names: while one of them is selected, the pages keep the theme they have. The themes are %s",
					t.Entity, strings.Join(bad, ", "), strings.Join(render.Themes(), ", "))})
			}
			return
		}
		if ThemeName(st) == "" {
			ps = append(ps, Problem{t.Line, fmt.Sprintf("theme: %s is %q, not a theme's name: the pages keep the theme they have until it names one", t.Entity, st)})
		}
	}
	check(s.Theme)
	for _, p := range s.Pages {
		check(p.Theme)
	}
	return ps
}
