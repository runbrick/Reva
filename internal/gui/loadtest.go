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

func (a *App) declareLoadTest() {
	s := &a.loadtest
	if s.runJob != nil {
		if s.runEffect == nil {
			s.runEffect = ui.NewEffectKeyed(runLoadTestWork).Sequential()
		}
		ui.Key("loadtest-run")
		ui.Effect(s.runEffect, s.runJob)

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
			ui.Key("loadtest-wake")
			ui.Effect(s.wakeEffect, s.wakeGen)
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
		ui.Key("loadtest-export")
		ui.Effect(s.exportEffect, s.exportJob)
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
		ui.Key("loadtest-import-jmx")
		ui.Effect(s.importJMXEff, s.importJMXJob)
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
		ui.Key("loadtest-export-jmx")
		ui.Effect(s.exportJMXEff, s.exportJMXJob)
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

func (a *App) loadtestPage() {
	ui.Key("loadtest-page")
	a.ensureLoadTestPlans()
	s, theme, l := &a.loadtest, ui.PageTheme(), a.S.P3
	s.syncFieldsFromSelected()

	ui.Row().Grow(1).MinWidth(0).FillHeight().Children(func() {
		// Left plan list sidebar
		ui.Column().Width(Space6 * 10).Shrink(0).FillHeight().Background(a.palette.Sidebar).Pad(Space3).Gap(Space2).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				ui.Text(l.LoadTestTitle).FontSize(theme.Metrics.FontSizeL).Bold().Grow(1)
				if ui.Button(l.LoadTestNewPlan).Icon(icons.Plus).Small().Outline().Clicked() {
					ui.After(func() {
						s.applyFieldsToSelected()
						p := loadtest.DefaultPlan(fmt.Sprintf("%s %d", l.LoadTestTitle, len(s.plans)+1))
						s.plans = append(s.plans, p)
						s.selected = len(s.plans) - 1
						s.syncedPlanID = ""
						s.syncFieldsFromSelected()
					})
				}
			})
			ui.Row().FillWidth().Gap(Space1).Children(func() {
				if ui.Button(l.LoadTestImportJMX).Icon(icons.Upload).Small().Outline().Grow(1).Disabled(s.importJMXJob != nil).Clicked() {
					ui.After(func() { a.openJMXPlanFile() })
				}
				if ui.Button(l.LoadTestExportJMX).Icon(icons.CodeXml).Small().Outline().Grow(1).Disabled(s.exportJMXJob != nil || s.currentPlan() == nil).Clicked() {
					ui.After(func() {
						s.applyFieldsToSelected()
						if p := s.currentPlan(); p != nil {
							a.saveJMXPlanFile(p.Clone())
						}
					})
				}
			})
			ui.Divider()
			ui.Scroll().Grow(1).FillWidth().Scrollbars().Children(func() {
				ui.Column().FillWidth().Gap(Space1).Children(func() {
					for i, p := range s.plans {
						ui.KeyInt(i)
						selected := i == s.selected
						bg := a.palette.Sidebar
						fg := theme.Foreground
						if selected {
							bg = a.palette.RailActive
							fg = theme.Primary
						}
						ui.Row().FillWidth().Items(ui.Center).Gap(Space1).Children(func() {
							ui.Key("sel")
							item := ui.Row().Grow(1).MinWidth(0).Height(theme.Metrics.ControlHeight).PadX(Space2).Items(ui.Center).
								Radius(theme.Metrics.RadiusControl).Background(bg).
								HitWith(ui.ID(), p.Name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).
								Hover(ui.Look{}.Background(theme.Hover)).Children(func() {
								ui.Icon(icons.Activity).Size(Space4, Space4).Color(fg)
								ui.Text(p.Name).PadLeft(Space2).Grow(1).Ellipsis().Color(fg)
							})
							if item.Clicked() {
								idx := i
								ui.After(func() {
									s.applyFieldsToSelected()
									s.selected = idx
									s.syncedPlanID = ""
									s.syncFieldsFromSelected()
								})
							}
							if len(s.plans) > 1 {
								ui.Key("del")
								if ui.Button(l.LoadTestDeletePlan).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
									idx := i
									ui.After(func() {
										s.plans = append(s.plans[:idx], s.plans[idx+1:]...)
										if s.selected >= len(s.plans) {
											s.selected = len(s.plans) - 1
										}
										s.syncedPlanID = ""
										s.syncFieldsFromSelected()
									})
								}
							}
						})
					}
				})
			})
		})
		ui.Divider().Vertical()

		// Main workbench: config + live/final metrics + aggregate report + trend chart + result tree
		p := s.currentPlan()
		if p == nil {
			return
		}
		busy := s.runJob != nil
		ui.Scroll().Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
			ui.Column().FillWidth().Pad(Space4).Gap(Space3).Children(func() {
				// Toolbar
				ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					ui.TextField(&p.Name, l.LoadTestPlanName, l.LoadTestPlanName).Grow(1)
					if !busy {
						if ui.Button(l.LoadTestRun).Icon(icons.Play).Clicked() {
							ui.After(func() {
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
						if ui.Button(l.LoadTestStop).Danger().Clicked() {
							ui.After(func() {
								if s.runJob != nil && s.runJob.progress != nil {
									s.runJob.progress.close()
								}
								s.runJob = nil
							})
						}
					}
					if ui.Button(l.LoadTestSavePlan).Icon(icons.Save).Outline().Clicked() {
						ui.After(func() {
							s.applyFieldsToSelected()
							if err := loadtest.SaveConfig("", s.plans); err != nil {
								a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
							} else {
								a.Toast(l.LoadTestSaved, "", ui.ToastSuccess)
							}
						})
					}
					if ui.Button(l.LoadTestExportJSON).Icon(icons.Download).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						ui.After(func() { a.saveLoadTestReport("json", rep) })
					}
					if ui.Button(l.LoadTestExportCSV).Icon(icons.Download).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						ui.After(func() { a.saveLoadTestReport("csv", rep) })
					}
					if ui.Button(l.LoadTestExportJTL).Icon(icons.Download).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						ui.After(func() { a.saveLoadTestReport("jtl", rep) })
					}
					if ui.Button(l.LoadTestExportHTML).Icon(icons.Globe).Outline().Small().Disabled(s.report == nil || s.exportJob != nil).Clicked() {
						rep := *s.report
						ui.After(func() { a.saveLoadTestReport("html", rep) })
					}
				})

				if busy {
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Spinner()
						ui.Text(l.LoadTestRunning).Muted()
					})
				}
				if s.lastErr != "" {
					ui.Wrap(s.lastErr).FillWidth().Color(theme.Danger)
				}

				// Thread group configuration card
				studioCard(l.LoadTestMode, icons.Timer, func() {
					ui.Row().FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
						ui.Choice(&p.ThreadGroup.Mode, loadtest.LoadModes, a.loadtestModeLabel)
						ui.Spacer()
						ui.Checkbox(&p.CookieManager.Enabled, l.LoadTestCookieMgr)
						if p.CookieManager.Enabled {
							ui.Checkbox(&p.CookieManager.ClearEachIteration, l.LoadTestCookieClear)
						}
					})
					ui.Row().FillWidth().Gap(Space2).Children(func() {
						ui.Column().Grow(1).Gap(Space1).Children(func() {
							ui.Text(l.LoadTestConcurrency).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(&s.concurrency, l.LoadTestConcurrency, "5").FillWidth()
						})
						ui.Column().Grow(1).Gap(Space1).Children(func() {
							ui.Text(l.LoadTestDurationMs).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(&s.durationMs, l.LoadTestDurationMs, "5000").FillWidth()
						})
						ui.Column().Grow(1).Gap(Space1).Children(func() {
							ui.Text(l.LoadTestIterations).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(&s.iterations, l.LoadTestIterations, "0").FillWidth()
						})
						ui.Column().Grow(1).Gap(Space1).Children(func() {
							ui.Text(l.LoadTestTargetTPS).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(&s.targetTPS, l.LoadTestTargetTPS, "0").FillWidth()
						})
						ui.Column().Grow(1).Gap(Space1).Children(func() {
							ui.Text(l.LoadTestOnError).FontSize(theme.Metrics.FontSizeS).Muted()
							if p.ThreadGroup.OnSampleError == "" {
								p.ThreadGroup.OnSampleError = loadtest.OnErrorContinue
							}
							ui.Select(&p.ThreadGroup.OnSampleError, loadtest.SampleErrorActions, a.loadtestOnErrorLabel).FillWidth()
						})
					})
					if p.ThreadGroup.Mode != loadtest.ModeFixed {
						ui.Row().FillWidth().Gap(Space2).Children(func() {
							switch p.ThreadGroup.Mode {
							case loadtest.ModeRampUp:
								ui.Column().Grow(1).Gap(Space1).Children(func() {
									ui.Text(l.LoadTestRampUpMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(&s.rampUpMs, l.LoadTestRampUpMs, "2000").FillWidth()
								})
							case loadtest.ModeStairs:
								ui.Column().Grow(1).Gap(Space1).Children(func() {
									ui.Text(l.LoadTestStairSteps).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(&s.stairSteps, l.LoadTestStairSteps, "3").FillWidth()
								})
								ui.Column().Grow(1).Gap(Space1).Children(func() {
									ui.Text(l.LoadTestStairHoldMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(&s.stairHoldMs, l.LoadTestStairHoldMs, "1500").FillWidth()
								})
							case loadtest.ModeSpike:
								ui.Column().Grow(1).Gap(Space1).Children(func() {
									ui.Text(l.LoadTestSpikeBase).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(&s.spikeBase, l.LoadTestSpikeBase, "2").FillWidth()
								})
								ui.Column().Grow(1).Gap(Space1).Children(func() {
									ui.Text(l.LoadTestSpikePeak).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(&s.spikePeak, l.LoadTestSpikePeak, "10").FillWidth()
								})
								ui.Column().Grow(1).Gap(Space1).Children(func() {
									ui.Text(l.LoadTestSpikeAtMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(&s.spikeAtMs, l.LoadTestSpikeAtMs, "1500").FillWidth()
								})
								ui.Column().Grow(1).Gap(Space1).Children(func() {
									ui.Text(l.LoadTestSpikeDurMs).FontSize(theme.Metrics.FontSizeS).Muted()
									ui.TextField(&s.spikeDurMs, l.LoadTestSpikeDurMs, "2000").FillWidth()
								})
							}
						})
					}
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Column().Width(Space6 * 6).Gap(Space1).Children(func() {
							ui.Text(l.LoadTestStartupMs).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(&s.startupMs, l.LoadTestStartupMs, "0").FillWidth()
						})
						ui.Column().Grow(1).Gap(Space1).Children(func() {
							ui.Text(l.LoadTestWorkers).FontSize(theme.Metrics.FontSizeS).Muted()
							ui.TextField(&s.workersInput, l.LoadTestWorkers, l.LoadTestWorkersHint).FillWidth()
						})
					})
				})

				// Configuration Tabs: Steps & Assertions | CSV Data / Defaults / SLA
				ui.Tabs(&s.configTab, []int{0, 1}, func(tab int) string {
					if tab == 1 {
						return l.LoadTestTabData
					}
					return l.LoadTestTabSteps
				})

				if s.configTab == 0 {
					a.loadtestStepsCard(p)
				} else {
					a.loadtestDataAndSLACards(p)
				}

				// Report & Trend Visualization
				if s.report == nil {
					ui.Wrap(l.LoadTestNoResults).Muted()
				} else {
					a.loadtestReportView(s.report)
				}
			})
		})
	})
}

func (a *App) loadtestStepsCard(p *loadtest.Plan) {
	s, theme, l := &a.loadtest, ui.PageTheme(), a.S.P3
	studioCard(l.LoadTestSteps, icons.Layers, func() {
		ui.Row().FillWidth().Gap(Space2).Children(func() {
			if ui.Button(l.LoadTestAddStep).Icon(icons.Plus).Small().Outline().Clicked() {
				ui.After(func() {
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
			if ui.Button(l.LoadTestImportTab).Icon(icons.Copy).Small().Outline().Clicked() {
				ui.After(func() {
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
			if ui.Button(l.LoadTestImportCol).Icon(icons.FolderOpen).Small().Outline().Clicked() {
				ui.After(func() { a.importCollectionIntoLoadPlan(p) })
			}
		})
		for i := range p.Steps {
			ui.KeyInt(i)
			step := &p.Steps[i]
			isSel := s.stepDetail && s.selectedStep == i
			ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.Select(&step.Request.Method, model.Methods, requestMethodLabel).Width(Space6 * 4)
				ui.TextField(&step.Name, l.LoadTestStepName, l.LoadTestStepName).Width(Space6 * 6)
				ui.TextField(&step.Request.URL, l.LoadTestStepURL, "http://127.0.0.1:8080/api").Grow(1)
				badgeCount := len(step.Assertions) + len(step.Extractors)
				cfgLabel := l.LoadTestStepDetail
				if badgeCount > 0 {
					cfgLabel = fmt.Sprintf("%s (%d)", l.LoadTestStepDetail, badgeCount)
				}
				ui.Key("cfg")
				cfgBtn := ui.Button(cfgLabel).Icon(icons.Settings).Small()
				if !isSel {
					cfgBtn.Outline()
				}
				if cfgBtn.Clicked() {
					idx := i
					ui.After(func() {
						if s.stepDetail && s.selectedStep == idx {
							s.stepDetail = false
						} else {
							s.selectedStep = idx
							s.stepDetail = true
						}
					})
				}
				if len(p.Steps) > 1 && ui.Button(a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Clicked() {
					idx := i
					ui.After(func() {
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
			ui.Divider()
			ui.Key(fmt.Sprintf("step-detail-%d", s.selectedStep))
			ui.Column().FillWidth().Pad(Space3).Gap(Space3).Background(a.palette.Surface).
				Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Text(fmt.Sprintf("%s: %s", l.LoadTestStepDetail, step.Name)).Bold()

				// Timers & SyncTimer row
				if step.Timer.Kind == "" {
					step.Timer.Kind = loadtest.TimerConstant
				}
				delayStr := strconv.Itoa(max(step.Timer.DelayMs, step.ThinkTimeMs))
				rangeStr := strconv.Itoa(step.Timer.RangeMs)
				syncUsersStr := strconv.Itoa(step.Timer.RendezvousUsers)
				syncTimeoutStr := strconv.Itoa(step.Timer.RendezvousTimeoutMs)
				ui.Key("timers")
				ui.Row().FillWidth().Gap(Space2).Children(func() {
					ui.Column().Grow(1).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestTimerKind).FontSize(theme.Metrics.FontSizeS).Muted()
						ui.Select(&step.Timer.Kind, loadtest.TimerKinds, a.loadtestTimerLabel).FillWidth()
					})
					ui.Column().Grow(1).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestThinkMs).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(&delayStr, l.LoadTestThinkMs, "0").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(delayStr)); err == nil && n >= 0 {
								step.Timer.DelayMs = n
								step.ThinkTimeMs = n
							}
						}
					})
					ui.Column().Grow(1).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestTimerRange).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(&rangeStr, l.LoadTestTimerRange, "0").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(rangeStr)); err == nil && n >= 0 {
								step.Timer.RangeMs = n
							}
						}
					})
					ui.Column().Grow(1).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestSyncUsers).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(&syncUsersStr, l.LoadTestSyncUsers, "0").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(syncUsersStr)); err == nil && n >= 0 {
								step.Timer.RendezvousUsers = n
							}
						}
					})
					ui.Column().Grow(1).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestSyncTimeout).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(&syncTimeoutStr, l.LoadTestSyncTimeout, "5000").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(syncTimeoutStr)); err == nil && n >= 0 {
								step.Timer.RendezvousTimeoutMs = n
							}
						}
					})
				})

				// Logic Controllers row
				loopStr := strconv.Itoa(step.Flow.LoopCount)
				weightStr := strconv.FormatFloat(step.Flow.Weight, 'f', -1, 64)
				ui.Key("flow")
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Checkbox(&step.Flow.Disabled, l.LoadTestStepDisable)
					ui.Checkbox(&step.Flow.OnceOnly, l.LoadTestOnceOnly)
					ui.Column().Width(Space6 * 4).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestLoopCount).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(&loopStr, l.LoadTestLoopCount, "1").FillWidth().Changed() {
							if n, err := strconv.Atoi(strings.TrimSpace(loopStr)); err == nil && n >= 0 {
								step.Flow.LoopCount = n
							}
						}
					})
					ui.Column().Width(Space6 * 4).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestWeight).FontSize(theme.Metrics.FontSizeS).Muted()
						if ui.TextField(&weightStr, l.LoadTestWeight, "100").FillWidth().Changed() {
							if f, err := strconv.ParseFloat(strings.TrimSpace(weightStr), 64); err == nil && f >= 0 {
								step.Flow.Weight = f
							}
						}
					})
					ui.Column().Grow(1).Gap(Space1).Children(func() {
						ui.Text(l.LoadTestCondition).FontSize(theme.Metrics.FontSizeS).Muted()
						ui.TextField(&step.Flow.Condition, l.LoadTestCondition, "{{token}} != \"\"").FillWidth()
					})
				})

				// Assertions editor
				ui.Key("assert-hdr")
				ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					ui.Text(l.LoadTestAssertions).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
					if ui.Button(l.LoadTestAddAssert).Icon(icons.Plus).Small().Outline().Clicked() {
						ui.After(func() {
							step.Assertions = append(step.Assertions, loadtest.Assertion{
								Kind:     loadtest.AssertStatus,
								Operator: loadtest.OpEquals,
								Expected: "200",
							})
						})
					}
				})
				for ai := range step.Assertions {
					ui.Key(fmt.Sprintf("assert-%d", ai))
					as := &step.Assertions[ai]
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Select(&as.Kind, loadtest.AssertionKinds, func(k loadtest.AssertionKind) string { return string(k) }).Width(Space6 * 4)
						ui.Select(&as.Operator, loadtest.AssertionOps, func(op loadtest.AssertionOp) string { return string(op) }).Width(Space6 * 4)
						ui.TextField(&as.Field, l.LoadTestAssertField, l.LoadTestAssertField).Width(Space6 * 6)
						ui.TextField(&as.Expected, l.LoadTestAssertVal, l.LoadTestAssertVal).Grow(1)
						ui.Checkbox(&as.Negate, l.LoadTestAssertNot)
						ui.Checkbox(&as.AssumeSuccess, l.LoadTestAssumeOK)
						if ui.Button(a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
							idx := ai
							ui.After(func() {
								step.Assertions = append(step.Assertions[:idx], step.Assertions[idx+1:]...)
							})
						}
					})
				}

				// Extractors editor
				ui.Key("ext-hdr")
				ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					ui.Text(l.LoadTestExtractors).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
					if ui.Button(l.LoadTestAddExtract).Icon(icons.Plus).Small().Outline().Clicked() {
						ui.After(func() {
							step.Extractors = append(step.Extractors, loadtest.Extractor{
								Name:   "token",
								Kind:   loadtest.ExtractJSON,
								Source: "$.data.token",
							})
						})
					}
				})
				for ei := range step.Extractors {
					ui.Key(fmt.Sprintf("ext-%d", ei))
					ext := &step.Extractors[ei]
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.TextField(&ext.Name, l.LoadTestExtName, l.LoadTestExtName).Width(Space6 * 5)
						ui.Select(&ext.Kind, loadtest.ExtractorKinds, func(k loadtest.ExtractorKind) string { return string(k) }).Width(Space6 * 4)
						ui.TextField(&ext.Source, l.LoadTestExtSource, l.LoadTestExtSource).Grow(1)
						if ext.Kind == loadtest.ExtractBoundary {
							ui.TextField(&ext.RightBoundary, l.LoadTestExtRight, l.LoadTestExtRight).Width(Space6 * 4)
						}
						ui.TextField(&ext.DefaultValue, l.LoadTestExtDefault, l.LoadTestExtDefault).Width(Space6 * 4)
						if ui.Button(a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
							idx := ei
							ui.After(func() {
								step.Extractors = append(step.Extractors[:idx], step.Extractors[idx+1:]...)
							})
						}
					})
				}
			})
		}
	})
}

func (a *App) loadtestDataAndSLACards(p *loadtest.Plan) {
	s, theme, l := &a.loadtest, ui.PageTheme(), a.S.P3

	// CSV Data Set Config
	ui.Key("csv-card")
	studioCard(l.LoadTestCSVTitle, icons.FilePlus, func() {
		ui.Row().FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
			ui.Checkbox(&p.CSVData.Enabled, l.LoadTestCSVEnable)
			if p.CSVData.Enabled {
				ui.Checkbox(&p.CSVData.RecycleOnEOF, l.LoadTestCSVRecycle)
				ui.Checkbox(&p.CSVData.StopThreadOnEOF, l.LoadTestCSVStopEOF)
				if p.CSVData.ShareMode == "" {
					p.CSVData.ShareMode = loadtest.CSVShareAll
				}
				ui.Choice(&p.CSVData.ShareMode, []loadtest.CSVShareMode{loadtest.CSVShareAll, loadtest.CSVShareThread}, func(m loadtest.CSVShareMode) string {
					if m == loadtest.CSVShareThread {
						return l.LoadTestCSVShareVU
					}
					return l.LoadTestCSVShareAll
				})
			}
		})
		if p.CSVData.Enabled {
			ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.TextField(&p.CSVData.Path, l.LoadTestCSVPath, l.LoadTestCSVPath).Grow(1)
				if ui.Button(l.LoadTestCSVPick).Icon(icons.FolderOpen).Small().Outline().Clicked() {
					ui.After(func() {
						paths, err := app.OpenFiles(app.OpenFileOptions{
							Title:   l.LoadTestCSVPick,
							Filters: []app.FileFilter{{Name: "CSV", Pattern: "*.csv"}, {Name: "All", Pattern: "*"}},
						})
						if err == nil && len(paths) > 0 {
							p.CSVData.Path = paths[0]
						}
					})
				}
				ui.TextField(&p.CSVData.Variables, l.LoadTestCSVVars, l.LoadTestCSVVars).Width(Space6 * 10)
				ui.TextField(&p.CSVData.Delimiter, l.LoadTestCSVDelim, ",").Width(Space6 * 3)
			})
			ui.TextArea(&p.CSVData.Inline, l.LoadTestCSVInline, "user,pass\nalice,123\nbob,456").Mono().FillWidth().Height(Space6 * 3)
		}
	})

	// HTTP Request Defaults, Global Headers & Variables
	ui.Key("defaults-card")
	studioCard(l.LoadTestHTTPDef, icons.Globe, func() {
		ui.Row().FillWidth().Gap(Space2).Children(func() {
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestBaseURL).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&p.HTTPDefaults.BaseURL, l.LoadTestBaseURL, "https://api.example.com").FillWidth()
			})
			ui.Column().Width(Space6 * 6).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestTimeoutMs).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.timeoutMs, l.LoadTestTimeoutMs, "30000").FillWidth()
			})
		})
		ui.Key("hdr-bar")
		ui.Row().FillWidth().Items(ui.Center).Children(func() {
			ui.Text(l.LoadTestDefHeaders).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
			if ui.Button(l.LoadTestAddHeader).Icon(icons.Plus).Small().Outline().Clicked() {
				ui.After(func() { p.DefaultHeaders = append(p.DefaultHeaders, model.KV{}) })
			}
		})
		for i := range p.DefaultHeaders {
			ui.Key(fmt.Sprintf("dh-%d", i))
			ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.TextField(&p.DefaultHeaders[i].Key, a.S.Common.Key, "Header").Width(Space6 * 8)
				ui.TextField(&p.DefaultHeaders[i].Value, a.S.Common.Value, "Value").Grow(1)
				if ui.Button(a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
					idx := i
					ui.After(func() { p.DefaultHeaders = append(p.DefaultHeaders[:idx], p.DefaultHeaders[idx+1:]...) })
				}
			})
		}
		ui.Key("var-bar")
		ui.Row().FillWidth().Items(ui.Center).Children(func() {
			ui.Text(l.LoadTestVariables).Bold().FontSize(theme.Metrics.FontSizeS).Grow(1)
			if ui.Button(l.LoadTestAddVar).Icon(icons.Plus).Small().Outline().Clicked() {
				ui.After(func() { p.Variables = append(p.Variables, model.KV{}) })
			}
		})
		for i := range p.Variables {
			ui.Key(fmt.Sprintf("pv-%d", i))
			ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.TextField(&p.Variables[i].Key, a.S.Common.Key, "name").Width(Space6 * 8)
				ui.TextField(&p.Variables[i].Value, a.S.Common.Value, "value").Grow(1)
				if ui.Button(a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Small().Clicked() {
					idx := i
					ui.After(func() { p.Variables = append(p.Variables[:idx], p.Variables[idx+1:]...) })
				}
			})
		}
	})

	// SLA Thresholds & Apdex card
	ui.Key("sla-card")
	studioCard(l.LoadTestThresholds, icons.CircleCheck, func() {
		ui.Row().FillWidth().Gap(Space2).Children(func() {
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestMaxErrPct).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.maxErrPct, l.LoadTestMaxErrPct, "5").FillWidth()
			})
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestMaxAvgMs).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.maxAvgMs, l.LoadTestMaxAvgMs, "300").FillWidth()
			})
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestMaxP95Ms).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.maxP95Ms, l.LoadTestMaxP95Ms, "500").FillWidth()
			})
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestMaxP99Ms).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.maxP99Ms, l.LoadTestMaxP99Ms, "1000").FillWidth()
			})
		})
		ui.Row().FillWidth().Gap(Space2).Children(func() {
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestMinTPS).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.minTPS, l.LoadTestMinTPS, "10").FillWidth()
			})
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestMinApdex).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.minApdex, l.LoadTestMinApdex, "0.85").FillWidth()
			})
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestApdexSat).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.apdexSatMs, l.LoadTestApdexSat, "500").FillWidth()
			})
			ui.Column().Grow(1).Gap(Space1).Children(func() {
				ui.Text(l.LoadTestApdexTol).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.TextField(&s.apdexTolMs, l.LoadTestApdexTol, "1500").FillWidth()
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

func (a *App) loadtestReportView(rep *loadtest.Report) {
	theme, l := ui.PageTheme(), a.S.P3
	m := rep.Metrics

	// Metrics summary strip (including Apdex & Bandwidth)
	ui.Row().FillWidth().Gap(Space2).Children(func() {
		ui.Key("total")
		a.loadtestMetricCard(l.LoadTestTotalReqs, strconv.FormatInt(m.TotalRequests, 10), theme.Foreground)
		ui.Key("tps")
		a.loadtestMetricCard(l.LoadTestTPS, fmt.Sprintf("%.1f/s", m.TPS), theme.Primary)
		errColor := theme.Foreground
		if m.ErrorCount > 0 {
			errColor = theme.Danger
		}
		ui.Key("err")
		a.loadtestMetricCard(l.LoadTestErrorRate, fmt.Sprintf("%.1f%% (%d)", m.ErrorRate*100, m.ErrorCount), errColor)
		apdexColor := theme.Success
		if m.Apdex < 0.7 {
			apdexColor = theme.Danger
		} else if m.Apdex < 0.85 {
			apdexColor = a.palette.Warning
		}
		ui.Key("apdex")
		a.loadtestMetricCard(l.LoadTestApdex, fmt.Sprintf("%.3f", m.Apdex), apdexColor)
		ui.Key("avg")
		a.loadtestMetricCard(l.LoadTestAvgMs, fmt.Sprintf("%.1f ms", m.AvgMs), theme.Foreground)
		ui.Key("p50")
		a.loadtestMetricCard(l.LoadTestP50, fmt.Sprintf("%.1f ms", m.P50Ms), theme.Foreground)
		ui.Key("p95")
		a.loadtestMetricCard(l.LoadTestP95, fmt.Sprintf("%.1f ms", m.P95Ms), theme.Foreground)
		ui.Key("p99")
		a.loadtestMetricCard(l.LoadTestP99, fmt.Sprintf("%.1f ms", m.P99Ms), theme.Foreground)
	})

	// SLA Thresholds status strip
	if len(rep.Thresholds) > 0 {
		ui.Key("sla-res")
		studioCard(l.LoadTestThresholds, icons.CircleCheck, func() {
			ui.Row().FillWidth().Gap(Space2).Children(func() {
				for i, tr := range rep.Thresholds {
					ui.KeyInt(i)
					col := theme.Success
					icon := icons.CircleCheck
					status := l.LoadTestSLAPass
					if !tr.Passed {
						col = theme.Danger
						icon = icons.CircleX
						status = l.LoadTestSLAFail
					}
					ui.Row().PadX(Space2).PadY(Space1).Gap(Space1).Items(ui.Center).
						Background(a.palette.Surface).Border(1, col).Radius(theme.Metrics.RadiusControl).Children(func() {
						ui.Icon(icon).Size(Space4, Space4).Color(col)
						ui.Text(fmt.Sprintf("%s %s (%s / %s)", status, tr.Metric, tr.Actual, tr.Expected)).FontSize(theme.Metrics.FontSizeS).Color(col).Bold()
					})
				}
			})
		})
	}

	// Trend bar chart using Viva ui/chart
	if len(rep.Trend) > 0 {
		studioCard(l.LoadTestTrend, icons.Activity, func() {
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
			ui.Column().FillWidth().Children(func() {
				chart.Bar(l.LoadTestTrend, &s.trendChart).FillWidth().Height(Space6 * 5)
				ui.Divider()
			})
		})
	}

	// JMeter Aggregate Report (Per-Step breakdown)
	if len(rep.StepStats) > 0 {
		ui.Key("agg-card")
		studioCard(l.LoadTestAggregate, icons.Layers, func() {
			ui.Key("agg-hdr")
			ui.Row().FillWidth().PadY(Space1).Gap(Space2).Background(a.palette.TableHeader).Children(func() {
				ui.Text(l.LoadTestStepName).Grow(1).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text("#").Width(Space6 * 2).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestErrorRate).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestAvgMs).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestP90).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestP95).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestP99).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestTPS).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestRecvKB).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(l.LoadTestApdex).Width(Space6 * 3).Bold().FontSize(theme.Metrics.FontSizeS)
			})
			for i, sm := range rep.StepStats {
				ui.Key(fmt.Sprintf("agg-%d", i))
				errCol := theme.Foreground
				if sm.ErrorCount > 0 {
					errCol = theme.Danger
				}
				ui.Row().FillWidth().PadY(Space1).Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(sm.StepName).Grow(1).Ellipsis().FontSize(theme.Metrics.FontSizeS)
					ui.Text(strconv.FormatInt(sm.TotalRequests, 10)).Width(Space6 * 2).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1f%%", sm.ErrorRate*100)).Width(Space6 * 3).Color(errCol).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1fms", sm.AvgMs)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1fms", sm.P90Ms)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1fms", sm.P95Ms)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1fms", sm.P99Ms)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1f/s", sm.TPS)).Width(Space6 * 3).Color(theme.Primary).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1fKB/s", sm.RecvKBPerSec)).Width(Space6 * 3).Muted().FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.2f", sm.Apdex)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS)
				})
			}
		})
	}

	// Top Errors summary
	if len(rep.TopErrors) > 0 {
		ui.Key("top-err")
		studioCard(l.LoadTestTopErrors, icons.TriangleAlert, func() {
			for i, er := range rep.TopErrors {
				ui.Key(fmt.Sprintf("err-%d", i))
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(strconv.FormatInt(er.Count, 10)).Width(Space6 * 2).Bold().Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
					ui.Text(fmt.Sprintf("%.1f%%", er.Percent)).Width(Space6 * 3).Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
					ui.Text(er.Reason).Grow(1).Ellipsis().Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
				})
			}
		})
	}

	// Result Tree (bounded)
	studioCard(l.LoadTestResultTree, icons.ListFilter, func() {
		limit := min(len(rep.ResultTree), 50)
		for i := 0; i < limit; i++ {
			sample := rep.ResultTree[len(rep.ResultTree)-1-i]
			ui.KeyInt(i)
			statusColor := a.palette.StatusColor(theme, sample.StatusCode)
			if sample.Error != "" {
				statusColor = theme.Danger
			}
			ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.Text(fmt.Sprintf("VU#%d", sample.VUID)).Width(Space6 * 2).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.Text(sample.Method).Width(Space6 * 2).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(sample.StepName).Width(Space6 * 5).Ellipsis().FontSize(theme.Metrics.FontSizeS)
				ui.Text(strconv.Itoa(sample.StatusCode)).Width(Space6 * 2).Color(statusColor).Bold().FontSize(theme.Metrics.FontSizeS)
				ui.Text(fmt.Sprintf("%.1f ms", sample.LatencyMs)).Width(Space6 * 3).FontSize(theme.Metrics.FontSizeS).Muted()
				if sample.Error != "" {
					ui.Text(sample.Error).Grow(1).Ellipsis().Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
				} else {
					ui.Text(sample.URL).Grow(1).Ellipsis().Muted().FontSize(theme.Metrics.FontSizeS)
				}
			})
		}
	})
}

func (a *App) loadtestMetricCard(label, value string, color ui.Color) {
	theme := ui.PageTheme()
	ui.Column().Grow(1).Pad(Space2).Gap(Space1).Background(theme.Card).
		Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Text(label).FontSize(theme.Metrics.FontSizeS).Muted().Ellipsis()
		ui.Text(value).FontSize(theme.Metrics.FontSizeL).Bold().Color(color).Ellipsis()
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
