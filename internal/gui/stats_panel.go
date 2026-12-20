package gui

import (
	"fmt"
	"strconv"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/stats"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func (a *App) statsView() {
	p := a.ensureP1()
	s := &a.S.P1
	theme := ui.PageTheme()
	summary := stats.Compute(a.Svc.History.List(), p.netlog.List())

	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Text(s.StatsTitle).Bold()
		ui.Spacer()
		if ui.Button(s.StatsExportJSON).Icon(icons.Copy).Small().Outline().Disabled(summary.Total == 0).Clicked() {
			ui.After(func() {
				raw, err := stats.ExportJSON(summary)
				if err != nil {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					return
				}
				if err := app.SetClipboardText(string(raw)); err != nil {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					return
				}
				a.Toast(s.StatsExportCopied, "", ui.ToastSuccess)
			})
		}
		if ui.Button(s.StatsExportCSV).Icon(icons.Download).Small().Outline().Disabled(summary.Total == 0).Clicked() {
			ui.After(func() {
				csvText, err := stats.ExportCSV(summary)
				if err != nil {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					return
				}
				if err := app.SetClipboardText(csvText); err != nil {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					return
				}
				a.Toast(s.StatsExportCopied, "", ui.ToastSuccess)
			})
		}
	})

	if summary.Total == 0 {
		ui.Column().FillWidth().Grow(1).Center().Gap(Space3).Children(func() {
			ui.Icon(icons.Activity).Size(2*Space6, 2*Space6).Color(theme.MutedForeground)
			ui.Paragraph(s.StatsEmpty, 0).Muted()
		})
		return
	}

	ui.Scroll().FillWidth().Grow(1).Scrollbars().Children(func() {
		ui.Column().FillWidth().Gap(Space4).Children(func() {
			// KPI cards row
			ui.Row().FillWidth().Gap(Space3).Children(func() {
				ui.Key("kpi-total")
				statsMetricCard(s.StatsTotal, strconv.Itoa(summary.Total), theme.Foreground)
				ui.Key("kpi-rate")
				statsMetricCard(s.StatsSuccessRate, fmt.Sprintf("%.1f%%", summary.SuccessRate), theme.Success)
				ui.Key("kpi-avg")
				statsMetricCard(s.StatsAvgLatency, fmt.Sprintf("%.1f ms", summary.AvgMs), theme.Primary)
				ui.Key("kpi-p95")
				statsMetricCard(s.StatsP95, fmt.Sprintf("%.1f ms", summary.P95Ms), theme.Primary)
				ui.Key("kpi-size")
				statsMetricCard(s.StatsTotalSize, formatStatsBytes(summary.TotalBytes), theme.Foreground)
			})

			// Status distribution & latency percentiles
			ui.Row().FillWidth().Gap(Space4).Children(func() {
				ui.Column().Basis(0).Grow(1).MinWidth(0).Children(func() {
					studioCard(s.StatsStatusDist, icons.Layers, func() {
						studioDetail("2xx", strconv.Itoa(summary.Success2xx))
						studioDetail("3xx", strconv.Itoa(summary.Redirect3xx))
						studioDetail("4xx", strconv.Itoa(summary.Client4xx))
						studioDetail("5xx", strconv.Itoa(summary.Server5xx))
						studioDetail(a.S.History.Error, strconv.Itoa(summary.NetworkErr))
					})
				})
				ui.Column().Basis(0).Grow(1).MinWidth(0).Children(func() {
					studioCard(s.StatsLatencyDist, icons.Timer, func() {
						studioDetail(s.StatsMinMax, fmt.Sprintf("%.1f / %.1f ms", summary.MinMs, summary.MaxMs))
						studioDetail(s.StatsP50, fmt.Sprintf("%.1f ms", summary.P50Ms))
						studioDetail(s.StatsP90, fmt.Sprintf("%.1f ms", summary.P90Ms))
						studioDetail(s.StatsP95, fmt.Sprintf("%.1f ms", summary.P95Ms))
						studioDetail(s.StatsP99, fmt.Sprintf("%.1f ms", summary.P99Ms))
						studioDetail(s.StatsAvgSize, formatStatsBytes(summary.AvgBytes))
					})
				})
			})

			// Latency buckets & error categories
			ui.Row().FillWidth().Gap(Space4).Children(func() {
				ui.Column().Basis(0).Grow(1).MinWidth(0).Children(func() {
					studioCard(s.StatsLatencyDist, icons.Clock, func() {
						for i, b := range summary.Buckets {
							ui.KeyInt(i)
							ui.Row().FillWidth().Gap(Space2).Children(func() {
								ui.Text(b.Label).Muted().Width(6 * Space4)
								ui.Text(strconv.Itoa(b.Count)).Bold()
							})
						}
					})
				})
				ui.Column().Basis(0).Grow(1).MinWidth(0).Children(func() {
					studioCard(s.StatsErrorCats, icons.TriangleAlert, func() {
						if len(summary.Errors) == 0 {
							ui.Text(s.StatsNoErrors).Muted()
							return
						}
						for i, e := range summary.Errors {
							ui.KeyInt(i)
							ui.Row().FillWidth().Gap(Space2).Children(func() {
								ui.Text(e.Category).Color(theme.Danger).Width(6 * Space4)
								ui.Text(strconv.Itoa(e.Count)).Bold()
							})
						}
					})
				})
			})
		})
	})
}

func statsMetricCard(label, value string, color ui.Color) {
	theme := ui.PageTheme()
	ui.Column().Basis(0).Grow(1).MinWidth(0).Pad(Space3).Gap(Space1).
		Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Text(label).Muted().FontSize(theme.Metrics.FontSizeS).Ellipsis()
		ui.Text(value).Bold().FontSize(theme.Metrics.FontSizeL).Color(color).Ellipsis()
	})
}

func formatStatsBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.2f MiB", float64(n)/float64(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
