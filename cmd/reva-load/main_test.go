package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/loadtest"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/request"
)

func TestRevaLoadCLILocalAndDistributed(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer target.Close()

	dir := t.TempDir()
	plan := loadtest.Plan{
		ID:   "cli-plan",
		Name: "CLI Smoke",
		ThreadGroup: loadtest.ThreadGroup{
			Mode:        loadtest.ModeFixed,
			Concurrency: 2,
			Iterations:  2,
		},
		Steps: []loadtest.Step{{
			ID:      "s1",
			Name:    "Health",
			Request: model.Request{Method: model.MethodGet, URL: target.URL},
		}},
	}
	planFile := filepath.Join(dir, "plan.json")
	raw, _ := json.Marshal(plan)
	if err := os.WriteFile(planFile, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"--plan", planFile, "--format", "json"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("local run exit=%d stderr=%s", code, stderr.String())
	}
	var rep loadtest.Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("decode stdout JSON: %v", err)
	}
	if rep.Metrics.TotalRequests != 4 {
		t.Fatalf("TotalRequests = %d, want 4", rep.Metrics.TotalRequests)
	}

	// Distributed CLI test against local httptest worker.
	worker := httptest.NewServer((&loadtest.WorkerServer{ID: "w1", Sender: request.New()}).Handler())
	defer worker.Close()

	stdout.Reset()
	stderr.Reset()
	code = run(context.Background(), []string{"--plan", planFile, "--workers", worker.URL, "--format", "csv"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("distributed run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "timestamp,vu_id,step") {
		t.Fatalf("expected CSV header, got %q", stdout.String())
	}
}

func TestRevaLoadCLIJMXJTLHTMLAndSLAGate(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"user":"` + r.URL.Query().Get("u") + `"}`))
	}))
	defer target.Close()

	dir := t.TempDir()
	plan := loadtest.Plan{
		ID:   "cli-jmx",
		Name: "CLI JMX Plan",
		ThreadGroup: loadtest.ThreadGroup{
			Mode:        loadtest.ModeFixed,
			Concurrency: 1,
			Iterations:  2,
		},
		Steps: []loadtest.Step{{
			ID:      "s1",
			Name:    "Lookup",
			Request: model.Request{Method: model.MethodGet, URL: target.URL + "/ok?u={{user}}"},
		}},
	}
	planFile := filepath.Join(dir, "plan.json")
	raw, _ := json.Marshal(plan)
	if err := os.WriteFile(planFile, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Export plan to .jmx
	jmxFile := filepath.Join(dir, "exported.jmx")
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"--plan", planFile, "--export-jmx", jmxFile}, &stdout, &stderr); code != exitOK {
		t.Fatalf("export-jmx exit=%d stderr=%s", code, stderr.String())
	}

	// 2. Run exported .jmx directly with CSV data set and export JTL
	csvFile := filepath.Join(dir, "users.csv")
	if err := os.WriteFile(csvFile, []byte("user\nalice\nbob\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run(context.Background(), []string{"--plan", jmxFile, "--csv-data", csvFile, "--format", "jtl"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("jmx->jtl exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "timeStamp,elapsed,label") || !strings.Contains(stdout.String(), "Lookup") {
		t.Fatalf("unexpected JTL output:\n%s", stdout.String())
	}

	// 3. Export standalone HTML dashboard
	stdout.Reset()
	stderr.Reset()
	if code := run(context.Background(), []string{"--plan", jmxFile, "--format", "html"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("jmx->html exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "<!DOCTYPE html>") || !strings.Contains(stdout.String(), "Aggregate Report") {
		t.Fatalf("unexpected HTML output")
	}

	// 4. SLA threshold failure returns exitFailed unless --ignore-thresholds is set
	failPlan := loadtest.Plan{
		ID:          "sla-fail",
		Name:        "SLA Gate",
		ThreadGroup: loadtest.ThreadGroup{Mode: loadtest.ModeFixed, Concurrency: 1, Iterations: 1},
		Thresholds:  loadtest.Thresholds{MaxErrorRate: 0.01},
		Steps:       []loadtest.Step{{ID: "f1", Name: "Boom", Request: model.Request{Method: model.MethodGet, URL: target.URL + "/fail"}}},
	}
	failFile := filepath.Join(dir, "fail.json")
	rawFail, _ := json.Marshal(failPlan)
	_ = os.WriteFile(failFile, rawFail, 0o600)

	stdout.Reset()
	stderr.Reset()
	if code := run(context.Background(), []string{"--plan", failFile}, &stdout, &stderr); code != exitFailed {
		t.Fatalf("expected exitFailed on SLA breach, got %d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run(context.Background(), []string{"--plan", failFile, "--ignore-thresholds"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("expected exitOK with --ignore-thresholds, got %d", code)
	}
}
