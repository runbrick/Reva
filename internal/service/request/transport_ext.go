package request

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/mtls"
)

type clientCertsKey struct{}
type persistentCookieJarKey struct{}

// WithClientCerts attaches host-matched mTLS client certificates to a send context.
func WithClientCerts(ctx context.Context, certs []mtls.CertEntry) context.Context {
	if len(certs) == 0 {
		return ctx
	}
	return context.WithValue(ctx, clientCertsKey{}, certs)
}

// WithPersistentCookieJar attaches a persistent domain cookie jar to a send context.
func WithPersistentCookieJar(ctx context.Context, jar http.CookieJar) context.Context {
	if jar == nil {
		return ctx
	}
	return context.WithValue(ctx, persistentCookieJarKey{}, jar)
}

func hasEnabledCerts(certs []mtls.CertEntry) bool {
	for _, c := range certs {
		if c.Enabled {
			return true
		}
	}
	return false
}

// ConfigureTransport applies proxy and mTLS client certificate overrides onto a
// clone of base when needed. The returned cleanup (if non-nil) closes idle
// connections on the cloned transport.
func ConfigureTransport(base http.RoundTripper, options model.RequestOptions, target *url.URL, certs []mtls.CertEntry) (http.RoundTripper, func(), error) {
	return transportForSend(base, options, target, certs)
}

// transportForSend applies per-send proxy and mTLS client certificate overrides
// onto a clone of base when needed, leaving the cached transport untouched.
// The returned cleanup closes idle connections on any cloned transport.
func transportForSend(base http.RoundTripper, options model.RequestOptions, target *url.URL, certs []mtls.CertEntry) (http.RoundTripper, func(), error) {
	proxyURL := strings.TrimSpace(options.ProxyURL)
	needProxy := proxyURL != ""
	needCert := hasEnabledCerts(certs)
	if !needProxy && !needCert {
		return base, nil, nil
	}
	tr, ok := base.(*http.Transport)
	if !ok {
		return base, nil, nil
	}
	cloned := tr.Clone()
	cleanup := cloned.CloseIdleConnections
	isHTTPProxy := false
	if needProxy {
		if err := configureProxy(cloned, proxyURL, options.NoProxy); err != nil {
			cleanup()
			return nil, nil, err
		}
		if u, err := url.Parse(proxyURL); err == nil {
			s := strings.ToLower(u.Scheme)
			isHTTPProxy = s == "http" || s == "https"
		}
	}
	if needCert {
		baseTLS := cloned.TLSClientConfig
		// Apply matching certs/CAs onto cloned.TLSClientConfig so CONNECT proxies
		// (both explicit HTTP/HTTPS proxies and environment proxies like HTTPS_PROXY,
		// where net/http bypasses DialTLSContext) still honor custom CAs and mTLS.
		// For non-HTTPS targets, empty host/port still attaches global "*" CAs for
		// subsequent http->https redirects over a proxy.
		host, port := "", ""
		if target != nil && strings.EqualFold(target.Scheme, "https") {
			host, port = target.Hostname(), target.Port()
		}
		tlsCfg, _, err := mtls.ApplyToTLSConfig(certs, baseTLS, host, port)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		cloned.TLSClientConfig = tlsCfg
		if !isHTTPProxy {
			// Match client certs and CAs dynamically per dialed TLS host:port from
			// the clean baseTLS so direct and SOCKS5 http->https and cross-origin
			// redirects never leak or drop certs.
			baseDial := cloned.DialContext
			if baseDial == nil {
				d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
				baseDial = d.DialContext
			}
			cloned.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					host, port = addr, ""
				}
				tlsCfg, _, err := mtls.ApplyToTLSConfig(certs, baseTLS, host, port)
				if err != nil {
					return nil, err
				}
				if tlsCfg == nil {
					tlsCfg = &tls.Config{}
				} else {
					tlsCfg = tlsCfg.Clone()
				}
				if tlsCfg.ServerName == "" {
					tlsCfg.ServerName = host
				}
				rawConn, err := baseDial(ctx, network, addr)
				if err != nil {
					return nil, err
				}
				tlsConn := tls.Client(rawConn, tlsCfg)
				if err := tlsConn.HandshakeContext(ctx); err != nil {
					_ = rawConn.Close()
					return nil, err
				}
				return tlsConn, nil
			}
		}
	}
	return cloned, cleanup, nil
}
