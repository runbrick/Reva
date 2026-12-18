package gui

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/runbrick/reva/internal/capture"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/loadtest"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/mtls"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/chart"
)

type loadtestProgressMailbox struct {
	mu     sync.Mutex
	ready  chan struct{}
	latest *loadtest.Report
	closed bool
}

func newLoadtestProgressMailbox() *loadtestProgressMailbox {
	return &loadtestProgressMailbox{ready: make(chan struct{}, 1)}
}

func (m *loadtestProgressMailbox) push(rep loadtest.Report) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	cp := rep
	m.latest = &cp
	select {
	case m.ready <- struct{}{}:
	default:
	}
}

func (m *loadtestProgressMailbox) drain() *loadtest.Report {
	m.mu.Lock()
	defer m.mu.Unlock()
	rep := m.latest
	m.latest = nil
	select {
	case <-m.ready:
	default:
	}
	return rep
}

func (m *loadtestProgressMailbox) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	select {
	case m.ready <- struct{}{}:
	default:
	}
}

type loadtestState struct {
	loaded       bool
	plans        []loadtest.Plan
	selected     int
	configTab    int // 0 = Steps & Assertions, 1 = CSV Data / Defaults / SLA
	selectedStep int
	stepDetail   bool
	concurrency  string
	durationMs   string
	iterations   string
	startupMs    string
	targetTPS    string
	rampUpMs     string
	stairSteps   string
	stairHoldMs  string
	spikeBase    string
	spikePeak    string
	spikeAtMs    string
	spikeDurMs   string
	timeoutMs    string
	maxErrPct    string
	maxAvgMs     string
	maxP95Ms     string
	maxP99Ms     string
	minTPS       string
	minApdex     string
	apdexSatMs   string
	apdexTolMs   string
	workersInput string
	syncedPlanID string
	runJob       *loadtestRunWork
	runEffect    *ui.EffectState[loadtest.Report, *loadtestRunWork]
	wakeEffect   *ui.EffectState[struct{}, int]
	wakeGen      int
	exportJob    *loadtestExportWork
	exportEffect *ui.EffectState[struct{}, *loadtestExportWork]
	importJMXJob *loadtestImportJMXWork
	importJMXEff *ui.EffectState[loadtestImportJMXResult, *loadtestImportJMXWork]
	exportJMXJob *loadtestExportJMXWork
	exportJMXEff *ui.EffectState[struct{}, *loadtestExportJMXWork]
	report       *loadtest.Report
	lastErr      string
	trendChart   chart.BarChartView
	trendReport  *loadtest.Report
	trendVersion uint32
	trendX       []float32
	trendOK      []float32
	trendErr     []float32
	trendSeries  [2]chart.Series
	trendValues  [2][]float32
}

type loadtestRunWork struct {
	plan     loadtest.Plan
	workers  []string
	sender   service.RequestService
	certs    []mtls.CertEntry
	progress *loadtestProgressMailbox
}

type loadtestExportWork struct {
	path   string
	format string
	report loadtest.Report
}

type loadtestImportJMXWork struct {
	path string
}

type loadtestImportJMXResult struct {
	plan    loadtest.Plan
	notices []string
}

type loadtestExportJMXWork struct {
	path string
	plan loadtest.Plan
}

func (a *App) ensureLoadTestPlans() {
	s := &a.loadtest
	if s.loaded {
		return
	}
	s.loaded = true
	if plans, err := loadtest.LoadConfig(""); err == nil && len(plans) > 0 {
		s.plans = plans
	}
	if len(s.plans) == 0 {
		p := loadtest.DefaultPlan(a.S.P3.LoadTestTitle + " 1")
		p.Steps[0].Request.URL = "http://127.0.0.1:8080/health"
		s.plans = []loadtest.Plan{p}
	}
	s.syncFieldsFromSelected()
}

func (s *loadtestState) currentPlan() *loadtest.Plan {
	if len(s.plans) == 0 {
		return nil
	}
	if s.selected < 0 || s.selected >= len(s.plans) {
		s.selected = 0
	}
	return &s.plans[s.selected]
}

func (s *loadtestState) syncFieldsFromSelected() {
	p := s.currentPlan()
	if p == nil || s.syncedPlanID == p.ID {
		return
	}
	s.syncedPlanID = p.ID
	s.selectedStep = 0
	tg := p.ThreadGroup
	s.concurrency = strconv.Itoa(tg.Concurrency)
	s.durationMs = strconv.Itoa(tg.DurationMs)
	if tg.Iterations > 0 {
		s.iterations = strconv.Itoa(tg.Iterations)
	} else {
		s.iterations = ""
	}
	if tg.StartupDelayMs > 0 {
		s.startupMs = strconv.Itoa(tg.StartupDelayMs)
	} else {
		s.startupMs = ""
	}
	if tg.TargetTPS > 0 {
		s.targetTPS = strconv.FormatFloat(tg.TargetTPS, 'f', -1, 64)
	} else {
		s.targetTPS = ""
	}
	s.rampUpMs = strconv.Itoa(tg.RampUpMs)
	s.stairSteps = strconv.Itoa(tg.StairSteps)
	s.stairHoldMs = strconv.Itoa(tg.StairHoldMs)
	s.spikeBase = strconv.Itoa(tg.SpikeBase)
	s.spikePeak = strconv.Itoa(tg.SpikePeak)
	s.spikeAtMs = strconv.Itoa(tg.SpikeAtMs)
	s.spikeDurMs = strconv.Itoa(tg.SpikeDurationMs)
	if p.HTTPDefaults.TimeoutMs > 0 {
		s.timeoutMs = strconv.Itoa(p.HTTPDefaults.TimeoutMs)
	} else {
		s.timeoutMs = ""
	}
	fmtOpt := func(v float64) string {
		if v <= 0 {
			return ""
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	s.maxErrPct = fmtOpt(p.Thresholds.MaxErrorRate * 100)
	s.maxAvgMs = fmtOpt(p.Thresholds.MaxAvgMs)
	s.maxP95Ms = fmtOpt(p.Thresholds.MaxP95Ms)
	s.maxP99Ms = fmtOpt(p.Thresholds.MaxP99Ms)
	s.minTPS = fmtOpt(p.Thresholds.MinTPS)
	s.minApdex = fmtOpt(p.Thresholds.MinApdex)
	sat, tol := p.Thresholds.ApdexBounds()
	s.apdexSatMs = strconv.FormatFloat(sat, 'f', -1, 64)
	s.apdexTolMs = strconv.FormatFloat(tol, 'f', -1, 64)
}

func (s *loadtestState) applyFieldsToSelected() {
	p := s.currentPlan()
	if p == nil {
		return
	}
	parsePos := func(val string, fallback int) int {
		if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && n >= 0 {
			return n
		}
		return fallback
	}
	parseOptFloat := func(val string) float64 {
		val = strings.TrimSpace(val)
		if val == "" {
			return 0
		}
		if f, err := strconv.ParseFloat(val, 64); err == nil && f >= 0 {
			return f
		}
		return 0
	}
	p.ThreadGroup.Concurrency = max(1, parsePos(s.concurrency, p.ThreadGroup.Concurrency))
	p.ThreadGroup.DurationMs = parsePos(s.durationMs, p.ThreadGroup.DurationMs)
	if strings.TrimSpace(s.iterations) != "" {
		p.ThreadGroup.Iterations = parsePos(s.iterations, p.ThreadGroup.Iterations)
	}
	if strings.TrimSpace(s.startupMs) != "" {
		p.ThreadGroup.StartupDelayMs = parsePos(s.startupMs, p.ThreadGroup.StartupDelayMs)
	} else {
		p.ThreadGroup.StartupDelayMs = 0
	}
	p.ThreadGroup.TargetTPS = parseOptFloat(s.targetTPS)
	p.ThreadGroup.RampUpMs = parsePos(s.rampUpMs, p.ThreadGroup.RampUpMs)
	p.ThreadGroup.StairSteps = max(1, parsePos(s.stairSteps, p.ThreadGroup.StairSteps))
	p.ThreadGroup.StairHoldMs = parsePos(s.stairHoldMs, p.ThreadGroup.StairHoldMs)
	p.ThreadGroup.SpikeBase = max(1, parsePos(s.spikeBase, p.ThreadGroup.SpikeBase))
	p.ThreadGroup.SpikePeak = max(1, parsePos(s.spikePeak, p.ThreadGroup.SpikePeak))
	p.ThreadGroup.SpikeAtMs = parsePos(s.spikeAtMs, p.ThreadGroup.SpikeAtMs)
	p.ThreadGroup.SpikeDurationMs = parsePos(s.spikeDurMs, p.ThreadGroup.SpikeDurationMs)

	p.HTTPDefaults.TimeoutMs = parsePos(s.timeoutMs, 0)
	p.Thresholds.MaxErrorRate = parseOptFloat(s.maxErrPct) / 100.0
	p.Thresholds.MaxAvgMs = parseOptFloat(s.maxAvgMs)
	p.Thresholds.MaxP95Ms = parseOptFloat(s.maxP95Ms)
	p.Thresholds.MaxP99Ms = parseOptFloat(s.maxP99Ms)
	p.Thresholds.MinTPS = parseOptFloat(s.minTPS)
	p.Thresholds.MinApdex = parseOptFloat(s.minApdex)
	p.Thresholds.ApdexSatisfiedMs = parseOptFloat(s.apdexSatMs)
	p.Thresholds.ApdexToleratedMs = parseOptFloat(s.apdexTolMs)
}

// sendCapturedToLoadTest converts proxy-captured HTTP entries into load test
// steps (JMeter HTTP(S) Test Script Recorder workflow).
func (a *App) sendCapturedToLoadTest(entries []capture.Entry, asNewPlan bool) {
	a.ensureLoadTestPlans()
	s := &a.loadtest
	s.applyFieldsToSelected()
	var steps []loadtest.Step
	for i, e := range entries {
		req := e.ToRequest()
		name := req.Name
		if name == "" {
			name = fmt.Sprintf("Recorded %d", i+1)
		}
		steps = append(steps, loadtest.Step{
			ID:      storage.NewID(),
			Name:    name,
			Request: req,
		})
	}
	if len(steps) == 0 {
		return
	}
	if asNewPlan {
		p := loadtest.DefaultPlan(fmt.Sprintf("%s (%d)", a.S.P3.CaptureTitle, len(steps)))
		p.Steps = steps
		s.plans = append(s.plans, p)
		s.selected = len(s.plans) - 1
		s.syncedPlanID = ""
		s.syncFieldsFromSelected()
	} else if p := s.currentPlan(); p != nil {
		p.Steps = append(p.Steps, steps...)
		s.selectedStep = len(p.Steps) - 1
	}
	a.Toast(a.S.P3.CaptureSentLoadTest, "", ui.ToastSuccess)
}

func (a *App) declareLoadTest(c ui.C) {
	s := &a.loadtest
	if s.runJob != nil {
		if s.runEffect == nil {
			s.runEffect = ui.NewEffectKeyed(runLoadTestWork).Sequential()
		}
		ui.Effect(c.Key("loadtest-run"), s.runEffect, s.runJob)

		// Live progress wake while run is active (idle when runJob == nil).
		if s.runJob.progress != nil {
			if s.wakeEffect == nil {
				s.wakeEffect = ui.NewEffectKeyed(func(ctx context.Context, _ int) (struct{}, error) {
					if s.runJob == nil || s.runJob.progress == nil {
						return struct{}{}, nil
					}
					select {
					case <-ctx.Done():
						return struct{}{}, ctx.Err()
					case <-s.runJob.progress.ready:
						return struct{}{}, nil
					}
				})
			}
			ui.Effect(c.Key("loadtest-wake"), s.wakeEffect, s.wakeGen)
			if _, _, ok := s.wakeEffect.Take(); ok {
				if live := s.runJob.progress.drain(); live != nil {
					s.report = live
				}
				s.wakeGen++
			}
		}

		if rep, err, ok := s.runEffect.Take(); ok {
			if s.runJob.progress != nil {
				s.runJob.progress.close()
			}
			s.runJob = nil
			if err != nil {
				s.lastErr = err.Error()
			} else {
				s.lastErr = ""
				r := rep
				s.report = &r
			}
		}
	}
	if s.exportJob != nil {
		if s.exportEffect == nil {
			s.exportEffect = ui.NewEffectKeyed(exportLoadTestWork).Sequential()
		}
		ui.Effect(c.Key("loadtest-export"), s.exportEffect, s.exportJob)
		if _, err, ok := s.exportEffect.Take(); ok {
			s.exportJob = nil
			if err != nil {
				a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
			} else {
				a.Toast(a.S.P3.LoadTestExported, "", ui.ToastSuccess)
			}
		}
	}
	if s.importJMXJob != nil {
		if s.importJMXEff == nil {
			s.importJMXEff = ui.NewEffectKeyed(importJMXWork).Sequential()
		}
		ui.Effect(c.Key("loadtest-import-jmx"), s.importJMXEff, s.importJMXJob)
		if res, err, ok := s.importJMXEff.Take(); ok {
			s.importJMXJob = nil
			if err != nil {
				a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
			} else {
				s.applyFieldsToSelected()
				s.plans = append(s.plans, res.plan)
				s.selected = len(s.plans) - 1
				s.syncedPlanID = ""
				s.syncFieldsFromSelected()
				desc := res.plan.Name
				if len(res.notices) > 0 {
					desc = fmt.Sprintf("%s (%d notices)", res.plan.Name, len(res.notices))
				}
				a.Toast(a.S.P3.LoadTestJMXImported, desc, ui.ToastSuccess)
			}
		}
	}
	if s.exportJMXJob != nil {
		if s.exportJMXEff == nil {
			s.exportJMXEff = ui.NewEffectKeyed(exportJMXWork).Sequential()
		}
		ui.Effect(c.Key("loadtest-export-jmx"), s.exportJMXEff, s.exportJMXJob)
		if _, err, ok := s.exportJMXEff.Take(); ok {
			s.exportJMXJob = nil
			if err != nil {
				a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
			} else {
				a.Toast(a.S.P3.LoadTestJMXExported, "", ui.ToastSuccess)
			}
		}
	}
}

func runLoadTestWork(ctx context.Context, work *loadtestRunWork) (loadtest.Report, error) {
	ctx = request.WithClientCerts(ctx, work.certs)
	if len(work.workers) > 0 {
		master := loadtest.NewMasterCoordinator(nil)
		for _, w := range work.workers {
			master.Register(w)
		}
		return master.Execute(ctx, work.plan)
	}
	opts := loadtest.RunOptions{Sender: work.sender}
	if work.progress != nil {
		opts.OnProgress = work.progress.push
	}
	return loadtest.Run(ctx, work.plan, opts)
}

func exportLoadTestWork(ctx context.Context, work *loadtestExportWork) (struct{}, error) {
	if err := ctx.Err(); err != nil {
		return struct{}{}, err
	}
	var buf bytes.Buffer
	var err error
	switch work.format {
	case "csv":
		err = loadtest.ExportCSV(&buf, work.report)
	case "jtl":
		err = loadtest.ExportJTL(&buf, work.report)
	case "html":
		err = loadtest.ExportHTML(&buf, work.report)
	default:
		err = loadtest.ExportJSON(&buf, work.report)
	}
	if err != nil {
		return struct{}{}, err
	}
	return struct{}{}, storage.WriteFileAtomic(work.path, buf.Bytes())
}

func importJMXWork(ctx context.Context, work *loadtestImportJMXWork) (loadtestImportJMXResult, error) {
	if err := ctx.Err(); err != nil {
		return loadtestImportJMXResult{}, err
	}
	data, err := os.ReadFile(work.path)
	if err != nil {
		return loadtestImportJMXResult{}, err
	}
	plan, notices, err := loadtest.ImportJMX(data)
	if err != nil {
		return loadtestImportJMXResult{}, err
	}
	return loadtestImportJMXResult{plan: plan, notices: notices}, nil
}

func exportJMXWork(ctx context.Context, work *loadtestExportJMXWork) (struct{}, error) {
	if err := ctx.Err(); err != nil {
		return struct{}{}, err
	}
	var buf bytes.Buffer
	if err := loadtest.ExportJMX(&buf, work.plan); err != nil {
		return struct{}{}, err
	}
	return struct{}{}, storage.WriteFileAtomic(work.path, buf.Bytes())
}

func (a *App) loadtestModeLabel(mode loadtest.LoadMode) string {
	l := a.S.P3
	switch mode {
	case loadtest.ModeRampUp:
		return l.LoadTestModeRampUp
	case loadtest.ModeStairs:
		return l.LoadTestModeStairs
	case loadtest.ModeSpike:
		return l.LoadTestModeSpike
	default:
		return l.LoadTestModeFixed
	}
}

func (a *App) loadtestOnErrorLabel(act loadtest.SampleErrorAction) string {
	l := a.S.P3
	switch act {
	case loadtest.OnErrorStartNextLoop:
		return l.LoadTestErrNextLoop
	case loadtest.OnErrorStopThread:
		return l.LoadTestErrStopVU
	case loadtest.OnErrorStopTest:
		return l.LoadTestErrStopTest
	default:
		return l.LoadTestErrContinue
	}
}

func (a *App) loadtestTimerLabel(kind loadtest.TimerKind) string {
	l := a.S.P3
	switch kind {
	case loadtest.TimerUniform:
		return l.LoadTestTimerUnif
	case loadtest.TimerGaussian:
		return l.LoadTestTimerGauss
	case loadtest.TimerPoisson:
		return l.LoadTestTimerPoiss
	default:
		return l.LoadTestTimerConst
	}
}

func (a *App) loadtestPage(c ui.C) {
	c = c.Key("loadtest-page")
	a.ensureLoadTestPlans()
	s, theme, l := &a.loadtest, c.Theme(), a.S.P3
	s.syncFieldsFromSelected()

	ui.Row(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
		// Left plan list sidebar
		ui.Column(c).Width(Space6 * 10).Shrink(0).FillHeight().Background(a.palette.Sidebar).Pad(Space3).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, l.LoadTestTitle).FontSize(theme.Metrics.FontSizeL).Bold().Grow(1)
				if ui.Button(c, l.LoadTestNewPlan).Icon(icons.Plus).Small().Outline().Clicked() {
					c.After(func() {
						s.applyFieldsToSelected()
						p := loadtest.DefaultPlan(fmt.Sprintf("%s %d", l.LoadTestTitle, len(s.plans)+1))
						s.plans = append(s.plans, p)
						s.selected = len(s.plans) - 1
						s.syncedPlanID = ""
						s.syncFieldsFromSelected()
					})
				}
			})
			ui.Row(c).FillWidth().Gap(Space1).Children(func() {
				if ui.Button(c, l.LoadTestImportJMX).Icon(icons.Upload).Small().Outline().Grow(1).Disabled(s.importJMXJob != nil).Clicked() {
					c.After(func() { a.openJMXPlanFile() })
				}
				if ui.Button(c, l.LoadTestExportJMX).Icon(icons.CodeXml).Small().Outline().Grow(1).Disabled(s.exportJMXJob != nil || s.currentPlan() == nil).Clicked() {
					c.After(func() {
						s.applyFieldsToSelected()
						if p := s.currentPlan(); p != nil {
							a.saveJMXPlanFile(p.Clone())
						}
					})
				}
			})
			ui.Divider(c)
			ui.Scroll(c).Grow(1).FillWidth().Scrollbars().Children(func() {
				ui.Column(c).FillWidth().Gap(Space1).Children(func() {
					for i, p := range s.plans {
						row := c.KeyInt(i)
						selected := i == s.selected
						bg := a.palette.Sidebar
						fg := theme.Foreground
						if selected {
							bg = a.palette.RailActive
							fg = theme.Primary
						}
						ui.Row(row).FillWidth().Items(ui.Center).Gap(Space1).Children(func() {
							selC := row.Key("sel")
							item := ui.Row(selC).Grow(1).MinWidth(0).Height(theme.Metrics.ControlHeight).PadX(Space2).Items(ui.Center).
								Radius(theme.Metrics.RadiusControl).Background(bg).
								HitWith(ui.ID(selC), p.Name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).
								Hover(ui.Look{}.Background(theme.Hover)).Children(func() {
								ui.Icon(selC, icons.Activity).Size(Space4, Space4).Color(fg)
								ui.Text(selC, p.Name).PadLeft(Space2).Grow(1).Ellipsis().Color(fg)
							})
							if item.Clicked() {
								idx := i
								row.After(func() {
									s.applyFieldsToSelected()
									s.selected = idx
									s.syncedPlanID = ""
									s.syncFieldsFromSelected()
								})
							}
							if len(s.plans) > 1 && ui.Button(row.Key("del"), l.LoadTestDeletePlan).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
								idx := i
								row.After(func() {
									s.plans = append(s.plans[:idx], s.plans[idx+1:]...)
									if s.selected >= len(s.plans) {
										s.selected = len(s.plans) - 1
									}
									s.syncedPlanID = ""
									s.syncFieldsFromSelected()
								})
							}
						})
					}
				})
			})
		})
		ui.Divider(c).Vertical()

		// Main workbench: config + live/final metrics + aggregate report + trend chart + result tree
		p := s.currentPlan()
		if p == nil {
			return
		}
		busy := s.runJob != nil
		ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
			ui.Column(c).FillWidth().Pad(Space4).Gap(Space3).Children(func() {
				// Toolbar
				ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					ui.TextField(c, &p.Name, l.LoadTestPlanName, l.LoadTestPlanName).Grow(1)
					if !busy {
						if ui.Button(c, l.LoadTestRun).Icon(icons.Play).Clicked() {
							c.After(func() {
								s.applyFieldsToSelected()
								var workers []string
								for _, part := range strings.Split(s.workersInput, ",") {
									part = strings.TrimSpace(part)
									if part != "" {
										workers = append(workers, part)
									}
								}
								s.lastErr = ""
								s.wakeGen++
								planClone := p.Clone()
								settings := a.Svc.Settings.Get()
								for i := range planClone.Steps {
									planClone.Steps[i].Request.Options = planClone.Steps[i].Request.Options.Resolve(settings)
								}
								s.runJob = &loadtestRunWork{
									plan:     planClone,
									workers:  workers,
									sender:   a.Svc.Requests,
									certs:    a.ensureP1().certs.List(),
									progress: newLoadtestProgressMailbox(),
								}
							})
						}
					} else {
						if ui.Button(c, l.LoadTestStop).Destructive().Clicked() {
							c.After(func() {
								if s.runJob != nil && s.runJob.progress != nil {
									s.runJob.progress.close()
								}
								s.runJob = nil
							})
						}
					}
					if ui.Button(c, l.LoadTestSavePlan).Icon(icons.Save).Outline().Clicked() {
						c.After(func() {
							s.applyFieldsToSelected()
							if err := loadtest.SaveConfig("", s.plans); err != nil {
								a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
							} else {
								a.Toast(l.LoadTestSaved, "", ui.ToastSuccess)
							}
						})
					}
					if ui.Button(c, l.LoadTestExportJSON).Icon(icons.Download).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						c.After(func() { a.saveLoadTestReport("json", rep) })
					}
					if ui.Button(c, l.LoadTestExportCSV).Icon(icons.Download).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						c.After(func() { a.saveLoadTestReport("csv", rep) })
					}
					if ui.Button(c, l.LoadTestExportJTL).Icon(icons.Download).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						c.After(func() { a.saveLoadTestReport("jtl", rep) })
					}
					if ui.Button(c, l.LoadTestExportHTML).Icon(icons.Globe).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						c.After(func() { a.saveLoadTestReport("html", rep) })
					}
				})

				if busy {
					ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Spinner(c)
						ui.Text(c, l.LoadTestRunning).Muted()
					})
				}
				if s.lastErr != "" {
					ui.Wrap(c, s.lastErr).FillWidth().Color(theme.Danger)
				}

				// Thread group configuration card
				studioCard(c, l.LoadTestMode, icons.Timer, func() {
					ui.Row(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
						ui.Choice(c, &p.ThreadGroup.Mode, loadtest.LoadModes, a.loadtestModeLabel)
						ui.Spacer(c)
						ui.Checkbox(c, &p.CookieManager.Enabled, l.LoadTestCookieMgr)
						if p.CookieManager.Enabled {
							ui.Checkbox(c, &p.CookieManager.ClearEachIteration, l.LoadTestCookieClear)
						}
					})
					ui.Row(c).FillWidth().Gap(Space2).Children(func() {
						ui.Column(c).Grow(1).Gap(Space1).Children(func() {
							ui.Text(c, l.LoadTestConcurrency).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(c, &s.concurrency, l.LoadTestConcurrency, "5").FillWidth()
						})
						ui.Column(c).Grow(1).Gap(Space1).Children(func() {
							ui.Text(c, l.LoadTestDurationMs).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(c, &s.durationMs, l.LoadTestDurationMs, "5000").FillWidth()
						})
						ui.Column(c).Grow(1).Gap(Space1).Children(func() {
							ui.Text(c, l.LoadTestIterations).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(c, &s.iterations, l.LoadTestIterations, "0").FillWidth()
						})
						ui.Column(c).Grow(1).Gap(Space1).Children(func() {
							ui.Text(c, l.LoadTestTargetTPS).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(c, &s.targetTPS, l.LoadTestTargetTPS, "0").FillWidth()
						})
						ui.Column(c).Grow(1).Gap(Space1).Children(func() {
							ui.Text(c, l.LoadTestOnError).FontSize(theme.Metrics.FontSizeS).Muted()
							if p.ThreadGroup.OnSampleError == "" {
								p.ThreadGroup.OnSampleError = loadtest.OnErrorContinue
							}
							ui.Select(c, &p.ThreadGroup.OnSampleError, loadtest.SampleErrorActions, a.loadtestOnErrorLabel).FillWidth()
						})
					})
					if p.ThreadGroup.Mode != loadtest.ModeFixed {
						ui.Row(c).FillWidth().Gap(Space2).Children(func() {
							switch p.ThreadGroup.Mode {
							case loadtest.ModeRampUp:
								ui.Column(c).Grow(1).Gap(Space1).Children(func() {
									ui.Text(c, l.LoadTestRampUpMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(c, &s.rampUpMs, l.LoadTestRampUpMs, "2000").FillWidth()
								})
							case loadtest.ModeStairs:
								ui.Column(c).Grow(1).Gap(Space1).Children(func() {
									ui.Text(c, l.LoadTestStairSteps).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(c, &s.stairSteps, l.LoadTestStairSteps, "3").FillWidth()
								})
								ui.Column(c).Grow(1).Gap(Space1).Children(func() {
									ui.Text(c, l.LoadTestStairHoldMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(c, &s.stairHoldMs, l.LoadTestStairHoldMs, "1500").FillWidth()
								})
							case loadtest.ModeSpike:
								ui.Column(c).Grow(1).Gap(Space1).Children(func() {
									ui.Text(c, l.LoadTestSpikeBase).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(c, &s.spikeBase, l.LoadTestSpikeBase, "2").FillWidth()
								})
								ui.Column(c).Grow(1).Gap(Space1).Children(func() {
									ui.Text(c, l.LoadTestSpikePeak).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(c, &s.spikePeak, l.LoadTestSpikePeak, "10").FillWidth()
								})
								ui.Column(c).Grow(1).Gap(Space1).Children(func() {
									ui.Text(c, l.LoadTestSpikeAtMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(c, &s.spikeAtMs, l.LoadTestSpikeAtMs, "1500").FillWidth()
								})
								ui.Column(c).Grow(1).Gap(Space1).Children(func() {
									ui.Text(c, l.LoadTestSpikeDurMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(c, &s.spikeDurMs, l.LoadTestSpikeDurMs, "2000").FillWidth()
								})
							}
						})
					}
					ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Column(c).Width(Space6 * 6).Gap(Space1).Children(func() {
							ui.Text(c, l.LoadTestStartupMs).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(c, &s.startupMs, l.LoadTestStartupMs, "0").FillWidth()
						})
						ui.Column(c).Grow(1).Gap(Space1).Children(func() {
							ui.Text(c, l.LoadTestWorkers).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(c, &s.workersInput, l.LoadTestWorkers, l.LoadTestWorkersHint).FillWidth()
						})
					})
				})

				// Configuration Tabs: Steps & Assertions | CSV Data / Defaults / SLA
				ui.Tabs(c, &s.configTab, []int{0, 1}, func(tab int) string {
					if tab == 1 {
						return l.LoadTestTabData
					}
					return l.LoadTestTabSteps
				})

				if s.configTab == 0 {
					a.loadtestStepsCard(c, p)
				} else {
					a.loadtestDataAndSLACards(c, p)
				}

				// Report & Trend Visualization
				if s.report == nil {
					ui.Wrap(c, l.LoadTestNoResults).Muted()
				} else {
					a.loadtestReportView(c, s.report)
				}
			})
		})
	})
}

func (a *App) loadtestStepsCard(c ui.C, p *loadtest.Plan) {
	s, theme, l := &a.loadtest, c.Theme(), a.S.P3
	studioCard(c, l.LoadTestSteps, icons.Layers, func() {
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			if ui.Button(c, l.LoadTestAddStep).Icon(icons.Plus).Small().Outline().Clicked() {
				c.After(func() {
					req := model.NewRequest(storage.NewID())
					req.Method = model.MethodGet
					p.Steps = append(p.Steps, loadtest.Step{
						ID:      storage.NewID(),
						Name:    fmt.Sprintf("Step %d", len(p.Steps)+1),
						Request: req,
					})
					s.selectedStep = len(p.Steps) - 1
				})
			}
			if ui.Button(c, l.LoadTestImportTab).Icon(icons.Copy).Small().Outline().Clicked() {
				c.After(func() {
					if active := a.Active(); active != nil && active.Kind == requestTabKind {
						req := active.Request.Clone()
						name := req.Name
						if name == "" {
							name = fmt.Sprintf("Step %d", len(p.Steps)+1)
						}
						p.Steps = append(p.Steps, loadtest.Step{
							ID:      storage.NewID(),
							Name:    name,
							Request: req,
						})
						s.selectedStep = len(p.Steps) - 1
					}
				})
			}
			if ui.Button(c, l.LoadTestImportCol).Icon(icons.FolderOpen).Small().Outline().Clicked() {
				c.After(func() { a.importCollectionIntoLoadPlan(p) })
			}
		})
		for i := range p.Steps {
			sc := c.KeyInt(i)
			step := &p.Steps[i]
			isSel := s.stepDetail && s.selectedStep == i
			ui.Row(sc).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.Select(sc, &step.Request.Method, model.Methods, requestMethodLabel).Width(Space6 * 4)
				ui.TextField(sc, &step.Name, l.LoadTestStepName, l.LoadTestStepName).Width(Space6 * 6)
				ui.TextField(sc, &step.Request.URL, l.LoadTestStepURL, "http://127.0.0.1:8080/api").Grow(1)
				badgeCount := len(step.Assertions) + len(step.Extractors)
				cfgLabel := l.LoadTestStepDetail
				if badgeCount > 0 {
					cfgLabel = fmt.Sprintf("%s (%d)", l.LoadTestStepDetail, badgeCount)
				}
				cfgBtn := ui.Button(sc.Key("cfg"), cfgLabel).Icon(icons.Settings).Small()
				if !isSel {
					cfgBtn.Outline()
				}
				if cfgBtn.Clicked() {
					idx := i
					sc.After(func() {
						if s.stepDetail && s.selectedStep == idx {
							s.stepDetail = false
						} else {
							s.selectedStep = idx
							s.stepDetail = true
						}
					})
				}
				if len(p.Steps) > 1 && ui.Button(sc, a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Clicked() {
					idx := i
					sc.After(func() {
						p.Steps = append(p.Steps[:idx], p.Steps[idx+1:]...)
						if s.selectedStep >= len(p.Steps) {
							s.selectedStep = max(0, len(p.Steps)-1)
						}
					})
				}
			})
		}

		// Expanded detail panel for the selected step (Timers, Flow Control, Assertions, Extractors)
		if s.stepDetail && s.selectedStep >= 0 && s.selectedStep < len(p.Steps) {
			step := &p.Steps[s.selectedStep]
			dc := c.Key(fmt.Sprintf("step-detail-%d", s.selectedStep))
			ui.Divider(dc)
			ui.Column(dc).FillWidth().Pad(Space3).Gap(Space3).Background(a.palette.Surface).
				Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Text(dc, fmt.Sprintf("%s: %s", l.LoadTestStepDetail, step.Name)).Bold()

				// Timers & SyncTimer row
				if step.Timer.Kind == "" {
					step.Timer.Kind = loadtest.TimerConstant
				}
				delayStr := strconv.Itoa(max(step.Timer.DelayMs, step.ThinkTimeMs))
				rangeStr := strconv.Itoa(step.Timer.RangeMs)
				syncUsersStr := strconv.Itoa(step.Timer.RendezvousUsers)
				syncTimeoutStr := strconv.Itoa(step.Timer.RendezvousTimeoutMs)
				ui.Row(dc.Key("timers")).FillWidth().Gap(Space2).Children(func() {
					ui.Column(dc).Grow(1).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestTimerKind).FontSize(theme.Metrics.FontSizeS).Muted()
						ui.Select(dc, &step.Timer.Kind, loadtest.TimerKinds, a.loadtestTimerLabel).FillWidth()
					})
					ui.Column(dc).Grow(1).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestThinkMs).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(dc, &delayStr, l.LoadTestThinkMs, "0").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(delayStr)); err == nil && n >= 0 {
								step.Timer.DelayMs = n
								step.ThinkTimeMs = n
							}
						}
					})
					ui.Column(dc).Grow(1).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestTimerRange).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(dc, &rangeStr, l.LoadTestTimerRange, "0").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(rangeStr)); err == nil && n >= 0 {
								step.Timer.RangeMs = n
							}
						}
					})
					ui.Column(dc).Grow(1).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestSyncUsers).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(dc, &syncUsersStr, l.LoadTestSyncUsers, "0").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(syncUsersStr)); err == nil && n >= 0 {
								step.Timer.RendezvousUsers = n
							}
						}
					})
					ui.Column(dc).Grow(1).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestSyncTimeout).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(dc, &syncTimeoutStr, l.LoadTestSyncTimeout, "5000").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(syncTimeoutStr)); err == nil && n >= 0 {
								step.Timer.RendezvousTimeoutMs = n
							}
						}
					})
				})

				// Logic Controllers row
				loopStr := strconv.Itoa(step.Flow.LoopCount)
				weightStr := strconv.FormatFloat(step.Flow.Weight, 'f', -1, 64)
				ui.Row(dc.Key("flow")).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Checkbox(dc, &step.Flow.Disabled, l.LoadTestStepDisable)
					ui.Checkbox(dc, &step.Flow.OnceOnly, l.LoadTestOnceOnly)
					ui.Column(dc).Width(Space6 * 4).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestLoopCount).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(dc, &loopStr, l.LoadTestLoopCount, "1").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(loopStr)); err == nil && n >= 0 {
								step.Flow.LoopCount = n
							}
						}
					})
					ui.Column(dc).Width(Space6 * 4).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestWeight).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(dc, &weightStr, l.LoadTestWeight, "100").FillWidth().Changed() {
							if f, err := strconv.ParseFloat(strings.TrimSpace(weightStr), 64); err == nil && f >= 0 {
								step.Flow.Weight = f
							}
						}
					})
					ui.Column(dc).Grow(1).Gap(Space1).Children(func() {
						ui.Text(dc, l.LoadTestCondition).FontSize(theme.Metrics.FontSizeS).Muted()
						ui.TextField(dc, &step.Flow.Condition, l.LoadTestCondition, "{{token}} != \"\"").FillWidth()
					})
				})

				// Assertions editor
				ui.Row(dc.Key("assert-hdr")).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					ui.Text(dc, l.LoadTestAssertions).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
					if ui.Button(dc, l.LoadTestAddAssert).Icon(icons.Plus).Small().Outline().Clicked() {
						dc.After(func() {
							step.Assertions = append(step.Assertions, loadtest.Assertion{
								Kind:     loadtest.AssertStatus,
								Operator: loadtest.OpEquals,
								Expected: "200",
							})
						})
					}
				})
				for ai := range step.Assertions {
					ac := dc.Key(fmt.Sprintf("assert-%d", ai))
					as := &step.Assertions[ai]
					ui.Row(ac).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Select(ac, &as.Kind, loadtest.AssertionKinds, func(k loadtest.AssertionKind) string { return string(k) }).Width(Space6 * 4)
						ui.Select(ac, &as.Operator, loadtest.AssertionOps, func(op loadtest.AssertionOp) string { return string(op) }).Width(Space6 * 4)
						ui.TextField(ac, &as.Field, l.LoadTestAssertField, l.LoadTestAssertField).Width(Space6 * 6)
						ui.TextField(ac, &as.Expected, l.LoadTestAssertVal, l.LoadTestAssertVal).Grow(1)
						ui.Checkbox(ac, &as.Negate, l.LoadTestAssertNot)
						ui.Checkbox(ac, &as.AssumeSuccess, l.LoadTestAssumeOK)
						if ui.Button(ac, a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
							idx := ai
							ac.After(func() {
								step.Assertions = append(step.Assertions[:idx], step.Assertions[idx+1:]...)
							})
						}
					})
				}

				// Extractors editor
				ui.Row(dc.Key("ext-hdr")).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					ui.Text(dc, l.LoadTestExtractors).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
					if ui.Button(dc, l.LoadTestAddExtract).Icon(icons.Plus).Small().Outline().Clicked() {
						dc.After(func() {
							step.Extractors = append(step.Extractors, loadtest.Extractor{
								Name:   "token",
								Kind:   loadtest.ExtractJSON,
								Source: "$.data.token",
							})
						})
					}
				})
				for ei := range step.Extractors {
					ec := dc.Key(fmt.Sprintf("ext-%d", ei))
					ext := &step.Extractors[ei]
					ui.Row(ec).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.TextField(ec, &ext.Name, l.LoadTestExtName, l.LoadTestExtName).Width(Space6 * 5)
						ui.Select(ec, &ext.Kind, loadtest.ExtractorKinds, func(k loadtest.ExtractorKind) string { return string(k) }).Width(Space6 * 4)
						ui.TextField(ec, &ext.Source, l.LoadTestExtSource, l.LoadTestExtSource).Grow(1)
						if ext.Kind == loadtest.ExtractBoundary {
							ui.TextField(ec, &ext.RightBoundary, l.LoadTestExtRight, l.LoadTestExtRight).Width(Space6 * 4)
						}
						ui.TextField(ec, &ext.DefaultValue, l.LoadTestExtDefault, l.LoadTestExtDefault).Width(Space6 * 4)
						if ui.Button(ec, a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
							idx := ei
							ec.After(func() {
								step.Extractors = append(step.Extractors[:idx], step.Extractors[idx+1:]...)
							})
						}
					})
				}
			})
		}
	})
}

func (a *App) loadtestDataAndSLACards(c ui.C, p *loadtest.Plan) {
	s, theme, l := &a.loadtest, c.Theme(), a.S.P3

	// CSV Data Set Config
	studioCard(c.Key("csv-card"), l.LoadTestCSVTitle, icons.FilePlus, func() {
		ui.Row(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
			ui.Checkbox(c, &p.CSVData.Enabled, l.LoadTestCSVEnable)
			if p.CSVData.Enabled {
				ui.Checkbox(c, &p.CSVData.RecycleOnEOF, l.LoadTestCSVRecycle)
				ui.Checkbox(c, &p.CSVData.StopThreadOnEOF, l.LoadTestCSVStopEOF)
				if p.CSVData.ShareMode == "" {
					p.CSVData.ShareMode = loadtest.CSVShareAll
				}
				ui.Choice(c, &p.CSVData.ShareMode, []loadtest.CSVShareMode{loadtest.CSVShareAll, loadtest.CSVShareThread}, func(m loadtest.CSVShareMode) string {
					if m == loadtest.CSVShareThread {
						return l.LoadTestCSVShareVU
					}
					return l.LoadTestCSVShareAll
				})
			}
		})
		if p.CSVData.Enabled {
			ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.TextField(c, &p.CSVData.Path, l.LoadTestCSVPath, l.LoadTestCSVPath).Grow(1)
				if ui.Button(c, l.LoadTestCSVPick).Icon(icons.FolderOpen).Small().Outline().Clicked() {
					c.After(func() {
						paths, err := app.OpenFiles(app.OpenFileOptions{
							Title:   l.LoadTestCSVPick,
							Filters: []app.FileFilter{{Name: "CSV", Pattern: "*.csv"}, {Name: "All", Pattern: "*"}},
						})
						if err == nil && len(paths) > 0 {
							p.CSVData.Path = paths[0]
						}
					})
				}
				ui.TextField(c, &p.CSVData.Variables, l.LoadTestCSVVars, l.LoadTestCSVVars).Width(Space6 * 10)
				ui.TextField(c, &p.CSVData.Delimiter, l.LoadTestCSVDelim, ",").Width(Space6 * 3)
			})
			ui.TextArea(c, &p.CSVData.Inline, l.LoadTestCSVInline, "user,pass\nalice,123\nbob,456").Mono().FillWidth().Height(Space6 * 3)
		}
	})

	// HTTP Request Defaults, Global Headers & Variables
	studioCard(c.Key("defaults-card"), l.LoadTestHTTPDef, icons.Globe, func() {
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestBaseURL).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &p.HTTPDefaults.BaseURL, l.LoadTestBaseURL, "https://api.example.com").FillWidth()
			})
			ui.Column(c).Width(Space6 * 6).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestTimeoutMs).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.timeoutMs, l.LoadTestTimeoutMs, "30000").FillWidth()
			})
		})
		ui.Row(c.Key("hdr-bar")).FillWidth().Items(ui.Center).Children(func() {
			ui.Text(c, l.LoadTestDefHeaders).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
			if ui.Button(c, l.LoadTestAddHeader).Icon(icons.Plus).Small().Outline().Clicked() {
				c.After(func() { p.DefaultHeaders = append(p.DefaultHeaders, model.KV{}) })
			}
		})
		for i := range p.DefaultHeaders {
			hc := c.Key(fmt.Sprintf("dh-%d", i))
			ui.Row(hc).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.TextField(hc, &p.DefaultHeaders[i].Key, a.S.Common.Key, "Header").Width(Space6 * 8)
				ui.TextField(hc, &p.DefaultHeaders[i].Value, a.S.Common.Value, "Value").Grow(1)
				if ui.Button(hc, a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
					idx := i
					hc.After(func() { p.DefaultHeaders = append(p.DefaultHeaders[:idx], p.DefaultHeaders[idx+1:]...) })
				}
			})
		}
		ui.Row(c.Key("var-bar")).FillWidth().Items(ui.Center).Children(func() {
			ui.Text(c, l.LoadTestVariables).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
			if ui.Button(c, l.LoadTestAddVar).Icon(icons.Plus).Small().Outline().Clicked() {
				c.After(func() { p.Variables = append(p.Variables, model.KV{}) })
			}
		})
		for i := range p.Variables {
			vc := c.Key(fmt.Sprintf("pv-%d", i))
			ui.Row(vc).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.TextField(vc, &p.Variables[i].Key, a.S.Common.Key, "name").Width(Space6 * 8)
				ui.TextField(vc, &p.Variables[i].Value, a.S.Common.Value, "value").Grow(1)
				if ui.Button(vc, a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
					idx := i
					vc.After(func() { p.Variables = append(p.Variables[:idx], p.Variables[idx+1:]...) })
				}
			})
		}
	})

	// SLA Thresholds & Apdex card
	studioCard(c.Key("sla-card"), l.LoadTestThresholds, icons.CircleCheck, func() {
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestMaxErrPct).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.maxErrPct, l.LoadTestMaxErrPct, "5").FillWidth()
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestMaxAvgMs).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.maxAvgMs, l.LoadTestMaxAvgMs, "300").FillWidth()
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestMaxP95Ms).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.maxP95Ms, l.LoadTestMaxP95Ms, "500").FillWidth()
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestMaxP99Ms).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.maxP99Ms, l.LoadTestMaxP99Ms, "1000").FillWidth()
			})
		})
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestMinTPS).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.minTPS, l.LoadTestMinTPS, "10").FillWidth()
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestMinApdex).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.minApdex, l.LoadTestMinApdex, "0.85").FillWidth()
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestApdexSat).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.apdexSatMs, l.LoadTestApdexSat, "500").FillWidth()
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, l.LoadTestApdexTol).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(c, &s.apdexTolMs, l.LoadTestApdexTol, "1500").FillWidth()
			})
		})
	})
}

func (a *App) importCollectionIntoLoadPlan(p *loadtest.Plan) {
	cols := a.Svc.Collections.List()
	if len(cols) == 0 {
		return
	}
	col := cols[0]
	if active := a.Active(); active != nil && active.CollectionID != "" {
		if found, ok := a.Svc.Collections.Get(active.CollectionID); ok {
			col = found
		}
	}
	var walk func(items []model.Item)
	added := 0
	walk = func(items []model.Item) {
		for _, item := range items {
			if item.Type == model.ItemFolder {
				walk(item.Items)
				continue
			}
			if item.Request == nil || item.Request.Method == model.MethodGRPC || item.Request.Method == "WS" {
				continue
			}
			req := item.Request.Clone()
			name := item.Name
			if name == "" {
				name = req.Name
			}
			p.Steps = append(p.Steps, loadtest.Step{
				ID:      storage.NewID(),
				Name:    name,
				Request: req,
			})
			added++
		}
	}
	walk(col.Items)
	if added > 0 {
		a.Toast(a.S.P3.LoadTestColImported, fmt.Sprintf("%s (+%d)", col.Name, added), ui.ToastSuccess)
	}
}

func (s *loadtestState) syncTrendChart(rep *loadtest.Report) {
	if rep == nil || (s.trendReport == rep && len(s.trendX) == len(rep.Trend)) {
		return
	}
	s.trendReport = rep
	s.trendVersion++
	s.trendX = s.trendX[:0]
	s.trendOK = s.trendOK[:0]
	s.trendErr = s.trendErr[:0]
	nan := float32(math.NaN())
	for _, tp := range rep.Trend {
		s.trendX = append(s.trendX, float32(tp.Second))
		if tp.ErrorCount > 0 {
			s.trendOK = append(s.trendOK, nan)
			s.trendErr = append(s.trendErr, float32(tp.Requests))
		} else {
			s.trendOK = append(s.trendOK, float32(tp.Requests))
			s.trendErr = append(s.trendErr, nan)
		}
	}
	s.trendValues[0] = s.trendOK
	s.trendValues[1] = s.trendErr
}

func formatTrendSecond(dst []byte, v float32) []byte {
	dst = strconv.AppendInt(dst, int64(v), 10)
	return append(dst, 's')
}

func formatTrendCount(dst []byte, v float32) []byte {
	return strconv.AppendInt(dst, int64(v), 10)
}

func (a *App) loadtestReportView(c ui.C, rep *loadtest.Report) {
	theme, l := c.Theme(), a.S.P3
	m := rep.Metrics

	// Metrics summary strip (including Apdex & Bandwidth)
	ui.Row(c).FillWidth().Gap(Space2).Children(func() {
		a.loadtestMetricCard(c.Key("total"), l.LoadTestTotalReqs, strconv.FormatInt(m.TotalRequests, 10), theme.Foreground)
		a.loadtestMetricCard(c.Key("tps"), l.LoadTestTPS, fmt.Sprintf("%.1f/s", m.TPS), theme.Primary)
		errColor := theme.Foreground
		if m.ErrorCount > 0 {
			errColor = theme.Danger
		}
		a.loadtestMetricCard(c.Key("err"), l.LoadTestErrorRate, fmt.Sprintf("%.1f%% (%d)", m.ErrorRate*100, m.ErrorCount), errColor)
		apdexColor := theme.Success
		if m.Apdex < 0.7 {
			apdexColor = theme.Danger
		} else if m.Apdex < 0.85 {
			apdexColor = a.palette.Warning
		}
		a.loadtestMetricCard(c.Key("apdex"), l.LoadTestApdex, fmt.Sprintf("%.3f", m.Apdex), apdexColor)
		a.loadtestMetricCard(c.Key("avg"), l.LoadTestAvgMs, fmt.Sprintf("%.1f ms", m.AvgMs), theme.Foreground)
		a.loadtestMetricCard(c.Key("p50"), l.LoadTestP50, fmt.Sprintf("%.1f ms", m.P50Ms), theme.Foreground)
		a.loadtestMetricCard(c.Key("p95"), l.LoadTestP95, fmt.Sprintf("%.1f ms", m.P95Ms), theme.Foreground)
		a.loadtestMetricCard(c.Key("p99"), l.LoadTestP99, fmt.Sprintf("%.1f ms", m.P99Ms), theme.Foreground)
	})

	// SLA Thresholds status strip
	if len(rep.Thresholds) > 0 {
		studioCard(c.Key("sla-res"), l.LoadTestThresholds, icons.CircleCheck, func() {
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				for i, tr := range rep.Thresholds {
					tc := c.KeyInt(i)
					col := theme.Success
					icon := icons.CircleCheck
					status := l.LoadTestSLAPass
					if !tr.Passed {
						col = theme.Danger
						icon = icons.CircleX
						status = l.LoadTestSLAFail
					}
					ui.Row(tc).PadX(Space2).PadY(Space1).Gap(Space1).Items(ui.Center).
						Background(a.palette.Surface).Border(1, col).Radius(theme.Metrics.RadiusControl).Children(func() {
						ui.Icon(tc, icon).Size(Space4, Space4).Color(col)
						ui.Text(tc, fmt.Sprintf("%s %s (%s / %s)", status, tr.Metric, tr.Actual, tr.Expected)).FontSize(theme.Metrics.FontSizeS).Color(col).Bold()
					})
				}
			})
		})
	}

	// Trend bar chart using Viva ui/chart
	if len(rep.Trend) > 0 {
		studioCard(c, l.LoadTestTrend, icons.Activity, func() {
			s := &a.loadtest
			s.syncTrendChart(rep)
			s.trendSeries[0] = chart.Series{Key: "ok", Label: l.LoadTestTotalReqs, Color: theme.Primary}
			s.trendSeries[1] = chart.Series{Key: "err", Label: l.LoadTestErrorRate, Color: theme.Danger}
			s.trendChart.Chart = chart.BarChart{
				Series:      s.trendSeries[:],
				X:           s.trendX,
				Values:      s.trendValues[:],
				Stack:       chart.StackStacked,
				Radius:      3,
				XAxis:       chart.Axis{Hidden: true, Format: formatTrendSecond},
				YAxis:       chart.Axis{Hidden: true},
				Grid:        chart.GridNone,
				Legend:      chart.LegendNone,
				ValueFormat: formatTrendCount,
				Label:       l.LoadTestTrend,
				Version:     s.trendVersion,
			}
			ui.Column(c).FillWidth().Children(func() {
				chart.Bar(c, l.LoadTestTrend, &s.trendChart).FillWidth().Height(Space6 * 5)
				ui.Divider(c)
			})
		})
	}

	// JMeter Aggregate Report (Per-Step breakdown)
	if len(rep.StepStats) > 0 {
		studioCard(c.Key("agg-card"), l.LoadTestAggregate, icons.Layers, func() {
			ui.Row(c.Key("agg-hdr")).FillWidth().PadY(Space1).Gap(Space2).Background(a.palette.TableHeader).Children(func() {
				ui.Text(c, l.LoadTestStepName).Grow(1).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, "#").Width(Space6 * 2).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestErrorRate).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestAvgMs).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestP90).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestP95).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestP99).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestTPS).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestRecvKB).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(c, l.LoadTestApdex).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
			})
			for i, sm := range rep.StepStats {
				rc := c.Key(fmt.Sprintf("agg-%d", i))
				errCol := theme.Foreground
				if sm.ErrorCount > 0 {
					errCol = theme.Danger
				}
				ui.Row(rc).FillWidth().PadY(Space1).Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(rc, sm.StepName).Grow(1).Ellipsis().FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, strconv.FormatInt(sm.TotalRequests, 10)).Width(Space6 * 2).FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.1f%%", sm.ErrorRate*100)).Width(Space6 * 3).Color(errCol).FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.1fms", sm.AvgMs)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.1fms", sm.P90Ms)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.1fms", sm.P95Ms)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.1fms", sm.P99Ms)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.1f/s", sm.TPS)).Width(Space6 * 3).Color(theme.Primary).FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.1fKB/s", sm.RecvKBPerSec)).Width(Space6 * 3).Muted().FontSize(theme.Metrics.FontSizeS)
					ui.Text(rc, fmt.Sprintf("%.2f", sm.Apdex)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
				})
			}
		})
	}

	// Top Errors summary
	if len(rep.TopErrors) > 0 {
		studioCard(c.Key("top-err"), l.LoadTestTopErrors, icons.TriangleAlert, func() {
			for i, er := range rep.TopErrors {
				ec := c.Key(fmt.Sprintf("err-%d", i))
				ui.Row(ec).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(ec, strconv.FormatInt(er.Count, 10)).Width(Space6 * 2).Bold().Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
					ui.Text(ec, fmt.Sprintf("%.1f%%", er.Percent)).Width(Space6 * 3).Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
					ui.Text(ec, er.Reason).Grow(1).Ellipsis().Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
				})
			}
		})
	}

	// Result Tree (bounded)
	studioCard(c, l.LoadTestResultTree, icons.ListFilter, func() {
		limit := min(len(rep.ResultTree), 50)
		for i := 0; i < limit; i++ {
			sample := rep.ResultTree[len(rep.ResultTree)-1-i]
			rc := c.KeyInt(i)
			statusColor := a.palette.StatusColor(theme, sample.StatusCode)
			if sample.Error != "" {
				statusColor = theme.Danger
			}
			ui.Row(rc).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.Text(rc, fmt.Sprintf("VU#%d", sample.VUID)).Width(Space6 * 2).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.Text(rc, sample.Method).Width(Space6 * 2).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(rc, sample.StepName).Width(Space6 * 5).Ellipsis().FontSize(theme.Metrics.FontSizeS)
				ui.Text(rc, strconv.Itoa(sample.StatusCode)).Width(Space6 * 2).Color(statusColor).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(rc, fmt.Sprintf("%.1f ms", sample.LatencyMs)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS).Muted()
				if sample.Error != "" {
					ui.Text(rc, sample.Error).Grow(1).Ellipsis().Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
				} else {
					ui.Text(rc, sample.URL).Grow(1).Ellipsis().Muted().FontSize(theme.Metrics.FontSizeS)
				}
			})
		}
	})
}

func (a *App) loadtestMetricCard(c ui.C, label, value string, color ui.Color) {
	theme := c.Theme()
	ui.Column(c).Grow(1).Pad(Space2).Gap(Space1).Background(theme.Card).
		Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Text(c, label).FontSize(theme.Metrics.FontSizeS).Muted().Ellipsis()
		ui.Text(c, value).FontSize(theme.Metrics.FontSizeL).Bold().Color(color).Ellipsis()
	})
}

func (a *App) saveLoadTestReport(format string, rep loadtest.Report) {
	ext := "json"
	filter := app.FileFilter{Name: "JSON", Pattern: "*.json"}
	switch format {
	case "csv":
		ext = "csv"
		filter = app.FileFilter{Name: "CSV", Pattern: "*.csv"}
	case "jtl":
		ext = "jtl"
		filter = app.FileFilter{Name: "JMeter JTL", Pattern: "*.jtl"}
	case "html":
		ext = "html"
		filter = app.FileFilter{Name: "HTML Report", Pattern: "*.html"}
	}
	path, err := app.SaveFile(app.SaveFileOptions{
		Title:            a.S.P3.LoadTestTitle,
		SuggestedName:    "loadtest-report." + ext,
		DefaultExtension: ext,
		Filters:          []app.FileFilter{filter},
	})
	if err != nil || path == "" {
		return
	}
	a.loadtest.exportJob = &loadtestExportWork{path: path, format: format, report: rep}
}

func (a *App) openJMXPlanFile() {
	paths, err := app.OpenFiles(app.OpenFileOptions{
		Title: a.S.P3.LoadTestImportJMX,
		Filters: []app.FileFilter{
			{Name: "JMeter Test Plan", Pattern: "*.jmx"},
			{Name: "XML", Pattern: "*.xml"},
			{Name: "All", Pattern: "*"},
		},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	a.loadtest.importJMXJob = &loadtestImportJMXWork{path: paths[0]}
}

func (a *App) saveJMXPlanFile(plan loadtest.Plan) {
	path, err := app.SaveFile(app.SaveFileOptions{
		Title:            a.S.P3.LoadTestExportJMX,
		SuggestedName:    "test-plan.jmx",
		DefaultExtension: "jmx",
		Filters:          []app.FileFilter{{Name: "JMeter Test Plan", Pattern: "*.jmx"}},
	})
	if err != nil || path == "" {
		return
	}
	a.loadtest.exportJMXJob = &loadtestExportJMXWork{path: path, plan: plan}
}
