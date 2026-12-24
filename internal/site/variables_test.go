package site

import (
	"strings"
	"testing"
)

// A page's variables are its site's with its own over them; a value is
// any YAML, and a template is run as one. A theme's template reads the
// variables of its scope.
func TestVariables(t *testing.T) {
	st, err := Parse("t.yaml", []byte(`
variables:
  accent: blue
  deck: { name: Bridge, number: 1 }
  shift: "{states.input_select.shift.state}"
theme: "nemesis-{variables.accent}"
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: light.bridge }] }]]
  - path: b
    title: B
    variables:
      accent: red
    theme: "[[[ return 'nemesis-' + variables.accent ]]]"
    columns: [[{ type: cells, items: [{ entity: light.bridge }] }]]
`))
	if err != nil {
		t.Fatal(err)
	}
	if v := st.Variables["deck"].Value.(map[string]any); v["name"] != "Bridge" || st.Variables["shift"].Template == nil {
		t.Errorf("site variables: %+v", st.Variables)
	}
	if st.Pages[1].Variables["accent"].Value != "red" || st.Pages[1].Variables["deck"].Value == nil || st.Pages[0].Variables["accent"].Value != "blue" {
		t.Errorf("page variables: %+v, %+v", st.Pages[0].Variables, st.Pages[1].Variables)
	}
	site, b := st.Theme.Template, st.Pages[1].Theme.Template
	if len(site.Vars) != 1 || site.Vars["accent"].Value != "blue" {
		t.Errorf("the site theme's variables: %+v", site.Vars)
	}
	if len(b.Vars) != 3 || b.Vars["accent"].Value != "red" {
		t.Errorf("page b's theme's variables: %+v", b.Vars)
	}
	if st.Pages[0].Theme.Template.Key() != site.Key() {
		t.Error("page a doesn't share its site's theme")
	}
}

// Variables that can't be one are errors at their line.
func TestVariableProblems(t *testing.T) {
	for _, tc := range []struct{ name, yaml, want string }{
		{"a list", "variables: [a]\n", "variables: write a mapping of names to values or templates"},
		{"a bad name", "variables: { 2x: a }\n", `variable "2x": a name is letters, digits and _`},
		{"reading variables", "variables: { a: b, c: \"{variables.a}\" }\n", "variable c: a variable's template can't read other variables"},
		{"a bad token", "variables: { a: \"{states.x}\" }\n", "variable a: {states.x} names no entity"},
		{"an unknown variable", "variables: { a: b }\ntheme: \"{variables.c}\"\n", "{variables.c}: there's no such variable here. The variables are a"},
		{"no variables", "theme: \"{variables.c}\"\n", "{variables.c}: there are no variables here"},
		{"on a page", "pages:\n  - path: p\n    title: P\n    variables: { 1: x }\n    columns: [[{ type: cells, items: [{ entity: light.bridge }] }]]\n", `page "p": variable "1"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			y := tc.yaml
			if !strings.Contains(y, "pages:") {
				y += "pages:\n  - path: p\n    title: P\n    columns: [[{ type: cells, items: [{ entity: light.bridge }] }]]\n"
			}
			_, err := Parse("t.yaml", []byte(y))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
