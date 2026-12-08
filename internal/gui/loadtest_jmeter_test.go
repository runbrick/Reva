package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/loadtest"
	"github.com/runbrick/reva/internal/model"
)

func TestLoadTestJMeterGUIWorkflows(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	enableAllExperimentalRail(t, h)
	if err := h.D.Resize(1400, 1200); err != nil {
		t.Fatal(err)
	}

	h.click(h.App.S.P3.LoadTestTitle)
	h.pump()

	// 1. Open step details and add an Assertion + Extractor via UI buttons
	l := h.App.S.P3
	h.click(l.LoadTestStepDetail)
	h.pump()
	if !h.App.loadtest.stepDetail {
		t.Fatal("expected step detail panel to open")
	}
	h.click(l.LoadTestAddAssert)
	h.pump()
	h.click(l.LoadTestAddExtract)
	h.pump()
	p := h.App.loadtest.currentPlan()
	if len(p.Steps[0].Assertions) != 1 || len(p.Steps[0].Extractors) != 1 {
		t.Fatalf("expected 1 assertion and 1 extractor, got %d/%d", len(p.Steps[0].Assertions), len(p.Steps[0].Extractors))
	}

	// 2. Switch to Data & SLA tab and verify CSV Data Set & Threshold controls appear
	h.click(l.LoadTestTabData)
	h.pump()
	if !h.shows(l.LoadTestCSVTitle) || !h.shows(l.LoadTestThresholds) {
		t.Fatalf("expected CSV Data Set and SLA Thresholds sections in Data tab")
	}

	// 3. Run plan with SLA thresholds and verify Aggregate Report + Apdex + SLA badge render
	if err := h.D.Resize(1400, 1800); err != nil {
		t.Fatal(err)
	}
	h.App.loadtest.stepDetail = false
	h.click(l.LoadTestTabSteps)
	h.pump()

	p.ThreadGroup.Concurrency = 2
	p.ThreadGroup.DurationMs = 0
	p.ThreadGroup.Iterations = 2
	h.App.loadtest.concurrency = "2"
	h.App.loadtest.durationMs = "0"
	h.App.loadtest.maxErrPct = "5"
	p.Steps[0].Request.URL = "http://fake.local/jmeter-check"
	h.pump()

	h.click(l.LoadTestRun)
	h.waitFor("load test finishes", func() bool {
		return h.App.loadtest.report != nil && h.App.loadtest.runJob == nil
	})
	h.pump()
	rep := h.App.loadtest.report
	if rep.Metrics.TotalRequests != 4 || len(rep.StepStats) != 1 || len(rep.Thresholds) != 1 {
		t.Fatalf("unexpected report: reqs=%d steps=%d thresholds=%d", rep.Metrics.TotalRequests, len(rep.StepStats), len(rep.Thresholds))
	}
	if !h.shows(l.LoadTestApdex) || !h.shows(l.LoadTestAggregate) || !h.shows(l.LoadTestSLAPass) {
		t.Fatalf("expected Apdex, SLA PASS, and Aggregate Report sections on screen")
	}

	// 4. Export JTL & HTML reports through file dialog
	jtlPath := filepath.Join(t.TempDir(), "out.jtl")
	if err := h.D.QueueSaveFile(jtlPath, nil); err != nil {
		t.Fatal(err)
	}
	h.click(l.LoadTestExportJTL)
	h.waitFor("jtl export", func() bool { return h.App.loadtest.exportJob == nil })
	jtlBytes, err := os.ReadFile(jtlPath)
	if err != nil || !strings.Contains(string(jtlBytes), "timeStamp,elapsed,label") {
		t.Fatalf("JTL export invalid: err=%v content=%q", err, string(jtlBytes))
	}

	htmlPath := filepath.Join(t.TempDir(), "out.html")
	if err := h.D.QueueSaveFile(htmlPath, nil); err != nil {
		t.Fatal(err)
	}
	h.click(l.LoadTestExportHTML)
	h.waitFor("html export", func() bool { return h.App.loadtest.exportJob == nil })
	htmlBytes, err := os.ReadFile(htmlPath)
	if err != nil || !strings.Contains(string(htmlBytes), "<!DOCTYPE html>") {
		t.Fatalf("HTML export invalid: err=%v", err)
	}

	// 5. Export JMX and re-import JMX through file dialogs
	jmxPath := filepath.Join(t.TempDir(), "plan.jmx")
	if err := h.D.QueueSaveFile(jmxPath, nil); err != nil {
		t.Fatal(err)
	}
	h.click(l.LoadTestExportJMX)
	h.waitFor("jmx export", func() bool { return h.App.loadtest.exportJMXJob == nil })
	jmxBytes, err := os.ReadFile(jmxPath)
	if err != nil || !strings.Contains(string(jmxBytes), "<jmeterTestPlan") {
		t.Fatalf("JMX export invalid: err=%v", err)
	}

	planCountBefore := len(h.App.loadtest.plans)
	if err := h.D.QueueOpenFiles([]string{jmxPath}, nil); err != nil {
		t.Fatal(err)
	}
	h.click(l.LoadTestImportJMX)
	h.waitFor("jmx import", func() bool {
		return h.App.loadtest.importJMXJob == nil && len(h.App.loadtest.plans) == planCountBefore+1
	})
}

func TestCaptureSendToLoadTestGUI(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	h := newHarness(t)
	enableAllExperimentalRail(t, h)
	h.click(h.App.S.P3.CaptureTitle)
	h.pump()

	h.App.capture.listenAddr = "127.0.0.1:0"
	h.pump()
	h.click(h.App.S.P3.CaptureStart)
	h.pump()
	proxy := h.App.ensureCaptureProxy()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = proxy.Stop(ctx)
	})

	proxyURL, _ := url.Parse("http://" + proxy.Addr())
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}, Timeout: 3 * time.Second}
	resp, err := client.Get(upstream.URL + "/recorded-for-load")
	if err != nil {
		t.Fatalf("proxied GET failed: %v", err)
	}
	resp.Body.Close()

	h.click(h.App.S.P3.CaptureRefresh)
	h.pump()

	h.click(h.App.S.P3.CaptureSendLoadTest)
	h.pump()

	p := h.App.loadtest.currentPlan()
	found := false
	for _, st := range p.Steps {
		if strings.Contains(st.Request.URL, "recorded-for-load") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected captured request appended to load test plan, got steps=%+v", p.Steps)
	}

	// Verify recording all filtered entries creates a new load plan
	plansBefore := len(h.App.loadtest.plans)
	h.click(h.App.S.P3.CaptureSendAllLoadTest)
	h.pump()
	if len(h.App.loadtest.plans) != plansBefore+1 {
		t.Fatalf("plans=%d, want %d", len(h.App.loadtest.plans), plansBefore+1)
	}
	_ = loadtest.ModeFixed
	_ = model.MethodGet
}
