package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The CLI prints readiness after binding and before waiting for cancellation.
type ordersReady func(string)

func (f ordersReady) Write(p []byte) (int, error) {
	f(string(p))
	return len(p), nil
}

func TestOrdersExampleMockCLI(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	t.Setenv("REVA_MOCK_API_KEY", "")
	dir := t.TempDir()
	fixture := filepath.Join("..", "..", "examples", "orders", "reva-data", "mock_servers.json")
	config, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mock_servers.json"), config, 0600); err != nil {
		t.Fatal(err)
	}
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	base := []string{"--data-dir", dir, "--server", "orders-mock", "--port"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	port := fmt.Sprint(occupied.Addr().(*net.TCPAddr).Port)
	if code := run(ctx, append(base, port), &stdout, &stderr); code != exitError ||
		stdout.Len() != 0 || !strings.Contains(stderr.String(), "start failed: listen 127.0.0.1:"+port) {
		t.Fatalf("occupied port: exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
	}

	stderr.Reset()
	var addr string
	ready := ordersReady(func(line string) {
		defer cancel()
		_, addr, _ = strings.Cut(strings.TrimSpace(line), " on http://")
		if !strings.HasPrefix(addr, "127.0.0.1:") {
			t.Errorf("unexpected ready message: %q", line)
			return
		}
		client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		for _, route := range []struct {
			method, path, body string
			status             int
		}{
			{"POST", "/orders", `{"id":"42"}`, 201},
			{"GET", "/orders/42", `{"id":"42","count":2}`, 200},
		} {
			req, err := http.NewRequestWithContext(ctx, route.method, "http://"+addr+route.path, nil)
			if err != nil {
				t.Error(err)
				return
			}
			res, err := client.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			body, err := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if err != nil || res.StatusCode != route.status || string(body) != route.body ||
				res.Header.Get("Content-Type") != "application/json" {
				t.Errorf("%s %s: status=%d body=%q read error=%v", route.method, route.path, res.StatusCode, body, err)
			}
		}
	})
	if code := run(ctx, append(base, "0"), ready, &stderr); code != exitOK || stderr.Len() != 0 || addr == "" {
		t.Fatalf("alternate port: exit=%d address=%q stderr=%s", code, addr, &stderr)
	}
	released, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("stop did not release the alternate port: %v", err)
	}
	_ = released.Close()
}
