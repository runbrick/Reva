package gui

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/vivaui/viva/gfx"
)

func TestResponseTraceTabShowsFullRedirectChainAndCopyActions(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx-backend")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<h1>404 Not Found</h1><center>nginx</center>"))
	}))
	defer backend.Close()

	finalURL := backend.URL + "/missing?r=index%2Fget-data-pack-info"
	edge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx-edge")
		w.Header().Set("Location", finalURL)
		w.WriteHeader(http.StatusFound)
	}))
	defer edge.Close()

	svc := fake.New()
	svc.Requests = request.New()
	if err := svc.Environments.Save(model.Environment{
		ID:   "env-trace",
		Name: "TraceEnv",
		Variables: []model.KV{
			{Key: "baseUrl", Value: strings.TrimPrefix(edge.URL, "http://")},
		},
	}); err != nil {
		t.Fatalf("save env: %v", err)
	}
	settings := svc.Settings.Get()
	settings.ActiveEnvID = "env-trace"
	if err := svc.Settings.Save(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	h := newHarness(t, svc)
	h.App.S = i18n.For(i18n.Zh)
	tab := h.App.Active()
	tab.Request = model.Request{
		ID:        "req-trace",
		Method:    model.MethodGet,
		URL:       "http://{{baseUrl}}/entry",
		Headers:   []model.KV{{Key: "X-Sign", Value: "{{sign}}"}},
		PreScript: `pm.environment.set("sign", "sig-9988");`,
	}
	if err := h.D.Resize(1440, 900); err != nil {
		t.Fatal(err)
	}

	h.click(h.App.S.Request.Send)
	h.waitFor("redirect chain send completion", func() bool { return !tab.Sending })
	h.pump()

	if tab.Err != "" || tab.Response == nil || tab.Response.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 response, got err=%q resp=%+v", tab.Err, tab.Response)
	}

	traceTabLabel := fmt.Sprintf(h.App.S.Response.TraceCount, 2)
	traceTabBounds := responseClickTab(h, traceTabLabel)
	h.pump()

	labels := h.App.S.Response.TraceDetail
	for _, want := range []string{
		fmt.Sprintf(labels.SummaryMulti, 2, 1),
		finalURL,
		edge.URL + "/entry",
		"sig-9988",
	} {
		if !h.shows(want) {
			t.Errorf("trace view missing %q", want)
		}
	}

	// Copy URL & Copy full trace buttons live in the overview card at the top.
	h.click(labels.CopyURL)
	if got := h.D.Clipboard(); got != finalURL {
		t.Errorf("CopyURL clipboard = %q, want %q", got, finalURL)
	}

	h.click(labels.CopyTrace)
	report := h.D.Clipboard()
	for _, want := range []string{
		edge.URL + "/entry",
		finalURL,
		"X-Sign: sig-9988",
		"nginx-edge",
		"nginx-backend",
		"404 Not Found",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("CopyTrace clipboard missing %q in:\n%s", want, report)
		}
	}

	// Scroll down inside the trace pane to verify intermediate hop response headers
	// and second hop details render cleanly.
	if err := h.D.Scroll(gfx.ScrollEvent{
		X:       traceTabBounds.X + traceTabBounds.Width/2,
		Y:       traceTabBounds.Y + traceTabBounds.Height + Space6*2,
		DeltaY:  500,
		Precise: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !h.shows("nginx-edge") {
		t.Error("scrolled trace view missing intermediate hop Server header nginx-edge")
	}

	// Switch language to English and verify tab label updates cleanly.
	h.App.S = i18n.For(i18n.En)
	if err := h.D.Resize(1440, 900); err != nil {
		t.Fatal(err)
	}
	if !h.shows(fmt.Sprintf(h.App.S.Response.TraceCount, 2)) {
		t.Fatal("English trace tab count label missing")
	}
}

func TestResponseTraceShownOnTransportErrorWithoutRedirects(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer live.Close()

	svc := fake.New()
	svc.Requests = request.New()
	h := newHarness(t, svc)
	h.App.S = i18n.For(i18n.En)
	tab := h.App.Active()
	tab.Request = model.Request{
		ID:      "req-fail-trace",
		Method:  model.MethodGet,
		URL:     "http://" + closedAddr + "/unreachable",
		Headers: []model.KV{{Key: "X-Debug", Value: "trace-on-fail"}},
	}
	if err := h.D.Resize(1440, 900); err != nil {
		t.Fatal(err)
	}

	h.click(h.App.S.Request.Send)
	h.waitFor("failed send", func() bool { return !tab.Sending && tab.Err != "" })
	h.pump()

	if tab.Response != nil || tab.failedTrace == nil {
		t.Fatalf("expected failedTrace on transport error, got resp=%+v trace=%+v", tab.Response, tab.failedTrace)
	}
	for _, want := range []string{
		"http://" + closedAddr + "/unreachable",
		"trace-on-fail",
	} {
		if !h.shows(want) {
			t.Errorf("failed send error view missing trace detail %q", want)
		}
	}

	// Retry against a live server and verify failedTrace clears cleanly.
	tab.Request.URL = live.URL + "/ok"
	responsePaint(h)
	h.click(h.App.S.Request.Send)
	h.waitFor("retry completion", func() bool { return !tab.Sending && tab.Response != nil })
	h.pump()

	if tab.failedTrace != nil {
		t.Fatal("expected failedTrace to be cleared after successful retry")
	}
}

func TestResponseTraceEmptyStateWhenUnavailable(t *testing.T) {
	h := responseHarness(t, model.Response{StatusCode: 200, Status: "200 OK"}, nil)
	responseClickTab(h, h.App.S.Response.Trace)
	h.pump()
	if !h.shows(h.App.S.Response.TraceDetail.Empty) {
		t.Fatalf("expected empty trace message %q", h.App.S.Response.TraceDetail.Empty)
	}
}
