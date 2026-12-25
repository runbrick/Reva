package gui

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/mtls"
	"github.com/runbrick/reva/internal/netlog"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/ui"
)

type netlogUIState struct {
	filter     string
	errorsOnly bool
	trafficList
	events   []netlog.Event
	selected int
}

func (a *App) recordNetworkEvent(job *sendJob, r execution.Result) {
	if !r.TransportStarted {
		return
	}
	p := a.ensureP1()
	combinedVars := append(p.globals.Enabled(), r.Variables...)
	expanded := vars.Apply(r.Prepared, combinedVars)
	proxyUsed := strings.TrimSpace(expanded.Options.ProxyURL)
	if strings.EqualFold(proxyUsed, "direct") || strings.EqualFold(proxyUsed, "none") {
		proxyUsed = ""
	}
	ev := netlog.Event{
		At:             time.Now(),
		Method:         expanded.Method,
		URL:            expanded.URL,
		ProxyUsed:      proxyUsed,
		TLSVerified:    expanded.Options.VerifyTLS != model.ToggleOff,
		RequestHeaders: expanded.Headers,
	}
	if job != nil && len(job.certs) > 0 {
		if u, err := url.Parse(expanded.URL); err == nil && strings.EqualFold(u.Scheme, "https") {
			_, ev.ClientCertUsed = mtls.MatchClientCert(job.certs, u.Hostname(), u.Port())
		}
	}
	if r.Err != nil {
		ev.Error = r.Err.Error()
	}
	if r.Response != nil {
		ev.StatusCode = r.Response.StatusCode
		ev.Status = r.Response.Status
		ev.Duration = r.Response.Duration
		ev.Size = r.Response.Size
		ev.ResponseHeaders = r.Response.Headers
		ev.Timeline = r.Response.Timeline
		if r.Response.URL != "" {
			ev.URL = r.Response.URL
		}
	}
	p.netlog.Add(ev)
}

func (a *App) netlogView() {
	p := a.ensureP1()
	st := &p.netlogUI
	s := &a.S.P1
	theme := ui.PageTheme()
	revision := p.netlog.Version()

	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.TextField(&st.filter, s.NetLogFilter, s.NetLogFilter).Icon(icons.Search).Grow(1)
		ui.Checkbox(&st.errorsOnly, s.NetLogErrorsOnly)
		if ui.Button(s.NetLogClear).Icon(icons.Trash2).Small().Danger().Disabled(p.netlog.Len() == 0).Clicked() {
			ui.After(func() {
				p.netlog.Clear()
				st.selectedID = ""
			})
		}
	})

	if st.refresh(revision, st.filter, "", st.errorsOnly) {
		st.events = p.netlog.List()

		query := strings.ToLower(strings.TrimSpace(st.filter))
		filtered := st.events[:0]
		for _, ev := range st.events {
			if st.errorsOnly && ev.Error == "" && ev.StatusCode < 400 {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(ev.URL), query) && !strings.Contains(strings.ToLower(string(ev.Method)), query) && !strings.Contains(strings.ToLower(ev.Error), query) {
				continue
			}
			failure := ""
			if ev.Error != "" || ev.StatusCode == 0 {
				failure = ev.ErrorCategory
			}
			st.add(ev.ID, ev.Method, ev.URL, ev.StatusCode, failure, ev.At, ev.Duration)
			filtered = append(filtered, ev)
		}
		clear(st.events[len(filtered):])
		st.events = filtered
		st.selected = st.finish()
	}
	if len(st.events) == 0 {
		ui.Column().FillWidth().Grow(1).Center().Gap(Space3).Children(func() {
			ui.Icon(icons.Activity).Size(2*Space6, 2*Space6).Color(theme.MutedForeground)
			ui.Paragraph(s.NetLogEmpty, 0).Muted()
		})
		return
	}

	ui.Row().FillWidth().Basis(0).Grow(1).MinHeight(0).Gap(Space4).Children(func() {
		ui.Column().Grow(1).MinWidth(0).MinHeight(0).FillHeight().Children(func() { a.trafficRows(&st.trafficList, s.HistoryTabNetLog) })
		if st.list.Changed() && st.list.Selected() >= 0 && st.list.Selected() < len(st.events) {
			st.selected = st.list.Selected()
		}
		selected := &st.events[st.selected]
		ui.Column().Width(22*Space4).FillHeight().Background(theme.Card).Border(1, theme.Border).
			Radius(theme.Metrics.RadiusSurface).Pad(Space4).Gap(Space2).Children(func() {
			ui.Text(s.NetLogDetail).Bold()
			ui.Divider()
			ui.Scroll().FillWidth().Grow(1).Scrollbars().Children(func() {
				ui.Column().FillWidth().Gap(Space2).Children(func() {
					a.MethodBadge(selected.Method)
					ui.Paragraph(selected.URL, 3).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
					if selected.ProxyUsed != "" {
						studioDetail(s.NetLogProxy, selected.ProxyUsed)
					}
					if selected.Size > 0 {
						studioDetail(s.NetLogSize, fmt.Sprintf("%d B", selected.Size))
					}
					if selected.Error != "" {
						ui.Text(s.NetLogDiagnostics).Bold().FontSize(theme.Metrics.FontSizeS)
						if selected.ErrorCategory != "" {
							studioDetail(s.NetLogCategory, selected.ErrorCategory)
						}
						ui.Paragraph(selected.Error, 0).FillWidth().Color(theme.Danger).Mono().FontSize(theme.Metrics.FontSizeS)
					}
					ui.Divider()
					ui.Text(s.NetLogTimeline).Bold().FontSize(theme.Metrics.FontSizeS)
					if len(selected.Timeline) == 0 {
						ui.Text(s.NetLogNoTimeline).Muted().FontSize(theme.Metrics.FontSizeS)
					} else {
						for i, ph := range selected.Timeline {
							ui.KeyInt(i)
							ui.Row().FillWidth().Gap(Space2).Children(func() {
								ui.Text(string(ph.Kind)).Muted().FontSize(theme.Metrics.FontSizeS).Width(5 * Space4)
								ui.Text(formatNetDuration(ph.Duration)).Mono().FontSize(theme.Metrics.FontSizeS)
							})
						}
					}
					ui.Divider()
					ui.Text(s.NetLogRequestHeaders).Bold().FontSize(theme.Metrics.FontSizeS)
					ui.Paragraph(formatHeaderLines(selected.RequestHeaders, s.NetLogNoHeaders), 8).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
					ui.Text(s.NetLogResponseHeaders).Bold().FontSize(theme.Metrics.FontSizeS)
					ui.Paragraph(formatHeaderLines(selected.ResponseHeaders, s.NetLogNoHeaders), 8).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
				})
			})
		})
	})
}

func formatNetDuration(d time.Duration) string {
	if d <= 0 {
		return "0ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

func formatHeaderLines(kvs []model.KV, fallback string) string {
	var b strings.Builder
	for _, h := range kvs {
		if h.Disabled || h.Key == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(h.Key)
		b.WriteString(": ")
		b.WriteString(h.Value)
	}
	if b.Len() == 0 {
		return fallback
	}
	return b.String()
}
