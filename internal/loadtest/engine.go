package loadtest

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/request"
)

// MaxResultTree caps stored per-request samples so memory stays bounded.
const MaxResultTree = 200

// MaxLatencySamples caps stored raw latencies for percentile calculation.
const MaxLatencySamples = 50000

// MaxStepLatencySamples caps stored per-step raw latencies.
const MaxStepLatencySamples = 10000

// SampleResult is one recorded request execution in the bounded result tree.
type SampleResult struct {
	Timestamp       time.Time `json:"timestamp"`
	VUID            int       `json:"vuId"`
	ThreadName      string    `json:"threadName,omitempty"`
	StepName        string    `json:"stepName"`
	Method          string    `json:"method"`
	URL             string    `json:"url"`
	StatusCode      int       `json:"statusCode"`
	LatencyMs       float64   `json:"latencyMs"`
	Bytes           int       `json:"bytes"`
	SentBytes       int       `json:"sentBytes,omitempty"`
	Success         bool      `json:"success"`
	Error           string    `json:"error,omitempty"`
	AssertionErrors []string  `json:"assertionErrors,omitempty"`
}

// TrendPoint aggregates activity in a single 1-second time bucket.
type TrendPoint struct {
	Second       int     `json:"second"`
	ActiveVUs    int     `json:"activeVUs"`
	Requests     int64   `json:"requests"`
	TPS          float64 `json:"tps"`
	AvgLatencyMs float64 `json:"avgLatencyMs"`
	ErrorCount   int64   `json:"errorCount"`
}

// Metrics summarizes performance statistics across a load test run.
type Metrics struct {
	TotalRequests   int64   `json:"totalRequests"`
	SuccessCount    int64   `json:"successCount"`
	ErrorCount      int64   `json:"errorCount"`
	ErrorRate       float64 `json:"errorRate"`
	TotalBytes      int64   `json:"totalBytes"`
	DurationMs      int64   `json:"durationMs"`
	TPS             float64 `json:"tps"`
	RecvKBPerSec    float64 `json:"recvKBPerSec"`
	MinMs           float64 `json:"minMs"`
	AvgMs           float64 `json:"avgMs"`
	P50Ms           float64 `json:"p50Ms"`
	P90Ms           float64 `json:"p90Ms"`
	P95Ms           float64 `json:"p95Ms"`
	P99Ms           float64 `json:"p99Ms"`
	MaxMs           float64 `json:"maxMs"`
	Apdex           float64 `json:"apdex"`
	SatisfiedCount  int64   `json:"satisfiedCount,omitempty"`
	ToleratedCount  int64   `json:"toleratedCount,omitempty"`
	FrustratedCount int64   `json:"frustratedCount,omitempty"`
}

// StepMetrics holds JMeter Aggregate/Summary Report metrics for one step label.
type StepMetrics struct {
	StepName        string    `json:"stepName"`
	TotalRequests   int64     `json:"totalRequests"`
	SuccessCount    int64     `json:"successCount"`
	ErrorCount      int64     `json:"errorCount"`
	ErrorRate       float64   `json:"errorRate"`
	TotalBytes      int64     `json:"totalBytes"`
	TPS             float64   `json:"tps"`
	RecvKBPerSec    float64   `json:"recvKBPerSec"`
	MinMs           float64   `json:"minMs"`
	AvgMs           float64   `json:"avgMs"`
	P50Ms           float64   `json:"p50Ms"`
	P90Ms           float64   `json:"p90Ms"`
	P95Ms           float64   `json:"p95Ms"`
	P99Ms           float64   `json:"p99Ms"`
	MaxMs           float64   `json:"maxMs"`
	Apdex           float64   `json:"apdex"`
	SatisfiedCount  int64     `json:"satisfiedCount,omitempty"`
	ToleratedCount  int64     `json:"toleratedCount,omitempty"`
	FrustratedCount int64     `json:"frustratedCount,omitempty"`
	RawLatencies    []float64 `json:"rawLatencies,omitempty"`
}

// ErrorSummary groups failure reasons like JMeter's Top 5 Errors table.
type ErrorSummary struct {
	Reason  string  `json:"reason"`
	Count   int64   `json:"count"`
	Percent float64 `json:"percent"`
}

// ThresholdResult records the outcome of one SLA threshold rule.
type ThresholdResult struct {
	Metric   string  `json:"metric"`
	Expected string  `json:"expected"`
	Actual   string  `json:"actual"`
	Passed   bool    `json:"passed"`
	Limit    float64 `json:"limit,omitempty"`
	Value    float64 `json:"value,omitempty"`
}

// Report is the complete snapshot or final result of a load test execution.
type Report struct {
	PlanID           string            `json:"planId"`
	PlanName         string            `json:"planName"`
	Mode             LoadMode          `json:"mode"`
	StartedAt        time.Time         `json:"startedAt"`
	FinishedAt       time.Time         `json:"finishedAt,omitempty"`
	Metrics          Metrics           `json:"metrics"`
	StepStats        []StepMetrics     `json:"stepStats,omitempty"`
	TopErrors        []ErrorSummary    `json:"topErrors,omitempty"`
	Thresholds       []ThresholdResult `json:"thresholds,omitempty"`
	ApdexSatisfiedMs float64           `json:"apdexSatisfiedMs,omitempty"`
	ApdexToleratedMs float64           `json:"apdexToleratedMs,omitempty"`
	Trend            []TrendPoint      `json:"trend"`
	ResultTree       []SampleResult    `json:"resultTree"`
	WorkerID         string            `json:"workerId,omitempty"`
	// RawLatencies is populated optionally for distributed percentile merging.
	RawLatencies []float64 `json:"rawLatencies,omitempty"`
}

// ThresholdsPassed reports whether every evaluated SLA threshold passed.
func (r Report) ThresholdsPassed() bool {
	for _, tr := range r.Thresholds {
		if !tr.Passed {
			return false
		}
	}
	return true
}

// EvaluateThresholds checks plan SLA thresholds against m.
func EvaluateThresholds(th Thresholds, m Metrics) []ThresholdResult {
	var out []ThresholdResult
	if th.MaxErrorRate > 0 {
		out = append(out, ThresholdResult{
			Metric:   "error_rate",
			Expected: fmt.Sprintf("<= %.2f%%", th.MaxErrorRate*100),
			Actual:   fmt.Sprintf("%.2f%%", m.ErrorRate*100),
			Passed:   m.ErrorRate <= th.MaxErrorRate,
			Limit:    th.MaxErrorRate,
			Value:    m.ErrorRate,
		})
	}
	if th.MaxAvgMs > 0 {
		out = append(out, ThresholdResult{
			Metric:   "avg_ms",
			Expected: fmt.Sprintf("<= %.1f ms", th.MaxAvgMs),
			Actual:   fmt.Sprintf("%.1f ms", m.AvgMs),
			Passed:   m.AvgMs <= th.MaxAvgMs,
			Limit:    th.MaxAvgMs,
			Value:    m.AvgMs,
		})
	}
	if th.MaxP95Ms > 0 {
		out = append(out, ThresholdResult{
			Metric:   "p95_ms",
			Expected: fmt.Sprintf("<= %.1f ms", th.MaxP95Ms),
			Actual:   fmt.Sprintf("%.1f ms", m.P95Ms),
			Passed:   m.P95Ms <= th.MaxP95Ms,
			Limit:    th.MaxP95Ms,
			Value:    m.P95Ms,
		})
	}
	if th.MaxP99Ms > 0 {
		out = append(out, ThresholdResult{
			Metric:   "p99_ms",
			Expected: fmt.Sprintf("<= %.1f ms", th.MaxP99Ms),
			Actual:   fmt.Sprintf("%.1f ms", m.P99Ms),
			Passed:   m.P99Ms <= th.MaxP99Ms,
			Limit:    th.MaxP99Ms,
			Value:    m.P99Ms,
		})
	}
	if th.MinTPS > 0 {
		out = append(out, ThresholdResult{
			Metric:   "tps",
			Expected: fmt.Sprintf(">= %.1f/s", th.MinTPS),
			Actual:   fmt.Sprintf("%.1f/s", m.TPS),
			Passed:   m.TPS >= th.MinTPS,
			Limit:    th.MinTPS,
			Value:    m.TPS,
		})
	}
	if th.MinApdex > 0 {
		out = append(out, ThresholdResult{
			Metric:   "apdex",
			Expected: fmt.Sprintf(">= %.3f", th.MinApdex),
			Actual:   fmt.Sprintf("%.3f", m.Apdex),
			Passed:   m.Apdex >= th.MinApdex,
			Limit:    th.MinApdex,
			Value:    m.Apdex,
		})
	}
	return out
}

// Collector gathers thread-safe real-time metrics during a run.
type Collector struct {
	mu           sync.Mutex
	planID       string
	planName     string
	mode         LoadMode
	thresholds   Thresholds
	apdexSatMs   float64
	apdexTolMs   float64
	startedAt    time.Time
	finishedAt   time.Time
	totalReqs    int64
	successCount int64
	errorCount   int64
	totalBytes   int64
	sumLatency   float64
	minLatency   float64
	maxLatency   float64
	satisfied    int64
	tolerated    int64
	frustrated   int64
	latencies    []float64
	buckets      map[int]*trendBucket
	stepOrder    []string
	stepAccum    map[string]*stepBucket
	errorReasons map[string]int64
	results      []SampleResult
}

type trendBucket struct {
	requests   int64
	errors     int64
	sumLatency float64
	activeVUs  int
}

type stepBucket struct {
	total      int64
	success    int64
	errors     int64
	bytes      int64
	sumLatency float64
	minLatency float64
	maxLatency float64
	satisfied  int64
	tolerated  int64
	frustrated int64
	latencies  []float64
}

// NewCollector initializes a metrics collector for plan.
func NewCollector(plan Plan) *Collector {
	sat, tol := plan.Thresholds.ApdexBounds()
	return &Collector{
		planID:       plan.ID,
		planName:     plan.Name,
		mode:         plan.ThreadGroup.Mode,
		thresholds:   plan.Thresholds,
		apdexSatMs:   sat,
		apdexTolMs:   tol,
		startedAt:    time.Now().UTC(),
		buckets:      make(map[int]*trendBucket),
		stepAccum:    make(map[string]*stepBucket),
		errorReasons: make(map[string]int64),
	}
}

// Record stores one completed sample.
func (c *Collector) Record(sample SampleResult, activeVUs int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.totalReqs++
	c.totalBytes += int64(sample.Bytes)
	c.sumLatency += sample.LatencyMs
	if c.totalReqs == 1 || sample.LatencyMs < c.minLatency {
		c.minLatency = sample.LatencyMs
	}
	if sample.LatencyMs > c.maxLatency {
		c.maxLatency = sample.LatencyMs
	}

	isErr := !sample.Success
	// Preserve backward compatibility for direct callers that construct SampleResult without Success.
	if !sample.Success && sample.Error == "" && len(sample.AssertionErrors) == 0 && sample.StatusCode > 0 && sample.StatusCode < 400 {
		isErr = false
		sample.Success = true
	}
	if sample.Error != "" || len(sample.AssertionErrors) > 0 {
		isErr = true
		sample.Success = false
	}

	if isErr {
		c.errorCount++
		c.frustrated++
		reason := classifySampleError(sample)
		c.errorReasons[reason]++
	} else {
		c.successCount++
		if sample.LatencyMs <= c.apdexSatMs {
			c.satisfied++
		} else if sample.LatencyMs <= c.apdexTolMs {
			c.tolerated++
		} else {
			c.frustrated++
		}
	}

	if len(c.latencies) < MaxLatencySamples {
		c.latencies = append(c.latencies, sample.LatencyMs)
	}

	// Per-step accumulation (JMeter Aggregate Report)
	stepKey := sample.StepName
	if stepKey == "" {
		stepKey = sample.Method + " " + sample.URL
	}
	sb := c.stepAccum[stepKey]
	if sb == nil {
		sb = &stepBucket{}
		c.stepAccum[stepKey] = sb
		c.stepOrder = append(c.stepOrder, stepKey)
	}
	sb.total++
	sb.bytes += int64(sample.Bytes)
	sb.sumLatency += sample.LatencyMs
	if sb.total == 1 || sample.LatencyMs < sb.minLatency {
		sb.minLatency = sample.LatencyMs
	}
	if sample.LatencyMs > sb.maxLatency {
		sb.maxLatency = sample.LatencyMs
	}
	if isErr {
		sb.errors++
		sb.frustrated++
	} else {
		sb.success++
		if sample.LatencyMs <= c.apdexSatMs {
			sb.satisfied++
		} else if sample.LatencyMs <= c.apdexTolMs {
			sb.tolerated++
		} else {
			sb.frustrated++
		}
	}
	if len(sb.latencies) < MaxStepLatencySamples {
		sb.latencies = append(sb.latencies, sample.LatencyMs)
	}

	sec := int(sample.Timestamp.Sub(c.startedAt).Seconds())
	if sec < 0 {
		sec = 0
	}
	b := c.buckets[sec]
	if b == nil {
		b = &trendBucket{}
		c.buckets[sec] = b
	}
	b.requests++
	if isErr {
		b.errors++
	}
	b.sumLatency += sample.LatencyMs
	if activeVUs > b.activeVUs {
		b.activeVUs = activeVUs
	}

	if len(c.results) >= MaxResultTree {
		copy(c.results, c.results[1:])
		c.results[len(c.results)-1] = sample
	} else {
		c.results = append(c.results, sample)
	}
}

func classifySampleError(sample SampleResult) string {
	if len(sample.AssertionErrors) > 0 {
		return sample.AssertionErrors[0]
	}
	if sample.Error != "" {
		return sample.Error
	}
	if sample.StatusCode >= 400 {
		return fmt.Sprintf("HTTP %d", sample.StatusCode)
	}
	return "unknown error"
}

func computeApdex(sat, tol, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return (float64(sat) + float64(tol)/2.0) / float64(total)
}

// Finish stamps the end time of the run.
func (c *Collector) Finish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.finishedAt = time.Now().UTC()
}

// Snapshot builds a point-in-time Report.
func (c *Collector) Snapshot(includeRaw bool) Report {
	c.mu.Lock()
	defer c.mu.Unlock()

	end := c.finishedAt
	if end.IsZero() {
		end = time.Now().UTC()
	}
	dur := end.Sub(c.startedAt)
	if dur < time.Millisecond {
		dur = time.Millisecond
	}
	durSec := dur.Seconds()

	m := Metrics{
		TotalRequests:   c.totalReqs,
		SuccessCount:    c.successCount,
		ErrorCount:      c.errorCount,
		TotalBytes:      c.totalBytes,
		DurationMs:      dur.Milliseconds(),
		MinMs:           c.minLatency,
		MaxMs:           c.maxLatency,
		SatisfiedCount:  c.satisfied,
		ToleratedCount:  c.tolerated,
		FrustratedCount: c.frustrated,
	}
	if c.totalReqs > 0 {
		m.ErrorRate = float64(c.errorCount) / float64(c.totalReqs)
		m.AvgMs = c.sumLatency / float64(c.totalReqs)
		m.TPS = float64(c.totalReqs) / durSec
		m.RecvKBPerSec = (float64(c.totalBytes) / 1024.0) / durSec
		m.Apdex = computeApdex(c.satisfied, c.tolerated, c.totalReqs)
	}
	if len(c.latencies) > 0 {
		sorted := slices.Clone(c.latencies)
		slices.Sort(sorted)
		m.P50Ms = percentile(sorted, 50)
		m.P90Ms = percentile(sorted, 90)
		m.P95Ms = percentile(sorted, 95)
		m.P99Ms = percentile(sorted, 99)
	}

	// Build per-step aggregate report
	stepStats := make([]StepMetrics, 0, len(c.stepOrder))
	for _, name := range c.stepOrder {
		sb := c.stepAccum[name]
		sm := StepMetrics{
			StepName:        name,
			TotalRequests:   sb.total,
			SuccessCount:    sb.success,
			ErrorCount:      sb.errors,
			TotalBytes:      sb.bytes,
			MinMs:           sb.minLatency,
			MaxMs:           sb.maxLatency,
			SatisfiedCount:  sb.satisfied,
			ToleratedCount:  sb.tolerated,
			FrustratedCount: sb.frustrated,
		}
		if sb.total > 0 {
			sm.ErrorRate = float64(sb.errors) / float64(sb.total)
			sm.AvgMs = sb.sumLatency / float64(sb.total)
			sm.TPS = float64(sb.total) / durSec
			sm.RecvKBPerSec = (float64(sb.bytes) / 1024.0) / durSec
			sm.Apdex = computeApdex(sb.satisfied, sb.tolerated, sb.total)
		}
		if len(sb.latencies) > 0 {
			sorted := slices.Clone(sb.latencies)
			slices.Sort(sorted)
			sm.P50Ms = percentile(sorted, 50)
			sm.P90Ms = percentile(sorted, 90)
			sm.P95Ms = percentile(sorted, 95)
			sm.P99Ms = percentile(sorted, 99)
			if includeRaw {
				sm.RawLatencies = slices.Clone(sb.latencies)
			}
		}
		stepStats = append(stepStats, sm)
	}

	// Top errors sorted descending
	topErrors := buildTopErrors(c.errorReasons, c.totalReqs, 10)

	var keys []int
	for k := range c.buckets {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	trend := make([]TrendPoint, 0, len(keys))
	for _, k := range keys {
		b := c.buckets[k]
		avg := 0.0
		if b.requests > 0 {
			avg = b.sumLatency / float64(b.requests)
		}
		trend = append(trend, TrendPoint{
			Second:       k,
			ActiveVUs:    b.activeVUs,
			Requests:     b.requests,
			TPS:          float64(b.requests),
			AvgLatencyMs: avg,
			ErrorCount:   b.errors,
		})
	}

	rep := Report{
		PlanID:           c.planID,
		PlanName:         c.planName,
		Mode:             c.mode,
		StartedAt:        c.startedAt,
		FinishedAt:       c.finishedAt,
		Metrics:          m,
		StepStats:        stepStats,
		TopErrors:        topErrors,
		Thresholds:       EvaluateThresholds(c.thresholds, m),
		ApdexSatisfiedMs: c.apdexSatMs,
		ApdexToleratedMs: c.apdexTolMs,
		Trend:            trend,
		ResultTree:       slices.Clone(c.results),
	}
	if includeRaw {
		rep.RawLatencies = slices.Clone(c.latencies)
	}
	return rep
}

func buildTopErrors(reasons map[string]int64, totalReqs int64, limit int) []ErrorSummary {
	if len(reasons) == 0 {
		return nil
	}
	out := make([]ErrorSummary, 0, len(reasons))
	for reason, count := range reasons {
		pct := 0.0
		if totalReqs > 0 {
			pct = float64(count) / float64(totalReqs) * 100.0
		}
		out = append(out, ErrorSummary{
			Reason:  reason,
			Count:   count,
			Percent: pct,
		})
	}
	slices.SortFunc(out, func(a, b ErrorSummary) int {
		if a.Count != b.Count {
			if a.Count > b.Count {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Reason, b.Reason)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if p <= 0 {
		return sorted[0]
	}
	if p >= 100 {
		return sorted[len(sorted)-1]
	}
	idx := int(math.Ceil(p/100.0*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// RunOptions configures a local load test execution.
type RunOptions struct {
	Sender        service.RequestService
	OnProgress    func(Report)
	IncludeRaw    bool
	ProgressEvery time.Duration
}

// Run executes plan to completion or context cancellation and returns the final Report.
func Run(ctx context.Context, plan Plan, opts RunOptions) (Report, error) {
	if err := plan.Validate(); err != nil {
		return Report{}, err
	}
	csvFeed, err := NewCSVFeed(plan.CSVData)
	if err != nil {
		return Report{}, err
	}
	sender := opts.Sender
	if sender == nil {
		sender = request.New()
	}

	if plan.ThreadGroup.StartupDelayMs > 0 {
		if !sleepContext(ctx, time.Duration(plan.ThreadGroup.StartupDelayMs)*time.Millisecond) {
			return Report{}, ctx.Err()
		}
	}

	runCtx, stopTest := context.WithCancel(ctx)
	defer stopTest()
	if plan.ThreadGroup.DurationMs > 0 {
		var timeoutCancel context.CancelFunc
		runCtx, timeoutCancel = context.WithTimeout(runCtx, time.Duration(plan.ThreadGroup.DurationMs)*time.Millisecond)
		defer timeoutCancel()
	}

	collector := NewCollector(plan)
	maxVUs := plan.ThreadGroup.MaxConcurrency()
	var activeCount atomic.Int32
	startTime := time.Now()
	pacer := NewThroughputPacer(plan.ThreadGroup.TargetTPS)

	// Pre-create per-step synchronizing barriers (JMeter SyncTimer).
	barriers := make([]*SyncBarrier, len(plan.Steps))
	for i, step := range plan.Steps {
		if step.Timer.RendezvousUsers > 1 {
			groupSize := min(step.Timer.RendezvousUsers, maxVUs)
			barriers[i] = NewSyncBarrier(groupSize, step.Timer.RendezvousTimeoutMs)
		}
	}

	// Optional periodic progress callback.
	var progressDone chan struct{}
	var progressStop chan struct{}
	if opts.OnProgress != nil {
		interval := opts.ProgressEvery
		if interval <= 0 {
			interval = 250 * time.Millisecond
		}
		progressDone = make(chan struct{})
		progressStop = make(chan struct{})
		go func() {
			defer close(progressDone)
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-runCtx.Done():
					return
				case <-progressStop:
					return
				case <-ticker.C:
					opts.OnProgress(collector.Snapshot(false))
				}
			}
		}()
	}

	var wg sync.WaitGroup
	for vu := 1; vu <= maxVUs; vu++ {
		wg.Add(1)
		go func(vuID int) {
			defer wg.Done()
			runVU(runCtx, stopTest, vuID, startTime, plan, sender, collector, &activeCount, csvFeed, pacer, barriers)
		}(vu)
	}
	wg.Wait()
	if progressDone != nil {
		close(progressStop)
		stopTest()
		<-progressDone
	}
	collector.Finish()
	return collector.Snapshot(opts.IncludeRaw), nil
}

func runVU(
	ctx context.Context,
	stopTest context.CancelFunc,
	vuID int,
	startTime time.Time,
	plan Plan,
	sender service.RequestService,
	collector *Collector,
	activeCount *atomic.Int32,
	csvFeed *CSVFeed,
	pacer *ThroughputPacer,
	barriers []*SyncBarrier,
) {
	iterations := plan.ThreadGroup.Iterations
	useDuration := plan.ThreadGroup.DurationMs > 0
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(vuID)*1000003+7))
	threadName := fmt.Sprintf("Thread Group 1-%d", vuID)

	var cookieSession *request.CookieSession
	if plan.CookieManager.Enabled {
		cookieSession = request.NewCookieSession()
	}

	for iter := 0; ; iter++ {
		if ctx.Err() != nil {
			return
		}
		if !useDuration && iter >= iterations {
			return
		}
		// Gate VU activity according to the thread group schedule.
		for {
			if ctx.Err() != nil {
				return
			}
			elapsed := time.Since(startTime)
			target := ComputeTargetVUs(plan.ThreadGroup, elapsed)
			if vuID <= target {
				break
			}
			if !useDuration && plan.ThreadGroup.Mode == ModeSpike {
				spikeDur := int64(plan.ThreadGroup.SpikeDurationMs)
				if spikeDur <= 0 {
					spikeDur = 1000
				}
				if elapsed.Milliseconds() >= int64(plan.ThreadGroup.SpikeAtMs)+spikeDur {
					return
				}
			}
			if !sleepContext(ctx, 25*time.Millisecond) {
				return
			}
		}

		if plan.CookieManager.Enabled && plan.CookieManager.ClearEachIteration && iter > 0 {
			cookieSession = request.NewCookieSession()
		}

		vuVars := slices.Clone(plan.Variables)
		vuVars = upsertVar(vuVars, "__threadNum", strconv.Itoa(vuID))
		vuVars = upsertVar(vuVars, "__iterationNum", strconv.Itoa(iter+1))

		if csvFeed != nil {
			rowVars, ok := csvFeed.Next(vuID)
			if !ok {
				return
			}
			for _, kv := range rowVars {
				vuVars = upsertVar(vuVars, kv.Key, kv.Value)
			}
		}

		cur := int(activeCount.Add(1))
		reqCtx := ctx
		if cookieSession != nil {
			reqCtx = request.WithCookieSession(ctx, cookieSession)
		}

		stopThread := false
		nextLoop := false

		for stepIdx, step := range plan.Steps {
			if ctx.Err() != nil || stopThread || nextLoop {
				break
			}
			if step.Flow.Disabled {
				continue
			}
			if step.Flow.OnceOnly && iter > 0 {
				continue
			}
			if step.Flow.Weight > 0 && step.Flow.Weight < 100 {
				if rng.Float64()*100.0 >= step.Flow.Weight {
					continue
				}
			}
			if step.Flow.Condition != "" && !EvaluateCondition(step.Flow.Condition, vuVars) {
				continue
			}

			loops := step.Flow.LoopCount
			if loops <= 0 {
				loops = 1
			}
			for l := 0; l < loops; l++ {
				if ctx.Err() != nil || stopThread || nextLoop {
					break
				}
				// Synchronizing Timer (JMeter SyncTimer)
				if barriers[stepIdx] != nil {
					if !barriers[stepIdx].Arrive(ctx) {
						activeCount.Add(-1)
						return
					}
				}
				// Constant Throughput Timer (JMeter ConstantThroughputTimer)
				if pacer != nil {
					if !pacer.Wait(ctx) {
						activeCount.Add(-1)
						return
					}
				}

				req := applyPlanDefaults(step.Request, plan.HTTPDefaults, plan.DefaultHeaders)
				stepStart := time.Now()
				resp, err := sender.Send(reqCtx, req, vuVars)
				elapsedMs := float64(time.Since(stepStart).Microseconds()) / 1000.0

				sample := SampleResult{
					Timestamp:  time.Now().UTC(),
					VUID:       vuID,
					ThreadName: threadName,
					StepName:   step.Name,
					Method:     string(req.Method),
					URL:        req.URL,
					LatencyMs:  elapsedMs,
					SentBytes:  len(req.Body.Text),
				}
				if err != nil {
					if ctx.Err() != nil {
						activeCount.Add(-1)
						return
					}
					sample.Success = false
					sample.Error = err.Error()
				} else {
					sample.StatusCode = resp.StatusCode
					sample.Bytes = len(resp.Body)
					if resp.Duration > 0 {
						sample.LatencyMs = float64(resp.Duration.Microseconds()) / 1000.0
					}
					assertErrs, assumeSuccess := EvaluateAssertions(step.Assertions, resp, sample.LatencyMs, vuVars)
					if len(assertErrs) > 0 {
						sample.AssertionErrors = assertErrs
						sample.Error = strings.Join(assertErrs, "; ")
						sample.Success = false
					} else if assumeSuccess {
						sample.Success = true
					} else {
						sample.Success = resp.StatusCode > 0 && resp.StatusCode < 400
					}
					for _, ext := range step.Extractors {
						if val, ok := ExtractValue(ext, resp); ok {
							vuVars = upsertVar(vuVars, ext.Name, val)
						} else if ext.DefaultValue != "" && ext.Name != "" {
							vuVars = upsertVar(vuVars, ext.Name, ext.DefaultValue)
						}
					}
				}
				collector.Record(sample, cur)

				if !sample.Success {
					switch plan.ThreadGroup.OnSampleError {
					case OnErrorStartNextLoop:
						nextLoop = true
					case OnErrorStopThread:
						stopThread = true
					case OnErrorStopTest:
						stopTest()
						stopThread = true
					}
				}
				if stopThread || nextLoop {
					break
				}

				if delay := ComputeStepDelay(step, rng); delay > 0 {
					if !sleepContext(ctx, delay) {
						activeCount.Add(-1)
						return
					}
				}
			}
		}
		activeCount.Add(-1)
		if stopThread {
			return
		}
	}
}

func applyPlanDefaults(req model.Request, defaults HTTPDefaults, defaultHeaders []model.KV) model.Request {
	out := req.Clone()
	if defaults.BaseURL != "" {
		rawURL := strings.TrimSpace(out.URL)
		if rawURL == "" {
			out.URL = defaults.BaseURL
		} else if !strings.Contains(rawURL, "://") && !strings.HasPrefix(rawURL, "{{") {
			base := strings.TrimRight(defaults.BaseURL, "/")
			if strings.HasPrefix(rawURL, "/") {
				out.URL = base + rawURL
			} else {
				out.URL = base + "/" + rawURL
			}
		}
	}
	if defaults.TimeoutMs > 0 && out.Options.TimeoutMs == 0 {
		out.Options.TimeoutMs = defaults.TimeoutMs
	}
	if len(defaultHeaders) > 0 {
		existing := make(map[string]bool, len(out.Headers))
		for _, h := range out.Headers {
			if !h.Disabled && h.Key != "" {
				existing[strings.ToLower(h.Key)] = true
			}
		}
		for _, dh := range defaultHeaders {
			if dh.Disabled || dh.Key == "" {
				continue
			}
			if !existing[strings.ToLower(dh.Key)] {
				out.Headers = append(out.Headers, dh)
			}
		}
	}
	return out
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func upsertVar(kvs []model.KV, key, value string) []model.KV {
	if key == "" {
		return kvs
	}
	for i := range kvs {
		if kvs[i].Key == key {
			kvs[i].Value = value
			kvs[i].Disabled = false
			return kvs
		}
	}
	return append(kvs, model.KV{Key: key, Value: value})
}

// ExtractValue extracts a variable from resp using ext.
func ExtractValue(ext Extractor, resp model.Response) (string, bool) {
	if ext.Name == "" {
		return "", false
	}
	if ext.Kind == ExtractStatus {
		return strconv.Itoa(resp.StatusCode), true
	}
	if ext.Source == "" {
		return "", false
	}
	switch ext.Kind {
	case ExtractHeader:
		for _, h := range resp.Headers {
			if strings.EqualFold(h.Key, ext.Source) {
				return h.Value, true
			}
		}
		return "", false
	case ExtractJSON:
		return extractJSONPath(resp.Body, ext.Source)
	case ExtractRegex:
		return extractRegex(string(resp.Body), ext)
	case ExtractBoundary:
		return extractBoundary(string(resp.Body), ext)
	case ExtractCookie:
		return extractCookie(resp, ext.Source)
	default:
		return "", false
	}
}

func extractRegex(body string, ext Extractor) (string, bool) {
	re, err := regexp.Compile(ext.Source)
	if err != nil {
		return "", false
	}
	matches := re.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return "", false
	}
	idx := 0
	if ext.MatchNo < 0 {
		idx = rand.IntN(len(matches))
	} else if ext.MatchNo > 0 {
		idx = ext.MatchNo - 1
		if idx >= len(matches) {
			return "", false
		}
	}
	sub := matches[idx]
	tmpl := strings.TrimSpace(ext.Template)
	if tmpl == "" {
		if len(sub) > 1 {
			return sub[1], true
		}
		return sub[0], true
	}
	// Support JMeter-style "$1$", "$2$" template substitution.
	result := tmpl
	for g := len(sub) - 1; g >= 0; g-- {
		token := fmt.Sprintf("$%d$", g)
		result = strings.ReplaceAll(result, token, sub[g])
	}
	return result, true
}

func extractBoundary(body string, ext Extractor) (string, bool) {
	left := ext.Source
	right := ext.RightBoundary
	if left == "" {
		return "", false
	}
	var found []string
	offset := 0
	for {
		li := strings.Index(body[offset:], left)
		if li < 0 {
			break
		}
		start := offset + li + len(left)
		if right == "" {
			found = append(found, body[start:])
			break
		}
		ri := strings.Index(body[start:], right)
		if ri < 0 {
			break
		}
		found = append(found, body[start:start+ri])
		offset = start + ri + len(right)
	}
	if len(found) == 0 {
		return "", false
	}
	idx := 0
	if ext.MatchNo < 0 {
		idx = rand.IntN(len(found))
	} else if ext.MatchNo > 0 {
		idx = ext.MatchNo - 1
		if idx >= len(found) {
			return "", false
		}
	}
	return found[idx], true
}

func extractCookie(resp model.Response, name string) (string, bool) {
	for _, c := range resp.Cookies {
		if strings.EqualFold(c.Name, name) {
			return c.Value, true
		}
	}
	for _, h := range resp.Headers {
		if !strings.EqualFold(h.Key, "Set-Cookie") {
			continue
		}
		first, _, _ := strings.Cut(h.Value, ";")
		k, v, ok := strings.Cut(first, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

// extractJSONPath evaluates simple dot and array-index paths like "$.data.items[0].id"
// or "token" against JSON bytes.
func extractJSONPath(body []byte, path string) (string, bool) {
	var cur any
	if err := json.Unmarshal(body, &cur); err != nil {
		return "", false
	}
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "$.")
	path = strings.TrimPrefix(path, "$")
	if path == "" {
		return formatScalar(cur)
	}
	segments := strings.Split(path, ".")
	for _, seg := range segments {
		if seg == "" {
			continue
		}
		// Handle optional array index suffix like items[0].
		key := seg
		index := -1
		if lb := strings.IndexByte(seg, '['); lb >= 0 && strings.HasSuffix(seg, "]") {
			key = seg[:lb]
			idx, err := strconv.Atoi(seg[lb+1 : len(seg)-1])
			if err != nil || idx < 0 {
				return "", false
			}
			index = idx
		}
		if key != "" {
			obj, ok := cur.(map[string]any)
			if !ok {
				return "", false
			}
			cur, ok = obj[key]
			if !ok {
				return "", false
			}
		}
		if index >= 0 {
			arr, ok := cur.([]any)
			if !ok || index >= len(arr) {
				return "", false
			}
			cur = arr[index]
		}
	}
	return formatScalar(cur)
}

func formatScalar(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", false
	case string:
		return x, true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(x), true
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return "", false
		}
		return string(b), true
	}
}

// ExportJSON writes rep as indented JSON.
func ExportJSON(w io.Writer, rep Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

// ExportCSV writes summary metrics and result tree rows as CSV.
func ExportCSV(w io.Writer, rep Report) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"timestamp", "vu_id", "step", "method", "url", "status_code", "latency_ms", "bytes", "error"}); err != nil {
		return err
	}
	for _, s := range rep.ResultTree {
		if err := cw.Write([]string{
			s.Timestamp.Format(time.RFC3339Nano),
			strconv.Itoa(s.VUID),
			s.StepName,
			s.Method,
			s.URL,
			strconv.Itoa(s.StatusCode),
			fmt.Sprintf("%.2f", s.LatencyMs),
			strconv.Itoa(s.Bytes),
			s.Error,
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
