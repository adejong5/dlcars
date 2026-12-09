package server

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
)

// The Core is the server's own pages. LCARS (/), the top-left panel of
// every page, is for the admin the site file's state (problems and warnings
// with their lines) and where to edit it; for a console, its status. The
// other tabs are blocks down the sidebar:
//
//   - Consoles: setting up consoles and pairing them (admin only).
//   - Pages: the site's pages with their addresses for consoles.
//   - Components: the component demo.
//
// The admin is the add-on's sidebar, or standalone, whoever has the admin
// password (or everyone, without pairing). The LCARS and Pages tabs refresh
// themselves when the file or its problems change, so they can sit beside an
// editor.

const (
	tabLCARS      = "./"
	tabConsoles   = "_/consoles"
	tabPages      = "_/pages"
	tabComponents = "_/components"
)

// coreBlocks is the left column of the Core's tabs, here marked.
func coreBlocks(here string, admin bool) []blockLink {
	tabs := []struct{ name, href string }{
		{"CONSOLES", tabConsoles}, {"PAGES", tabPages}, {"COMPONENTS", tabComponents},
	}
	var ps []blockLink
	n := 3
	for _, t := range tabs {
		if t.href == tabConsoles && !admin {
			continue
		}
		ps = append(ps, blockLink{N: n, Code: fmt.Sprintf("%02d-%s", n, t.name), Href: t.href, Here: t.href == here})
		n++
	}
	for ; n <= 9; n++ {
		ps = append(ps, blockLink{N: n, Code: fmt.Sprintf("%02d", n)})
	}
	return ps
}

// coreFrame is the frame of a Core tab.
func (s *Server) coreFrame(r *http.Request, ix *index, tab, title, banner string) frameData {
	label := ix.site.Label
	if label == "" {
		label = "LCARS"
	}
	return frameData{Title: title, Banner: strings.ToUpper(label) + " • " + banner, Site: ix.site.Label,
		Theme: s.cfg.Theme, Base: BasePath(r), Home: true, AtHome: tab == tabLCARS, Blocks: coreBlocks(tab, isAdmin(r))}
}

type coreData struct {
	frameData
	Addon    bool
	Mock     bool
	HA       string // Home Assistant's connection: "connected", "not connected" or "" (mock)
	Path     string // the site file as the server reads it
	EditPath string // where the user finds it (add-on: under /addon_configs)
	Missing  bool   // no site file
	Pages    int
	Errors   []string // the last change's problems; the previous good site serves
	Warnings []string // entity mismatches with Home Assistant

	ConsoleBase string // where consoles open pages; "" = no console port yet
	Pairing     bool
	Paired      int
	Waiting     int
}

func (s *Server) handleCore(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		s.handleStatus(w, r)
		return
	}
	ix := s.index()
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()

	info := s.addon(r)
	d := coreData{
		frameData: s.coreFrame(r, ix, tabLCARS, "Duotronic Core", "DUOTRONIC CORE"),
		Addon:     s.cfg.Addon,
		Mock:      s.cfg.Mock,
		HA:        s.haState(),
		Path:      st.Path,
		EditPath:  st.Path,
		Pages:     len(ix.site.Pages),
		Errors:    st.Errors,
		Warnings:  st.Warnings,

		ConsoleBase: s.consoleBase(r, info),
		Pairing:     s.devices != nil,
	}
	d.Watch = true
	if _, err := os.Stat(st.Path); errors.Is(err, fs.ErrNotExist) && len(ix.site.Pages) == 0 {
		d.Missing = true
	}
	if info.Slug != "" && strings.HasPrefix(st.Path, "/config/") {
		d.EditPath = "/addon_configs/" + info.Slug + "/" + strings.TrimPrefix(st.Path, "/config/")
	}
	if s.devices != nil {
		devs, _ := s.devices.Devices()
		d.Paired = len(devs)
		for _, q := range s.devices.Requests() {
			if !q.Approved() {
				d.Waiting++
			}
		}
	}
	if err := s.render.Page(w, "core", d); err != nil {
		s.log.Error("render core", "err", err)
	}
}

// statusData is the LCARS tab for a console: is everything it needs up.
type statusData struct {
	frameData
	HA       string // as coreData's
	Pages    int
	Problem  bool   // the last change to the site file didn't load
	Console  string // the paired console's name
	Paired   string
	HTTPS    bool
	Time     string
	Warnings int
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ix := s.index()
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	d := statusData{
		frameData: s.coreFrame(r, ix, tabLCARS, "Status", "STATUS"),
		HA:        s.haState(),
		Pages:     len(ix.site.Pages),
		Problem:   len(st.Errors) > 0,
		Warnings:  len(st.Warnings),
		HTTPS:     r.TLS != nil,
		Time:      time.Now().Format("2 Jan 2006 15:04"),
	}
	d.Watch = true
	if dev, ok := pairedDevice(r); ok {
		d.Console, d.Paired = dev.Name, dev.Created.Local().Format("2 Jan 2006")
	}
	if err := s.render.Page(w, "status", d); err != nil {
		s.log.Error("render status", "err", err)
	}
}

type pagesData struct {
	frameData
	Admin    bool
	Addon    bool
	Pages    []corePage
	NoPort   bool // the add-on has no console port yet
	Problems bool // the site file's last change didn't load
}

type corePage struct {
	Slug, Title, Href, ConsoleURL, Screen string
}

func (s *Server) handlePages(w http.ResponseWriter, r *http.Request) {
	ix := s.index()
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	base := s.consoleBase(r, s.addon(r))
	d := pagesData{
		frameData: s.coreFrame(r, ix, tabPages, "Pages", "PAGES"),
		Admin:     isAdmin(r),
		Addon:     s.cfg.Addon,
		NoPort:    base == "",
		Problems:  len(st.Errors) > 0,
	}
	d.Watch = true
	for _, p := range ix.site.Pages {
		sp := corePage{Slug: p.Slug, Title: p.Title, Href: p.Slug, Screen: p.Screen.String()}
		if base != "" {
			sp.ConsoleURL = base + "/" + p.Slug
		}
		d.Pages = append(d.Pages, sp)
	}
	if err := s.render.Page(w, "pages", d); err != nil {
		s.log.Error("render pages", "err", err)
	}
}

// haState is Home Assistant's connection, as the Core shows it: "" with
// fabricated data.
func (s *Server) haState() string {
	if s.cfg.Mock {
		return ""
	}
	if c, ok := s.src.(interface{ Connected() bool }); ok && !c.Connected() {
		return "not connected"
	}
	return "connected"
}

// addon asks the Supervisor about the add-on, briefly: the Core shows
// without the answer.
func (s *Server) addon(r *http.Request) ha.AddonInfo {
	if !s.cfg.Addon || s.addonInfo == nil || !isAdmin(r) {
		return ha.AddonInfo{}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	info, err := s.addonInfo(ctx)
	if err != nil {
		s.log.Debug("supervisor info", "err", err)
	}
	return info
}

// SetCertificate gives the Core the consoles' certificate, for their
// addresses and its expiry.
func (s *Server) SetCertificate(leaf func() *x509.Certificate) { s.cert = leaf }

func (s *Server) leaf() *x509.Certificate {
	if s.cert == nil {
		return nil
	}
	return s.cert()
}

// consoleBase is where consoles open the pages, "https://kiosk.example.com:8080":
// "" when the add-on has no console port. The host is the one this page
// was opened with, unless the consoles' port serves HTTPS with a
// certificate that doesn't name it: then the certificate's name. On the
// consoles' port itself, it's where this page came from.
func (s *Server) consoleBase(r *http.Request, info ha.AddonInfo) string {
	var host, port string
	secure := r.TLS != nil
	if s.cfg.Addon && isAdmin(r) {
		if info.ConsolePort == 0 {
			return ""
		}
		host, port, secure = hostOnly(forwardedHost(r)), strconv.Itoa(info.ConsolePort), s.cfg.TLS()
	} else {
		host = hostOnly(r.Host)
		if _, p, err := net.SplitHostPort(r.Host); err == nil {
			port = p
		}
	}
	scheme := "http://"
	if secure {
		scheme = "https://"
		host = certHost(s.leaf(), host)
	}
	switch {
	case (secure && port == "443") || (!secure && port == "80") || port == "":
		if strings.Contains(host, ":") {
			return scheme + "[" + host + "]"
		}
		return scheme + host
	}
	return scheme + net.JoinHostPort(host, port)
}

// certHost is host if the certificate names it, else the certificate's
// first name that isn't a wildcard.
func certHost(leaf *x509.Certificate, host string) string {
	if leaf == nil || leaf.VerifyHostname(host) == nil {
		return host
	}
	for _, n := range leaf.DNSNames {
		if !strings.HasPrefix(n, "*") {
			return n
		}
	}
	return host
}

// forwardedHost is the host the browser used: behind Home Assistant's ingress
// proxy that is X-Forwarded-Host, not the container's own address.
func forwardedHost(r *http.Request) string {
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		return strings.TrimSpace(strings.Split(h, ",")[0])
	}
	return r.Host
}

func hostOnly(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return strings.Trim(hostport, "[]")
}
