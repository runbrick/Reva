package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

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

func TestP3ToolboxExtrasAndMiddlewareGUI(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)

	h.click(h.App.S.Toolbox.Title)
	h.pump()
	// Collapse built-in groups so P3 extra & middleware tiles are visible in the 800px viewport.
	h.click(h.App.S.Toolbox.Encoding)
	h.click(h.App.S.Toolbox.Crypto)
	h.click(h.App.S.Toolbox.Views)
	h.click(h.App.S.Toolbox.Other)
	h.pump()

	// Cron tool
	h.click(h.App.S.P3.ToolCron)
	h.pump()
	h.App.toolboxExtra.cronExpr = "0 12 * * *"
	h.click(h.App.S.Toolbox.Run)
	h.pump()
	if h.App.toolboxExtra.cronResult == nil || len(h.App.toolboxExtra.cronResult.NextRuns) != 10 {
		t.Fatalf("expected 10 cron runs, got %+v", h.App.toolboxExtra.cronResult)
	}

	// Diff tool
	h.click(h.App.S.P3.ToolDiff)
	h.pump()
	h.App.toolboxExtra.diffLeft = "line1\nline2"
	h.App.toolboxExtra.diffRight = "line1\nline3"
	h.click(h.App.S.P3.DiffCompare)
	h.pump()
	if h.App.toolboxExtra.diffResult == nil || h.App.toolboxExtra.diffResult.Added != 1 || h.App.toolboxExtra.diffResult.Removed != 1 {
		t.Fatalf("unexpected diff result: %+v", h.App.toolboxExtra.diffResult)
	}

	// SQL Formatter
	h.click(h.App.S.P3.ToolSQLFormat)
	h.pump()
	h.App.toolboxExtra.sqlInput = "select id from users where id = 1"
	h.click(h.App.S.P3.SQLFormatBtn)
	h.pump()
	if !strings.Contains(h.App.toolboxExtra.sqlOutput, "SELECT") || !strings.Contains(h.App.toolboxExtra.sqlOutput, "FROM users") {
		t.Fatalf("unexpected formatted SQL: %q", h.App.toolboxExtra.sqlOutput)
	}

	// Elasticsearch client against httptest
	esSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"green"}`))
	}))
	defer esSrv.Close()

	h.click("Elasticsearch")
	h.pump()
	h.App.toolboxExtra.mwProfile.Endpoint = esSrv.URL
	h.App.toolboxExtra.mwMethod = "GET"
	h.App.toolboxExtra.mwPath = "/_cluster/health"
	h.click(h.App.S.P3.MWExecute)
	h.waitFor("elasticsearch response", func() bool {
		return h.App.toolboxExtra.mwJob == nil && strings.Contains(h.App.toolboxExtra.mwOutput, "green")
	})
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
