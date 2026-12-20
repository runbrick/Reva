package gui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/capture"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type captureState struct {
	proxy       *capture.Proxy
	listenAddr  string
	filterQuery string
	filterMeth  string
	selectedID  string
	lastErr     string
}

func (a *App) ensureCaptureProxy() *capture.Proxy {
	s := &a.capture
	if s.proxy == nil {
		s.proxy = capture.NewProxy(capture.DefaultCapacity)
	}
	if s.listenAddr == "" {
		s.listenAddr = "127.0.0.1:8888"
	}
	return s.proxy
}

func (a *App) capturePage() {
	ui.Key("capture-page")
	proxy := a.ensureCaptureProxy()
	s, theme, l := &a.capture, ui.PageTheme(), a.S.P3
	running := proxy.Running()

	ui.Column().Grow(1).MinWidth(0).FillHeight().Pad(Space4).Gap(Space3).Children(func() {
		// Top proxy controls
		ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Icon(icons.Radio).Size(Space6, Space6).Color(theme.Primary)
			ui.Text(l.CaptureTitle).FontSize(theme.Metrics.FontSizeL).Bold()
			statusText := l.CaptureStopped
			statusCol := theme.MutedForeground
			if running {
				statusText = l.CaptureRunning + " (" + proxy.Addr() + ")"
				statusCol = theme.Primary
			}
			ui.Text(statusText).Color(statusCol).FontSize(theme.Metrics.FontSizeS).Bold()
			ui.Spacer()
			ui.Text(l.CaptureListenAddr).FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
			ui.TextField(&s.listenAddr, l.CaptureListenAddr, "127.0.0.1:8888").Mono().Width(Space6 * 8).Disabled(running)
			if !running {
				if ui.Button(l.CaptureStart).Icon(icons.Play).Clicked() {
					ui.After(func() {
						addr, err := proxy.Start(strings.TrimSpace(s.listenAddr))
						if err != nil {
							s.lastErr = err.Error()
						} else {
							s.lastErr = ""
							s.listenAddr = addr
						}
					})
				}
			} else {
				if ui.Button(l.CaptureStop).Danger().Clicked() {
					ui.After(func() {
						ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
						defer cancel()
						_ = proxy.Stop(ctx)
					})
				}
			}
		})
		if s.lastErr != "" {
			ui.Wrap(s.lastErr).Color(theme.Danger)
		}

		// Filter bar
		ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.TextField(&s.filterQuery, l.CaptureFilter, l.CaptureFilter).Grow(1)
			ui.TextField(&s.filterMeth, l.CaptureMethod, "ALL / GET / POST").Width(Space6 * 5)
			if ui.Button(l.CaptureRefresh).Icon(icons.RefreshCw).Outline().Clicked() {
				// Clicking triggers repaint, refreshing entries from the ring buffer.
			}
			if ui.Button(l.CaptureSendAllLoadTest).Icon(icons.Activity).Outline().Clicked() {
				ui.After(func() {
					filtered := proxy.Buffer().Filter(s.filterQuery, s.filterMeth)
					if len(filtered) > 0 {
						a.sendCapturedToLoadTest(filtered, true)
					}
				})
			}
			if ui.Button(l.CaptureClear).Icon(icons.Trash2).Outline().Clicked() {
				ui.After(func() {
					proxy.Buffer().Clear()
					s.selectedID = ""
				})
			}
		})

		entries := proxy.Buffer().Filter(s.filterQuery, s.filterMeth)
		if len(entries) == 0 {
			ui.Wrap(l.CaptureEmpty).Muted()
			return
		}

		var selected *capture.Entry
		for i := range entries {
			if entries[i].ID == s.selectedID {
				selected = &entries[i]
				break
			}
		}
		if selected == nil {
			selected = &entries[0]
			s.selectedID = selected.ID
		}

		// Split list + inspector
		ui.Row().FillWidth().Grow(1).MinHeight(0).Gap(Space3).Children(func() {
			// Captured traffic list
			ui.Scroll().Width(Space6 * 18).Shrink(0).FillHeight().Scrollbars().Children(func() {
				ui.Column().FillWidth().Gap(Space1).Children(func() {
					limit := min(len(entries), 100)
					for i := 0; i < limit; i++ {
						e := entries[i]
						ui.Key(e.ID)
						isSel := e.ID == s.selectedID
						bg := theme.Card
						if isSel {
							bg = a.palette.RailActive
						}
						statusCol := a.palette.StatusColor(theme, e.StatusCode)
						row := ui.Row().FillWidth().Pad(Space2).Gap(Space2).Items(ui.Center).
							Background(bg).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).
							HitWith(ui.ID(), e.Method+" "+e.URL, gfx.HitOptions{Role: gfx.RoleButton, Selected: isSel}).
							Hover(ui.Look{}.Background(theme.Hover)).Children(func() {
							ui.Text(e.Method).Width(Space6 * 2).Bold().FontSize(theme.Metrics.FontSizeS)
							ui.Text(strconv.Itoa(e.StatusCode)).Width(Space6 * 2).Bold().Color(statusCol).FontSize(theme.Metrics.FontSizeS)
							ui.Text(e.URL).Grow(1).Ellipsis().FontSize(theme.Metrics.FontSizeS)
							ui.Text(fmt.Sprintf("%dms", e.Duration.Milliseconds())).Muted().FontSize(theme.Metrics.FontSizeS)
						})
						if row.Clicked() {
							id := e.ID
							ui.After(func() { s.selectedID = id })
						}
					}
				})
			})

			// Detail inspector
			ui.Scroll().Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
				entry := *selected
				ui.Column().FillWidth().Pad(Space3).Gap(Space3).Background(theme.Card).
					Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
					ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
						ui.Text(entry.Method + " " + entry.URL).Bold().Grow(1).Ellipsis()
						if ui.Button(l.CaptureOpenTab).Icon(icons.ExternalLink).Small().Clicked() {
							ui.After(func() {
								a.OpenRequest(entry.ToRequest(), "")
							})
						}
						if ui.Button(l.CaptureSaveCol).Icon(icons.Save).Small().Outline().Clicked() {
							ui.After(func() {
								a.saveCapturedToCollection(entry)
							})
						}
						if ui.Button(l.CaptureSendLoadTest).Icon(icons.Activity).Small().Outline().Clicked() {
							ui.After(func() {
								a.sendCapturedToLoadTest([]capture.Entry{entry}, false)
							})
						}
					})
					ui.Divider()
					ui.Text(l.CaptureReqHeaders).Bold()
					ui.Key("req-hdr")
					a.captureKVBlock(entry.RequestHeaders)
					if entry.RequestBody != "" {
						ui.Text(l.CaptureReqBody).Bold()
						ui.Paragraph(entry.RequestBody, 16).Mono().FillWidth().Pad(Space2).
							Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
					}
					ui.Text(l.CaptureResHeaders).Bold()
					ui.Key("res-hdr")
					a.captureKVBlock(entry.ResponseHeaders)
					if entry.ResponseBody != "" {
						ui.Text(l.CaptureResBody).Bold()
						ui.Paragraph(entry.ResponseBody, 16).Mono().FillWidth().Pad(Space2).
							Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
					}
				})
			})
		})
	})
}

func (a *App) captureKVBlock(kvs []model.KV) {
	theme := ui.PageTheme()
	if len(kvs) == 0 {
		ui.Text("—").Muted().FontSize(theme.Metrics.FontSizeS)
		return
	}
	var lines []string
	for _, kv := range kvs {
		lines = append(lines, kv.Key+": "+kv.Value)
	}
	ui.Paragraph(strings.Join(lines, "\n"), 12).Mono().FillWidth().Pad(Space2).
		FontSize(theme.Metrics.FontSizeS).Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
}

func (a *App) saveCapturedToCollection(entry capture.Entry) {
	cols := a.Svc.Collections.List()
	var colID string
	if len(cols) > 0 {
		colID = cols[0].ID
	} else {
		created, err := a.Svc.Collections.Create(a.S.P3.CaptureTitle)
		if err != nil {
			a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
			return
		}
		colID = created.ID
	}
	if _, err := a.Svc.Collections.SaveRequest(colID, "", entry.ToRequest()); err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		return
	}
	a.Toast(a.S.P3.CaptureSavedCol, "", ui.ToastSuccess)
}
