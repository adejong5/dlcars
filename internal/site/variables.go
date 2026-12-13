package site

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Var is a variable templates read, as variables.name: a value the site
// file gives, or a template's result.
type Var struct {
	Value    any       // the value, as JSON has it; nil for a template
	Template *Template // a template whose result is the value; it reads no variables
	Line     int
}

// Variables are a site's or a page's variables, by name: a page's are its
// site's with its own over them.
type Variables map[string]Var

// varName is a variable's name, as JavaScript reads it: variables.name.
var varName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// variablesYAML is variables as the site file writes them: a mapping of
// names to values or templates.
type variablesYAML struct {
	names []string
	nodes map[string]*yaml.Node
	lines map[string]int
	line  int
	bad   string
}

func (v *variablesYAML) UnmarshalYAML(n *yaml.Node) error {
	v.line = n.Line
	if n.Kind != yaml.MappingNode {
		v.bad = "variables: write a mapping of names to values or templates, like { room: bridge, warm: \"[[[ return states['sensor.demo_temperature'].state > 75 ]]]\" }"
		return nil
	}
	v.nodes, v.lines = map[string]*yaml.Node{}, map[string]int{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i].Value
		v.names = append(v.names, k)
		v.nodes[k], v.lines[k] = n.Content[i+1], n.Content[i].Line
	}
	return nil
}

// variables builds a scope's variables: those of the scope around it
// (outer), with v's over them. where names its owner in problems ("" for
// the site).
func (b *builder) variables(v variablesYAML, outer Variables, where string) Variables {
	say := func(line int, format string, a ...any) {
		if where != "" {
			format = where + ": " + format
		}
		b.add(line, format, a...)
	}
	if v.bad != "" {
		say(v.line, "%s", v.bad)
		return outer
	}
	if len(v.names) == 0 {
		return outer
	}
	out := Variables{}
	for k, x := range outer {
		out[k] = x
	}
	for _, name := range v.names {
		line, n := v.lines[name], v.nodes[name]
		if !varName.MatchString(name) {
			say(line, "variable %q: a name is letters, digits and _, not starting with a digit, as templates read it: variables.%s", name, name)
			continue
		}
		if n.Kind == yaml.ScalarNode && n.Tag == "!!str" {
			t, ok, err := ParseTemplate(n.Value, "", n.Line)
			if err != nil {
				say(n.Line, "variable %s: %s", name, err)
				continue
			}
			if ok {
				if t.readsVariables() {
					say(n.Line, "variable %s: a variable's template can't read other variables", name)
					continue
				}
				out[name] = Var{Template: &t, Line: line}
				continue
			}
		}
		var x any
		if err := n.Decode(&x); err != nil {
			say(n.Line, "variable %s: %v", name, err)
			continue
		}
		out[name] = Var{Value: jsonable(x), Line: line}
	}
	return out
}

// readsVariables reports whether t reads variables: a {variables.…} token,
// or JavaScript that names them.
func (t Template) readsVariables() bool {
	switch t.Syntax {
	case SyntaxJS, SyntaxJinja:
		return strings.Contains(t.Source, "variables")
	case SyntaxToken:
		return slices.ContainsFunc(Tokens(t.Source), func(tk Token) bool { return tk.Path[0] == "variables" })
	}
	return false
}

// bind gives t the variables of scope it reads: those its tokens name, or
// for JavaScript or Jinja2 that names variables, all of them. A token that names a
// variable the scope doesn't have is an error.
func (t *Template) bind(scope Variables) error {
	if !t.readsVariables() {
		return nil
	}
	vars := Variables{}
	switch t.Syntax {
	case SyntaxJS, SyntaxJinja:
		vars = scope
	case SyntaxToken:
		for _, tk := range Tokens(t.Source) {
			if tk.Path[0] != "variables" {
				continue
			}
			v, ok := scope[tk.Path[1]]
			if !ok {
				names := make([]string, 0, len(scope))
				for k := range scope {
					names = append(names, k)
				}
				sort.Strings(names)
				if len(names) == 0 {
					return fmt.Errorf("{variables.%s}: there are no variables here: give them under variables, at the top or on the page", tk.Path[1])
				}
				return fmt.Errorf("{variables.%s}: there's no such variable here. The variables are %s", tk.Path[1], strings.Join(names, ", "))
			}
			vars[tk.Path[1]] = v
		}
	}
	if len(vars) > 0 {
		t.Vars = vars
	}
	return nil
}

// varsKey is the part of a template's key its variables make: each one's
// name and value, or its template's key.
func (vs Variables) key() string {
	names := make([]string, 0, len(vs))
	for k := range vs {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, k := range names {
		v := vs[k]
		b.WriteString("\x00" + k + "=")
		if v.Template != nil {
			b.WriteString("tpl:" + v.Template.Key())
		} else {
			fmt.Fprintf(&b, "%#v", v.Value)
		}
	}
	return b.String()
}
