package request

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/cookies"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/mtls"
)

func TestHTTPProxyAndNoProxyBypass(t *testing.T) {
	var proxyHits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("via-proxy:" + r.URL.String()))
	}))
	defer proxy.Close()

	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("direct"))
	}))
	defer direct.Close()

	svc := New()
	req := model.NewRequest("p1")
	req.URL = direct.URL + "/hello"
	req.Options.ProxyURL = proxy.URL

	resp, err := svc.Send(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if proxyHits.Load() != 1 || !strings.HasPrefix(string(resp.Body), "via-proxy:") {
		t.Fatalf("proxy not used: hits=%d body=%q", proxyHits.Load(), string(resp.Body))
	}

	// Bypass with NoProxy matching loopback.
	req.Options.NoProxy = "127.0.0.1,localhost"
	resp, err = svc.Send(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Body) != "direct" || proxyHits.Load() != 1 {
		t.Fatalf("noProxy did not bypass: hits=%d body=%q", proxyHits.Load(), string(resp.Body))
	}
}

func TestSOCKS5ProxyDial(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("socks-ok"))
	}))
	defer target.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var handled atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handleMinimalSOCKS5(c, &handled)
		}
	}()

	svc := New()
	req := model.NewRequest("s5")
	req.URL = target.URL
	req.Options.ProxyURL = "socks5://" + ln.Addr().String()

	resp, err := svc.Send(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Body) != "socks-ok" || handled.Load() == 0 {
		t.Fatalf("socks5 failed: body=%q handled=%d", string(resp.Body), handled.Load())
	}
}

func handleMinimalSOCKS5(c net.Conn, counter *atomic.Int32) {
	defer c.Close()
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	_, _ = c.Write([]byte{0x05, 0x00})

	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil {
		return
	}
	var host string
	switch req[3] {
	case 0x01:
		var ip [4]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(c, l[:]); err != nil {
			return
		}
		buf := make([]byte, l[0])
		if _, err := io.ReadFull(c, buf); err != nil {
			return
		}
		host = string(buf)
	default:
		return
	}
	var pb [2]byte
	if _, err := io.ReadFull(c, pb[:]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(pb[:])
	dst, err := net.Dial("tcp", net.JoinHostPort(host, strings.TrimSpace(strconvItoa(int(port)))))
	if err != nil {
		return
	}
	defer dst.Close()
	counter.Add(1)
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
	go func() { _, _ = io.Copy(dst, c) }()
	_, _ = io.Copy(c, dst)
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestMTLSClientCertificate(t *testing.T) {
	// Generate a self-signed client cert and require it on httptest.NewTLSServer.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "reva-mtls-client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(key)
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))

	clientPool := x509.NewCertPool()
	clientPool.AddCert(cert)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("mtls:" + r.TLS.PeerCertificates[0].Subject.CommonName))
	}))
	srv.TLS = &tls.Config{
		ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs:  clientPool,
	}
	srv.StartTLS()
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	svc := New()
	req := model.NewRequest("mtls1")
	req.URL = srv.URL
	req.Options.VerifyTLS = model.ToggleOff

	// Without client cert -> TLS handshake fails.
	if _, err := svc.Send(context.Background(), req, nil); err == nil {
		t.Fatal("expected mTLS failure without client certificate")
	}

	// With matching client cert -> succeeds and server sees CN.
	certs := []mtls.CertEntry{{
		ID:      "c1",
		Host:    u.Hostname(),
		Port:    u.Port(),
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
		Enabled: true,
	}}
	ctx := WithClientCerts(context.Background(), certs)
	resp, err := svc.Send(ctx, req, nil)
	if err != nil {
		t.Fatalf("mTLS send failed: %v", err)
	}
	if string(resp.Body) != "mtls:reva-mtls-client" {
		t.Fatalf("mTLS body = %q", string(resp.Body))
	}
}

func TestPersistentCookieJarTransport(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "xyz", Path: "/"})
			w.WriteHeader(http.StatusOK)
			return
		}
		c, err := r.Cookie("session")
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("cookie:" + c.Value))
	}))
	defer srv.Close()

	jar := cookies.NewMemory()
	ctx := WithPersistentCookieJar(context.Background(), jar)
	svc := New()

	loginReq := model.NewRequest("l")
	loginReq.URL = srv.URL + "/login"
	if _, err := svc.Send(ctx, loginReq, nil); err != nil {
		t.Fatal(err)
	}

	checkReq := model.NewRequest("c")
	checkReq.URL = srv.URL + "/profile"
	resp, err := svc.Send(ctx, checkReq, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || string(resp.Body) != "cookie:xyz" {
		t.Fatalf("persistent cookie failed: status=%d body=%q", resp.StatusCode, string(resp.Body))
	}
}

func TestCustomCACertificateTrustsSelfSignedServer(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("trusted-ca-ok"))
	}))
	defer srv.Close()

	caPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: srv.Certificate().Raw,
	}))

	svc := New()
	req := model.NewRequest("ca1")
	req.URL = srv.URL
	req.Options.VerifyTLS = model.ToggleOn

	// Without custom CA, default TLS verification fails with UnknownAuthorityError.
	if _, err := svc.Send(context.Background(), req, nil); err == nil {
		t.Fatal("expected x509 unknown authority failure without custom CA")
	} else {
		var unknownAuth x509.UnknownAuthorityError
		if !errors.As(err, &unknownAuth) {
			t.Fatalf("err = %v, want x509.UnknownAuthorityError", err)
		}
	}

	// With a CA-only "*" entry (no client cert/key), VerifyTLS=On succeeds.
	certs := []mtls.CertEntry{{
		ID:      "ca-global",
		Host:    "*",
		CAPEM:   caPEM,
		Enabled: true,
	}}
	ctx := WithClientCerts(context.Background(), certs)
	resp, err := svc.Send(ctx, req, nil)
	if err != nil {
		t.Fatalf("send with custom CA failed: %v", err)
	}
	if string(resp.Body) != "trusted-ca-ok" {
		t.Fatalf("body = %q, want trusted-ca-ok", string(resp.Body))
	}

	// ConfigureTransport also populates TLSClientConfig.RootCAs even when no
	// explicit ProxyURL is set (so environment HTTPS_PROXY CONNECT tunnels work).
	targetURL, _ := url.Parse(srv.URL)
	tr, cleanup, err := ConfigureTransport(http.DefaultTransport, req.Options, targetURL, certs)
	if err != nil {
		t.Fatalf("ConfigureTransport failed: %v", err)
	}
	if cleanup != nil {
		defer cleanup()
	}
	httpTr, ok := tr.(*http.Transport)
	if !ok || httpTr.TLSClientConfig == nil || httpTr.TLSClientConfig.RootCAs == nil {
		t.Fatalf("expected cloned transport TLSClientConfig.RootCAs to be populated for CONNECT proxies")
	}
}
