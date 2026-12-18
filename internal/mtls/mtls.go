// Package mtls manages host-matched client TLS certificates (mTLS) stored
// locally with 0600 permissions, isolated from collections and share exports.
package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

const filename = "certs.json"

// CertEntry configures host-matched TLS certificates (mTLS client certificates
// and/or custom trusted CA certificates) matched by host[:port].
// Host accepts an exact hostname, "*.example.com", or "*" for all hosts.
// CertPEM, KeyPEM, and CAPEM accept either inline PEM blocks or local file paths.
type CertEntry struct {
	ID      string `json:"id"`
	Host    string `json:"host"`
	Port    string `json:"port,omitempty"`
	CertPEM string `json:"certPem,omitempty"`
	KeyPEM  string `json:"keyPem,omitempty"`
	CAPEM   string `json:"caPem,omitempty"`
	Enabled bool   `json:"enabled"`
	Note    string `json:"note,omitempty"`
}

// HasClientCert reports whether entry defines a client certificate or private key.
func (e CertEntry) HasClientCert() bool {
	return strings.TrimSpace(e.CertPEM) != "" || strings.TrimSpace(e.KeyPEM) != ""
}

// HasCA reports whether entry defines a custom CA certificate.
func (e CertEntry) HasCA() bool {
	return strings.TrimSpace(e.CAPEM) != ""
}

type fileFormat struct {
	Version int         `json:"version"`
	Certs   []CertEntry `json:"certs"`
}

// Store holds client certificate entries and persists them to disk.
type Store struct {
	mu    sync.RWMutex
	path  string
	certs []CertEntry
}

// Open loads client certificates from dir/certs.json.
func Open(dir string) (*Store, error) {
	path := filepath.Join(dir, filename)
	s := &Store{path: path}
	var data fileFormat
	if err := storage.ReadJSON(path, &data); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return s, err
		}
		return s, nil
	}
	s.certs = slices.Clone(data.Certs)
	return s, nil
}

// NewMemory creates an in-memory client certificate store for tests.
func NewMemory(initial ...CertEntry) *Store {
	return &Store{certs: slices.Clone(initial)}
}

// List returns a copy of all configured client certificates.
func (s *Store) List() []CertEntry {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.certs)
}

// Upsert validates and saves entry (assigning an ID if empty).
func (s *Store) Upsert(entry CertEntry) (CertEntry, error) {
	if s == nil {
		return entry, errors.New("mtls store is nil")
	}
	entry.Host = strings.TrimSpace(strings.ToLower(entry.Host))
	entry.Port = strings.TrimSpace(entry.Port)
	if err := Validate(entry); err != nil {
		return entry, err
	}
	if entry.ID == "" {
		entry.ID = storage.NewID()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := slices.Clone(s.certs)
	replaced := false
	for i := range cp {
		if cp[i].ID == entry.ID {
			cp[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		cp = append(cp, entry)
	}
	if err := s.persistLocked(cp); err != nil {
		return entry, err
	}
	s.certs = cp
	return entry, nil
}

// Delete removes the certificate entry with the given ID.
func (s *Store) Delete(id string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := slices.DeleteFunc(slices.Clone(s.certs), func(e CertEntry) bool { return e.ID == id })
	if err := s.persistLocked(cp); err != nil {
		return err
	}
	s.certs = cp
	return nil
}

func (s *Store) persistLocked(certs []CertEntry) error {
	if s.path == "" {
		return nil
	}
	if err := storage.WriteJSON(s.path, fileFormat{Version: model.SchemaVersion, Certs: certs}); err != nil {
		return err
	}
	_ = os.Chmod(s.path, 0o600)
	return nil
}

// Validate checks that entry has a host and either a loadable client
// certificate/key pair, a loadable CA certificate, or both.
func Validate(entry CertEntry) error {
	if strings.TrimSpace(entry.Host) == "" {
		return errors.New("certificate host is required")
	}
	hasClient := entry.HasClientCert()
	hasCA := entry.HasCA()
	if !hasClient && !hasCA {
		return errors.New("client certificate/key pair or CA certificate is required")
	}
	if hasClient {
		if _, err := loadKeyPair(entry.CertPEM, entry.KeyPEM); err != nil {
			return err
		}
	}
	if hasCA {
		caBytes, err := resolvePEM(entry.CAPEM)
		if err != nil {
			return fmt.Errorf("read CA certificate: %w", err)
		}
		pool := x509.NewCertPool()
		if !appendCertBytes(pool, caBytes) {
			return errors.New("invalid CA certificate PEM or DER")
		}
	}
	return nil
}

// Match returns the highest-priority enabled certificate matching host and port.
// Priority: exact host+port > exact host+any port > wildcard host+port > wildcard host+any port > "*"+port > "*"+any port.
func (s *Store) Match(host, port string) (CertEntry, bool) {
	if s == nil {
		return CertEntry{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return MatchEntries(s.certs, host, port)
}

func normalizeHostPort(host, port string) (string, string) {
	host = strings.TrimSpace(strings.ToLower(host))
	port = strings.TrimSpace(port)
	if host != "" && port == "" {
		port = "443"
	}
	return host, port
}

func matchEntryScore(e CertEntry, host, port string) int {
	if !e.Enabled {
		return 0
	}
	pattern := strings.TrimSpace(strings.ToLower(e.Host))
	if pattern == "" {
		return 0
	}
	hostScore := 0
	if pattern == "*" {
		hostScore = 5
	} else if host != "" && pattern == host {
		hostScore = 20
	} else if host != "" && strings.HasPrefix(pattern, "*.") {
		suffix := pattern[1:] // ".example.com"
		if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
			hostScore = 10
		}
	}
	if hostScore == 0 {
		return 0
	}
	portScore := 0
	ep := strings.TrimSpace(e.Port)
	if ep == "" {
		portScore = 1
	} else if port != "" && ep == port {
		portScore = 5
	} else {
		return 0
	}
	return hostScore + portScore
}

// MatchEntries finds the best matching enabled certificate entry from entries.
func MatchEntries(entries []CertEntry, host, port string) (CertEntry, bool) {
	host, port = normalizeHostPort(host, port)
	bestScore := 0
	var best CertEntry
	for _, e := range entries {
		if score := matchEntryScore(e, host, port); score > bestScore {
			bestScore = score
			best = e
		}
	}
	return best, bestScore > 0
}

// MatchClientCert finds the highest-priority enabled entry with a client
// certificate/key pair matching host and port.
func MatchClientCert(entries []CertEntry, host, port string) (CertEntry, bool) {
	host, port = normalizeHostPort(host, port)
	bestScore := 0
	var best CertEntry
	for _, e := range entries {
		if !e.HasClientCert() {
			continue
		}
		if score := matchEntryScore(e, host, port); score > bestScore {
			bestScore = score
			best = e
		}
	}
	return best, bestScore > 0
}

// ApplyToTLSConfig clones base and attaches the highest-priority matching client
// certificate (if any) and all matching custom CA certificates (if any).
// Returns (cfg, true, nil) when at least one client or CA certificate was applied.
func ApplyToTLSConfig(entries []CertEntry, base *tls.Config, host, port string) (*tls.Config, bool, error) {
	normHost, normPort := normalizeHostPort(host, port)
	clientEntry, hasClient := MatchClientCert(entries, normHost, normPort)

	var caEntries []CertEntry
	for _, e := range entries {
		if e.HasCA() && matchEntryScore(e, normHost, normPort) > 0 {
			caEntries = append(caEntries, e)
		}
	}
	if !hasClient && len(caEntries) == 0 {
		return base, false, nil
	}

	var cfg *tls.Config
	if base != nil {
		cfg = base.Clone()
	} else {
		cfg = &tls.Config{}
	}
	if hasClient {
		pair, err := loadKeyPair(clientEntry.CertPEM, clientEntry.KeyPEM)
		if err != nil {
			return nil, false, fmt.Errorf("load client certificate for %s: %w", host, err)
		}
		cfg.Certificates = append(slices.Clone(cfg.Certificates), pair)
	}
	if len(caEntries) > 0 {
		var pool *x509.CertPool
		if cfg.RootCAs != nil {
			pool = cfg.RootCAs.Clone()
		} else if sys, sysErr := x509.SystemCertPool(); sysErr == nil && sys != nil {
			pool = sys
		} else {
			pool = x509.NewCertPool()
		}
		for _, caEntry := range caEntries {
			caBytes, err := resolvePEM(caEntry.CAPEM)
			if err != nil {
				return nil, false, fmt.Errorf("load CA certificate for %s: %w", host, err)
			}
			if !appendCertBytes(pool, caBytes) {
				return nil, false, fmt.Errorf("invalid CA certificate for %s", host)
			}
		}
		cfg.RootCAs = pool
	}
	return cfg, true, nil
}

func appendCertBytes(pool *x509.CertPool, data []byte) bool {
	if pool.AppendCertsFromPEM(data) {
		return true
	}
	cert, err := x509.ParseCertificate(data)
	if err != nil {
		return false
	}
	pool.AddCert(cert)
	return true
}

func loadKeyPair(certInput, keyInput string) (tls.Certificate, error) {
	certBytes, err := resolvePEM(certInput)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("read certificate: %w", err)
	}
	keyBytes, err := resolvePEM(keyInput)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("read private key: %w", err)
	}
	pair, err := tls.X509KeyPair(certBytes, keyBytes)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("invalid certificate/key pair: %w", err)
	}
	return pair, nil
}

func resolvePEM(input string) ([]byte, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(input, "\uFEFF"))
	if trimmed == "" {
		return nil, errors.New("empty PEM or file path")
	}
	if strings.Contains(trimmed, "-----BEGIN ") {
		return []byte(trimmed), nil
	}
	path := strings.Trim(trimmed, "\"'")
	return os.ReadFile(path)
}
