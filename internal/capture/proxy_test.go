package capture

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestProxyCapturesHTTPAndConvertsToRequest(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Upstream", "yes")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"echo":` + `"` + string(body) + `"}`))
	}))
	defer upstream.Close()

	proxy := NewProxy(10)
	addr, err := proxy.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = proxy.Stop(ctx)
	}()

	proxyURL, _ := url.Parse("http://" + addr)
	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
		Timeout:   5 * time.Second,
	}

	req, _ := http.NewRequest(http.MethodPost, upstream.URL+"/items?a=1", strings.NewReader(`{"name":"demo"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client", "reva-test")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("proxied request failed: %v", err)
	}
	respBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	if !strings.Contains(string(respBody), "demo") {
		t.Fatalf("unexpected response body: %s", string(respBody))
	}

	entries := proxy.Buffer().Entries()
	if len(entries) != 1 {
		t.Fatalf("captured entries = %d, want 1", len(entries))
	}
	e := entries[0]
	if e.Method != http.MethodPost || e.StatusCode != http.StatusCreated {
		t.Fatalf("unexpected entry: %+v", e)
	}
	if !strings.Contains(e.RequestBody, "demo") || !strings.Contains(e.ResponseBody, "demo") {
		t.Fatalf("captured bodies missing: req=%q resp=%q", e.RequestBody, e.ResponseBody)
	}

	converted := e.ToRequest()
	if converted.Method != "POST" || !strings.Contains(converted.URL, "/items?a=1") {
		t.Fatalf("converted request = %+v", converted)
	}
	if converted.Body.Mode != "json" || !strings.Contains(converted.Body.Text, "demo") {
		t.Fatalf("converted body = %+v", converted.Body)
	}

	filtered := proxy.Buffer().Filter("items", "POST")
	if len(filtered) != 1 {
		t.Fatalf("filtered len = %d, want 1", len(filtered))
	}
	if len(proxy.Buffer().Filter("nope", "GET")) != 0 {
		t.Fatalf("expected 0 matches for non-matching filter")
	}
}

func TestRingBufferBounded(t *testing.T) {
	buf := NewRingBuffer(3)
	for i := 0; i < 5; i++ {
		buf.Add(Entry{Method: "GET", URL: "http://example.com/" + string(rune('a'+i))})
	}
	entries := buf.Entries()
	if len(entries) != 3 {
		t.Fatalf("len = %d, want 3", len(entries))
	}
	// Newest first: e, d, c
	if !strings.HasSuffix(entries[0].URL, "/e") || !strings.HasSuffix(entries[2].URL, "/c") {
		t.Fatalf("unexpected order: %+v", entries)
	}
}
