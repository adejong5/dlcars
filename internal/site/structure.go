package site

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

// Structural templates (#85, decision 1c): a template in a setting that
// takes none otherwise (a page's slug, a section's type, a list of items)
// is worked out before the site is built. The site file is a template of
// itself: Structure.Build puts each template's result in its place and
// builds the site from that, and a new result builds it again.

// Structure is a site file with structural templates: the site is built
// from it once they have results (Build).
type Structure struct {
	// Templates are the structural templates, in the file's order, each
	// bound to the variables in scope where it is: its page's, else the
	// site's.
	Templates []Template
	name      string
	root      *yaml.Node   // the file, as read and migrated
	nodes     []*yaml.Node // in root, one per template
	warns     []Problem    // the migration's
	// images are the image files the last build read (the load's, at
	// first): a build reads again only those whose file has changed.
	mu     sync.Mutex
	images map[string]keptRead
}

// Build builds the site with results, one per template in Templates, in
// their places. A result written as a template is refused: a result is
// never run as one.
func (x *Structure) Build(results []string) (*Site, error) {
	if len(results) != len(x.Templates) {
		return nil, fmt.Errorf("%d results for %d structural templates", len(results), len(x.Templates))
	}
	root, copies := cloneNode(x.root)
	errs := &Errors{File: x.name}
	for i, n := range x.nodes {
		if err := put(copies[n], results[i]); err != nil {
			errs.Problems = append(errs.Problems, Problem{n.Line, err.Error()})
		}
	}
	if len(errs.Problems) > 0 {
		return nil, errs
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	img := newImageFiles(x.name)
	img.prior = x.images
	defer img.close()
	st, err := finish(root, append([]Problem(nil), x.warns...), errs, img)
	x.images = img.kept()
	return st, err
}

// put puts a structural template's result v in node n's place: a list or
// a mapping, written as YAML or JSON, when it begins with [ or {, or runs
// over lines; otherwise a scalar, typed as YAML types it (3 a number).
func put(n *yaml.Node, v string) error {
	if writtenAsTemplate(v) {
		return fmt.Errorf("the template gave %q, which is written as a template: a result is never run as one", v)
	}
	t := strings.TrimSpace(v)
	if strings.HasPrefix(t, "[") || strings.HasPrefix(t, "{") || strings.Contains(t, "\n") {
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(t), &doc); err == nil && len(doc.Content) == 1 {
			if c := doc.Content[0]; c.Kind == yaml.SequenceNode || c.Kind == yaml.MappingNode {
				if err := safeResult(c); err != nil {
					return fmt.Errorf("the template gave %q, %v", v, err)
				}
				setLines(c, n.Line)
				*n = *c
				return nil
			}
		} else if err != nil && !strings.Contains(t, "\n") {
			return fmt.Errorf("the template gave %q, which isn't a list or a mapping (%v)", v, strings.TrimPrefix(err.Error(), "yaml: "))
		}
	}
	*n = yaml.Node{Kind: yaml.ScalarNode, Value: t, Line: n.Line, Column: n.Column}
	return nil
}

// writtenAsTemplate reports whether v is written as a template.
func writtenAsTemplate(v string) bool {
	_, ok, _ := ParseTemplate(v, "sensor.x", 0)
	return ok || strings.Contains(v, "[[[")
}

// resultActionKeys are the settings that make a press act: a list or mapping
// result can't hold them, so a state can't put a press that calls an
// action on a console.
var resultActionKeys = map[string]bool{"tap_action": true, "hold_action": true, "double_tap_action": true,
	"perform_action": true, "service": true, "data": true, "service_data": true, "target": true}

// safeResult checks a list or mapping result as YAML read it: none of its
// values, its escapes decoded, may be written as a template, and none of
// its keys may make a press act (resultActionKeys).
func safeResult(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if writtenAsTemplate(n.Value) {
			return fmt.Errorf("which holds %q, written as a template: a result is never run as one", n.Value)
		}
	case yaml.AliasNode:
		return fmt.Errorf("which holds an alias (*%s): a result has none", n.Value)
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i].Value; resultActionKeys[k] {
				return fmt.Errorf("which holds %s: a result can't make a press act; write actions in the site file", k)
			}
		}
	}
	for _, c := range n.Content {
		if err := safeResult(c); err != nil {
			return err
		}
	}
	return nil
}

// setLines puts a result's nodes at line, its template's: the site's
// problems in it are at the template.
func setLines(n *yaml.Node, line int) {
	n.Line = line
	for _, c := range n.Content {
		setLines(c, line)
	}
}

// cloneNode copies a node tree, and gives each node's copy.
func cloneNode(n *yaml.Node) (*yaml.Node, map[*yaml.Node]*yaml.Node) {
	copies := map[*yaml.Node]*yaml.Node{}
	var clone func(n *yaml.Node) *yaml.Node
	clone = func(n *yaml.Node) *yaml.Node {
		if n == nil {
			return nil
		}
		c := *n
		copies[n] = &c
		c.Content = nil
		for _, x := range n.Content {
			c.Content = append(c.Content, clone(x))
		}
		c.Alias = clone(n.Alias)
		return &c
	}
	return clone(n), copies
}

// candidate is a scalar written as a template, where it is: its parent
// (a mapping, whose value it is, or a list) and its page (-1 outside the
// pages).
type candidate struct {
	node, parent *yaml.Node
	page         int
}

// candidates are the file's scalars written as templates, but for those
// that are never structural: in variables (they are templates of their
// own), in presets (an item that takes one takes its templates), and in
// a slider's style and text (LCARdS's slider runs them).
func candidates(root *yaml.Node) []candidate {
	var out []candidate
	var walk func(n, parent *yaml.Node, page int, top bool)
	walk = func(n, parent *yaml.Node, page int, top bool) {
		switch n.Kind {
		case yaml.DocumentNode:
			for _, c := range n.Content {
				walk(c, n, page, true)
			}
		case yaml.ScalarNode:
			if parent != nil && parent.Kind != yaml.DocumentNode && looksTemplate(n) {
				out = append(out, candidate{n, parent, page})
			}
		case yaml.SequenceNode:
			for _, c := range n.Content {
				walk(c, n, page, false)
			}
		case yaml.MappingNode:
			slider := false
			if t := valueAt(n, "type"); t != nil && t.Kind == yaml.ScalarNode {
				slider = contains(sectionTypeNames(KindSlider), t.Value)
			}
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i].Value, n.Content[i+1]
				switch {
				case k == "variables", top && k == "presets", slider && (k == "style" || k == "text"):
					continue
				case top && k == "pages" && v.Kind == yaml.SequenceNode:
					for p, c := range v.Content {
						walk(c, v, p, false)
					}
					continue
				}
				walk(v, n, page, false)
			}
		}
	}
	walk(root, nil, -1, false)
	return out
}

// remove takes n out of parent: its key and it from a mapping, or it
// from a list.
func remove(parent, n *yaml.Node) {
	for i, c := range parent.Content {
		if c != n {
			continue
		}
		if parent.Kind == yaml.MappingNode && i%2 == 1 {
			parent.Content = append(parent.Content[:i-1], parent.Content[i+1:]...)
		} else {
			parent.Content = append(parent.Content[:i], parent.Content[i+1:]...)
		}
		return
	}
}

// structure finds the file's structural templates: its scalars written as
// templates that the site, built as the file is written, doesn't run. A
// template where the file can't be read as written (a number, a list, a
// mapping) is one; it is set aside, and the file read again without it.
// When there are none, the site is the one built (nil when the file can't
// be read, for finish to say why); an error when one of them can't be
// read, or the site has problems.
func structure(name string, root *yaml.Node, warns []Problem, img *imageFiles) (*Structure, *Site, error) {
	cands := candidates(root)
	if len(cands) == 0 {
		return nil, nil, nil
	}
	aside := map[*yaml.Node]bool{}
	var built *Site
	buildErrs := &Errors{File: name}
	for {
		c, copies := cloneNode(root)
		for _, cd := range cands {
			if aside[cd.node] {
				remove(copies[cd.parent], copies[cd.node])
			}
		}
		var f fileYAML
		err := c.Decode(&f)
		if err == nil {
			buildErrs = &Errors{File: name}
			built = build(&f, buildErrs, img)
			break
		}
		// A template where the file wants a number, a list or a mapping
		// (yaml's type errors), or a whole item of a list (where an item's
		// own reading refuses it), is set aside; a problem of the
		// settings' own, such as a template refused where one decides
		// alone, isn't.
		lines, ownErr := map[int]bool{}, true
		var te *yaml.TypeError
		if errors.As(err, &te) {
			ownErr = false
		}
		for _, p := range yamlProblems(err) {
			lines[p.Line] = true
		}
		more := false
		for _, cd := range cands {
			if !aside[cd.node] && lines[cd.node.Line] && (!ownErr || cd.parent.Kind == yaml.SequenceNode) {
				aside[cd.node], more = true, true
			}
		}
		if !more {
			break // a problem of its own: the site's build says it
		}
	}
	x := &Structure{name: name, root: root, warns: warns, images: img.kept()}
	errs := &Errors{File: name}
	for _, cd := range cands {
		if !aside[cd.node] && (built == nil || built.seen[cd.node.Value]) {
			continue
		}
		t, _, err := ParseTemplate(cd.node.Value, "", cd.node.Line)
		if err == nil && built != nil {
			scope := built.Variables
			if cd.page >= 0 && cd.page < len(built.Pages) {
				scope = built.Pages[cd.page].Variables
			}
			err = t.bind(scope)
		}
		if err != nil {
			errs.Problems = append(errs.Problems, Problem{cd.node.Line, err.Error()})
			continue
		}
		x.Templates = append(x.Templates, t)
		x.nodes = append(x.nodes, cd.node)
	}
	if len(errs.Problems) > 0 {
		sortProblems(errs.Problems)
		return nil, nil, errs
	}
	if len(x.Templates) > 0 {
		return x, nil, nil
	}
	if built == nil {
		return nil, nil, nil // the file can't be read: finish says why
	}
	// None: the site built here, from the file as written, is the site.
	if len(buildErrs.Problems) > 0 {
		sortProblems(buildErrs.Problems)
		return nil, nil, buildErrs
	}
	built.Warnings = append(warns, built.Warnings...)
	sortProblems(built.Warnings)
	built.src = sourceOf(root)
	return nil, built, nil
}
