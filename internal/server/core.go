package server

import (
	"context"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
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
// The admin is the app's sidebar, or standalone, whoever has the admin
// password (or everyone, without pairing). The LCARS and Pages tabs refresh
// themselves when the file or its problems change, so they can sit beside an
// editor.

const (
	tabLCARS      = "./"
	tabStatus     = "_/status"
	tabConsoles   = "_/consoles"
	tabPages      = "_/pages"
	tabComponents = "_/components"
)

// coreBlocks is the left column of the Core's tabs, here marked.
func coreBlocks(here string, admin bool) []blockLink {
	tabs := []struct{ name, href string }{
		{"Consoles", tabConsoles}, {"Pages", tabPages}, {"Components", tabComponents},
	}
	var ps []blockLink
	n := 3
	for _, t := range tabs {
		if t.href == tabConsoles && !admin {
			continue
		}
		ps = append(ps, blockLink{N: n, Color: n, Code: fmt.Sprintf("%02d-%s", n, t.name), Href: t.href, Here: t.href == here})
		n++
	}
	for ; n <= 9; n++ {
		ps = append(ps, blockLink{N: n, Color: n, Code: fmt.Sprintf("%02d", n)})
	}
	return ps
}

// coreFrame is the frame of a Core tab. Its banner is its title after the
// site of a paired console, or the only site, in their own case (the
// stylesheet draws the banner in capitals).
func (s *Server) coreFrame(r *http.Request, tab, title string) frameData {
	label, href := "LCARS", ""
	if sites := s.visibleSites(r); len(sites) == 1 {
		if name := s.siteName(sites[0].ix.site).Text; name != "" {
			label = name
		}
		if pages := sites[0].ix.site.Pages; len(pages) > 0 {
			href = sites[0].name + "/" + pages[0].Slug
		}
	}
	return frameData{Title: title, Banner: label + " • " + title, Site: label, SiteHref: href,
		Theme: s.cfg.Theme, Base: BasePath(r), Home: true, HomeHref: homeHref(r, ""), AtHome: tab == tabLCARS || (tab == tabStatus && !isAdmin(r)),
		Blocks: coreBlocks(tab, isAdmin(r))}
}

type coreData struct {
	frameData
	Addon    bool
	Mock     bool
	HA       string // Home Assistant's connection: "connected", "not connected" or "" (mock)
	HAUser   string // its token's user: "admin", "user", or "" not known
	Folder   bool   // SITE is a folder of site files
	EditPath string // SITE where the user finds it (app: under /addon_configs)
	Sites    []coreSite
	Pages    int // in every site

	ConsoleBase string // where consoles open pages; "" = no console port yet
	Pairing     bool
	PlainHTTP   bool // consoles pair over plain HTTP
	Proxied     bool // TRUSTED_PROXIES: consoles may come through a proxy's HTTPS
	Paired      int
	Waiting     int
}

// coreSite is one site file's state on the Core.
type coreSite struct {
	Name     string
	EditPath string // its file where the user finds it
	Href     string // its first page; "" without pages
	Pages    int
	Errors   []string // the last change's problems; the previous good version serves
	Warnings []string // entity mismatches with Home Assistant
}

// editPath is path where the user finds it: in the app, under
// /addon_configs on the host.
func editPath(info ha.AddonInfo, path string) string {
	if info.Slug != "" && strings.HasPrefix(path, "/config/") {
		return "/addon_configs/" + info.Slug + "/" + strings.TrimPrefix(path, "/config/")
	}
	return path
}

// haUser is whether Home Assistant's token is an administrator's ("admin")
// or a user's ("user"), once Home Assistant has said; "" with mock data.
func (s *Server) haUser() string {
	a, ok := s.ha.(interface{ Admin() (admin, known bool) })
	if !ok || s.cfg.Mock {
		return ""
	}
	switch admin, known := a.Admin(); {
	case !known:
		return ""
	case admin:
		return "admin"
	}
	return "user"
}

func (s *Server) handleCore(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		s.handleStatus(w, r)
		return
	}
	info := s.addon(r)
	d := coreData{
		frameData: s.coreFrame(r, tabLCARS, "Duotronic Core"),
		Addon:     s.cfg.Addon,
		Mock:      s.cfg.Mock,
		HA:        s.haState(),
		HAUser:    s.haUser(),
		Folder:    site.IsFolder(s.cfg.SitePath),
		EditPath:  editPath(info, s.cfg.SitePath),

		ConsoleBase: s.consoleBase(r, info),
		Pairing:     s.devices != nil,
		PlainHTTP:   s.devices != nil && !s.consolesSecure(r),
		Proxied:     len(s.cfg.TrustedProxies) > 0,
	}
	d.Watch = true
	pages := map[string]*index{}
	for _, si := range s.sitePages() {
		pages[si.name] = si.ix
	}
	for _, st := range s.siteList() {
		cs := coreSite{Name: st.Name, EditPath: editPath(info, st.Path), Pages: st.Pages, Errors: st.Errors, Warnings: st.Warnings}
		if ix := pages[st.Name]; ix != nil && len(ix.site.Pages) > 0 {
			cs.Href = st.Name + "/" + ix.site.Pages[0].Slug
		}
		d.Sites = append(d.Sites, cs)
		d.Pages += st.Pages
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
	Site     string // the console's site; "" for a console that isn't paired
	NoSite   bool   // a paired console with no site, or whose site is gone
	Pages    int
	Problem  bool   // the last change to its site file didn't load
	Console  string // the paired console's name
	Paired   string
	HTTPS    bool
	Time     string
	Warnings int
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	d := statusData{
		frameData: s.coreFrame(r, tabStatus, "Status"),
		HA:        s.haState(),
		HTTPS:     secure(r),
		Time:      time.Now().Format("2 Jan 2006 15:04"),
	}
	d.Watch = true
	dev, paired := s.console(r)
	if paired {
		d.Console, d.Paired, d.Site = dev.Name, dev.Created.Local().Format("2 Jan 2006"), dev.Site
		d.NoSite = true
	}
	for _, st := range s.siteList() {
		if paired && st.Name != dev.Site {
			continue
		}
		d.NoSite = false
		d.Pages += st.Pages
		d.Problem = d.Problem || len(st.Errors) > 0
		d.Warnings += len(st.Warnings)
	}
	if err := s.render.Page(w, "status", d); err != nil {
		s.log.Error("render status", "err", err)
	}
}

type pagesData struct {
	frameData
	Admin  bool
	Addon  bool
	Sites  []pageGroup
	NoPort bool // the app has no console port yet
}

// pageGroup is a site's pages on the Pages tab.
type pageGroup struct {
	Name     string
	Pages    []corePage
	Problems bool // its file's last change didn't load
}

type corePage struct {
	Slug, Title, Href, ConsoleURL, Screen string
}

func (s *Server) handlePages(w http.ResponseWriter, r *http.Request) {
	base := s.consoleBase(r, s.addon(r))
	d := pagesData{
		frameData: s.coreFrame(r, tabPages, "Pages"),
		Admin:     isAdmin(r),
		Addon:     s.cfg.Addon,
		NoPort:    base == "",
	}
	d.Watch = true
	problems := map[string]bool{}
	for _, st := range s.siteList() {
		problems[st.Name] = len(st.Errors) > 0
	}
	for _, si := range s.visibleSites(r) {
		g := pageGroup{Name: si.name, Problems: problems[si.name]}
		for _, p := range si.ix.site.Pages {
			path := si.name + "/" + p.Slug
			cp := corePage{Slug: path, Title: s.pageTitle(p).Text, Href: path, Screen: s.pageScreen(si.ix, p).String()}
			if base != "" {
				cp.ConsoleURL = base + "/" + path
			}
			g.Pages = append(g.Pages, cp)
		}
		d.Sites = append(d.Sites, g)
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
	if c, ok := s.ha.(interface{ Connected() bool }); ok && !c.Connected() {
		return "not connected"
	}
	return "connected"
}

// addon asks the Supervisor about the app, briefly: the Core shows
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

// consolesSecure reports whether consoles reach the server over HTTPS: its
// own, or a reverse proxy's. On the consoles' port, that's whether this
// request did; on the admin port or in the app's sidebar, whether the
// port serves HTTPS itself. Consoles behind a reverse proxy
// (TRUSTED_PROXIES) may have its HTTPS, which the admin can't see from
// there: the warning says so.
func (s *Server) consolesSecure(r *http.Request) bool {
	if onAdminPort(r) || (s.cfg.Addon && isAdmin(r)) {
		return s.cfg.TLS()
	}
	return secure(r)
}

// consoleBase is where consoles open the pages, "https://kiosk.example.com:8080":
// "" when the app has no console port. The host is the one this page
// was opened with, unless the consoles' port serves HTTPS with a
// certificate that doesn't name it: then the certificate's name. On the
// consoles' port itself, it's where this page came from.
func (s *Server) consoleBase(r *http.Request, info ha.AddonInfo) string {
	var host, port string
	https := secure(r)
	switch {
	case onAdminPort(r):
		host, port, https = hostOnly(r.Host), strconv.Itoa(s.cfg.Port()), s.cfg.TLS()
	case s.cfg.Addon && isAdmin(r):
		if info.ConsolePort == 0 {
			return ""
		}
		host, port, https = hostOnly(forwardedHost(r)), strconv.Itoa(info.ConsolePort), s.cfg.TLS()
	default:
		host = hostOnly(r.Host)
		if _, p, err := net.SplitHostPort(r.Host); err == nil {
			port = p
		}
	}
	scheme := "http://"
	if https {
		scheme = "https://"
		host = certHost(s.leaf(), host)
	}
	switch {
	case (https && port == "443") || (!https && port == "80") || port == "":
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
