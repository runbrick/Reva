package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/loadtest"
	"github.com/runbrick/reva/internal/model"
)

func TestP3LoadTestGUI(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	enableAllExperimentalRail(t, h)

	h.click(h.App.S.P3.LoadTestTitle)
	h.pump()
	if h.App.Main != PageLoadTest {
		t.Fatalf("Main = %v, want PageLoadTest", h.App.Main)
	}

	p := h.App.loadtest.currentPlan()
	p.ThreadGroup.Concurrency = 2
	p.ThreadGroup.DurationMs = 0
	p.ThreadGroup.Iterations = 2
	h.App.loadtest.concurrency = "2"
	h.App.loadtest.durationMs = "0"
	p.Steps[0].Request.URL = "http://fake.local/load"
	h.pump()

	h.click(h.App.S.P3.LoadTestRun)
	h.waitFor("load test report", func() bool {
		return h.App.loadtest.report != nil && h.App.loadtest.runJob == nil
	})
	if h.App.loadtest.report.Metrics.TotalRequests != 4 {
		t.Fatalf("TotalRequests = %d, want 4", h.App.loadtest.report.Metrics.TotalRequests)
	}
	if !h.shows(h.App.S.P3.LoadTestTrend) {
		t.Fatalf("expected trend section on screen")
	}

	// Switch load mode to Spike via UI choice button and verify Spike controls appear.
	h.click(h.App.S.P3.LoadTestModeSpike)
	h.pump()
	if !h.shows(h.App.S.P3.LoadTestSpikePeak) {
		t.Fatalf("expected spike peak field when in spike mode")
	}
}

func TestLoadTestTrendChartRendersPrimaryAndErrorBars(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	enableAllExperimentalRail(t, h)
	h.App.Main = PageLoadTest
	h.App.loadtest.report = &loadtest.Report{
		Metrics: loadtest.Metrics{TotalRequests: 30, ErrorCount: 5, ErrorRate: 5.0 / 30.0, TPS: 15},
		Trend: []loadtest.TrendPoint{
			{Second: 1, Requests: 10, ErrorCount: 0},
			{Second: 2, Requests: 20, ErrorCount: 5},
		},
	}
	for _, mode := range []string{"light", "dark"} {
		settings := h.Svc.Settings.Get()
		settings.Theme = mode
		h.App.ApplySettings(settings)
		if err := h.D.Resize(1280, 1400); err != nil {
			t.Fatal(err)
		}
		h.pump()
		snap := h.D.Snapshot()
		var chartBounds struct {
			found  bool
			x, y   float32
			x2, y2 float32
		}
		for _, hit := range snap.Hits {
			if hit.Label == h.App.S.P3.LoadTestTrend {
				chartBounds.found = true
				chartBounds.x, chartBounds.y = hit.Bounds.X, hit.Bounds.Y
				chartBounds.x2, chartBounds.y2 = hit.Bounds.X+hit.Bounds.Width, hit.Bounds.Y+hit.Bounds.Height
				break
			}
		}
		if !chartBounds.found {
			t.Fatalf("%s theme: chart hit %q not found", mode, h.App.S.P3.LoadTestTrend)
		}
		var hasPrimary, hasDanger bool
		for _, p := range snap.Primitives {
			if p.Bounds.X < chartBounds.x || p.Bounds.X+p.Bounds.Width > chartBounds.x2 ||
				p.Bounds.Y < chartBounds.y || p.Bounds.Y+p.Bounds.Height > chartBounds.y2 {
				continue
			}
			if p.Bounds.Height <= 2 || p.Bounds.Width <= 2 || p.Radius <= 0 {
				continue
			}
			if p.Color == h.App.theme.Primary {
				hasPrimary = true
			}
			if p.Color == h.App.theme.Danger {
				hasDanger = true
			}
		}
		if !hasPrimary || !hasDanger {
			t.Fatalf("%s theme trend chart missing rounded bars inside chart bounds: primary=%t danger=%t", mode, hasPrimary, hasDanger)
		}
	}
}

func TestP3CaptureProxyGUI(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"captured":true}`))
	}))
	defer upstream.Close()

	h := newHarness(t)
	enableAllExperimentalRail(t, h)
	h.click(h.App.S.P3.CaptureTitle)
	h.pump()
	if h.App.Main != PageCapture {
		t.Fatalf("Main = %v, want PageCapture", h.App.Main)
	}

	h.App.capture.listenAddr = "127.0.0.1:0"
	h.pump()
	h.click(h.App.S.P3.CaptureStart)
	h.pump()

	proxy := h.App.ensureCaptureProxy()
	if !proxy.Running() {
		t.Fatalf("expected proxy to be running")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = proxy.Stop(ctx)
	})

	proxyURL, _ := url.Parse("http://" + proxy.Addr())
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}, Timeout: 3 * time.Second}
	resp, err := client.Get(upstream.URL + "/capture-check")
	if err != nil {
		t.Fatalf("proxied GET failed: %v", err)
	}
	resp.Body.Close()

	h.click(h.App.S.P3.CaptureRefresh)
	h.pump()
	if !h.shows("capture-check") {
		t.Fatalf("expected captured URL on screen")
	}

	// Save to collection and open in tab
	h.click(h.App.S.P3.CaptureSaveCol)
	h.pump()
	if len(h.Svc.Collections.List()) == 0 {
		t.Fatalf("expected collection created/updated on Save to Collection")
	}

	h.click(h.App.S.P3.CaptureOpenTab)
	h.pump()
	if h.App.Main != PageWorkbench || !strings.Contains(h.App.Active().Request.URL, "capture-check") {
		t.Fatalf("expected captured request opened in active tab, got main=%v url=%q", h.App.Main, h.App.Active().Request.URL)
	}
}

func TestP3EditorEnhanceAndFileDrop(t *testing.T) {
	jsonSrc := "{\n  \"user\": {\n    \"id\": 1,\n    \"name\": \"Alice\"\n  }\n}"
	regions := ComputeFoldRegions(jsonSrc)
	if len(regions) < 2 {
		t.Fatalf("expected >=2 fold regions, got %+v", regions)
	}
	folded := FoldTopLevelBlocks(jsonSrc)
	if !strings.Contains(folded, "{...}") {
		t.Fatalf("expected folded placeholder, got:\n%s", folded)
	}

	if n := CountEditorMatches("Hello hello HELLO", "hello", false); n != 3 {
		t.Fatalf("case-insensitive matches = %d, want 3", n)
	}
	replaced, n := ReplaceEditorMatches("Hello hello", "hello", "hi", false, true)
	if n != 2 || replaced != "hi hi" {
		t.Fatalf("ReplaceEditorMatches = %q (%d)", replaced, n)
	}

	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.Body.Mode = model.BodyBinary
	if attached := h.App.AttachDroppedFiles(tab, []string{"/tmp/sample.bin"}); attached != 1 || tab.Request.Body.FilePath != "/tmp/sample.bin" {
		t.Fatalf("binary drop attached=%d path=%q", attached, tab.Request.Body.FilePath)
	}
	tab.Request.Body.Mode = model.BodyFormData
	if attached := h.App.AttachDroppedFiles(tab, []string{"/tmp/a.txt", "/tmp/b.txt"}); attached != 2 || len(tab.Request.Body.Form) != 2 {
		t.Fatalf("form-data drop attached=%d form=%+v", attached, tab.Request.Body.Form)
	}
}

func TestP3PluginsGUI(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	enableAllExperimentalRail(t, h)

	h.click(h.App.S.P3.PluginsTitle)
	h.pump()
	if h.App.Main != PagePlugins {
		t.Fatalf("Main = %v, want PagePlugins", h.App.Main)
	}

	h.App.plugins.action = "upper"
	h.App.plugins.input = "reva-plugin"
	h.pump()
	h.click(h.App.S.P3.PluginsRun)
	h.waitFor("plugin output", func() bool {
		return h.App.plugins.runJob == nil && h.App.plugins.output == "REVA-PLUGIN"
	})
}
