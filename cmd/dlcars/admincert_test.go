package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// The admin port's own certificate is made once, kept with its key
// readable only by the server, and served for this machine's names.
func TestAdminCert(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	now := time.Now()
	c, made, err := adminCert(dir, now)
	if err != nil || !made {
		t.Fatalf("made %v: %v", made, err)
	}
	leaf, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := leaf.VerifyHostname("localhost"); err != nil {
		t.Error(err)
	}
	if err := leaf.VerifyHostname("127.0.0.1"); err != nil {
		t.Error(err)
	}
	// Apple's systems refuse a TLS server's certificate that lasts over
	// 825 days.
	if life := leaf.NotAfter.Sub(leaf.NotBefore); life > 825*24*time.Hour || life < 824*24*time.Hour {
		t.Errorf("lasts %v", life)
	}
	st, err := os.Stat(filepath.Join(dir, adminCertKeyName))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("key file: %v %v", st, err)
	}

	again, made, err := adminCert(dir, now.Add(24*time.Hour))
	if err != nil || made || string(again.Certificate[0]) != string(c.Certificate[0]) {
		t.Errorf("a second start made another: %v %v", made, err)
	}
	// Within 30 days of its end, a start makes a new one, kept from then on.
	later := now.Add(adminCertLife - 20*24*time.Hour)
	renewed, made, err := adminCert(dir, later)
	if err != nil || !made || string(renewed.Certificate[0]) == string(c.Certificate[0]) {
		t.Fatalf("not renewed: %v %v", made, err)
	}
	if kept, made, _ := adminCert(dir, later); made || string(kept.Certificate[0]) != string(renewed.Certificate[0]) {
		t.Error("the renewed certificate wasn't kept")
	}
	if fp := fingerprint(c.Certificate[0]); !regexp.MustCompile(`^([0-9A-F]{2}:){31}[0-9A-F]{2}$`).MatchString(fp) {
		t.Errorf("fingerprint %q", fp)
	}

	// One that lasts longer than Apple accepts is replaced.
	long := filepath.Join(t.TempDir(), "long")
	if err := os.MkdirAll(long, 0o700); err != nil {
		t.Fatal(err)
	}
	writeLongCert(t, long, now)
	if _, made, err := adminCert(long, now); err != nil || !made {
		t.Errorf("a 10-year certificate kept: %v %v", made, err)
	}

	// A broken file is reported, not replaced.
	if err := os.WriteFile(filepath.Join(dir, adminCertName), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := adminCert(dir, now); err == nil {
		t.Error("a broken certificate was taken")
	}
}

// writeLongCert writes a self-signed certificate that lasts 10 years into
// dir, as the admin port's.
func writeLongCert(t *testing.T, dir string, now time.Time) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now, NotAfter: now.Add(10 * 365 * 24 * time.Hour),
		DNSNames: []string{"localhost"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kder, _ := x509.MarshalECPrivateKey(key)
	if err := os.WriteFile(filepath.Join(dir, adminCertName), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, adminCertKeyName), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), 0o600); err != nil {
		t.Fatal(err)
	}
}
