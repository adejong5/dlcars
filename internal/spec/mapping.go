package spec

import (
	_ "embed"
	"fmt"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed conformance.yaml
var conformanceYAML []byte

// How Duotronic LCARS keeps a rule (Entry.Kept).
const (
	Server = "server"
	Site   = "site"
	Both   = "both"
	Breaks = "breaks"
	NA     = "n/a"
)

// An Entry is how Duotronic LCARS meets one rule: its side of it, never the
// rule's words (conformance.yaml explains each field).
type Entry struct {
	Kept     string   `yaml:"kept"`
	How      string   `yaml:"how"`
	Test     string   `yaml:"test"`
	Settings []string `yaml:"settings"`
	Docs     []string `yaml:"docs"`
	Warns    bool     `yaml:"warns"`
	Partly   string   `yaml:"partly"`
	Issue    int      `yaml:"issue"`
	Unsure   string   `yaml:"unsure"`
}

// A Mapping is every rule's entry, by id.
type Mapping map[string]Entry

// LoadMapping parses the embedded conformance.yaml.
func LoadMapping() (Mapping, error) {
	var m Mapping
	if err := yaml.Unmarshal(conformanceYAML, &m); err != nil {
		return nil, fmt.Errorf("conformance.yaml: %w", err)
	}
	return m, nil
}

// IDs are the mapping's rule ids, in the spec's order.
func (m Mapping) IDs() []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return Less(ids[i], ids[j]) })
	return ids
}

// Check compares the mapping with the index: each rule mapped once, nothing
// mapped that the index doesn't have, and each entry's fields as its kind
// needs them. It returns every problem found.
func (m Mapping) Check(x *Index) []string {
	var ps []string
	for _, r := range x.Rules {
		if _, ok := m[r.ID]; !ok {
			ps = append(ps, fmt.Sprintf("%s (%s, %s) isn't mapped: decide how Duotronic LCARS meets it", r.ID, r.Strength, r.Title))
		}
	}
	for _, id := range m.IDs() {
		e := m[id]
		if _, ok := x.Rule(id); !ok {
			ps = append(ps, fmt.Sprintf("%s is mapped, but the pinned spec has no such rule", id))
		}
		if strings.TrimSpace(e.How) == "" {
			ps = append(ps, id+": no how")
		}
		switch e.Kept {
		case Server, Both:
			if e.Test == "" {
				ps = append(ps, id+": a "+e.Kept+" rule names its test, or test: none")
			}
		case Site, Breaks, NA:
			if e.Test != "" {
				ps = append(ps, id+": test is for server and both")
			}
		default:
			ps = append(ps, fmt.Sprintf("%s: kept %q isn't server, site, both, breaks or n/a", id, e.Kept))
		}
		if e.Issue != 0 && e.Kept != Breaks && e.Partly == "" {
			ps = append(ps, id+": issue is for what breaks")
		}
		if e.Partly != "" && (e.Kept == Breaks || e.Kept == NA) {
			ps = append(ps, id+": partly is for a rule that is kept")
		}
	}
	return ps
}

// Excepted are the musts Duotronic LCARS breaks: the ids its conformance
// statement names.
func (m Mapping) Excepted(x *Index) []string {
	var ids []string
	for _, r := range x.Rules {
		if r.Strength == "must" && m[r.ID].Kept == Breaks {
			ids = append(ids, r.ID)
		}
	}
	return ids
}
