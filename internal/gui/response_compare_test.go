package gui

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestResponseCompareOrderExample(t *testing.T) {
	const original = `{"id":"42","count":2}`
	var variant atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/orders":
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"id":"42"}`)
		case r.Method == "GET" && r.URL.Path == "/orders/42":
			switch variant.Load() {
			case 0:
				io.WriteString(w, original)
			case 1:
				w.WriteHeader(http.StatusCreated)
				io.WriteString(w, `{"count":2.0,"id":"42"}`)
			case 2:
				io.WriteString(w, `{"id":"42","count":3,"note":null}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	for _, tc := range []struct {
		theme string
		lang  i18n.Lang
	}{{"light", i18n.En}, {"dark", i18n.Zh}} {
		t.Run(tc.theme, func(t *testing.T) {
			variant.Store(0)
			dir := t.TempDir()
			t.Setenv("REVA_HOME", dir)
			disk, err := store.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			settings := disk.Settings().Get()
			settings.Theme = tc.theme
			if err := disk.Settings().Save(settings); err != nil {
				t.Fatal(err)
			}
			svc := service.Services{Requests: request.New(), Collections: disk.Collections(), Environments: disk.Environments(), Settings: disk.Settings(), History: disk.History()}
			env, err := svc.Environments.Create("Local orders")
			if err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			h.App.S = i18n.For(tc.lang)
			h.App.setActiveEnvironment(env.ID)
			labels := i18n.ResponseCompareFor(tc.lang)
			tab := h.App.Active()
			tab.Request.Method, tab.Request.URL = model.MethodPost, server.URL+"/orders"
			send := func(code int, body string, afterClick func()) {
				t.Helper()
				if err := h.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				h.click(h.App.S.Request.Send)
				if afterClick != nil {
					afterClick()
				}
				h.waitFor(body, func() bool {
					return tab.Response != nil && tab.Response.StatusCode == code && string(tab.Response.Body) == body
				})
			}
			send(201, `{"id":"42"}`, nil)
			tab.Request.Method, tab.Request.URL = model.MethodGet, server.URL+"/orders/42"
			send(200, original, func() { h.App.setActiveEnvironment("") })
			entry := svc.History.List()[0]
			h.click(labels.Pin)
			variant.Store(1)
			send(201, `{"count":2.0,"id":"42"}`, nil)
			h.click(labels.Open)
			for _, want := range []string{
				labels.SameBody, fmt.Sprintf(labels.ChangedStatus, 200, 201),
				fmt.Sprintf(labels.BaselineEnv, env.Name), fmt.Sprintf(labels.CurrentEnv, h.App.S.Env.NoEnvironment),
			} {
				if !h.shows(want) {
					t.Fatalf("comparison did not display %q", want)
				}
			}
			if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}

			variant.Store(2)
			send(200, `{"id":"42","count":3,"note":null}`, nil)
			view := h.App.response.views[tab.ID]
			view.code.collapseAll()
			h.click(labels.Open)
			if !h.shows(fmt.Sprintf(labels.Counts, 1, 0, 1)) {
				t.Fatal("comparison did not preserve the first baseline")
			}
			h.click(fmt.Sprintf(labels.Locate, "/count"))
			if view.compare.open || view.code.selectedText() != "3" || view.code.anyCollapsed() {
				t.Fatal("field navigation did not select and unfold count")
			}
			h.click(labels.Open)
			h.click(labels.Replace)
			if !h.shows(labels.SameBody) {
				t.Fatal("replacement did not compare against the displayed response")
			}
			h.click(labels.Clear)
			if view.compare.baseline != nil {
				t.Fatal("clear retained the baseline")
			}
			h.click(labels.Pin)

			h.App.openHistory(entry, false)
			historyTab := h.App.Active()
			responsePaint(h)
			if historyTab.ID == tab.ID || string(historyTab.Response.Body) != original {
				t.Fatal("history did not restore the original response in a separate tab")
			}
			h.click(labels.Pin)
			h.click(labels.Open)
			if !h.shows(fmt.Sprintf(labels.BaselineEnv, labels.Unknown)) || !h.shows(fmt.Sprintf(labels.CurrentEnv, labels.Unknown)) {
				t.Fatal("historical results should show unknown environments")
			}
			if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			h.App.discardRequestTab(historyTab.ID)
			h.App.reopenRequestTab()
			responsePaint(h)
			if historyTab.responseContext.compare.baseline != nil || h.App.Active().ID == historyTab.ID || h.App.response.views[tab.ID].compare.baseline == nil {
				t.Fatal("closing or reopening a tab affected the wrong baseline")
			}
			if got := len(svc.History.List()); got != 4 {
				t.Fatalf("pin, compare and history open caused extra history writes: %d entries", got)
			}
		})
	}
}

func TestResponseCompareBodyLimits(t *testing.T) {
	state := responseCompareState{}
	for _, tc := range []struct {
		size  int
		issue responseCompareIssue
	}{
		{512 * 1024, compareOK}, {512*1024 + 1, compareJSONLimit},
		{1024 * 1024, compareJSONLimit}, {1024*1024 + 1, comparePinLimit},
	} {
		r := &model.Response{StatusCode: 200, Body: []byte("[" + strings.Repeat(" ", tc.size-3) + "0]")}
		previous := state.baseline
		state.pin(r, responseEnvironment{})
		state.resetResult()
		state.update(r)
		if tc.issue == comparePinLimit {
			if state.baseline != previous || responsePinIssue(r) != comparePinLimit {
				t.Fatal("oversized replacement displaced the snapshot")
			}
		} else if state.baseline == previous || state.baselineIssue != tc.issue || state.currentIssue != tc.issue {
			t.Fatalf("%d bytes: baseline issue %v, current issue %v", tc.size, state.baselineIssue, state.currentIssue)
		}
	}
}

func TestResponseCompareDegradedBodies(t *testing.T) {
	h := responseHarness(t, model.Response{StatusCode: 200, Status: "200 OK", Body: []byte(`{"note":null}`)}, nil)
	tab := h.App.Active()
	labels := i18n.ResponseCompareFor(h.App.S.Lang)
	h.click(labels.Pin)
	tab.Response = &model.Response{StatusCode: 200, Status: "200 OK", Body: []byte("{}")}
	responsePaint(h)
	h.click(labels.Open)
	if !h.shows(fmt.Sprintf(labels.Removed, "/note")) || !h.shows("− null") {
		t.Fatal("removed null did not show its path and old value")
	}
	for _, hit := range h.hitLabels() {
		if hit == fmt.Sprintf(labels.Locate, "/note") {
			t.Fatal("removed field has a navigation action")
		}
	}
	if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body, message string
		truncated     bool
	}{
		{"[broken", labels.Invalid, false},
		{"{}", labels.Truncated, true},
		{"", labels.Missing, false},
	} {
		tab.Response = &model.Response{StatusCode: 201, Status: "201 Created", Body: []byte(tc.body), Truncated: tc.truncated}
		responsePaint(h)
		h.click(labels.Open)
		if h.shows(labels.SameBody) || !h.shows(tc.message) || !h.shows(fmt.Sprintf(labels.ChangedStatus, 200, 201)) {
			t.Fatalf("degraded comparison did not show metadata and %q", tc.message)
		}
		if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
	}
	h.click(labels.Open)
	h.click(labels.Clear)
	h.click(labels.Pin)
	if h.App.response.views[tab.ID].compare.baseline != nil {
		t.Fatal("a result with no body could be pinned")
	}
}

func BenchmarkResponseComparePaint(b *testing.B) {
	for _, open := range []bool{false, true} {
		b.Run(fmt.Sprintf("open=%t", open), func(b *testing.B) {
			a := New(fake.New())
			tab := a.Active()
			tab.Response = &model.Response{StatusCode: 200, Status: "200 OK", Body: []byte(`{"id":"42","count":3,"note":null}`)}
			tab.responseContext.compare.pin(&model.Response{StatusCode: 200, Body: []byte(`{"id":"42","count":2}`)}, responseEnvironment{})
			tab.responseContext.compare.open = open
			authBenchmarkPaint(b, a, func() {
				ui.Column().Fill().Children(func() { a.responseResult(tab) })
			}, 960, 600)
		})
	}
}
