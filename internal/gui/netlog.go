package gui

import (
	"fmt"
	"net/url"
	"strconv"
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
	selectedID string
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

func (a *App) netlogView(c ui.C) {
	p := a.ensureP1()
	st := &p.netlogUI
	s := &a.S.P1
	theme := c.Theme()
	events := p.netlog.List()

	ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.TextField(c, &st.filter, s.NetLogFilter, s.NetLogFilter).Icon(icons.Search).Grow(1)
		ui.Checkbox(c, &st.errorsOnly, s.NetLogErrorsOnly)
		if ui.Button(c, s.NetLogClear).Icon(icons.Trash2).Small().Destructive().Disabled(len(events) == 0).Clicked() {
			c.After(func() {
				p.netlog.Clear()
				st.selectedID = ""
			})
		}
	})

	query := strings.ToLower(strings.TrimSpace(st.filter))
	var filtered []netlog.Event
	for _, ev := range events {
		if st.errorsOnly && ev.Error == "" && ev.StatusCode < 400 {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(ev.URL), query) &&
			!strings.Contains(strings.ToLower(string(ev.Method)), query) &&
			!strings.Contains(strings.ToLower(ev.Error), query) {
			continue
		}
		filtered = append(filtered, ev)
	}

	if len(filtered) == 0 {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(Space3).Children(func() {
			ui.Icon(c, icons.Activity).Size(2*Space6, 2*Space6).Color(theme.MutedForeground)
			ui.Paragraph(c, s.NetLogEmpty, 0).Muted()
		})
		return
	}

	var selected *netlog.Event
	for i := range filtered {
		if filtered[i].ID == st.selectedID {
			selected = &filtered[i]
			break
		}
	}
	if selected == nil {
		selected = &filtered[0]
		st.selectedID = selected.ID
	}

	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Gap(Space4).Children(func() {
		ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
			ui.Column(c).FillWidth().Gap(Space1).Children(func() {
				for _, ev := range filtered {
					item := ev
					isSel := item.ID == st.selectedID
					row := ui.ButtonBase(c.Key("nl-"+item.ID), string(item.Method)+" "+item.URL).FillWidth().
						PadX(Space3).PadY(Space2).Gap(Space2).Justify(ui.Start).Radius(theme.Metrics.RadiusControl).
						Hover(ui.Look{}.Background(theme.Hover))
					if isSel {
						row.Background(theme.Accent)
					}
					row.Children(func() {
						ui.Text(c, item.At.Local().Format("15:04:05")).Muted().FontSize(theme.Metrics.FontSizeS).Width(4 * Space4)
						a.MethodBadge(c, item.Method).Width(4 * Space4)
						ui.Text(c, item.URL).Grow(1).MinWidth(0).Ellipsis()
						statusLabel := strconv.Itoa(item.StatusCode)
						code := item.StatusCode
						if item.Error != "" || item.StatusCode == 0 {
							statusLabel = item.ErrorCategory
							code = 0
						}
						ui.Text(c, statusLabel).Color(a.palette.StatusColor(theme, code)).FontSize(theme.Metrics.FontSizeS).Width(4 * Space4)
						ui.Text(c, formatNetDuration(item.Duration)).Muted().FontSize(theme.Metrics.FontSizeS).Width(4 * Space4)
					})
					if row.Clicked() {
						st.selectedID = item.ID
					}
				}
			})
		})

		ui.Column(c).Width(22*Space4).FillHeight().Background(theme.Card).Border(1, theme.Border).
			Radius(theme.Metrics.RadiusSurface).Pad(Space4).Gap(Space2).Children(func() {
			ui.Text(c, s.NetLogDetail).Bold()
			ui.Divider(c)
			ui.Scroll(c).FillWidth().Grow(1).Scrollbars().Children(func() {
				ui.Column(c).FillWidth().Gap(Space2).Children(func() {
					a.MethodBadge(c, selected.Method)
					ui.Paragraph(c, selected.URL, 3).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
					if selected.ProxyUsed != "" {
						studioDetail(c, s.NetLogProxy, selected.ProxyUsed)
					}
					if selected.Size > 0 {
						studioDetail(c, s.NetLogSize, fmt.Sprintf("%d B", selected.Size))
					}
					if selected.Error != "" {
						ui.Text(c, s.NetLogDiagnostics).Bold().FontSize(theme.Metrics.FontSizeS)
						if selected.ErrorCategory != "" {
							studioDetail(c, s.NetLogCategory, selected.ErrorCategory)
						}
						ui.Paragraph(c, selected.Error, 0).FillWidth().Color(theme.Danger).Mono().FontSize(theme.Metrics.FontSizeS)
					}
					ui.Divider(c)
					ui.Text(c, s.NetLogTimeline).Bold().FontSize(theme.Metrics.FontSizeS)
					if len(selected.Timeline) == 0 {
						ui.Text(c, s.NetLogNoTimeline).Muted().FontSize(theme.Metrics.FontSizeS)
					} else {
						for i, ph := range selected.Timeline {
							ui.Row(c.KeyInt(i)).FillWidth().Gap(Space2).Children(func() {
								ui.Text(c, string(ph.Kind)).Muted().FontSize(theme.Metrics.FontSizeS).Width(5 * Space4)
								ui.Text(c, formatNetDuration(ph.Duration)).Mono().FontSize(theme.Metrics.FontSizeS)
							})
						}
					}
					ui.Divider(c)
					ui.Text(c, s.NetLogRequestHeaders).Bold().FontSize(theme.Metrics.FontSizeS)
					ui.Paragraph(c, formatHeaderLines(selected.RequestHeaders, s.NetLogNoHeaders), 8).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
					ui.Text(c, s.NetLogResponseHeaders).Bold().FontSize(theme.Metrics.FontSizeS)
					ui.Paragraph(c, formatHeaderLines(selected.ResponseHeaders, s.NetLogNoHeaders), 8).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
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
