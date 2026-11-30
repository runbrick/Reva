package request

import (
	"context"
	"net/http"
	"net/url"
	"strings"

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

// transportForSend applies per-send proxy and mTLS client certificate overrides
// onto a clone of base when needed, leaving the cached transport untouched.
func transportForSend(base http.RoundTripper, options model.RequestOptions, target *url.URL, certs []mtls.CertEntry) (http.RoundTripper, error) {
	proxyURL := strings.TrimSpace(options.ProxyURL)
	needProxy := proxyURL != ""
	var needCert bool
	if len(certs) > 0 && target != nil && strings.EqualFold(target.Scheme, "https") {
		_, needCert = mtls.MatchEntries(certs, target.Hostname(), target.Port())
	}
	if !needProxy && !needCert {
		return base, nil
	}
	tr, ok := base.(*http.Transport)
	if !ok {
		return base, nil
	}
	cloned := tr.Clone()
	if needProxy {
		if err := configureProxy(cloned, proxyURL, options.NoProxy); err != nil {
			return nil, err
		}
	}
	if needCert {
		tlsCfg, _, err := mtls.ApplyToTLSConfig(certs, cloned.TLSClientConfig, target.Hostname(), target.Port())
		if err != nil {
			return nil, err
		}
		cloned.TLSClientConfig = tlsCfg
	}
	return cloned, nil
}
