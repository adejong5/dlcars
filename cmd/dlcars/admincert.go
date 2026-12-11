package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The admin port serves only HTTPS (decisions/0023). Without TLS_CERT, it
// uses a certificate the server makes for itself on its first start and
// keeps beside the admin key: browsers warn about it, since no authority
// vouches for it, but what crosses the network is encrypted. The log
// gives its fingerprint, to compare with the one the browser shows.
//
// It lasts 825 days, the longest Apple's systems accept for a TLS
// server's certificate (iOS 13, macOS 10.15 and later), and is made again
// at a start within adminCertRenew of its end: a new fingerprint, which
// the log says.
const (
	adminCertName    = "admin-cert.pem"
	adminCertKeyName = "admin-cert-key.pem"
	adminCertLife    = 825 * 24 * time.Hour
	adminCertRenew   = 30 * 24 * time.Hour
)

// adminCert is the admin port's own certificate in dir at now: the one
// made before, or a new one if there is none or it ends within
// adminCertRenew (or lasts longer than Apple accepts). made reports a new
// one.
func adminCert(dir string, now time.Time) (cert tls.Certificate, made bool, err error) {
	certFile, keyFile := filepath.Join(dir, adminCertName), filepath.Join(dir, adminCertKeyName)
	cert, err = tls.LoadX509KeyPair(certFile, keyFile)
	switch {
	case err == nil:
		if leaf := cert.Leaf; leaf != nil && now.Add(adminCertRenew).Before(leaf.NotAfter) &&
			leaf.NotAfter.Sub(leaf.NotBefore) <= adminCertLife+time.Hour {
			return cert, false, nil
		}
	case !errors.Is(err, os.ErrNotExist):
		return cert, false, fmt.Errorf("the admin port's certificate %s: %w; delete it and %s for a new one", certFile, err, adminCertKeyName)
	}
	certPEM, keyPEM, err := makeAdminCert(now)
	if err != nil {
		return cert, false, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return cert, false, fmt.Errorf("save the admin port's certificate: %w", err)
	}
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		return cert, false, fmt.Errorf("save the admin port's certificate: %w", err)
	}
	if err := os.WriteFile(certFile, certPEM, 0o644); err != nil {
		return cert, false, fmt.Errorf("save the admin port's certificate: %w", err)
	}
	cert, err = tls.X509KeyPair(certPEM, keyPEM)
	return cert, true, err
}

// makeAdminCert makes a self-signed certificate for this machine's names:
// localhost, its loopback addresses and its host name. Browsers warn about
// it for any name; the names only spare a tool that checks them.
func makeAdminCert(now time.Time) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	names := []string{"localhost"}
	if h, err := os.Hostname(); err == nil && h != "" && h != "localhost" {
		names = append(names, h)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Duotronic LCARS admin"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(adminCertLife - time.Hour), // with NotBefore, 825 days
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), nil
}

// fingerprint is a certificate's SHA-256 fingerprint as browsers show it:
// pairs of hex digits, separated by colons.
func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	var b strings.Builder
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(h[i : i+2])
	}
	return b.String()
}
