package loadtest

import (
	"encoding/csv"
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ExportJTL writes rep in Apache JMeter's standard CSV JTL format matching
// org.apache.jmeter.save.CSVSaveService so results can be opened directly in
// JMeter listeners or JMeter's dashboard generator.
func ExportJTL(w io.Writer, rep Report) error {
	cw := csv.NewWriter(w)
	header := []string{
		"timeStamp", "elapsed", "label", "responseCode", "responseMessage",
		"threadName", "dataType", "success", "failureMessage", "bytes",
		"sentBytes", "grpThreads", "allThreads", "URL", "Latency", "IdleTime", "Connect",
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, s := range rep.ResultTree {
		elapsed := int64(s.LatencyMs + 0.5)
		respMsg := http.StatusText(s.StatusCode)
		if respMsg == "" && s.Error != "" {
			respMsg = "Error"
		}
		threadName := s.ThreadName
		if threadName == "" {
			threadName = fmt.Sprintf("Thread Group 1-%d", s.VUID)
		}
		success := s.Success
		if !success && s.Error == "" && len(s.AssertionErrors) == 0 && s.StatusCode > 0 && s.StatusCode < 400 {
			success = true
		}
		row := []string{
			strconv.FormatInt(s.Timestamp.UnixMilli(), 10),
			strconv.FormatInt(elapsed, 10),
			s.StepName,
			strconv.Itoa(s.StatusCode),
			respMsg,
			threadName,
			"text",
			strconv.FormatBool(success),
			s.Error,
			strconv.Itoa(s.Bytes),
			strconv.Itoa(s.SentBytes),
			"1",
			"1",
			s.URL,
			strconv.FormatInt(elapsed, 10),
			"0",
			"0",
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ExportHTML writes a self-contained JMeter-style HTML performance dashboard
// report with inline CSS and SVG charts (zero external CDN dependencies).
func ExportHTML(w io.Writer, rep Report) error {
	var b strings.Builder
	m := rep.Metrics
	satMs := rep.ApdexSatisfiedMs
	if satMs <= 0 {
		satMs = DefaultApdexSatisfiedMs
	}
	tolMs := rep.ApdexToleratedMs
	if tolMs <= 0 {
		tolMs = DefaultApdexToleratedMs
	}

	b.WriteString(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Reva Load Test Report - ` + html.EscapeString(rep.PlanName) + `</title>
<style>
  :root { --bg:#f8fafc; --card:#ffffff; --border:#e2e8f0; --fg:#0f172a; --muted:#64748b; --primary:#2563eb; --ok:#16a34a; --warn:#d97706; --err:#dc2626; }
  * { box-sizing: border-box; }
  body { margin:0; padding:24px; font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif; background:var(--bg); color:var(--fg); line-height:1.5; }
  .wrap { max-width:1280px; margin:0 auto; }
  .header { display:flex; justify-content:space-between; align-items:flex-end; flex-wrap:wrap; gap:12px; margin-bottom:20px; border-bottom:1px solid var(--border); padding-bottom:16px; }
  .header h1 { margin:0; font-size:22px; }
  .meta { color:var(--muted); font-size:13px; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(160px,1fr)); gap:12px; margin-bottom:20px; }
  .card { background:var(--card); border:1px solid var(--border); border-radius:8px; padding:14px 16px; }
  .kpi-label { font-size:12px; color:var(--muted); text-transform:uppercase; letter-spacing:0.04em; }
  .kpi-val { font-size:22px; font-weight:700; margin-top:4px; }
  .ok { color:var(--ok); } .warn { color:var(--warn); } .err { color:var(--err); } .pri { color:var(--primary); }
  .section { background:var(--card); border:1px solid var(--border); border-radius:8px; padding:16px; margin-bottom:20px; }
  .section h2 { margin:0 0 12px 0; font-size:16px; }
  table { width:100%; border-collapse:collapse; font-size:13px; }
  th, td { text-align:left; padding:8px 10px; border-bottom:1px solid var(--border); }
  th { background:#f1f5f9; font-weight:600; color:#334155; }
  tr.total { font-weight:700; background:#f8fafc; }
  .badge { display:inline-block; padding:2px 8px; border-radius:999px; font-size:12px; font-weight:600; }
  .badge-pass { background:#dcfce7; color:#166534; }
  .badge-fail { background:#fee2e2; color:#991b1b; }
  .charts { display:grid; grid-template-columns:repeat(auto-fit,minmax(420px,1fr)); gap:16px; margin-bottom:20px; }
  svg { width:100%; height:220px; display:block; }
  .mono { font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace; font-size:12px; }
</style>
</head>
<body>
<div class="wrap">
  <div class="header">
    <div>
      <h1>` + html.EscapeString(rep.PlanName) + `</h1>
      <div class="meta">Mode: ` + html.EscapeString(string(rep.Mode)) + ` &middot; Started: ` + html.EscapeString(rep.StartedAt.Format(time.RFC3339)) + ` &middot; Duration: ` + strconv.FormatInt(m.DurationMs, 10) + ` ms</div>
    </div>
    <div class="meta">Apdex T=` + fmt.Sprintf("%.0fms", satMs) + ` / F=` + fmt.Sprintf("%.0fms", tolMs) + `</div>
  </div>
`)

	// KPI Grid
	apdexClass := "ok"
	if m.Apdex < 0.7 {
		apdexClass = "err"
	} else if m.Apdex < 0.85 {
		apdexClass = "warn"
	}
	errClass := "ok"
	if m.ErrorCount > 0 {
		errClass = "err"
	}
	b.WriteString(`  <div class="grid">`)
	writeKPICard(&b, "Total Samples", strconv.FormatInt(m.TotalRequests, 10), "")
	writeKPICard(&b, "Throughput (TPS)", fmt.Sprintf("%.2f /s", m.TPS), "pri")
	writeKPICard(&b, "Error Rate", fmt.Sprintf("%.2f%% (%d)", m.ErrorRate*100, m.ErrorCount), errClass)
	writeKPICard(&b, "Apdex Score", fmt.Sprintf("%.3f", m.Apdex), apdexClass)
	writeKPICard(&b, "Average", fmt.Sprintf("%.1f ms", m.AvgMs), "")
	writeKPICard(&b, "P50 / Median", fmt.Sprintf("%.1f ms", m.P50Ms), "")
	writeKPICard(&b, "P95", fmt.Sprintf("%.1f ms", m.P95Ms), "")
	writeKPICard(&b, "P99", fmt.Sprintf("%.1f ms", m.P99Ms), "")
	writeKPICard(&b, "Received", fmt.Sprintf("%.2f KB/s", m.RecvKBPerSec), "")
	b.WriteString("  </div>\n")

	// SLA Thresholds
	if len(rep.Thresholds) > 0 {
		b.WriteString(`  <div class="section"><h2>SLA Thresholds</h2><table><thead><tr><th>Metric</th><th>Expected</th><th>Actual</th><th>Status</th></tr></thead><tbody>`)
		for _, tr := range rep.Thresholds {
			badge := `<span class="badge badge-pass">PASS</span>`
			if !tr.Passed {
				badge = `<span class="badge badge-fail">FAIL</span>`
			}
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
				html.EscapeString(tr.Metric), html.EscapeString(tr.Expected), html.EscapeString(tr.Actual), badge)
		}
		b.WriteString("</tbody></table></div>\n")
	}

	// Inline SVG Trend Charts
	if len(rep.Trend) > 0 {
		b.WriteString(`  <div class="charts">`)
		b.WriteString(`    <div class="section"><h2>Throughput &amp; Errors Over Time (req/s)</h2>` + renderSVGThroughputChart(rep.Trend) + `</div>`)
		b.WriteString(`    <div class="section"><h2>Average Latency Over Time (ms)</h2>` + renderSVGLatencyChart(rep.Trend) + `</div>`)
		b.WriteString("  </div>\n")
	}

	// Aggregate Statistics Table (JMeter Aggregate Report)
	b.WriteString(`  <div class="section"><h2>Aggregate Report</h2><table><thead><tr><th>Label</th><th>Samples</th><th>Errors</th><th>Error %</th><th>Avg (ms)</th><th>Min</th><th>P50</th><th>P90</th><th>P95</th><th>P99</th><th>Max</th><th>TPS</th><th>KB/s</th><th>Apdex</th></tr></thead><tbody>`)
	for _, sm := range rep.StepStats {
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%d</td><td>%d</td><td>%.2f%%</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.2f</td><td>%.2f</td><td>%.3f</td></tr>`,
			html.EscapeString(sm.StepName), sm.TotalRequests, sm.ErrorCount, sm.ErrorRate*100,
			sm.AvgMs, sm.MinMs, sm.P50Ms, sm.P90Ms, sm.P95Ms, sm.P99Ms, sm.MaxMs, sm.TPS, sm.RecvKBPerSec, sm.Apdex)
	}
	fmt.Fprintf(&b, `<tr class="total"><td>TOTAL</td><td>%d</td><td>%d</td><td>%.2f%%</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.1f</td><td>%.2f</td><td>%.2f</td><td>%.3f</td></tr>`,
		m.TotalRequests, m.ErrorCount, m.ErrorRate*100,
		m.AvgMs, m.MinMs, m.P50Ms, m.P90Ms, m.P95Ms, m.P99Ms, m.MaxMs, m.TPS, m.RecvKBPerSec, m.Apdex)
	b.WriteString("</tbody></table></div>\n")

	// Top Errors
	if len(rep.TopErrors) > 0 {
		b.WriteString(`  <div class="section"><h2>Top Errors</h2><table><thead><tr><th>Error / Failure Reason</th><th>Count</th><th>% of Samples</th></tr></thead><tbody>`)
		for _, er := range rep.TopErrors {
			fmt.Fprintf(&b, `<tr><td class="mono err">%s</td><td>%d</td><td>%.2f%%</td></tr>`,
				html.EscapeString(er.Reason), er.Count, er.Percent)
		}
		b.WriteString("</tbody></table></div>\n")
	}

	// Recent Samples
	if len(rep.ResultTree) > 0 {
		b.WriteString(`  <div class="section"><h2>Recent Samples (latest ` + strconv.Itoa(min(len(rep.ResultTree), 100)) + `)</h2><table><thead><tr><th>VU</th><th>Step</th><th>Method</th><th>Status</th><th>Latency (ms)</th><th>Bytes</th><th>URL / Error</th></tr></thead><tbody>`)
		limit := min(len(rep.ResultTree), 100)
		for i := 0; i < limit; i++ {
			s := rep.ResultTree[len(rep.ResultTree)-1-i]
			detail := s.URL
			cls := ""
			if s.Error != "" {
				detail = s.Error
				cls = "err"
			}
			fmt.Fprintf(&b, `<tr><td>VU#%d</td><td>%s</td><td>%s</td><td class="%s">%d</td><td>%.1f</td><td>%d</td><td class="mono %s">%s</td></tr>`,
				s.VUID, html.EscapeString(s.StepName), html.EscapeString(s.Method), cls, s.StatusCode, s.LatencyMs, s.Bytes, cls, html.EscapeString(detail))
		}
		b.WriteString("</tbody></table></div>\n")
	}

	b.WriteString("</div>\n</body>\n</html>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func writeKPICard(b *strings.Builder, label, val, class string) {
	fmt.Fprintf(b, `<div class="card"><div class="kpi-label">%s</div><div class="kpi-val %s">%s</div></div>`,
		html.EscapeString(label), class, html.EscapeString(val))
}

func renderSVGThroughputChart(trend []TrendPoint) string {
	const w, h, padL, padB, padT = 520.0, 200.0, 42.0, 24.0, 14.0
	plotW := w - padL - 12
	plotH := h - padT - padB
	maxVal := 1.0
	for _, tp := range trend {
		if float64(tp.Requests) > maxVal {
			maxVal = float64(tp.Requests)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" xmlns="http://www.w3.org/2000/svg">`, w, h)
	fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#cbd5e1" stroke-width="1"/>`, padL, padT+plotH, w-12, padT+plotH)
	fmt.Fprintf(&b, `<text x="4" y="%.1f" fill="#64748b" font-size="11">%.0f</text>`, padT+10, maxVal)
	fmt.Fprintf(&b, `<text x="4" y="%.1f" fill="#64748b" font-size="11">0</text>`, padT+plotH)
	barW := plotW / float64(len(trend))
	gap := min(4.0, barW*0.2)
	for i, tp := range trend {
		x := padL + float64(i)*barW + gap/2
		bw := max(2.0, barW-gap)
		totalH := float64(tp.Requests) / maxVal * plotH
		errH := float64(tp.ErrorCount) / maxVal * plotH
		okH := max(0.0, totalH-errH)
		if okH > 0 {
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#2563eb"/>`, x, padT+plotH-totalH, bw, okH)
		}
		if errH > 0 {
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#dc2626"/>`, x, padT+plotH-errH, bw, errH)
		}
	}
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#64748b" font-size="11">%ds</text>`, padL, h-4, trend[0].Second)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#64748b" font-size="11" text-anchor="end">%ds</text>`, w-12, h-4, trend[len(trend)-1].Second)
	b.WriteString(`</svg>`)
	return b.String()
}

func renderSVGLatencyChart(trend []TrendPoint) string {
	const w, h, padL, padB, padT = 520.0, 200.0, 48.0, 24.0, 14.0
	plotW := w - padL - 12
	plotH := h - padT - padB
	maxVal := 1.0
	for _, tp := range trend {
		if tp.AvgLatencyMs > maxVal {
			maxVal = tp.AvgLatencyMs
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" xmlns="http://www.w3.org/2000/svg">`, w, h)
	fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#cbd5e1" stroke-width="1"/>`, padL, padT+plotH, w-12, padT+plotH)
	fmt.Fprintf(&b, `<text x="4" y="%.1f" fill="#64748b" font-size="11">%.0fms</text>`, padT+10, maxVal)
	fmt.Fprintf(&b, `<text x="4" y="%.1f" fill="#64748b" font-size="11">0</text>`, padT+plotH)

	var pts []string
	for i, tp := range trend {
		var x float64
		if len(trend) == 1 {
			x = padL + plotW/2
		} else {
			x = padL + float64(i)/float64(len(trend)-1)*plotW
		}
		y := padT + plotH - (tp.AvgLatencyMs/maxVal)*plotH
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y))
	}
	if len(pts) > 1 {
		fmt.Fprintf(&b, `<polyline fill="none" stroke="#16a34a" stroke-width="2" points="%s"/>`, strings.Join(pts, " "))
	} else if len(pts) == 1 {
		xy := strings.Split(pts[0], ",")
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="4" fill="#16a34a"/>`, xy[0], xy[1])
	}
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#64748b" font-size="11">%ds</text>`, padL, h-4, trend[0].Second)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#64748b" font-size="11" text-anchor="end">%ds</text>`, w-12, h-4, trend[len(trend)-1].Second)
	b.WriteString(`</svg>`)
	return b.String()
}
