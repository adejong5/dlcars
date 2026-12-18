package site

import (
	"bytes"
	"crypto/sha256"
	"reflect"

	"go.yaml.in/yaml/v3"
)

// ChangedPages compares two builds of a site: all, when what every page
// shows changed (the site's settings, its controls, or its pages' slugs
// and titles, which every sidebar lists), else the slugs of the pages that
// changed. Each build is compared both as written (the YAML it was built
// from, which settings kept as code, such as a control's state rule or a
// tile's states, come from) and as built (lines and image files included),
// so a page that moved in the file, or whose picture's file changed,
// counts as changed.
func ChangedPages(old, now *Site) (all bool, changed []string) {
	if old == nil || now == nil || old.src == nil || now.src == nil ||
		len(old.Pages) != len(now.Pages) || old.src.site != now.src.site || len(old.src.pages) != len(old.Pages) || len(now.src.pages) != len(now.Pages) {
		return true, nil
	}
	o, n := *old, *now
	for _, s := range []*Site{&o, &n} {
		// The pages compare one by one; the images, with the pictures that
		// show them; the warnings and the build's bookkeeping show on no
		// page.
		s.Pages, s.Images, s.Warnings, s.Structure, s.seen, s.src = nil, nil, nil, nil, nil, nil
	}
	if !same(o, n) {
		return true, nil
	}
	for i := range old.Pages {
		op, np := &old.Pages[i], &now.Pages[i]
		if op.Slug != np.Slug || op.Title != np.Title || !same(op.Fields, np.Fields) {
			return true, nil
		}
	}
	for i := range old.Pages {
		if old.src.pages[i] != now.src.pages[i] || !same(old.Pages[i], now.Pages[i]) {
			changed = append(changed, now.Pages[i].Slug)
		}
	}
	return false, changed
}

// buildSource is the YAML a site was built from, as prints: the file
// without its pages, and each page.
type buildSource struct {
	site  [32]byte
	pages [][32]byte
}

// sourceOf prints the file root (read and migrated, with any structural
// results in place) for ChangedPages; nil if it has no pages list.
func sourceOf(root *yaml.Node) *buildSource {
	if root == nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	m := root.Content[0]
	rest := *m
	rest.Content = nil
	src := &buildSource{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Value == "pages" && v.Kind == yaml.SequenceNode {
			for _, p := range v.Content {
				src.pages = append(src.pages, printNode(p))
			}
			continue
		}
		rest.Content = append(rest.Content, k, v)
	}
	src.site = printNode(&rest)
	return src
}

func printNode(n *yaml.Node) [32]byte {
	b, err := yaml.Marshal(n)
	if err != nil {
		return [32]byte{} // a node that can't be written compares unequal to any that can
	}
	return sha256.Sum256(b)
}

// same is reflect.DeepEqual, but any two funcs are the same: what a
// setting kept as code (a control's state rule, a tile's formatter) was
// built from is compared as written (buildSource). Images compare by
// their content's hash, and bytes as bytes.
func same(a, b any) bool {
	return sameValue(reflect.ValueOf(a), reflect.ValueOf(b), map[[2]uintptr]bool{})
}

// imageType compares by its Name, its content's hash, not byte by byte.
var imageType = reflect.TypeFor[*Image]()

func sameValue(a, b reflect.Value, seen map[[2]uintptr]bool) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Func:
		return true
	case reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		if a.Pointer() == b.Pointer() {
			return true
		}
		if a.Type() == imageType {
			return a.Elem().FieldByName("Name").String() == b.Elem().FieldByName("Name").String() // its content's hash
		}
		k := [2]uintptr{a.Pointer(), b.Pointer()}
		if seen[k] {
			return true
		}
		seen[k] = true
		return sameValue(a.Elem(), b.Elem(), seen)
	case reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return sameValue(a.Elem(), b.Elem(), seen)
	case reflect.Struct:
		for i := range a.NumField() {
			if !sameValue(a.Field(i), b.Field(i), seen) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		if a.Len() > 0 && a.Pointer() == b.Pointer() {
			return true
		}
		if a.Type().Elem().Kind() == reflect.Uint8 {
			return bytes.Equal(a.Bytes(), b.Bytes())
		}
		fallthrough
	case reflect.Array:
		for i := range a.Len() {
			if !sameValue(a.Index(i), b.Index(i), seen) {
				return false
			}
		}
		return true
	case reflect.Map:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		it := a.MapRange()
		for it.Next() {
			bv := b.MapIndex(it.Key())
			if !bv.IsValid() || !sameValue(it.Value(), bv, seen) {
				return false
			}
		}
		return true
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return a.Uint() == b.Uint()
	case reflect.Float32, reflect.Float64:
		return a.Float() == b.Float()
	case reflect.Complex64, reflect.Complex128:
		return a.Complex() == b.Complex()
	case reflect.String:
		return a.String() == b.String()
	default: // channels, unsafe pointers
		return a.Pointer() == b.Pointer()
	}
}
