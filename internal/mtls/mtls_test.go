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

func TestCAOnlyWildcardDERAndMerging(t *testing.T) {
	dir := t.TempDir()
	ca1PEM, _ := generateTestCertPEM(t, "root-ca-1")
	ca2PEM, _ := generateTestCertPEM(t, "root-ca-2")
	clientPEM, clientKeyPEM := generateTestCertPEM(t, "client-cert")

	// Empty entry fails validation.
	if err := Validate(CertEntry{Host: "*", Enabled: true}); err == nil {
		t.Fatal("expected error for entry without client cert or CA")
	}
	// Partial client cert without key fails validation.
	if err := Validate(CertEntry{Host: "api.example.com", CertPEM: clientPEM, Enabled: true}); err == nil {
		t.Fatal("expected error for client cert without private key")
	}

	// DER-encoded .cer file with Windows-style surrounding quotes is accepted.
	block, _ := pem.Decode([]byte(ca1PEM))
	if block == nil {
		t.Fatal("failed to decode test CA PEM")
	}
	derPath := filepath.Join(dir, "corp-root.cer")
	if err := os.WriteFile(derPath, block.Bytes, 0o600); err != nil {
		t.Fatal(err)
	}

	store := NewMemory()
	globalCA, err := store.Upsert(CertEntry{
		Host:    "*",
		CAPEM:   `"` + derPath + `"`,
		Enabled: true,
		Note:    "global corp CA",
	})
	if err != nil {
		t.Fatalf("CA-only upsert failed: %v", err)
	}
	if globalCA.HasClientCert() || !globalCA.HasCA() {
		t.Fatalf("unexpected flags on CA-only entry: hasClient=%v hasCA=%v", globalCA.HasClientCert(), globalCA.HasCA())
	}

	// MatchClientCert skips CA-only entries.
	if _, ok := MatchClientCert(store.List(), "api.example.com", "443"); ok {
		t.Fatal("expected MatchClientCert to ignore CA-only entry")
	}
	// MatchEntries matches "*" for any host.
	if got, ok := store.Match("any.internal", "8443"); !ok || got.ID != globalCA.ID {
		t.Fatalf("wildcard '*' match = %+v (%v), want %s", got, ok, globalCA.ID)
	}

	// Host-specific mTLS entry with a second CA merges both CAs and attaches the client cert.
	if _, err := store.Upsert(CertEntry{
		Host:    "*.example.com",
		CertPEM: clientPEM,
		KeyPEM:  clientKeyPEM,
		CAPEM:   ca2PEM,
		Enabled: true,
	}); err != nil {
		t.Fatalf("mTLS upsert failed: %v", err)
	}
	if _, ok := MatchClientCert(store.List(), "api.example.com", "443"); !ok {
		t.Fatal("expected MatchClientCert to match *.example.com")
	}

	cfg, applied, err := ApplyToTLSConfig(store.List(), nil, "api.example.com", "443")
	if err != nil || !applied || cfg == nil {
		t.Fatalf("ApplyToTLSConfig = (%v, %v, %v)", cfg, applied, err)
	}
	if len(cfg.Certificates) != 1 {
		t.Fatalf("client cert count = %d, want 1", len(cfg.Certificates))
	}
	if cfg.RootCAs == nil {
		t.Fatal("expected merged RootCAs pool to be non-nil")
	}
	// Verify both CA certificates are trusted by the merged RootCAs pool.
	for i, rawPEM := range []string{ca1PEM, ca2PEM} {
		b, _ := pem.Decode([]byte(rawPEM))
		cert, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cert.Verify(x509.VerifyOptions{Roots: cfg.RootCAs}); err != nil {
			t.Fatalf("CA %d not verified by merged RootCAs: %v", i+1, err)
		}
	}
}
