package site

import (
	"slices"
	"strings"
	"testing"
)

// A setting's text is a template when it is [[[ … ]]], Jinja2 as LCARdS
// finds it, or has a token that reads a state; other braces are text.
func TestParseTemplate(t *testing.T) {
	for _, tc := range []struct {
		text, entity string
		ok           bool
		syntax       Syntax
		reads        []string
		err          string
	}{
		{"nemesis-blue", "", false, "", nil, ""},
		{"{not a token}", "", false, "", nil, ""},
		{"{{ states('sensor.x') }} {{ state_attr('light.y', 'a') }} {{ states.sun.sun.state }}", "", true, SyntaxJinja, []string{"light.y", "sensor.x", "sun.sun"}, ""},
		{"{% if is_state('input_boolean.z', 'on') %}a{% endif %}", "", true, SyntaxJinja, []string{"input_boolean.z"}, ""},
		{"a {{ b", "", false, "", nil, ""},
		{"[[[ return states['sensor.a'].state + states[\"sensor.b\"].state ]]]", "", true, SyntaxJS, []string{"sensor.a", "sensor.b"}, ""},
		{"[[[ return entity.state ]]]", "light.bridge", true, SyntaxJS, []string{"light.bridge"}, ""},
		{"[[[ ]]]", "", true, "", nil, "the template is empty"},
		{"T {states.sensor.a.state} {states.sensor.b.attributes.unit}", "", true, SyntaxToken, []string{"sensor.a", "sensor.b"}, ""},
		{"{entity.state} {entity.name}", "light.bridge", true, SyntaxToken, []string{"light.bridge"}, ""},
		{"{entity.state}", "", true, "", nil, "there is no entity here"},
		{"{states.sensor.state}", "", true, "", nil, "names no entity"},
		{"{states.sensor.a.last_changed}", "", true, "", nil, "a token reads a state or an attribute"},
	} {
		tp, ok, err := ParseTemplate(tc.text, tc.entity, 3)
		if ok != tc.ok {
			t.Errorf("%s: template %v, want %v", tc.text, ok, tc.ok)
			continue
		}
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%s: error %v, want %q", tc.text, err, tc.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.text, err)
			continue
		}
		if tp.Syntax != tc.syntax || !slices.Equal(tp.Reads(), tc.reads) {
			t.Errorf("%s: %s reading %v, want %s reading %v", tc.text, tp.Syntax, tp.Reads(), tc.syntax, tc.reads)
		}
		if ok && (tp.Line != 3 || tp.Entity != tc.entity) {
			t.Errorf("%s: line %d, entity %q", tc.text, tp.Line, tp.Entity)
		}
	}
}

// Two templates are the same when their syntax, text and entity are.
func TestTemplateKey(t *testing.T) {
	a, _, _ := ParseTemplate("{entity.state}", "light.a", 1)
	b, _, _ := ParseTemplate("{entity.state}", "light.b", 2)
	c, _, _ := ParseTemplate("{entity.state}", "light.a", 9)
	if a.Key() == b.Key() || a.Key() != c.Key() {
		t.Errorf("keys: %q %q %q", a.Key(), b.Key(), c.Key())
	}
}
