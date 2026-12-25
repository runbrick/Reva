package gui

import (
	"fmt"
	"testing"

	"github.com/runbrick/reva/internal/capture"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/netlog"
	"github.com/vivaui/viva/ui"
)

func TestTrafficListOldestSelectionAndNewArrival(t *testing.T) {
	for _, page := range []MainPage{PageHistory, PageCapture} {
		t.Run(fmt.Sprint(page), func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			h := newHarness(t)
			h.App.Main = page
			p := h.App.ensureP1()
			p.historyTab = historyTabNetLog
			traffic := &p.netlogUI.trafficList
			if page == PageCapture {
				traffic = &h.App.capture.trafficList
			}
			add := func(i int) {
				id := fmt.Sprint(i)
				url := "https://example.test/orders/" + id
				if page == PageHistory {
					p.netlog.Add(netlog.Event{ID: id, URL: url, Method: model.MethodGet, StatusCode: 200})
				} else {
					h.App.ensureCaptureProxy().Buffer().Add(capture.Entry{ID: id, URL: url, Method: "GET", StatusCode: 200, RequestBody: "body-" + id})
				}
			}
			for i := range 250 {
				add(i)
			}
			repaint := func() { authMust(t, h.D.Resize(1280, 800)) }
			repaint()
			if len(traffic.rows) != 250 || traffic.selectedID != "249" {
				t.Fatal("incomplete traffic snapshot")
			}
			traffic.list.ScrollTo(249, ui.ListEnd)
			repaint()
			repaint()
			h.click("GET https://example.test/orders/0")
			repaint()
			if traffic.selectedID != "0" {
				t.Fatalf("selected %s instead of oldest", traffic.selectedID)
			}
			add(250)
			repaint()
			if traffic.selectedID != "0" || len(traffic.rows) != 251 {
				t.Fatal("selection lost after insertion")
			}
			if page == PageCapture && !h.shows("body-0") {
				t.Fatal("wrong capture detail")
			}
			if page == PageHistory {
				h.click(h.App.S.P1.NetLogClear)
			} else {
				h.click(h.App.S.P3.CaptureClear)
			}
			repaint()
			if len(traffic.rows) != 0 || traffic.selectedID != "" {
				t.Fatal("stale rows after clear")
			}
		})
	}
}

func TestResponseSyntaxFollowsVisibleMode(t *testing.T) {
	var view responseView
	view.prepare(&model.Response{Body: []byte(`{"a":1}`)})
	view.syncCodeView()
	if len(view.prettyTokens) == 0 || view.rawTokens != nil {
		t.Fatal("unexpected raw tokenization")
	}
	view.mode = responseRaw
	view.syncCodeView()
	if len(view.rawTokens) != 1 {
		t.Fatal("missing raw syntax")
	}
	view.prepare(&model.Response{Body: []byte("plain")})
	if view.rawTokens != nil || view.prettyTokens != nil || view.previewReady {
		t.Fatal("stale response retained")
	}
}
