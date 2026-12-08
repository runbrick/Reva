package loadtest

import (
	"bytes"
	"context"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/request"
)

func TestAssertionsAllKindsAndAssumeSuccess(t *testing.T) {
	resp := model.Response{
		StatusCode: 404,
		Headers: []model.KV{
			{Key: "Content-Type", Value: "application/json"},
			{Key: "X-Trace-Id", Value: "trace-12345"},
		},
		Body: []byte(`{"error":"not_found","code":404,"meta":{"retry":false}}`),
	}

	// 404 with AssumeSuccess + matching status/body/header/jsonpath/duration/size assertions passes!
	assertions := []Assertion{
		{Name: "status-404", Kind: AssertStatus, Operator: OpEquals, Expected: "404", AssumeSuccess: true},
		{Name: "body-sub", Kind: AssertBody, Operator: OpContains, Expected: "not_found"},
		{Name: "body-not", Kind: AssertBody, Operator: OpContains, Expected: "fatal_crash", Negate: true},
		{Name: "hdr-regex", Kind: AssertHeader, Field: "X-Trace-Id", Operator: OpRegex, Expected: `^trace-\d+$`},
		{Name: "jp-eq", Kind: AssertJSONPath, Field: "$.error", Operator: OpEquals, Expected: "not_found"},
		{Name: "jp-exists", Kind: AssertJSONPath, Field: "$.meta.retry", Operator: OpExists},
		{Name: "dur", Kind: AssertDuration, Operator: OpLTE, Expected: "100"},
		{Name: "size", Kind: AssertSize, Operator: OpGTE, Expected: "10"},
	}
	errs, assume := EvaluateAssertions(assertions, resp, 42.5, nil)
	if len(errs) != 0 || !assume {
		t.Fatalf("expected pass + assumeSuccess=true, got errs=%v assume=%v", errs, assume)
	}

	// Failing assertions report clear diagnostics
	failAssertions := []Assertion{
		{Name: "dur-tight", Kind: AssertDuration, Operator: OpLTE, Expected: "10"},
		{Name: "size-huge", Kind: AssertSize, Operator: OpGT, Expected: "9999"},
		{Name: "jp-wrong", Kind: AssertJSONPath, Field: "$.code", Operator: OpEquals, Expected: "200"},
	}
	errs, _ = EvaluateAssertions(failAssertions, resp, 42.5, nil)
	if len(errs) != 3 {
		t.Fatalf("expected 3 assertion failures, got %v", errs)
	}
}

func TestExtractorsRegexBoundaryCookieStatusAndDefault(t *testing.T) {
	resp := model.Response{
		StatusCode: 201,
		Headers: []model.KV{
			{Key: "Set-Cookie", Value: "sid=abc999; Path=/; HttpOnly"},
		},
		Body: []byte(`<html><input name="csrf" value="tok-1"/><input name="csrf" value="tok-2"/></html>`),
	}

	if v, ok := ExtractValue(Extractor{Name: "c1", Kind: ExtractRegex, Source: `value="([^"]+)"`, Template: "$1$", MatchNo: 2}, resp); !ok || v != "tok-2" {
		t.Fatalf("regex match 2 = (%q, %v), want (tok-2, true)", v, ok)
	}
	if v, ok := ExtractValue(Extractor{Name: "b1", Kind: ExtractBoundary, Source: `value="`, RightBoundary: `"`, MatchNo: 1}, resp); !ok || v != "tok-1" {
		t.Fatalf("boundary match 1 = (%q, %v), want (tok-1, true)", v, ok)
	}
	if v, ok := ExtractValue(Extractor{Name: "ck", Kind: ExtractCookie, Source: "sid"}, resp); !ok || v != "abc999" {
		t.Fatalf("cookie = (%q, %v), want (abc999, true)", v, ok)
	}
	if v, ok := ExtractValue(Extractor{Name: "st", Kind: ExtractStatus}, resp); !ok || v != "201" {
		t.Fatalf("status = (%q, %v), want (201, true)", v, ok)
	}
	if _, ok := ExtractValue(Extractor{Name: "miss", Kind: ExtractBoundary, Source: "nope", RightBoundary: "!"}, resp); ok {
		t.Fatalf("expected miss extractor to return ok=false")
	}
}

func TestTimersSyncBarrierAndThroughputPacer(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	if d := ComputeStepDelay(Step{Timer: TimerConfig{Kind: TimerConstant, DelayMs: 50}}, rng); d != 50*time.Millisecond {
		t.Fatalf("constant delay = %v, want 50ms", d)
	}
	for i := 0; i < 20; i++ {
		d := ComputeStepDelay(Step{Timer: TimerConfig{Kind: TimerUniform, DelayMs: 20, RangeMs: 30}}, rng)
		if d < 20*time.Millisecond || d > 50*time.Millisecond {
			t.Fatalf("uniform delay out of bounds: %v", d)
		}
		dg := ComputeStepDelay(Step{Timer: TimerConfig{Kind: TimerGaussian, DelayMs: 100, RangeMs: 10}}, rng)
		if dg < 0 {
			t.Fatalf("gaussian delay negative: %v", dg)
		}
		dp := ComputeStepDelay(Step{Timer: TimerConfig{Kind: TimerPoisson, DelayMs: 10, RangeMs: 15}}, rng)
		if dp < 10*time.Millisecond {
			t.Fatalf("poisson delay < offset: %v", dp)
		}
	}

	// SyncBarrier releases 3 concurrent callers together
	barrier := NewSyncBarrier(3, 2000)
	var released atomic.Int32
	done := make(chan struct{}, 3)
	for i := 0; i < 3; i++ {
		go func() {
			if barrier.Arrive(context.Background()) {
				released.Add(1)
			}
			done <- struct{}{}
		}()
	}
	for i := 0; i < 3; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("SyncBarrier timed out")
		}
	}
	if released.Load() != 3 {
		t.Fatalf("released = %d, want 3", released.Load())
	}

	// ThroughputPacer spaces out 3 slots at 20 TPS (~100ms total for 3 slots)
	pacer := NewThroughputPacer(20)
	start := time.Now()
	for i := 0; i < 3; i++ {
		if !pacer.Wait(context.Background()) {
			t.Fatal("pacer cancelled unexpectedly")
		}
	}
	if time.Since(start) < 80*time.Millisecond {
		t.Fatalf("pacer did not throttle: elapsed %v", time.Since(start))
	}
}

func TestCSVDataSetAllAndThreadShareModes(t *testing.T) {
	csvText := "user,role\nalice,admin\nbob,member\n"

	// Shared mode with StopThreadOnEOF
	feedAll, err := NewCSVFeed(CSVDataSet{
		Enabled:         true,
		Inline:          csvText,
		RecycleOnEOF:    false,
		StopThreadOnEOF: true,
		ShareMode:       CSVShareAll,
	})
	if err != nil {
		t.Fatal(err)
	}
	r1, ok1 := feedAll.Next(1)
	r2, ok2 := feedAll.Next(2)
	_, ok3 := feedAll.Next(1)
	if !ok1 || !ok2 || ok3 {
		t.Fatalf("shared EOF behavior: ok1=%v ok2=%v ok3=%v", ok1, ok2, ok3)
	}
	if r1[0].Value != "alice" || r2[0].Value != "bob" {
		t.Fatalf("unexpected rows: %+v / %+v", r1, r2)
	}

	// Per-thread mode with file & recycle
	p := filepath.Join(t.TempDir(), "users.csv")
	if err := os.WriteFile(p, []byte("u;p\ncharlie;pw1\ndana;pw2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	feedThread, err := NewCSVFeed(CSVDataSet{
		Enabled:         true,
		Path:            p,
		Variables:       "username,password",
		Delimiter:       ";",
		IgnoreFirstLine: true,
		RecycleOnEOF:    true,
		ShareMode:       CSVShareThread,
	})
	if err != nil {
		t.Fatal(err)
	}
	t1a, _ := feedThread.Next(1)
	t2a, _ := feedThread.Next(2)
	t1b, _ := feedThread.Next(1)
	t1c, _ := feedThread.Next(1)
	if t1a[0].Value != "charlie" || t2a[0].Value != "charlie" || t1b[0].Value != "dana" || t1c[0].Value != "charlie" {
		t.Fatalf("thread/recycle mismatch: %v %v %v %v", t1a, t2a, t1b, t1c)
	}
}

func TestFlowControllersCookiesCSVAndOnSampleError(t *testing.T) {
	var loginHits, dataHits, cookieHits, condHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			if r.Header.Get("X-Global") != "yes" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			loginHits.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "s-ok", Path: "/"})
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"flag":"go","token":"t1"}`))
		case "/data":
			dataHits.Add(1)
			if c, err := r.Cookie("session"); err == nil && c.Value == "s-ok" {
				cookieHits.Add(1)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"user":"` + r.URL.Query().Get("u") + `"}`))
		case "/cond":
			condHits.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`ok`))
		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	plan := Plan{
		ID:   "flow-1",
		Name: "JMeter Flow",
		ThreadGroup: ThreadGroup{
			Mode:        ModeFixed,
			Concurrency: 2,
			Iterations:  2,
		},
		HTTPDefaults: HTTPDefaults{
			BaseURL:   srv.URL,
			TimeoutMs: 5000,
		},
		DefaultHeaders: []model.KV{
			{Key: "X-Global", Value: "yes"},
		},
		CookieManager: CookieManagerConfig{
			Enabled:            true,
			ClearEachIteration: false,
		},
		CSVData: CSVDataSet{
			Enabled:      true,
			Inline:       "user\nalice\nbob\n",
			RecycleOnEOF: true,
			ShareMode:    CSVShareAll,
		},
		Thresholds: Thresholds{
			MaxErrorRate:     0.01,
			MaxAvgMs:         5000,
			MinApdex:         0.9,
			ApdexSatisfiedMs: 500,
			ApdexToleratedMs: 1500,
		},
		Steps: []Step{
			{
				ID:   "login",
				Name: "Login",
				Request: model.Request{
					Method: model.MethodPost,
					URL:    "/login",
				},
				Flow: FlowControl{OnceOnly: true},
				Extractors: []Extractor{
					{Name: "flag", Kind: ExtractJSON, Source: "$.flag"},
				},
				Assertions: []Assertion{
					{Name: "ok", Kind: AssertStatus, Operator: OpEquals, Expected: "200"},
				},
			},
			{
				ID:   "data",
				Name: "Fetch Data",
				Request: model.Request{
					Method: model.MethodGet,
					URL:    "/data?u={{user}}",
				},
				Flow: FlowControl{LoopCount: 2},
			},
			{
				ID:   "cond",
				Name: "Conditional",
				Request: model.Request{
					Method: model.MethodGet,
					URL:    "/cond",
				},
				Flow: FlowControl{Condition: `{{flag}} == go`},
			},
			{
				ID:   "skip",
				Name: "Disabled Step",
				Request: model.Request{
					Method: model.MethodGet,
					URL:    "/fail",
				},
				Flow: FlowControl{Disabled: true},
			},
		},
	}

	rep, err := Run(context.Background(), plan, RunOptions{Sender: request.New()})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// 2 VUs * OnceOnly = 2 logins
	if loginHits.Load() != 2 {
		t.Fatalf("loginHits = %d, want 2", loginHits.Load())
	}
	// 2 VUs * 2 iterations * LoopCount 2 = 8 data requests, all carrying session cookie!
	if dataHits.Load() != 8 || cookieHits.Load() != 8 {
		t.Fatalf("dataHits=%d cookieHits=%d, want 8/8", dataHits.Load(), cookieHits.Load())
	}
	// Conditional step runs on iter 0 (when Login extracted flag=go) => 2 hits
	if condHits.Load() != 2 {
		t.Fatalf("condHits = %d, want 2", condHits.Load())
	}
	if rep.Metrics.ErrorCount != 0 {
		t.Fatalf("ErrorCount = %d, want 0 (topErrors=%+v)", rep.Metrics.ErrorCount, rep.TopErrors)
	}
	if len(rep.StepStats) != 3 {
		t.Fatalf("StepStats len = %d, want 3", len(rep.StepStats))
	}
	if rep.Metrics.Apdex < 0.9 || !rep.ThresholdsPassed() {
		t.Fatalf("Apdex=%v Thresholds=%+v", rep.Metrics.Apdex, rep.Thresholds)
	}

	// Test OnErrorStopThread stops after first failure instead of running remaining iterations
	errPlan := Plan{
		ID:   "err-stop",
		Name: "Stop Thread",
		ThreadGroup: ThreadGroup{
			Mode:          ModeFixed,
			Concurrency:   1,
			Iterations:    5,
			OnSampleError: OnErrorStopThread,
		},
		Steps: []Step{{
			ID:      "f1",
			Name:    "Always Fail",
			Request: model.Request{Method: model.MethodGet, URL: srv.URL + "/fail"},
		}},
	}
	errRep, err := Run(context.Background(), errPlan, RunOptions{Sender: request.New()})
	if err != nil {
		t.Fatal(err)
	}
	if errRep.Metrics.TotalRequests != 1 || len(errRep.TopErrors) == 0 {
		t.Fatalf("OnErrorStopThread TotalRequests=%d TopErrors=%+v", errRep.Metrics.TotalRequests, errRep.TopErrors)
	}
}

func TestExportJTLAndHTMLDashboard(t *testing.T) {
	rep := Report{
		PlanID:           "p1",
		PlanName:         `Checkout <Stress> & "Peak"`,
		Mode:             ModeRampUp,
		StartedAt:        time.Now().UTC().Add(-2 * time.Second),
		FinishedAt:       time.Now().UTC(),
		ApdexSatisfiedMs: 500,
		ApdexToleratedMs: 1500,
		Metrics: Metrics{
			TotalRequests: 20,
			SuccessCount:  18,
			ErrorCount:    2,
			ErrorRate:     0.10,
			DurationMs:    2000,
			TPS:           10,
			RecvKBPerSec:  12.5,
			AvgMs:         120,
			P50Ms:         100,
			P90Ms:         250,
			P95Ms:         350,
			P99Ms:         600,
			MaxMs:         700,
			Apdex:         0.85,
		},
		StepStats: []StepMetrics{{
			StepName:      "POST /order",
			TotalRequests: 20,
			SuccessCount:  18,
			ErrorCount:    2,
			ErrorRate:     0.10,
			AvgMs:         120,
			TPS:           10,
			Apdex:         0.85,
		}},
		TopErrors: []ErrorSummary{{Reason: "HTTP 500", Count: 2, Percent: 10}},
		Thresholds: []ThresholdResult{
			{Metric: "error_rate", Expected: "<= 5.00%", Actual: "10.00%", Passed: false},
			{Metric: "p95_ms", Expected: "<= 500.0 ms", Actual: "350.0 ms", Passed: true},
		},
		Trend: []TrendPoint{
			{Second: 0, Requests: 8, ErrorCount: 0, AvgLatencyMs: 90},
			{Second: 1, Requests: 12, ErrorCount: 2, AvgLatencyMs: 140},
		},
		ResultTree: []SampleResult{
			{Timestamp: time.Now().UTC(), VUID: 1, ThreadName: "Thread Group 1-1", StepName: "POST /order", Method: "POST", URL: "http://example.test/order", StatusCode: 200, LatencyMs: 85.4, Bytes: 512, Success: true},
			{Timestamp: time.Now().UTC(), VUID: 2, ThreadName: "Thread Group 1-2", StepName: "POST /order", Method: "POST", URL: "http://example.test/order", StatusCode: 500, LatencyMs: 610.2, Bytes: 64, Success: false, Error: "HTTP 500"},
		},
	}

	var jtlBuf bytes.Buffer
	if err := ExportJTL(&jtlBuf, rep); err != nil {
		t.Fatalf("ExportJTL: %v", err)
	}
	jtl := jtlBuf.String()
	if !strings.HasPrefix(jtl, "timeStamp,elapsed,label,responseCode,responseMessage,threadName,dataType,success,failureMessage,bytes,sentBytes,grpThreads,allThreads,URL,Latency,IdleTime,Connect") {
		t.Fatalf("unexpected JTL header:\n%s", jtl)
	}
	if !strings.Contains(jtl, "Thread Group 1-1") || !strings.Contains(jtl, ",false,HTTP 500,") {
		t.Fatalf("missing JTL sample fields:\n%s", jtl)
	}

	var htmlBuf bytes.Buffer
	if err := ExportHTML(&htmlBuf, rep); err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	doc := htmlBuf.String()
	for _, want := range []string{
		"<!DOCTYPE html>",
		"Checkout &lt;Stress&gt; &amp; &#34;Peak&#34;",
		"Aggregate Report",
		"SLA Thresholds",
		"badge-fail",
		"badge-pass",
		"Top Errors",
		"<svg viewBox=",
		"POST /order",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("HTML report missing %q", want)
		}
	}
}

func TestImportAndExportJMXRoundTrip(t *testing.T) {
	orig := Plan{
		ID:   "jmx-rt",
		Name: "E-Commerce Stress",
		ThreadGroup: ThreadGroup{
			Mode:           ModeRampUp,
			Concurrency:    10,
			RampUpMs:       4000,
			DurationMs:     30000,
			StartupDelayMs: 2000,
			TargetTPS:      25,
			OnSampleError:  OnErrorStartNextLoop,
		},
		HTTPDefaults: HTTPDefaults{
			BaseURL:   "https://shop.example.test:8443",
			TimeoutMs: 15000,
		},
		DefaultHeaders: []model.KV{
			{Key: "Accept", Value: "application/json"},
		},
		CookieManager: CookieManagerConfig{
			Enabled:            true,
			ClearEachIteration: true,
		},
		CSVData: CSVDataSet{
			Enabled:         true,
			Path:            "users.csv",
			Variables:       "user,pass",
			Delimiter:       ",",
			RecycleOnEOF:    true,
			StopThreadOnEOF: false,
			ShareMode:       CSVShareThread,
		},
		Variables: []model.KV{
			{Key: "env", Value: "staging"},
		},
		Steps: []Step{
			{
				ID:   "s1",
				Name: "Login",
				Request: model.Request{
					Method: model.MethodPost,
					URL:    "https://shop.example.test:8443/api/login",
					Headers: []model.KV{
						{Key: "Content-Type", Value: "application/json"},
					},
					Body: model.Body{
						Mode: model.BodyJSON,
						Text: `{"user":"{{user}}","env":"{{env}}"}`,
					},
				},
				Flow: FlowControl{OnceOnly: true},
				Timer: TimerConfig{
					Kind:                TimerUniform,
					DelayMs:             100,
					RangeMs:             50,
					RendezvousUsers:     5,
					RendezvousTimeoutMs: 3000,
				},
				Assertions: []Assertion{
					{Name: "HTTP 200", Kind: AssertStatus, Operator: OpEquals, Expected: "200"},
					{Name: "Fast", Kind: AssertDuration, Operator: OpLTE, Expected: "500"},
					{Name: "NonEmpty", Kind: AssertSize, Operator: OpGTE, Expected: "10"},
					{Name: "HasToken", Kind: AssertJSONPath, Field: "$.token", Operator: OpExists},
				},
				Extractors: []Extractor{
					{Name: "token", Kind: ExtractJSON, Source: "$.token", DefaultValue: "none"},
					{Name: "csrf", Kind: ExtractRegex, Source: `csrf=([a-z0-9]+)`, Template: "$1$", MatchNo: 1},
					{Name: "rid", Kind: ExtractBoundary, Source: `"rid":"`, RightBoundary: `"`, MatchNo: 1},
				},
			},
			{
				ID:   "s2",
				Name: "Checkout",
				Request: model.Request{
					Method: model.MethodGet,
					URL:    "https://shop.example.test:8443/api/checkout",
					Params: []model.KV{{Key: "token", Value: "{{token}}"}},
				},
				Flow: FlowControl{
					LoopCount: 3,
					Condition: "{{token}} != none",
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := ExportJMX(&buf, orig); err != nil {
		t.Fatalf("ExportJMX: %v", err)
	}
	xmlText := buf.String()
	if !strings.Contains(xmlText, "${user}") || !strings.Contains(xmlText, "${token}") {
		t.Fatalf("expected Reva {{var}} converted to JMeter ${var}:\n%s", xmlText)
	}

	parsed, notices, err := ImportJMX(buf.Bytes())
	if err != nil {
		t.Fatalf("ImportJMX: %v (notices=%v)", err, notices)
	}
	if parsed.Name != orig.Name {
		t.Fatalf("Name = %q, want %q", parsed.Name, orig.Name)
	}
	if parsed.ThreadGroup.Concurrency != 10 || parsed.ThreadGroup.RampUpMs != 4000 || parsed.ThreadGroup.DurationMs != 30000 || parsed.ThreadGroup.StartupDelayMs != 2000 {
		t.Fatalf("ThreadGroup mismatch: %+v", parsed.ThreadGroup)
	}
	if parsed.ThreadGroup.OnSampleError != OnErrorStartNextLoop {
		t.Fatalf("OnSampleError = %q, want start-next-loop", parsed.ThreadGroup.OnSampleError)
	}
	if parsed.ThreadGroup.TargetTPS < 24.9 || parsed.ThreadGroup.TargetTPS > 25.1 {
		t.Fatalf("TargetTPS = %v, want 25", parsed.ThreadGroup.TargetTPS)
	}
	if !parsed.CookieManager.Enabled || !parsed.CookieManager.ClearEachIteration {
		t.Fatalf("CookieManager mismatch: %+v", parsed.CookieManager)
	}
	if !parsed.CSVData.Enabled || parsed.CSVData.Path != "users.csv" || parsed.CSVData.ShareMode != CSVShareThread {
		t.Fatalf("CSVData mismatch: %+v", parsed.CSVData)
	}
	if len(parsed.Steps) != 2 {
		t.Fatalf("Steps = %d, want 2", len(parsed.Steps))
	}
	s1 := parsed.Steps[0]
	if !s1.Flow.OnceOnly || s1.Timer.Kind != TimerUniform || s1.Timer.DelayMs != 100 || s1.Timer.RendezvousUsers != 5 {
		t.Fatalf("Step 1 flow/timer mismatch: flow=%+v timer=%+v", s1.Flow, s1.Timer)
	}
	if !strings.Contains(s1.Request.Body.Text, "{{user}}") {
		t.Fatalf("Step 1 body did not convert ${user} -> {{user}}: %q", s1.Request.Body.Text)
	}
	if len(s1.Assertions) != 4 || len(s1.Extractors) != 3 {
		t.Fatalf("Step 1 assertions=%d extractors=%d, want 4/3", len(s1.Assertions), len(s1.Extractors))
	}
	s2 := parsed.Steps[1]
	if s2.Flow.LoopCount != 3 || s2.Flow.Condition != "{{token}} != none" {
		t.Fatalf("Step 2 flow mismatch: %+v", s2.Flow)
	}
}
