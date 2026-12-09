package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/server"
	"github.com/adejong5/dlcars/internal/site"
)

// serve runs the HTTP server until SIGINT/SIGTERM.
func serve(cfg config.Config) {
	level := slog.LevelInfo
	if cfg.Dev {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	// Data source: mock fabricated data, or a live HA WebSocket connection.
	// Both satisfy ha.Source, so the HTTP layer is identical either way.
	var src ha.Source
	var live *ha.LiveClient // nil in mock mode
	var startSource func(context.Context)
	if cfg.Mock {
		mock := ha.NewMock()
		src = mock
		startSource = func(ctx context.Context) {
			if !cfg.Frozen {
				mock.Run(ctx, time.Second)
			}
		}
	} else {
		if cfg.HAToken == "" || (!cfg.Addon && cfg.HAHost == "") {
			log.Error("MOCK=false requires HA_TOKEN (and HA_HOST unless ADDON=true)")
			os.Exit(1)
		}
		live = ha.NewLive(haURL(cfg), cfg.HAToken, log)
		src = live
		startSource = func(ctx context.Context) { live.Run(ctx) }
	}

	if cfg.Theme != "" && !render.KnownTheme(cfg.Theme) {
		log.Error("unknown THEME", "theme", cfg.Theme, "themes", strings.Join(render.Themes(), ", "))
		os.Exit(1)
	}

	rnd, err := render.New(cfg.Dev)
	if err != nil {
		log.Error("parse templates", "err", err)
		os.Exit(1)
	}

	// Serve until SIGINT/SIGTERM, then shut down gracefully.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := server.New(cfg, log, src, rnd)

	// With live data, compare the site's entities with Home Assistant's
	// whenever either changes (a site load, or a (re)connect filling the
	// store), and report the mismatches as warnings.
	var current atomic.Pointer[site.Site]
	checkEntities := func() {
		st := current.Load()
		if live == nil || st == nil || !live.Seeded() {
			return
		}
		states := map[string]string{}
		for _, s := range live.All() {
			states[s.EntityID] = s.State
		}
		warnings := site.Format(cfg.SitePath, "", site.CheckEntities(st, states))
		for _, w := range warnings {
			log.Warn("site entity", "at", w)
		}
		srv.SetSiteWarnings(warnings)
	}
	if live != nil {
		live.OnSeed = checkEntities
	}

	// In the add-on, write a starter site on first start and let the Core ask
	// the Supervisor where the config folder is and which port consoles use.
	if cfg.Addon {
		if ok, err := site.Seed(cfg.SitePath); err != nil {
			log.Warn("could not write a starter site file", "site", cfg.SitePath, "err", err)
		} else if ok {
			log.Info("wrote a starter site file", "site", cfg.SitePath)
		}
		srv.SetAddonInfo(cachedAddonInfo(cfg.SupervisorToken, cfg.Port()))
	}

	// Pairing and HTTPS on the consoles' port (decisions/0014).
	if err := checkConsoleSecurity(cfg); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
	if cfg.Pairing {
		store, err := devices.Open(cfg.DevicesPath)
		if err != nil {
			log.Error("read the paired consoles", "devices", cfg.DevicesPath, "err", err)
			os.Exit(1)
		}
		srv.SetDevices(store)
		if !cfg.TLS() {
			log.Warn("consoles pair over plain HTTP: anyone on the network can read a console's cookie; set up HTTPS")
		}
	}
	var certs *certFiles
	if cfg.TLS() {
		if certs, err = loadCertFiles(cfg.TLSCert, cfg.TLSKey, log); err != nil {
			log.Error("HTTPS", "err", err)
			os.Exit(1)
		}
		srv.SetCertificate(certs.leaf)
	}

	// Load the site file, then keep watching it: a change that loads swaps in
	// the new site and refreshes open pages; one that doesn't is logged and the
	// last good site keeps serving. Wait for the first load before serving.
	loaded := make(chan struct{})
	var once sync.Once
	go site.Watch(ctx, cfg.SitePath, 2*time.Second, func(st *site.Site, err error) {
		defer once.Do(func() { close(loaded) })
		switch {
		case errors.Is(err, fs.ErrNotExist):
			log.Info("no site file; the Core at / says where to create one", "site", cfg.SitePath)
			srv.SetSite(nil)
			srv.SetSiteWarnings(nil)
			current.Store(nil)
		case err != nil:
			log.Error("site file not loaded; the current site keeps serving", "site", cfg.SitePath)
			for _, line := range strings.Split(err.Error(), "\n") {
				log.Error("site problem", "at", line)
			}
			srv.SetSiteError(err)
		default:
			log.Info("site loaded", "site", cfg.SitePath, "pages", len(st.Pages), "controls", len(st.Controls))
			srv.SetSite(st)
			current.Store(st)
			checkEntities()
		}
	})
	<-loaded

	newServer := func(addr string, h http.Handler) *http.Server {
		return &http.Server{
			Addr:              addr,
			Handler:           h,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       60 * time.Second,
			ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug), // TLS handshake noise
		}
	}
	// The consoles' port, and in the add-on the sidebar's (ingress) port.
	// Standalone, the one port is both.
	console := newServer(cfg.Addr, srv.ConsoleHandler())
	if certs != nil {
		console.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: certs.get}
	}
	servers := []*http.Server{console}
	if cfg.IngressAddr != "" {
		servers = append(servers, newServer(cfg.IngressAddr, srv.IngressHandler()))
	}

	// Start the data source: the mock drift loop, or the live HA connection.
	go startSource(ctx)

	for _, hs := range servers {
		go func() {
			var err error
			if hs.TLSConfig != nil {
				log.Info("listening", "addr", hs.Addr, "https", true, "pairing", cfg.Pairing, "mock", cfg.Mock)
				err = hs.ListenAndServeTLS("", "")
			} else {
				log.Info("listening", "addr", hs.Addr, "pairing", cfg.Pairing && hs == console, "mock", cfg.Mock)
				err = hs.ListenAndServe()
			}
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("server failed", "addr", hs.Addr, "err", err)
				stop()
			}
		}()
	}

	<-ctx.Done()
	log.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	failed := false
	for _, hs := range servers {
		if err := hs.Shutdown(shutdownCtx); err != nil {
			log.Error("graceful shutdown failed", "addr", hs.Addr, "err", err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

// minAdminKey is the shortest ADMIN_KEY accepted: it guards the page that
// pairs consoles.
const minAdminKey = 16

// checkConsoleSecurity reports settings for pairing and HTTPS that can't
// work together.
func checkConsoleSecurity(cfg config.Config) error {
	switch {
	case (cfg.TLSCert == "") != (cfg.TLSKey == ""):
		return errors.New("HTTPS needs both TLS_CERT and TLS_KEY")
	case cfg.AdminKey != "" && len(cfg.AdminKey) < minAdminKey:
		return fmt.Errorf("ADMIN_KEY must be at least %d characters; make one with: openssl rand -hex 16", minAdminKey)
	case cfg.Pairing && cfg.IngressAddr == "" && cfg.AdminKey == "":
		return errors.New("PAIRING needs ADMIN_KEY: the admin key, to sign in at /_/consoles and approve consoles")
	}
	return nil
}

// cachedAddonInfo asks the Supervisor about the add-on at most every 30
// seconds (the console port only changes with a restart, but the Core may
// be reloaded often).
func cachedAddonInfo(token string, port int) func(context.Context) (ha.AddonInfo, error) {
	var mu sync.Mutex
	var info ha.AddonInfo
	var at time.Time
	return func(ctx context.Context) (ha.AddonInfo, error) {
		mu.Lock()
		defer mu.Unlock()
		if !at.IsZero() && time.Since(at) < 30*time.Second {
			return info, nil
		}
		got, err := ha.SelfInfo(ctx, ha.SupervisorURL, token, port)
		if err != nil {
			return info, err
		}
		info, at = got, time.Now()
		return info, nil
	}
}
