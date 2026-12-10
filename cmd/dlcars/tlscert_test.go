package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/config"
)

func writeCert(t *testing.T, dir, name string, mod time.Time) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalECPrivateKey(key)
	cert, keyf := filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem")
	os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	os.WriteFile(keyf, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
	os.Chtimes(cert, mod, mod)
	os.Chtimes(keyf, mod, mod)
}

// A renewed certificate serves without a restart; a broken one leaves the
// previous one serving.
func TestCertFilesRenewal(t *testing.T) {
	dir := t.TempDir()
	start := time.Now().Add(-time.Hour)
	writeCert(t, dir, "old.example", start)
	f, err := loadCertFiles(filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	name := func() string {
		c, _ := f.get(nil)
		leaf, _ := x509.ParseCertificate(c.Certificate[0])
		if f.leaf().DNSNames[0] != leaf.Subject.CommonName {
			t.Error("the Core's certificate isn't the one served")
		}
		return leaf.Subject.CommonName
	}
	writeCert(t, dir, "new.example", start.Add(time.Minute))
	if name() != "old.example" {
		t.Error("read again within a minute")
	}
	f.checked = time.Time{}
	if name() != "new.example" {
		t.Error("renewal not picked up")
	}
	os.WriteFile(filepath.Join(dir, "privkey.pem"), []byte("garbage"), 0o600)
	f.checked = time.Time{}
	if name() != "new.example" {
		t.Error("a broken renewal replaced the certificate")
	}
}

func TestCheckConsoleSecurity(t *testing.T) {
	for _, c := range []struct {
		cfg config.Config
		ok  bool
	}{
		{config.Config{}, true},
		{config.Config{TLSCert: "c"}, false},
		{config.Config{Pairing: true}, false}, // standalone: who approves?
		{config.Config{Pairing: true, AdminKey: "short"}, false},
		{config.Config{Pairing: true, AdminKey: "0123456789abcdef"}, true},
		{config.Config{Pairing: true, IngressAddr: ":8099"}, true}, // the sidebar approves
		{config.Config{TrustedProxies: []string{"172.18.0.0/16"}}, true},
		{config.Config{TrustedProxies: []string{"proxy.lan"}}, false}, // addresses only
	} {
		if err := checkConsoleSecurity(c.cfg); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c.cfg, err)
		}
	}
}
