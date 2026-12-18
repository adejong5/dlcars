package site

import "reflect"

// ChangedPages compares two builds of a site: all, when what every page
// shows changed (the site's settings, its controls, or its pages' slugs
// and titles, which every sidebar lists), else the slugs of the pages that
// changed. A page compares whole, sections, panels and lines included, so
// a page that moved in the file counts as changed.
func ChangedPages(old, now *Site) (all bool, changed []string) {
	if old == nil || now == nil || len(old.Pages) != len(now.Pages) {
		return true, nil
	}
	o, n := *old, *now
	for _, s := range []*Site{&o, &n} {
		// The pages compare one by one; the images, with the pictures that
		// show them; the warnings and the build's bookkeeping show on no
		// page.
		s.Pages, s.Images, s.Warnings, s.Structure, s.seen = nil, nil, nil, nil, nil
	}
	if !reflect.DeepEqual(o, n) {
		return true, nil
	}
	for i := range old.Pages {
		op, np := &old.Pages[i], &now.Pages[i]
		if op.Slug != np.Slug || op.Title != np.Title || !reflect.DeepEqual(op.Fields, np.Fields) {
			return true, nil
		}
	}
	for i := range old.Pages {
		if !reflect.DeepEqual(old.Pages[i], now.Pages[i]) {
			changed = append(changed, now.Pages[i].Slug)
		}
	}
	return false, changed
}
