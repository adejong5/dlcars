package site

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Syntax is a template's language.
type Syntax string

const (
	// SyntaxJS is JavaScript, written [[[ … ]]], run as LCARdS runs its
	// cards' templates.
	SyntaxJS Syntax = "js"
	// SyntaxToken is text with LCARdS's tokens in it:
	// {states.sensor.demo_temperature.state}, {entity.attributes.unit}.
	SyntaxToken Syntax = "token"
	// SyntaxJinja is Home Assistant's Jinja2, {{ … }}, which Home
	// Assistant renders.
	SyntaxJinja Syntax = "jinja"
	// SyntaxEntity is an entity: written as a template (Of), whose result
	// names the entity. Its result is a copy of that entity's state, with
	// its id as an attribute (a mirror), so what shows it follows it as it
	// follows any entity.
	SyntaxEntity Syntax = "entity"
)

// TemplateDomain is the domain of templates' results: a template's result
// is the state tpl.<hash> (Template.ID), and an entity's mirror is
// tpl.entity_<hash>.
const (
	TemplateDomain = "tpl"
	mirrorPrefix   = TemplateDomain + ".entity_"
)

// IsMirror reports whether id is a templated entity's mirror.
func IsMirror(id string) bool { return strings.HasPrefix(id, mirrorPrefix) }

// IsEntityID reports whether s is written as an entity id: domain.object_id.
func IsEntityID(s string) bool { return entityRe.MatchString(s) }

// Template is a value worked out from Home Assistant's states, again
// whenever what it reads of them changes.
type Template struct {
	Syntax Syntax
	// Source is the JavaScript between [[[ and ]]], trimmed, or the text
	// with tokens or Jinja2.
	Source string
	// Entity is the entity a template's entity (and {entity.…}) is: the
	// element's own; "" where there is none, as for a theme.
	Entity string
	// Vars are the variables it reads (variables.name), from its scope:
	// its page's or its site's.
	Vars Variables
	Line int // its line in the site file
	// Of is an entity's template (SyntaxEntity): the template whose result
	// names the entity.
	Of *Template
}

// IsZero reports whether t is no template.
func (t Template) IsZero() bool { return t.Syntax == "" }

// Key is what makes two templates the same: the same key, the same result,
// wherever they are written.
func (t Template) Key() string {
	if t.Of != nil {
		return string(t.Syntax) + "\x00" + t.Of.Key()
	}
	return string(t.Syntax) + "\x00" + t.Entity + "\x00" + t.Source + t.Vars.key()
}

// ID is the entity id of a template's result: tpl.<hash> of its key, or
// for an entity's template, its mirror, tpl.entity_<hash>.
func (t Template) ID() string {
	h := sha256.Sum256([]byte(t.Key()))
	prefix := TemplateDomain + "."
	if t.Syntax == SyntaxEntity {
		prefix = mirrorPrefix
	}
	return prefix + hex.EncodeToString(h[:8])
}

// Reads are the entities a template names in its text: its tokens', and a
// JavaScript template's states['…'] with the id written out. One that
// builds an id in code is found as it runs; these are for checking a site
// file against Home Assistant.
func (t Template) Reads() []string {
	var ids []string
	switch t.Syntax {
	case SyntaxEntity:
		return t.Of.Reads()
	case SyntaxJS:
		for _, m := range statesIndex.FindAllStringSubmatch(t.Source, -1) {
			ids = append(ids, m[1])
		}
		if t.Entity != "" && strings.Contains(t.Source, "entity") {
			ids = append(ids, t.Entity)
		}
	case SyntaxToken:
		for _, tk := range Tokens(t.Source) {
			if id := tk.Entity(t.Entity); id != "" {
				ids = append(ids, id)
			}
		}
	case SyntaxJinja:
		for _, m := range jinjaReads.FindAllStringSubmatch(t.Source, -1) {
			ids = append(ids, m[1]+m[2])
		}
	}
	sort.Strings(ids)
	return slices.Compact(ids)
}

// jsTemplate is a [[[ … ]]] template, its code in group 1.
var jsTemplate = regexp.MustCompile(`(?s)^\[\[\[(.*)\]\]\]$`)

// jinjaReads are the entities a Jinja2 template names: states('…'),
// is_state('…', …), state_attr('…', …) and the like, or states.domain.id.
var jinjaReads = regexp.MustCompile(`(?:\b(?:states|is_state|state_attr|is_state_attr|state_translated)\(\s*['"]([a-z_]+\.[a-z0-9_]+)['"]|\bstates\.([a-z_]+\.[a-z0-9_]+)\b)`)

// isJinja reports whether s is Jinja2, as LCARdS finds it: {{ … }},
// {% … %} or {# … #}.
func isJinja(s string) bool {
	return strings.Contains(s, "{{") && strings.Contains(s, "}}") ||
		strings.Contains(s, "{%") && strings.Contains(s, "%}") ||
		strings.Contains(s, "{#") && strings.Contains(s, "#}")
}

// ParseTemplate reads a setting's text as a template: [[[ … ]]], Jinja2,
// or text with at least one LCARdS token. ok is false for plain text, which is
// the value itself. A template that can't be worked out (an empty one, a
// token that names nothing) gives an error that says how to write it.
func ParseTemplate(s, entity string, line int) (t Template, ok bool, err error) {
	v := strings.TrimSpace(s)
	if m := jsTemplate.FindStringSubmatch(v); m != nil {
		code := strings.TrimSpace(m[1])
		if code == "" {
			return Template{}, true, fmt.Errorf("the template is empty: write the code that gives the value, like [[[ return states['input_select.lcars_theme'].state ]]]")
		}
		return Template{Syntax: SyntaxJS, Source: code, Entity: entity, Line: line}, true, nil
	}
	if isJinja(s) {
		return Template{Syntax: SyntaxJinja, Source: s, Entity: entity, Line: line}, true, nil
	}
	tks := Tokens(s)
	if len(tks) == 0 {
		return Template{}, false, nil
	}
	for _, tk := range tks {
		if msg := tk.check(entity); msg != "" {
			return Template{}, true, fmt.Errorf("%s", msg)
		}
	}
	return Template{Syntax: SyntaxToken, Source: s, Entity: entity, Line: line}, true, nil
}

// Token is one of LCARdS's tokens in a text, {states.sensor.x.state}: its
// place in the text and its path, split at dots.
type Token struct {
	Start, End int // the braces included
	Path       []string
}

// tokenRe is a token's braces, as LCARdS finds them: not {{, {% or {#
// (Jinja2), nor its data sources'.
var tokenRe = regexp.MustCompile(`\{([^{}]+)\}`)

// Tokens are the tokens in s that read states or variables: {states.…},
// {entity.…} and {variables.…}, as LCARdS writes them. Other braces are
// text.
func Tokens(s string) []Token {
	var out []Token
	for _, m := range tokenRe.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > 0 && s[m[0]-1] == '{' {
			continue // {{ … }}: Jinja2
		}
		in := strings.TrimSpace(s[m[2]:m[3]])
		if strings.HasPrefix(in, "%") || strings.HasPrefix(in, "#") {
			continue
		}
		path := strings.Split(in, ".")
		if path[0] != "states" && path[0] != "entity" && path[0] != "variables" {
			continue
		}
		out = append(out, Token{Start: m[0], End: m[1], Path: path})
	}
	return out
}

// Entity is the entity a token reads: its states.domain.object_id, or for
// {entity.…} the template's own (entity); "" for a variable.
func (tk Token) Entity(entity string) string {
	switch tk.Path[0] {
	case "entity":
		return entity
	case "variables":
		return ""
	}
	if len(tk.Path) >= 3 {
		return tk.Path[1] + "." + tk.Path[2]
	}
	return ""
}

// Field is what a token reads of its entity: "state", "name" (its friendly
// name), or "attributes" with Attr the attribute.
func (tk Token) Field() (field, attr string) {
	rest := tk.Path[1:]
	if tk.Path[0] == "states" {
		rest = tk.Path[min(3, len(tk.Path)):]
	}
	switch {
	case len(rest) == 1 && (rest[0] == "state" || rest[0] == "name"):
		return rest[0], ""
	case len(rest) == 2 && rest[0] == "attributes":
		return "attributes", rest[1]
	}
	return "", ""
}

// check says what's wrong with a token in a template whose entity is
// entity, or "".
func (tk Token) check(entity string) string {
	text := "{" + strings.Join(tk.Path, ".") + "}"
	if tk.Path[0] == "variables" {
		if len(tk.Path) < 2 || tk.Path[1] == "" {
			return fmt.Sprintf("%s names no variable: write {variables.name}", text)
		}
		return ""
	}
	if tk.Path[0] == "entity" && entity == "" {
		return fmt.Sprintf("%s: there is no entity here: name one, like {states.sensor.demo_temperature.state}", text)
	}
	if tk.Path[0] == "states" && (len(tk.Path) < 4 || !entityRe.MatchString(tk.Path[1]+"."+tk.Path[2])) {
		return fmt.Sprintf("%s names no entity: write {states.domain.object_id.state}, like {states.sensor.demo_temperature.state}", text)
	}
	if f, _ := tk.Field(); f == "" || f == "name" && tk.Path[0] == "states" {
		return fmt.Sprintf("%s: a token reads a state or an attribute: {…state} or {…attributes.name}", text)
	}
	return ""
}
