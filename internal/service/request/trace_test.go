package request

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestRequestTraceSingleHopCapturesWireDetailsAndStaysInMemory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx")
		w.Header().Set("X-Request-Id", "req-404")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<h1>404 Not Found</h1>"))
	}))
	defer srv.Close()

	host := strings.TrimPrefix(srv.URL, "http://")
	req := model.Request{
		Method: model.MethodPost,
		URL:    "http://{{baseUrl}}/api?r=index/get-data-pack-info",
		Headers: []model.KV{
			{Key: "X-Sign", Value: "{{sign}}"},
		},
		Body: model.Body{
			Mode: model.BodyJSON,
			Text: `{"hello":"world"}`,
		},
	}
	vars := []model.KV{
		{Key: "baseUrl", Value: host},
		{Key: "sign", Value: "signed-secret-123"},
	}

	resp, err := New().Send(context.Background(), req, vars)
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if resp.Trace == nil || len(resp.Trace.Hops) != 1 {
		t.Fatalf("expected 1 trace hop, got %+v", resp.Trace)
	}
	hop := resp.Trace.Hops[0]
	if hop.Method != model.MethodPost {
		t.Errorf("hop.Method = %q, want POST", hop.Method)
	}
	if !strings.HasPrefix(hop.URL, srv.URL+"/api?") || !strings.Contains(hop.URL, "r=index/get-data-pack-info") {
		t.Errorf("hop.URL = %q, want expanded URL preserving query slash", hop.URL)
	}
	if hop.Host != host {
		t.Errorf("hop.Host = %q, want %q", hop.Host, host)
	}
	if hop.RemoteAddr == "" {
		t.Error("expected non-empty RemoteAddr")
	}
	if hop.StatusCode != http.StatusNotFound || hop.Proto == "" {
		t.Errorf("unexpected status/proto: %d %q", hop.StatusCode, hop.Proto)
	}
	if hop.RequestBodyMode != model.BodyJSON || hop.RequestBody != `{"hello":"world"}` || hop.RequestBodySize != 17 || hop.RequestBodyCut {
		t.Errorf("unexpected request body summary: %+v", hop)
	}
	if !hasKV(hop.RequestHeaders, "X-Sign", "signed-secret-123") {
		t.Errorf("missing X-Sign in request headers: %+v", hop.RequestHeaders)
	}
	if !hasKV(hop.ResponseHeaders, "Server", "nginx") || !hasKV(hop.ResponseHeaders, "X-Request-Id", "req-404") {
		t.Errorf("missing response headers in hop: %+v", hop.ResponseHeaders)
	}
	rawJSON, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	if strings.Contains(string(rawJSON), "signed-secret-123") {
		t.Fatalf("in-memory trace leaked into JSON response: %s", rawJSON)
	}
}

func TestRequestTraceCapturesRedirectChainTo404(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx-backend")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("backend missing"))
	}))
	defer backend.Close()

	edge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx-edge")
		w.Header().Set("Location", backend.URL+"/missing?from=edge")
		w.WriteHeader(http.StatusFound)
	}))
	defer edge.Close()

	req := model.Request{
		Method: model.MethodPost,
		URL:    edge.URL + "/start",
		Auth:   model.Auth{Type: model.AuthBearer, Token: "hop-secret"},
		Body:   model.Body{Mode: model.BodyRaw, Text: "payload"},
	}

	resp, err := New().Send(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if resp.Trace == nil || len(resp.Trace.Hops) != 2 {
		t.Fatalf("expected 2 trace hops, got %+v", resp.Trace)
	}
	first, second := resp.Trace.Hops[0], resp.Trace.Hops[1]
	if first.Method != model.MethodPost || first.URL != edge.URL+"/start" || first.StatusCode != http.StatusFound {
		t.Errorf("unexpected first hop: %+v", first)
	}
	if first.Location != backend.URL+"/missing?from=edge" {
		t.Errorf("first.Location = %q, want %q", first.Location, backend.URL+"/missing?from=edge")
	}
	if !hasKV(first.RequestHeaders, "Authorization", "Bearer hop-secret") {
		t.Errorf("first hop missing Authorization header: %+v", first.RequestHeaders)
	}
	if !hasKV(first.ResponseHeaders, "Server", "nginx-edge") {
		t.Errorf("first hop missing edge Server header: %+v", first.ResponseHeaders)
	}
	if first.RequestBody != "payload" {
		t.Errorf("first.RequestBody = %q, want payload", first.RequestBody)
	}

	if second.Method != model.MethodGet || second.URL != backend.URL+"/missing?from=edge" || second.StatusCode != http.StatusNotFound {
		t.Errorf("unexpected second hop: %+v", second)
	}
	if hasKV(second.RequestHeaders, "Authorization", "Bearer hop-secret") {
		t.Errorf("cross-origin second hop should not carry Authorization: %+v", second.RequestHeaders)
	}
	if !hasKV(second.ResponseHeaders, "Server", "nginx-backend") {
		t.Errorf("second hop missing backend Server header: %+v", second.ResponseHeaders)
	}
	if second.RequestBody != "" {
		t.Errorf("302-rewritten GET hop should not show POST body, got %q", second.RequestBody)
	}
}

func TestRequestTraceCapturesTLSAndTransportFailure(t *testing.T) {
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer tlsSrv.Close()

	resp, err := New().Send(context.Background(), model.Request{
		Method:  model.MethodGet,
		URL:     tlsSrv.URL + "/secure",
		Options: model.RequestOptions{VerifyTLS: model.ToggleOff},
	}, nil)
	if err != nil {
		t.Fatalf("TLS send failed: %v", err)
	}
	if resp.Trace == nil || len(resp.Trace.Hops) != 1 {
		t.Fatalf("expected 1 TLS trace hop, got %+v", resp.Trace)
	}
	if resp.Trace.VerifyTLS {
		t.Error("expected Trace.VerifyTLS == false")
	}
	if resp.Trace.Hops[0].TLSVersion == "" {
		t.Error("expected TLSVersion to be captured for HTTPS hop")
	}

	// Find a closed local port to trigger a deterministic connection error.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	failedResp, err := New().Send(context.Background(), model.Request{
		Method:  model.MethodGet,
		URL:     "http://" + closedAddr + "/down",
		Headers: []model.KV{{Key: "X-Debug", Value: "trace-me"}},
	}, nil)
	if err == nil {
		t.Fatal("expected transport error for closed port")
	}
	if failedResp.Trace == nil || len(failedResp.Trace.Hops) != 1 {
		t.Fatalf("expected 1 failed trace hop, got %+v", failedResp.Trace)
	}
	failedHop := failedResp.Trace.Hops[0]
	if failedHop.URL != "http://"+closedAddr+"/down" || failedHop.Error == "" {
		t.Errorf("unexpected failed hop: %+v", failedHop)
	}
	if !hasKV(failedHop.RequestHeaders, "X-Debug", "trace-me") {
		t.Errorf("failed hop missing X-Debug header: %+v", failedHop.RequestHeaders)
	}
}

func hasKV(items []model.KV, key, value string) bool {
	for _, item := range items {
		if strings.EqualFold(item.Key, key) && item.Value == value {
			return true
		}
	}
	return false
}
