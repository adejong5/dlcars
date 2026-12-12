package server

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
)

// Pictures' images in Home Assistant's www folder (/local/..., ADR 0025):
// the server fetches each when a site that names it loads, and asks again
// every localEvery whether it changed. A console gets it from the server,
// at an address named for its content as an image in the site folder is,
// so it need not reach Home Assistant; when it changes, the pages showing
// it reload. A file Home Assistant doesn't serve is a warning on the sites
// that name it, and until it arrives their pictures are empty.

// localEvery is how often the server asks Home Assistant whether its www
// folder's images changed: a conditional request, cheap when they didn't.
const localEvery = time.Minute

// localImages are the images fetched from Home Assistant's www folder.
type localImages struct {
	mu      sync.Mutex
	files   map[string]localFile // by path, /local/...
	kick    chan struct{}        // fetch now: a site loaded
	started bool
}

// localFile is a /local/ image: the last good copy and its ETag, and what
// was wrong with the last fetch or with the file.
type localFile struct {
	img       *site.Image
	etag      string
	err, warn string
}

// wantLocal fetches the /local/ images the sites name, now and every
// localEvery, starting the fetcher the first time a site names one.
func (s *Server) wantLocal() {
	s.local.mu.Lock()
	if !s.local.started {
		s.local.started = true
		s.local.kick = make(chan struct{}, 1)
		go s.fetchLocals()
	}
	kick := s.local.kick
	s.local.mu.Unlock()
	select {
	case kick <- struct{}{}:
	default: // a fetch is already due
	}
}

func (s *Server) fetchLocals() {
	tick := time.NewTicker(localEvery)
	defer tick.Stop()
	for {
		select {
		case <-s.local.kick:
		case <-tick.C:
		}
		s.refreshLocals()
	}
}

// refreshLocals fetches every /local/ image a site names, and reloads the
// pages of the sites whose images changed and updates their warnings.
func (s *Server) refreshLocals() {
	files, ok := s.src.(ha.Files)
	sites := s.sitePages()
	want := map[string]bool{}
	for _, si := range sites {
		for p := range si.ix.locals {
			want[p] = true
		}
	}
	s.local.mu.Lock()
	had := s.local.files
	s.local.mu.Unlock()

	now := map[string]localFile{}
	changed := map[string]bool{} // paths whose image or problem changed
	for p := range want {
		old := had[p]
		f := old
		if !ok {
			f.err = fmt.Sprintf("image %q: the data source fetches no files", p)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			got, err := files.File(ctx, p, old.etag, site.MaxImage)
			cancel()
			switch {
			case errors.Is(err, ha.ErrNotModified):
				f.err = ""
			case err != nil:
				f.err = fmt.Sprintf("image %q: %v", p, err) // the last good copy keeps showing
			default:
				img, warn, err := site.NewImage(p, got.Data)
				if err != nil {
					f.err = err.Error()
					break
				}
				f.img, f.etag, f.err, f.warn = img, got.ETag, "", warn
			}
		}
		if f.err != "" && f.err != old.err {
			s.log.Warn("picture", "err", f.err)
		}
		now[p] = f
		if imgName(f.img) != imgName(old.img) || f.err != old.err || f.warn != old.warn {
			changed[p] = true
		}
	}
	s.local.mu.Lock()
	s.local.files = now
	s.local.mu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, si := range sites {
		sl, ok := s.sites[si.name]
		if !ok || sl.ix != si.ix {
			continue // reloaded since: the next refresh sees it
		}
		var reload bool
		var ps []site.Problem
		for p, lines := range si.ix.locals {
			reload = reload || changed[p] && imgName(now[p].img) != imgName(had[p].img)
			for _, line := range lines {
				if msg := now[p].err; msg != "" {
					ps = append(ps, site.Problem{Line: line, Msg: msg})
				}
				if msg := now[p].warn; msg != "" {
					ps = append(ps, site.Problem{Line: line, Msg: msg})
				}
			}
		}
		sort.Slice(ps, func(i, j int) bool {
			return ps[i].Line < ps[j].Line || ps[i].Line == ps[j].Line && ps[i].Msg < ps[j].Msg
		})
		warnings := site.Format(sl.status.Path, "", ps)
		warned := !slices.Equal(warnings, sl.imageWarnings)
		if warned {
			sl.imageWarnings = warnings
			sl.status.Warnings = append(append([]string(nil), sl.fileWarnings...), warnings...)
		}
		switch {
		case reload:
			s.signalSite(si.name)
		case warned:
			s.signalStatus()
		}
	}
}

func imgName(img *site.Image) string {
	if img == nil {
		return ""
	}
	return img.Name
}

// localImage is the /local/ image at p, as last fetched; nil if there is
// none yet.
func (s *Server) localImage(p string) *site.Image {
	s.local.mu.Lock()
	defer s.local.mu.Unlock()
	return s.local.files[p].img
}

// siteImage is the image named name that the site ix shows: from its
// images folder, or fetched from Home Assistant's www folder.
func (s *Server) siteImage(ix *index, name string) *site.Image {
	if img, ok := ix.images[name]; ok {
		return img
	}
	if path.Ext(name) == "" {
		return nil
	}
	s.local.mu.Lock()
	defer s.local.mu.Unlock()
	for p := range ix.locals {
		if img := s.local.files[p].img; img != nil && img.Name == name {
			return img
		}
	}
	return nil
}
