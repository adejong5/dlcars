package main

import (
	"crypto/x509"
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
	c, made, err := adminCert(dir)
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
	if time.Until(leaf.NotAfter) < 9*365*24*time.Hour {
		t.Errorf("expires %v", leaf.NotAfter)
	}
	st, err := os.Stat(filepath.Join(dir, adminCertKeyName))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("key file: %v %v", st, err)
	}

	again, made, err := adminCert(dir)
	if err != nil || made || string(again.Certificate[0]) != string(c.Certificate[0]) {
		t.Errorf("a second start made another: %v %v", made, err)
	}
	if fp := fingerprint(c.Certificate[0]); !regexp.MustCompile(`^([0-9A-F]{2}:){31}[0-9A-F]{2}$`).MatchString(fp) {
		t.Errorf("fingerprint %q", fp)
	}

	// A broken file is reported, not replaced.
	if err := os.WriteFile(filepath.Join(dir, adminCertName), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := adminCert(dir); err == nil {
		t.Error("a broken certificate was taken")
	}
}
