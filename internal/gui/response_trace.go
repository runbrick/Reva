package gui

import (
	"fmt"
	"strings"

	"github.com/runbrick/reva/internal/format"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type responseTraceState struct {
	source              *model.RequestTrace
	fallbackURL         string
	selection           ui.TextSelectionState
	expandedRespHeaders map[int]bool
}

func (s *responseTraceState) sync(trace *model.RequestTrace, fallbackURL string, hops []model.TraceHop) {
	if s.source == trace && s.fallbackURL == fallbackURL && s.expandedRespHeaders != nil {
		return
	}
	s.source = trace
	s.fallbackURL = fallbackURL
	s.expandedRespHeaders = make(map[int]bool, len(hops))
	for i := range hops {
		// Expand intermediate redirect hops by default so Server/Location/Set-Cookie
		// are visible immediately; final hop response headers are one click away.
		if i < len(hops)-1 {
			s.expandedRespHeaders[i] = true
		}
	}
}

func responseTraceHopCount(r *model.Response) int {
	if r == nil {
		return 0
	}
	if r.Trace != nil && len(r.Trace.Hops) > 0 {
		return len(r.Trace.Hops)
	}
	if r.URL != "" {
		return 1
	}
	return 0
}

func resolveResponseTrace(r *model.Response, explicit *model.RequestTrace) (*model.RequestTrace, []model.TraceHop) {
	trace := explicit
	if trace == nil && r != nil {
		trace = r.Trace
	}
	if trace != nil && len(trace.Hops) > 0 {
		return trace, trace.Hops
	}
	if r != nil && r.URL != "" {
		hop := model.TraceHop{
			URL:             r.URL,
			Proto:           r.Proto,
			StatusCode:      r.StatusCode,
			Status:          r.Status,
			ResponseHeaders: r.Headers,
			Duration:        r.Duration,
		}
		return &model.RequestTrace{
			FollowRedirects: true,
			VerifyTLS:       true,
			Hops:            []model.TraceHop{hop},
		}, []model.TraceHop{hop}
	}
	return nil, nil
}

func (a *App) responseTraceSection(r *model.Response) {
	trace, hops := resolveResponseTrace(r, nil)
	if len(hops) == 0 {
		a.responseEmpty(icons.Activity, a.S.Response.TraceDetail.Empty)
		return
	}
	ui.Scroll().FillWidth().Grow(1).Scrollbars().Children(func() {
		ui.Key("trace-scroll")
		a.responseTraceContent(r, trace)
	})
}

func (a *App) responseTraceContent(r *model.Response, explicit *model.RequestTrace) {
	trace, hops := resolveResponseTrace(r, explicit)
	if len(hops) == 0 {
		a.responseEmpty(icons.Activity, a.S.Response.TraceDetail.Empty)
		return
	}
	fallbackURL := ""
	if r != nil {
		fallbackURL = r.URL
	}
	state := ui.State[responseTraceState]("trace")
	state.sync(trace, fallbackURL, hops)

	theme := ui.PageTheme()
	labels := &a.S.Response.TraceDetail
	finalHop := hops[len(hops)-1]
	narrow := a.responsePaneWidth() < 520

	summaryText := labels.SummarySingle
	if len(hops) > 1 {
		summaryText = fmt.Sprintf(labels.SummaryMulti, len(hops), len(hops)-1)
	}

	copyURL := func() {
		target := finalHop.URL
		ui.After(func() {
			if err := app.SetClipboardText(target); err != nil {
				a.Toast(labels.CopyError, err.Error(), ui.ToastError)
				return
			}
			a.Toast(labels.CopiedURL, "", ui.ToastSuccess)
		})
	}
	copyAll := func() {
		report := formatTracePlainText(trace, *labels)
		ui.After(func() {
			if err := app.SetClipboardText(report); err != nil {
				a.Toast(labels.CopyError, err.Error(), ui.ToastError)
				return
			}
			a.Toast(labels.CopiedTrace, "", ui.ToastSuccess)
		})
	}

	ui.TextSelectionArea(&state.selection).FillWidth().Gap(Space3).Pad(Space1).Children(func() {
		// Overview card: final resolved URL, network route, and copy actions.
		ui.Column().FillWidth().Pad(Space3).Gap(Space2).
			Background(theme.Card).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusSurface).Children(func() {
			renderActions := func() {
				if finalHop.URL != "" {
					ui.Key("copy-url")
					if ui.Button(labels.CopyURL).Icon(icons.Copy).Small().Outline().Clicked() {
						copyURL()
					}
				}
				ui.Key("copy-trace")
				if ui.Button(labels.CopyTrace).Icon(icons.Copy).Small().Outline().Clicked() {
					copyAll()
				}
			}
			if narrow {
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(labels.Title).Bold().Shrink(0)
					ui.Text(summaryText).Muted().FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
				})
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(renderActions)
			} else {
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(labels.Title).Bold().Shrink(0)
					ui.Text(summaryText).Muted().FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
					renderActions()
				})
			}

			if finalHop.URL != "" {
				ui.Column().FillWidth().Gap(Space1).Pad(Space2).
					Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Text(labels.FinalURL).Muted().FontSize(theme.Metrics.FontSizeS)
					ui.Wrap(finalHop.URL).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
				})
			}

			// Summary network metadata.
			proxyLabel := labels.Direct
			if trace.Proxy != "" {
				proxyLabel = trace.Proxy
			}
			a.traceMetaLine(labels.RemoteAddr, finalHop.RemoteAddr)
			a.traceMetaLine(labels.Protocol, finalHop.Proto)
			a.traceMetaLine(labels.Proxy, proxyLabel)
			if tlsSummary := formatTraceTLS(finalHop.TLSVersion, finalHop.TLSServerName, !trace.VerifyTLS, labels.TLSInsecure); tlsSummary != "" {
				a.traceMetaLine(labels.TLS, tlsSummary)
			}
		})

		// Hop-by-hop cards in chronological order.
		for i, hop := range hops {
			hopIdx := i
			isLast := hopIdx == len(hops)-1
			ui.KeyInt(hopIdx)
			ui.Column().FillWidth().Pad(Space3).Gap(Space2).
				Background(theme.Card).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
				a.responseTraceHopCard(state, trace, hop, hopIdx, isLast)
			})
		}
	})
}

func (a *App) responseTraceHopCard(state *responseTraceState, trace *model.RequestTrace, hop model.TraceHop, index int, isLast bool) {
	theme := ui.PageTheme()
	labels := &a.S.Response.TraceDetail

	// Hop header row: step number + role badge + method + status/error + proto + duration.
	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Text(fmt.Sprintf(labels.HopTitle, index+1)).Bold().FontSize(theme.Metrics.FontSizeS).Shrink(0)
		roleLabel, roleColor := labels.FinalHop, theme.Primary
		switch {
		case hop.Error != "":
			roleLabel, roleColor = labels.FailedHop, theme.Danger
		case !isLast || hop.Location != "":
			roleLabel, roleColor = labels.RedirectHop, a.palette.Options
		}
		ui.Row().Shrink(0).PadX(Space2).PadY(2).Radius(gfx.RadiusFull).Background(roleColor.WithAlpha(0.14)).Children(func() {
			ui.Text(roleLabel).FontSize(theme.Metrics.FontSizeS).Color(roleColor).Bold()
		})
		if hop.Method != "" {
			a.MethodBadge(hop.Method).Shrink(0)
		}
		if hop.StatusCode > 0 {
			sc := a.palette.StatusColor(theme, hop.StatusCode)
			statusText := hop.Status
			if statusText == "" {
				statusText = fmt.Sprintf("%d", hop.StatusCode)
			}
			ui.Row().Shrink(0).PadX(Space2).PadY(2).Radius(gfx.RadiusFull).Background(sc.WithAlpha(0.14)).Children(func() {
				ui.Text(statusText).FontSize(theme.Metrics.FontSizeS).Color(sc).Bold()
			})
		}
		if hop.Proto != "" {
			ui.Text(hop.Proto).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Shrink(0)
		}
		ui.Spacer()
		if hop.Duration > 0 {
			ui.Text(format.Duration(hop.Duration)).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Shrink(0)
		}
	})

	// Actual wire URL sent on this hop.
	if hop.URL != "" {
		ui.Column().FillWidth().Gap(Space1).Pad(Space2).
			Background(a.palette.Subtle).Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Text(labels.RequestURL).Muted().FontSize(theme.Metrics.FontSizeS)
			ui.Wrap(hop.URL).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
		})
	}

	// Redirect Location header if present.
	if hop.Location != "" {
		ui.Column().FillWidth().Gap(Space1).Pad(Space2).
			Background(a.palette.Options.WithAlpha(0.08)).Border(1, a.palette.Options.WithAlpha(0.28)).
			Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Text(labels.RedirectTo).Color(a.palette.Options).Bold().FontSize(theme.Metrics.FontSizeS)
			ui.Wrap(hop.Location).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
		})
	}

	// Transport error if this hop failed.
	if hop.Error != "" {
		ui.Column().FillWidth().Gap(Space1).Pad(Space2).
			Background(theme.Danger.WithAlpha(0.08)).Border(1, theme.Danger.WithAlpha(0.28)).
			Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Text(labels.Error).Color(theme.Danger).Bold().FontSize(theme.Metrics.FontSizeS)
			ui.Wrap(hop.Error).FillWidth().Color(theme.Danger).Mono().FontSize(theme.Metrics.FontSizeS)
		})
	}

	// Per-hop network metadata.
	a.traceMetaLine(labels.Host, hop.Host)
	a.traceMetaLine(labels.RemoteAddr, hop.RemoteAddr)
	if len(hop.DNSAddrs) > 0 {
		a.traceMetaLine(labels.DNS, strings.Join(hop.DNSAddrs, ", "))
	}
	if hop.RemoteAddr != "" || hop.ReusedConn {
		connLabel := labels.ConnNew
		if hop.ReusedConn {
			connLabel = labels.ConnReused
		}
		a.traceMetaLine(labels.Connection, connLabel)
	}
	if hop.Proxy != "" {
		a.traceMetaLine(labels.Proxy, hop.Proxy)
	}
	if tlsSummary := formatTraceTLS(hop.TLSVersion, hop.TLSServerName, !trace.VerifyTLS, labels.TLSInsecure); tlsSummary != "" {
		a.traceMetaLine(labels.TLS, tlsSummary)
	}

	// Actual wire request headers sent on this hop.
	if len(hop.RequestHeaders) > 0 {
		ui.Text(fmt.Sprintf(labels.RequestHeaders, len(hop.RequestHeaders))).Bold().FontSize(theme.Metrics.FontSizeS)
		ui.Key("req-headers")
		a.traceHeaderBlock(hop.RequestHeaders)
	}

	// Actual request body preview/summary when present.
	if hop.RequestBodyMode != "" && hop.RequestBodyMode != model.BodyNone {
		ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Text(fmt.Sprintf(labels.RequestBody, string(hop.RequestBodyMode), format.ByteSize(hop.RequestBodySize))).
				Bold().FontSize(theme.Metrics.FontSizeS).Shrink(0)
			if hop.RequestBodyCut {
				ui.Text(labels.BodyTruncated).Muted().FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
			}
		})
		if hop.RequestBody != "" {
			ui.Column().FillWidth().Pad(Space2).
				Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Wrap(hop.RequestBody).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
			})
		}
	}

	// Per-hop response headers (expanded by default on intermediate hops, toggleable on all hops).
	if len(hop.ResponseHeaders) > 0 {
		expanded := state.expandedRespHeaders[index]
		toggleLabel := fmt.Sprintf(labels.ShowResponseHeaders, len(hop.ResponseHeaders))
		toggleIcon := icons.ChevronRight
		if expanded {
			toggleLabel = fmt.Sprintf(labels.HideResponseHeaders, len(hop.ResponseHeaders))
			toggleIcon = icons.ChevronDown
		}
		ui.Row().FillWidth().Children(func() {
			ui.Key("toggle-resp-headers")
			if ui.Button(toggleLabel).Icon(toggleIcon).Small().Ghost().Clicked() {
				state.expandedRespHeaders[index] = !expanded
			}
		})
		if expanded {
			ui.Key("resp-headers")
			a.traceHeaderBlock(hop.ResponseHeaders)
		}
	}
}

func (a *App) traceMetaLine(key, value string) {
	if value == "" {
		return
	}
	theme := ui.PageTheme()
	ui.Row().FillWidth().Gap(Space2).Items(ui.Start).Children(func() {
		ui.Text(key).Width(Space6 * 4).Muted().FontSize(theme.Metrics.FontSizeS).Shrink(0)
		ui.Wrap(value).Grow(1).MinWidth(0).Mono().FontSize(theme.Metrics.FontSizeS)
	})
}

func (a *App) traceHeaderBlock(headers []model.KV) {
	theme := ui.PageTheme()
	ui.Column().FillWidth().Pad(Space2).Gap(Space1).
		Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
		for i, h := range headers {
			ui.KeyInt(i)
			ui.Row().FillWidth().Gap(Space2).Items(ui.Start).Children(func() {
				ui.Wrap(h.Key + ":").Width(Space6 * 7).Bold().Mono().FontSize(theme.Metrics.FontSizeS).Shrink(0)
				ui.Wrap(h.Value).Grow(1).MinWidth(0).Mono().FontSize(theme.Metrics.FontSizeS)
			})
		}
	})
}

func formatTraceTLS(version, serverName string, insecure bool, insecureLabel string) string {
	var parts []string
	if version != "" {
		parts = append(parts, version)
	}
	if serverName != "" {
		parts = append(parts, serverName)
	}
	if insecure && (version != "" || serverName != "") {
		parts = append(parts, insecureLabel)
	}
	return strings.Join(parts, " · ")
}

func formatTracePlainText(trace *model.RequestTrace, labels i18n.ResponseTrace) string {
	if trace == nil || len(trace.Hops) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(labels.Title)
	b.WriteByte('\n')
	if len(trace.Hops) == 1 {
		b.WriteString(labels.SummarySingle)
	} else {
		fmt.Fprintf(&b, labels.SummaryMulti, len(trace.Hops), len(trace.Hops)-1)
	}
	if trace.Proxy != "" {
		fmt.Fprintf(&b, "\n%s: %s", labels.Proxy, trace.Proxy)
	} else {
		fmt.Fprintf(&b, "\n%s: %s", labels.Proxy, labels.Direct)
	}
	for i, hop := range trace.Hops {
		fmt.Fprintf(&b, "\n\n=== %s ===", fmt.Sprintf(labels.HopTitle, i+1))
		if hop.Method != "" || hop.URL != "" {
			fmt.Fprintf(&b, "\n%s %s", hop.Method, hop.URL)
		}
		if hop.Status != "" {
			fmt.Fprintf(&b, "\n%s %s (%s)", hop.Proto, hop.Status, format.Duration(hop.Duration))
		} else if hop.StatusCode > 0 {
			fmt.Fprintf(&b, "\n%d (%s)", hop.StatusCode, format.Duration(hop.Duration))
		} else if hop.Duration > 0 {
			fmt.Fprintf(&b, "\n%s", format.Duration(hop.Duration))
		}
		if hop.Error != "" {
			fmt.Fprintf(&b, "\n%s: %s", labels.Error, hop.Error)
		}
		if hop.Location != "" {
			fmt.Fprintf(&b, "\n%s: %s", labels.RedirectTo, hop.Location)
		}
		if hop.Host != "" {
			fmt.Fprintf(&b, "\n%s: %s", labels.Host, hop.Host)
		}
		if hop.RemoteAddr != "" {
			fmt.Fprintf(&b, "\n%s: %s", labels.RemoteAddr, hop.RemoteAddr)
		}
		if len(hop.DNSAddrs) > 0 {
			fmt.Fprintf(&b, "\n%s: %s", labels.DNS, strings.Join(hop.DNSAddrs, ", "))
		}
		if hop.Proxy != "" {
			fmt.Fprintf(&b, "\n%s: %s", labels.Proxy, hop.Proxy)
		}
		if tlsSummary := formatTraceTLS(hop.TLSVersion, hop.TLSServerName, !trace.VerifyTLS, labels.TLSInsecure); tlsSummary != "" {
			fmt.Fprintf(&b, "\n%s: %s", labels.TLS, tlsSummary)
		}
		if len(hop.RequestHeaders) > 0 {
			fmt.Fprintf(&b, "\n-- %s --", fmt.Sprintf(labels.RequestHeaders, len(hop.RequestHeaders)))
			for _, h := range hop.RequestHeaders {
				fmt.Fprintf(&b, "\n%s: %s", h.Key, h.Value)
			}
		}
		if hop.RequestBodyMode != "" && hop.RequestBodyMode != model.BodyNone {
			fmt.Fprintf(&b, "\n-- %s --", fmt.Sprintf(labels.RequestBody, string(hop.RequestBodyMode), format.ByteSize(hop.RequestBodySize)))
			if hop.RequestBody != "" {
				fmt.Fprintf(&b, "\n%s", hop.RequestBody)
			}
		}
		if len(hop.ResponseHeaders) > 0 {
			fmt.Fprintf(&b, "\n-- %s --", fmt.Sprintf(labels.ResponseHeaders, len(hop.ResponseHeaders)))
			for _, h := range hop.ResponseHeaders {
				fmt.Fprintf(&b, "\n%s: %s", h.Key, h.Value)
			}
		}
	}
	return b.String()
}

func (a *App) responseFailedTraceAction(t *Tab, label string) {
	if !t.diagnostics.showTrace {
		responseDiagnosticAction("trace", label, func() { t.diagnostics.showTrace = true })
	}
}
