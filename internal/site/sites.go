package site

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// A server serves several sites (decisions/0020): the site files in a
// folder, each named after its file, or one site file alone. A site's pages
// are at /<site>/<page>.

// Ext is a site file's extension, in a folder of them.
const Ext = ".yaml"

// Name is the site a file is, by its name: bridge.yaml is bridge. It is an
// error unless the name is lower-case letters, digits and -, as a page's
// slug is, since it is the first part of the site's addresses.
func Name(file string) (string, error) {
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	switch {
	case !slugRe.MatchString(name):
		return name, fmt.Errorf("%s: a site is named after its file, and %q can't be part of an address: use lower-case letters, digits and -, like bridge.yaml", filepath.Base(file), name)
	case reserved[name]:
		return name, fmt.Errorf("%s: %q is reserved; rename the file", filepath.Base(file), name)
	}
	return name, nil
}

// IsFolder reports whether path names a folder of site files rather than one
// file: it is a folder, or doesn't exist and has no extension.
func IsFolder(path string) bool {
	if fi, err := os.Stat(path); err == nil {
		return fi.IsDir()
	}
	return filepath.Ext(path) == ""
}

// Files are the site files path names: the *.yaml files in a folder, by
// name, or the one file. A folder that doesn't exist has none.
func Files(path string) ([]string, error) {
	if !IsFolder(path) {
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == Ext && !strings.HasPrefix(e.Name(), ".") {
			files = append(files, filepath.Join(path, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

// Event is a change to one of the sites: it loaded (Site), didn't (Err), or
// its file went away (Gone).
type Event struct {
	Name, File string
	Site       *Site
	Err        error
	Gone       bool
}

// WatchAll watches the site files path names, as Watch watches one, and
// calls apply with each change: each file as it is found and whenever it
// changes, and Gone when it is removed. A file whose name can't be a site's
// is reported once with Err. A folder is listed again every interval, so
// sites come and go without a restart. The first event of every file there
// at the start comes before ready is called. WatchAll returns when ctx is
// done.
func WatchAll(ctx context.Context, path string, interval time.Duration, apply func(Event), ready func()) {
	type watched struct {
		name   string
		cancel context.CancelFunc
	}
	events := make(chan Event)
	running := map[string]watched{} // file → its watch
	waiting := map[string]bool{}    // files found at the start, not yet reported
	started := false

	scan := func() {
		files, err := Files(path)
		if err != nil {
			return // unreadable for now: keep the sites as they are
		}
		seen := map[string]bool{}
		names := map[string]string{} // site name → its file, to refuse a second
		for _, f := range files {
			seen[f] = true
			if _, ok := running[f]; ok {
				names[running[f].name] = f
				continue
			}
			name, err := Name(f)
			if err == nil {
				if other, dup := names[name]; dup {
					err = fmt.Errorf("%s: %s is already site %q", filepath.Base(f), filepath.Base(other), name)
				}
			}
			wctx, cancel := context.WithCancel(ctx)
			running[f] = watched{name: name, cancel: cancel}
			if !started {
				waiting[f] = true
			}
			if err != nil {
				go func() { events <- Event{Name: name, File: f, Err: err} }()
				continue
			}
			names[name] = f
			go Watch(wctx, f, interval, func(st *Site, err error) {
				ev := Event{Name: name, File: f, Site: st, Err: err}
				if errors.Is(err, fs.ErrNotExist) {
					ev.Err, ev.Gone = nil, true
				}
				select {
				case events <- ev:
				case <-wctx.Done():
				}
			})
		}
		for f, w := range running {
			if !seen[f] {
				w.cancel()
				delete(running, f)
				apply(Event{Name: w.name, File: f, Gone: true})
				if waiting[f] {
					if delete(waiting, f); len(waiting) == 0 && started {
						ready()
					}
				}
			}
		}
	}

	tick := time.NewTicker(interval)
	defer tick.Stop()
	scan()
	started = true
	if len(waiting) == 0 {
		ready()
	}
	for {
		select {
		case <-ctx.Done():
			for _, w := range running {
				w.cancel()
			}
			return
		case ev := <-events:
			if _, ok := running[ev.File]; !ok {
				continue // removed since
			}
			apply(ev)
			if waiting[ev.File] {
				if delete(waiting, ev.File); len(waiting) == 0 {
					ready()
				}
			}
		case <-tick.C:
			if IsFolder(path) {
				scan()
			}
		}
	}
}
