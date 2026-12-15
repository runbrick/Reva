package request

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
)

func TestSendSkipsEmptyKeysAndSetsContentLength(t *testing.T) {
	var gotLength int64
	var gotTE []string
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLength = r.ContentLength
		gotTE = r.TransferEncoding
		gotQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	req := model.NewRequest("cl1")
	req.Method = model.MethodPost
	req.URL = srv.URL
	req.Params = []model.KV{{Key: "", Value: "ignored"}, {Key: "a", Value: "1"}}
	req.Headers = []model.KV{{Key: "", Value: "blank-key-ignored"}, {Key: "X-Ok", Value: "yes"}}
	req.Body = model.Body{Mode: model.BodyJSON, Text: `{"hello":"world"}`}

	if _, err := New().Send(context.Background(), req, nil); err != nil {
		t.Fatalf("send failed with empty-key rows: %v", err)
	}
	if gotLength != int64(len(req.Body.Text)) || len(gotTE) != 0 {
		t.Fatalf("ContentLength=%d TransferEncoding=%v, want %d and empty", gotLength, gotTE, len(req.Body.Text))
	}
	if gotQuery != "a=1" {
		t.Fatalf("query = %q, want a=1", gotQuery)
	}
}

func TestShouldBypassProxyPortsAndIPv6(t *testing.T) {
	if shouldBypassProxy("example.com", "80", "example.com:8080") {
		t.Fatal("port rule example.com:8080 must not bypass port 80")
	}
	if !shouldBypassProxy("example.com", "8080", "example.com:8080") {
		t.Fatal("port rule example.com:8080 should bypass port 8080")
	}
	if !shouldBypassProxy("::1", "443", "[::1]") {
		t.Fatal("bracketed IPv6 rule [::1] should match ::1")
	}
}

func TestSOCKS5HandshakeHonorsContextCancelWithoutDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		// Stall forever without responding to greeting.
		time.Sleep(5 * time.Second)
	}()

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(80*time.Millisecond, cancel)
	start := time.Now()
	_, err = dialSOCKS5(ctx, &net.Dialer{Timeout: 5 * time.Second}, ln.Addr().String(), "", "", "127.0.0.1:80")
	if err == nil {
		t.Fatal("expected error on cancelled SOCKS5 handshake")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("SOCKS5 handshake did not abort on cancel: took %v", time.Since(start))
	}
}

func TestSendPreservesRawQuerySlashesAndParameterOrder(t *testing.T) {
	const wantRawQuery = "r=index/get-data-pack-info&project_name=F3_org&platform=red_web&biz_date=2026"
	var gotRawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRawQuery = r.URL.RawQuery
		if r.URL.RawQuery != wantRawQuery {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	params := []model.KV{
		{Key: "r", Value: "index/get-data-pack-info"},
		{Key: "project_name", Value: "F3_org"},
		{Key: "platform", Value: "red_web"},
		{Key: "biz_date", Value: "2026"},
	}

	for _, tc := range []struct {
		name string
		req  model.Request
	}{
		{
			name: "url and synced params",
			req:  model.Request{Method: model.MethodGet, URL: srv.URL + "/api_check/web/index.php?" + wantRawQuery, Params: params},
		},
		{
			name: "params only",
			req:  model.Request{Method: model.MethodGet, URL: srv.URL + "/api_check/web/index.php", Params: params},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotRawQuery = ""
			resp, err := New().Send(context.Background(), tc.req, nil)
			if err != nil {
				t.Fatalf("send failed: %v", err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, raw query = %q, want %q", resp.StatusCode, gotRawQuery, wantRawQuery)
			}
		})
	}
}
