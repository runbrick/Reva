// Package loadtest implements Reva's JMeter-style performance and load testing
// engine, including load profile scheduling, assertions, chained extractors,
// timers, CSV data sets, flow controllers, per-VU cookie sessions, real-time
// metrics & Apdex aggregation, JMX import/export, JTL/HTML/JSON/CSV reports,
// SLA threshold gates, and distributed Master/Worker execution.
package loadtest

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

// ConfigFile is the persisted filename inside Reva's data directory.
const ConfigFile = "performance_config.json"

// LoadMode selects how virtual users (threads) scale over time.
type LoadMode string

const (
	ModeFixed  LoadMode = "fixed"
	ModeRampUp LoadMode = "ramp-up"
	ModeStairs LoadMode = "stairs"
	ModeSpike  LoadMode = "spike"
)

// LoadModes lists all supported thread-group modes in display order.
var LoadModes = []LoadMode{ModeFixed, ModeRampUp, ModeStairs, ModeSpike}

// SampleErrorAction mirrors JMeter's ThreadGroup.on_sample_error policy.
type SampleErrorAction string

const (
	OnErrorContinue      SampleErrorAction = "continue"
	OnErrorStartNextLoop SampleErrorAction = "start-next-loop"
	OnErrorStopThread    SampleErrorAction = "stop-thread"
	OnErrorStopTest      SampleErrorAction = "stop-test"
)

// SampleErrorActions lists all supported sample-error actions.
var SampleErrorActions = []SampleErrorAction{
	OnErrorContinue,
	OnErrorStartNextLoop,
	OnErrorStopThread,
	OnErrorStopTest,
}

// ExtractorKind selects where and how a variable value is extracted from a response.
type ExtractorKind string

const (
	ExtractJSON     ExtractorKind = "json"
	ExtractHeader   ExtractorKind = "header"
	ExtractRegex    ExtractorKind = "regex"
	ExtractBoundary ExtractorKind = "boundary"
	ExtractCookie   ExtractorKind = "cookie"
	ExtractStatus   ExtractorKind = "status"
)

// ExtractorKinds lists all supported extractor kinds in display order.
var ExtractorKinds = []ExtractorKind{
	ExtractJSON,
	ExtractHeader,
	ExtractRegex,
	ExtractBoundary,
	ExtractCookie,
	ExtractStatus,
}

// Extractor pulls a value from a step's HTTP response into a per-VU variable
// so subsequent steps in the same iteration can reference {{name}}.
type Extractor struct {
	Name          string        `json:"name"`
	Kind          ExtractorKind `json:"kind"`
	Source        string        `json:"source"`                  // JSONPath, header/cookie name, regex pattern, or left boundary
	RightBoundary string        `json:"rightBoundary,omitempty"` // ExtractBoundary: right delimiter
	Template      string        `json:"template,omitempty"`      // ExtractRegex: e.g. "$1$" (default first group or full match)
	MatchNo       int           `json:"matchNo,omitempty"`       // 1-based match index (0 or 1 => first, -1 => random)
	DefaultValue  string        `json:"defaultValue,omitempty"`  // fallback value when extraction fails
}

// AssertionKind selects what property of a sample is checked (JMeter Assertions).
type AssertionKind string

const (
	AssertStatus   AssertionKind = "status"
	AssertBody     AssertionKind = "body"
	AssertHeader   AssertionKind = "header"
	AssertJSONPath AssertionKind = "jsonpath"
	AssertDuration AssertionKind = "duration"
	AssertSize     AssertionKind = "size"
)

// AssertionKinds lists all supported assertion kinds.
var AssertionKinds = []AssertionKind{
	AssertStatus,
	AssertBody,
	AssertHeader,
	AssertJSONPath,
	AssertDuration,
	AssertSize,
}

// AssertionOp selects the comparison operator for an Assertion.
type AssertionOp string

const (
	OpEquals   AssertionOp = "equals"
	OpContains AssertionOp = "contains"
	OpRegex    AssertionOp = "regex"
	OpExists   AssertionOp = "exists"
	OpLT       AssertionOp = "lt"
	OpLTE      AssertionOp = "lte"
	OpGT       AssertionOp = "gt"
	OpGTE      AssertionOp = "gte"
)

// AssertionOps lists all supported assertion operators.
var AssertionOps = []AssertionOp{
	OpEquals,
	OpContains,
	OpRegex,
	OpExists,
	OpLT,
	OpLTE,
	OpGT,
	OpGTE,
}

// Assertion verifies a step's HTTP response against a JMeter-style rule.
type Assertion struct {
	Name          string        `json:"name,omitempty"`
	Kind          AssertionKind `json:"kind"`
	Field         string        `json:"field,omitempty"`         // Header name or JSONPath
	Operator      AssertionOp   `json:"operator,omitempty"`      // equals, contains, regex, exists, lt, lte, gt, gte
	Expected      string        `json:"expected,omitempty"`      // expected text, pattern, status code, ms, or byte size
	Negate        bool          `json:"negate,omitempty"`        // JMeter "Not" flag
	AssumeSuccess bool          `json:"assumeSuccess,omitempty"` // JMeter "Ignore Status" flag (allows asserting 4xx/5xx)
}

// TimerKind selects the think-time / pacing delay distribution (JMeter Timers).
type TimerKind string

const (
	TimerConstant TimerKind = "constant"
	TimerUniform  TimerKind = "uniform"
	TimerGaussian TimerKind = "gaussian"
	TimerPoisson  TimerKind = "poisson"
)

// TimerKinds lists all supported timer kinds.
var TimerKinds = []TimerKind{TimerConstant, TimerUniform, TimerGaussian, TimerPoisson}

// TimerConfig configures JMeter-style step timers including random distributions
// and synchronizing rendezvous barriers (JMeter SyncTimer).
type TimerConfig struct {
	Kind                TimerKind `json:"kind,omitempty"`
	DelayMs             int       `json:"delayMs,omitempty"`             // constant delay / offset (ms)
	RangeMs             int       `json:"rangeMs,omitempty"`             // uniform max range / gaussian std-dev / poisson lambda (ms)
	RendezvousUsers     int       `json:"rendezvousUsers,omitempty"`     // SyncTimer: wait until N VUs arrive before firing
	RendezvousTimeoutMs int       `json:"rendezvousTimeoutMs,omitempty"` // SyncTimer: max wait timeout in ms (default 5000)
}

// FlowControl models JMeter Logic Controllers attached to a step.
type FlowControl struct {
	Disabled  bool    `json:"disabled,omitempty"`  // skip step completely
	OnceOnly  bool    `json:"onceOnly,omitempty"`  // JMeter OnceOnlyController: run only on iteration 0 per VU
	LoopCount int     `json:"loopCount,omitempty"` // JMeter LoopController: repeat step N times per iteration (<=1 means 1)
	Weight    float64 `json:"weight,omitempty"`    // JMeter ThroughputController: execution percentage (0 or >=100 means always)
	Condition string  `json:"condition,omitempty"` // JMeter IfController: e.g. "{{status}} == 200" or "{{token}}"
}

// Step is one HTTP request in a load test scenario with optional think time,
// timers, flow control, assertions, and response extractors.
type Step struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Request     model.Request `json:"request"`
	ThinkTimeMs int           `json:"thinkTimeMs,omitempty"`
	Timer       TimerConfig   `json:"timer,omitempty"`
	Flow        FlowControl   `json:"flow,omitempty"`
	Assertions  []Assertion   `json:"assertions,omitempty"`
	Extractors  []Extractor   `json:"extractors,omitempty"`
}

// CSVShareMode mirrors JMeter CSVDataSet ShareMode.
type CSVShareMode string

const (
	CSVShareAll    CSVShareMode = "all"    // single shared cursor across all VUs
	CSVShareThread CSVShareMode = "thread" // independent cursor per VU
)

// CSVDataSet models JMeter's CSV Data Set Config for data-driven load testing.
type CSVDataSet struct {
	Enabled         bool         `json:"enabled,omitempty"`
	Path            string       `json:"path,omitempty"`            // local CSV file path
	Inline          string       `json:"inline,omitempty"`          // optional inline CSV data (used when Path is empty)
	Variables       string       `json:"variables,omitempty"`       // comma-separated variable names (empty => first row is header)
	Delimiter       string       `json:"delimiter,omitempty"`       // field delimiter (default ",")
	IgnoreFirstLine bool         `json:"ignoreFirstLine,omitempty"` // skip header line when Variables is explicitly provided
	RecycleOnEOF    bool         `json:"recycleOnEOF,omitempty"`    // wrap back to row 0 at EOF
	StopThreadOnEOF bool         `json:"stopThreadOnEOF,omitempty"` // stop VU cleanly on EOF (when RecycleOnEOF is false)
	ShareMode       CSVShareMode `json:"shareMode,omitempty"`       // "all" (default) or "thread"
}

// HTTPDefaults models JMeter's HTTP Request Defaults config element.
type HTTPDefaults struct {
	BaseURL   string `json:"baseUrl,omitempty"`   // prepended to relative step URLs (e.g. "https://api.example.com")
	TimeoutMs int    `json:"timeoutMs,omitempty"` // default per-request timeout in ms when step has none
}

// CookieManagerConfig models JMeter's HTTP Cookie Manager.
type CookieManagerConfig struct {
	Enabled            bool `json:"enabled,omitempty"`            // maintain per-VU cookies across steps
	ClearEachIteration bool `json:"clearEachIteration,omitempty"` // reset VU cookies at start of each iteration
}

// Thresholds defines SLA pass/fail gates and Apdex thresholds for CI and dashboards.
type Thresholds struct {
	MaxErrorRate     float64 `json:"maxErrorRate,omitempty"`     // e.g. 0.05 means <= 5% error rate
	MaxAvgMs         float64 `json:"maxAvgMs,omitempty"`         // max average latency in ms
	MaxP95Ms         float64 `json:"maxP95Ms,omitempty"`         // max P95 latency in ms
	MaxP99Ms         float64 `json:"maxP99Ms,omitempty"`         // max P99 latency in ms
	MinTPS           float64 `json:"minTps,omitempty"`           // minimum throughput req/s
	MinApdex         float64 `json:"minApdex,omitempty"`         // minimum Apdex score (0..1)
	ApdexSatisfiedMs float64 `json:"apdexSatisfiedMs,omitempty"` // T threshold in ms (default 500)
	ApdexToleratedMs float64 `json:"apdexToleratedMs,omitempty"` // F threshold in ms (default 1500)
}

// ThreadGroup configures how virtual users are scheduled.
type ThreadGroup struct {
	Mode            LoadMode          `json:"mode"`
	Concurrency     int               `json:"concurrency"`               // target/max virtual users
	DurationMs      int               `json:"durationMs,omitempty"`      // total duration in ms (0 => use Iterations)
	Iterations      int               `json:"iterations,omitempty"`      // per-VU iteration limit when DurationMs == 0
	StartupDelayMs  int               `json:"startupDelayMs,omitempty"`  // JMeter ThreadGroup.delay before starting VUs
	TargetTPS       float64           `json:"targetTps,omitempty"`       // JMeter ConstantThroughputTimer target req/s (0 => unlimited)
	OnSampleError   SampleErrorAction `json:"onSampleError,omitempty"`   // continue | start-next-loop | stop-thread | stop-test
	RampUpMs        int               `json:"rampUpMs,omitempty"`        // ModeRampUp: time to reach Concurrency
	StairSteps      int               `json:"stairSteps,omitempty"`      // ModeStairs: number of step increments
	StairHoldMs     int               `json:"stairHoldMs,omitempty"`     // ModeStairs: hold duration per step
	SpikeBase       int               `json:"spikeBase,omitempty"`       // ModeSpike: baseline VUs outside spike
	SpikePeak       int               `json:"spikePeak,omitempty"`       // ModeSpike: peak VUs during spike
	SpikeAtMs       int               `json:"spikeAtMs,omitempty"`       // ModeSpike: offset when spike begins
	SpikeDurationMs int               `json:"spikeDurationMs,omitempty"` // ModeSpike: how long the spike lasts
}

// Plan is a saved load test configuration.
type Plan struct {
	SchemaVersion  int                 `json:"schemaVersion"`
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	ThreadGroup    ThreadGroup         `json:"threadGroup"`
	HTTPDefaults   HTTPDefaults        `json:"httpDefaults,omitempty"`
	DefaultHeaders []model.KV          `json:"defaultHeaders,omitempty"`
	CookieManager  CookieManagerConfig `json:"cookieManager,omitempty"`
	CSVData        CSVDataSet          `json:"csvData,omitempty"`
	Thresholds     Thresholds          `json:"thresholds,omitempty"`
	Steps          []Step              `json:"steps"`
	Variables      []model.KV          `json:"variables,omitempty"`
	UpdatedAt      time.Time           `json:"updatedAt,omitempty"`
}

// ConfigDocument is the on-disk wrapper for performance_config.json.
type ConfigDocument struct {
	SchemaVersion int    `json:"schemaVersion"`
	Plans         []Plan `json:"plans"`
}

// DefaultApdexSatisfiedMs and DefaultApdexToleratedMs match JMeter's dashboard defaults.
const (
	DefaultApdexSatisfiedMs = 500.0
	DefaultApdexToleratedMs = 1500.0
)

// ApdexBounds returns resolved (satisfiedMs, toleratedMs) with JMeter defaults.
func (t Thresholds) ApdexBounds() (float64, float64) {
	sat := t.ApdexSatisfiedMs
	if sat <= 0 {
		sat = DefaultApdexSatisfiedMs
	}
	tol := t.ApdexToleratedMs
	if tol < sat {
		tol = max(DefaultApdexToleratedMs, sat*3)
	}
	return sat, tol
}

// DefaultPlan creates a starter load test plan.
func DefaultPlan(name string) Plan {
	req := model.NewRequest(storage.NewID())
	req.Name = "Step 1"
	req.Method = model.MethodGet
	return Plan{
		SchemaVersion: model.SchemaVersion,
		ID:            storage.NewID(),
		Name:          name,
		ThreadGroup: ThreadGroup{
			Mode:            ModeFixed,
			Concurrency:     5,
			DurationMs:      5000,
			OnSampleError:   OnErrorContinue,
			RampUpMs:        2000,
			StairSteps:      3,
			StairHoldMs:     1500,
			SpikeBase:       2,
			SpikePeak:       10,
			SpikeAtMs:       1500,
			SpikeDurationMs: 2000,
		},
		CookieManager: CookieManagerConfig{
			Enabled: false,
		},
		CSVData: CSVDataSet{
			Delimiter:    ",",
			RecycleOnEOF: true,
			ShareMode:    CSVShareAll,
		},
		Thresholds: Thresholds{
			ApdexSatisfiedMs: DefaultApdexSatisfiedMs,
			ApdexToleratedMs: DefaultApdexToleratedMs,
		},
		Steps: []Step{{
			ID:      storage.NewID(),
			Name:    "Step 1",
			Request: req,
		}},
		UpdatedAt: time.Now().UTC(),
	}
}

// Clone returns a deep copy of p.
func (p Plan) Clone() Plan {
	out := p
	out.Steps = make([]Step, len(p.Steps))
	for i, s := range p.Steps {
		s.Request = s.Request.Clone()
		s.Assertions = append([]Assertion(nil), s.Assertions...)
		s.Extractors = append([]Extractor(nil), s.Extractors...)
		out.Steps[i] = s
	}
	out.Variables = append([]model.KV(nil), p.Variables...)
	out.DefaultHeaders = append([]model.KV(nil), p.DefaultHeaders...)
	return out
}

// Validate checks that p has runnable parameters.
func (p Plan) Validate() error {
	if len(p.Steps) == 0 {
		return errors.New("load plan requires at least one step")
	}
	enabledSteps := 0
	for i, s := range p.Steps {
		if s.Flow.Disabled {
			continue
		}
		enabledSteps++
		if s.Request.URL == "" && p.HTTPDefaults.BaseURL == "" {
			return fmt.Errorf("step %d (%s) has empty URL", i+1, s.Name)
		}
	}
	if enabledSteps == 0 {
		return errors.New("load plan requires at least one enabled step")
	}
	if p.ThreadGroup.Concurrency <= 0 && p.ThreadGroup.Mode != ModeSpike {
		return errors.New("concurrency must be positive")
	}
	if p.ThreadGroup.Mode == ModeSpike && p.ThreadGroup.SpikePeak <= 0 && p.ThreadGroup.Concurrency <= 0 {
		return errors.New("spike peak concurrency must be positive")
	}
	if p.ThreadGroup.DurationMs <= 0 && p.ThreadGroup.Iterations <= 0 {
		return errors.New("either durationMs or iterations must be positive")
	}
	return nil
}

// MaxConcurrency returns the maximum number of virtual users that tg may run.
func (tg ThreadGroup) MaxConcurrency() int {
	n := tg.Concurrency
	if tg.Mode == ModeSpike {
		if tg.SpikePeak > n {
			n = tg.SpikePeak
		}
		if tg.SpikeBase > n {
			n = tg.SpikeBase
		}
	}
	if n < 1 {
		n = 1
	}
	return n
}

// ComputeTargetVUs returns the desired active virtual user count at elapsed
// time for all 4 JMeter-style load modes.
func ComputeTargetVUs(tg ThreadGroup, elapsed time.Duration) int {
	if elapsed < 0 {
		elapsed = 0
	}
	target := tg.Concurrency
	if target < 1 {
		target = 1
	}
	switch tg.Mode {
	case ModeRampUp:
		if tg.RampUpMs <= 0 {
			return target
		}
		ratio := float64(elapsed.Milliseconds()) / float64(tg.RampUpMs)
		if ratio >= 1 {
			return target
		}
		v := int(math.Ceil(ratio * float64(target)))
		if v < 1 {
			return 1
		}
		return v
	case ModeStairs:
		steps := tg.StairSteps
		if steps <= 1 {
			return target
		}
		hold := tg.StairHoldMs
		if hold <= 0 {
			if tg.DurationMs > 0 {
				hold = tg.DurationMs / steps
			}
			if hold <= 0 {
				hold = 1000
			}
		}
		stage := int(elapsed.Milliseconds())/hold + 1
		if stage > steps {
			stage = steps
		}
		v := int(math.Ceil(float64(stage) / float64(steps) * float64(target)))
		if v < 1 {
			return 1
		}
		if v > target {
			return target
		}
		return v
	case ModeSpike:
		base := tg.SpikeBase
		if base < 1 {
			base = 1
		}
		peak := tg.SpikePeak
		if peak < base {
			peak = target
		}
		if peak < base {
			peak = base
		}
		ms := elapsed.Milliseconds()
		start := int64(tg.SpikeAtMs)
		dur := int64(tg.SpikeDurationMs)
		if dur <= 0 {
			dur = 1000
		}
		if ms >= start && ms < start+dur {
			return peak
		}
		return base
	default: // ModeFixed
		return target
	}
}

// LoadConfig reads performance_config.json from dir. Missing file returns empty slice.
func LoadConfig(dir string) ([]Plan, error) {
	if dir == "" {
		var err error
		dir, err = storage.Dir()
		if err != nil {
			return nil, err
		}
	}
	path := filepath.Join(dir, ConfigFile)
	var doc ConfigDocument
	if err := storage.ReadJSON(path, &doc); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return doc.Plans, nil
}

// SaveConfig writes plans atomically to performance_config.json in dir.
func SaveConfig(dir string, plans []Plan) error {
	if dir == "" {
		var err error
		dir, err = storage.Dir()
		if err != nil {
			return err
		}
	}
	doc := ConfigDocument{
		SchemaVersion: model.SchemaVersion,
		Plans:         plans,
	}
	return storage.WriteJSON(filepath.Join(dir, ConfigFile), doc)
}
