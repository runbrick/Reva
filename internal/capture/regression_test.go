package capture

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestProxyForwardsFullLargeBodyAndStripsProxyAuth(t *testing.T) {
	var gotSize int
	var gotProxyAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotSize = len(b)
		gotProxyAuth = r.Header.Get("Proxy-Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	p := NewProxy(0)
	addr, err := p.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = p.Stop(ctx)
	}()

	proxyURL, _ := url.Parse("http://" + addr)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	payload := bytes.Repeat([]byte("A"), MaxCapturedBody+4096)
	req, _ := http.NewRequest(http.MethodPost, upstream.URL+"/upload", bytes.NewReader(payload))
	req.Header.Set("Proxy-Authorization", "Basic secret")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if gotSize != len(payload) {
		t.Fatalf("upstream received %d bytes, want %d", gotSize, len(payload))
	}
	if gotProxyAuth != "" {
		t.Fatalf("Proxy-Authorization leaked to upstream: %q", gotProxyAuth)
	}
}
