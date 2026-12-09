package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
)

// certFiles serves a certificate from PEM files and reads them again when
// they change, at most once a minute: a renewal (the Let's Encrypt add-on's,
// say) applies without a restart.
type certFiles struct {
	cert, key string
	log       *slog.Logger

	mu      sync.Mutex
	current *tls.Certificate
	mod     time.Time // the newer of the two files' modification times
	checked time.Time
}

func loadCertFiles(cert, key string, log *slog.Logger) (*certFiles, error) {
	f := &certFiles{cert: cert, key: key, log: log}
	if err := f.load(); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *certFiles) modTime() (time.Time, error) {
	var newest time.Time
	for _, p := range []string{f.cert, f.key} {
		st, err := os.Stat(p)
		if err != nil {
			return time.Time{}, err
		}
		if st.ModTime().After(newest) {
			newest = st.ModTime()
		}
	}
	return newest, nil
}

func (f *certFiles) load() error {
	mod, err := f.modTime()
	if err != nil {
		return err
	}
	c, err := tls.LoadX509KeyPair(f.cert, f.key)
	if err != nil {
		return fmt.Errorf("TLS certificate %s and key %s: %w", f.cert, f.key, err)
	}
	f.current, f.mod, f.checked = &c, mod, time.Now()
	return nil
}

// get is tls.Config.GetCertificate.
func (f *certFiles) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Since(f.checked) >= time.Minute {
		f.checked = time.Now()
		if mod, err := f.modTime(); err == nil && mod.After(f.mod) {
			if err := f.load(); err != nil {
				f.log.Error("TLS certificate not renewed; the previous one serves", "err", err)
			} else {
				f.log.Info("TLS certificate renewed", "cert", f.cert)
			}
		}
	}
	return f.current, nil
}

// leaf is the certificate being served, for the Core.
func (f *certFiles) leaf() *x509.Certificate {
	c, _ := f.get(nil)
	return c.Leaf
}
