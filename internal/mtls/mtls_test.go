package mtls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func generateTestCertPEM(t *testing.T, cn string) (certPEM, keyPEM string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	return certPEM, keyPEM
}

func TestStorePersistenceAndMatching(t *testing.T) {
	dir := t.TempDir()
	certPEM, keyPEM := generateTestCertPEM(t, "client.test")

	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	wild, err := store.Upsert(CertEntry{Host: "*.example.com", CertPEM: certPEM, KeyPEM: keyPEM, Enabled: true, Note: "wildcard"})
	if err != nil {
		t.Fatal(err)
	}
	exact, err := store.Upsert(CertEntry{Host: "api.example.com", Port: "8443", CertPEM: certPEM, KeyPEM: keyPEM, Enabled: true, Note: "exact"})
	if err != nil {
		t.Fatal(err)
	}

	// Exact host+port beats wildcard.
	got, ok := store.Match("api.example.com", "8443")
	if !ok || got.ID != exact.ID {
		t.Fatalf("match exact = %+v (%v), want %s", got, ok, exact.ID)
	}
	// Different port falls back to wildcard.
	got, ok = store.Match("api.example.com", "443")
	if !ok || got.ID != wild.ID {
		t.Fatalf("match wildcard = %+v (%v), want %s", got, ok, wild.ID)
	}
	// Reload from disk.
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.List()) != 2 {
		t.Fatalf("reopened count = %d, want 2", len(reopened.List()))
	}

	// File-path based cert/key loading works too.
	certPath := filepath.Join(dir, "client.crt")
	keyPath := filepath.Join(dir, "client.key")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Upsert(CertEntry{Host: "file.test", CertPEM: certPath, KeyPEM: keyPath, Enabled: true}); err != nil {
		t.Fatalf("file path cert failed: %v", err)
	}
	if err := reopened.Delete(wild.ID); err != nil {
		t.Fatal(err)
	}
	if len(reopened.List()) != 2 {
		t.Fatalf("after delete count = %d, want 2", len(reopened.List()))
	}
}
