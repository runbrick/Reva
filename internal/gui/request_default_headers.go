package gui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const revaDefaultUserAgent = "Reva/0.1"

type defaultHeadersState struct {
	show   bool
	fields map[string]*varFieldState
}

func (s *defaultHeadersState) field(key string) *varFieldState {
	if s.fields == nil {
		s.fields = make(map[string]*varFieldState)
	}
	f := s.fields[key]
	if f == nil {
		f = &varFieldState{}
		s.fields[key] = f
	}
	return f
}

type defaultHeaderSpec struct {
	key         string
	value       string
	placeholder string
	description string
}

func defaultHeadersForRequest(req model.Request, labels *i18n.Request) []defaultHeaderSpec {
	specs := []defaultHeaderSpec{
		{
			key:         "User-Agent",
			value:       revaDefaultUserAgent,
			placeholder: revaDefaultUserAgent,
			description: labels.DefaultHeaderDescUA,
		},
		{
			key:         "Host",
			value:       requestURLHost(req.URL),
			placeholder: labels.DefaultHeaderAuto,
			description: labels.DefaultHeaderDescHost,
		},
		{
			key:         "Accept-Encoding",
			value:       "gzip",
			placeholder: "gzip",
			description: labels.DefaultHeaderDescEncoding,
		},
		{
			key:         "Connection",
			value:       "keep-alive",
			placeholder: "keep-alive",
			description: labels.DefaultHeaderDescConnection,
		},
	}
	if ct := defaultContentTypeForBody(req.Body); ct != "" {
		specs = append(specs, defaultHeaderSpec{
			key:         "Content-Type",
			value:       ct,
			placeholder: ct,
			description: labels.DefaultHeaderDescContentType,
		})
	}
	return specs
}

func defaultContentTypeForBody(body model.Body) string {
	switch body.Mode {
	case "", model.BodyNone:
		return ""
	case model.BodyJSON:
		return "application/json"
	case model.BodyRaw:
		if strings.TrimSpace(body.ContentType) != "" {
			return body.ContentType
		}
		return "text/plain"
	case model.BodyURLEncoded:
		return "application/x-www-form-urlencoded"
	case model.BodyFormData:
		return "multipart/form-data; boundary=<auto>"
	case model.BodyBinary:
		return "application/octet-stream"
	default:
		return ""
	}
}

func requestURLHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if cut := strings.IndexAny(s, "/?#"); cut >= 0 {
		s = s[:cut]
	}
	if at := strings.LastIndex(s, "@"); at >= 0 {
		s = s[at+1:]
	}
	return strings.TrimSpace(s)
}

func findEnabledHeaderIndex(headers []model.KV, key string) int {
	for i, h := range headers {
		if !h.Disabled && strings.EqualFold(strings.TrimSpace(h.Key), key) {
			return i
		}
	}
	return -1
}

func (a *App) requestHeadersSection(c ui.C, t *Tab, s *requestTabState) bool {
	labels := &a.S.Request
	theme := c.Theme()
	specs := defaultHeadersForRequest(t.Request, labels)

	hiddenCount := 0
	for _, spec := range specs {
		if findEnabledHeaderIndex(t.Request.Headers, spec.key) < 0 {
			hiddenCount++
		}
	}

	toggleLabel := labels.DefaultHeadersHide
	if !s.defaultHeaders.show {
		if hiddenCount > 0 {
			toggleLabel = fmt.Sprintf(labels.DefaultHeadersHidden, hiddenCount)
		} else {
			toggleLabel = labels.DefaultHeadersShow
		}
	}

	const checkColW float32 = 44
	rowH := theme.Metrics.ControlHeight

	hooks := kvTableHooks{
		toolbarLeft: func() {
			btn := ui.ButtonBase(c.Key("toggle-default-headers"), toggleLabel).Height(26).PadX(Space2).Gap(Space1).
				Radius(theme.Metrics.RadiusControl).Border(1, theme.Border).Background(theme.Card).Shrink(0).
				Hover(ui.Look{}.Background(theme.Hover).Border(a.palette.BorderStrong)).
				Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
			if s.defaultHeaders.show {
				btn.Background(a.palette.Subtle).Border(1, theme.Primary.WithAlpha(0.45))
			}
			btn.Children(func() {
				iconColor := theme.MutedForeground
				if s.defaultHeaders.show {
					iconColor = theme.Primary
				}
				ui.Icon(c, icons.Eye).Size(12, 12).Color(iconColor)
				txt := ui.Text(c, toggleLabel).FontSize(theme.Metrics.FontSizeS)
				if s.defaultHeaders.show {
					txt.Color(theme.Primary)
				} else {
					txt.Muted()
				}
			})
			if btn.Clicked() {
				s.defaultHeaders.show = !s.defaultHeaders.show
			}
		},
	}

	if s.defaultHeaders.show {
		hooks.prependRows = func() bool {
			edited := false
			for _, spec := range specs {
				headerSpec := spec
				overrideIdx := findEnabledHeaderIndex(t.Request.Headers, headerSpec.key)
				overridden := overrideIdx >= 0
				currentValue := headerSpec.value
				if overridden {
					currentValue = t.Request.Headers[overrideIdx].Value
				}
				editValue := currentValue
				fieldState := s.defaultHeaders.field(headerSpec.key)

				rowCtx := c.Key("default-header-" + headerSpec.key)
				row := ui.Row(rowCtx).FillWidth().Height(rowH).Items(ui.Center).Background(a.palette.Subtle)
				row.Children(func() {
					ui.Row(c).Width(checkColW).Shrink(0).Center().Children(func() {
						checked := true
						cb := ui.Checkbox(c, &checked, "").Label(labels.Enabled + " " + headerSpec.key).Disabled(true)
						_ = cb
					})
					ui.Row(c).Basis(0).Grow(1).MinWidth(0).PadX(Space2).Items(ui.Center).Children(func() {
						ui.Text(c, headerSpec.key).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
					})
					cellStyle := varFieldStyle{
						height:   rowH - 2,
						padX:     Space2,
						bgColor:  theme.Card,
						grow:     1,
						hasBasis: true,
						basis:    0,
					}
					if a.varTextField(c.Part("def-val"), t, fieldState, &editValue, headerSpec.key, headerSpec.placeholder, cellStyle).Changed() {
						if overrideIdx >= 0 {
							t.Request.Headers[overrideIdx].Value = editValue
						} else {
							t.Request.Headers = append(t.Request.Headers, model.KV{
								Key:         headerSpec.key,
								Value:       editValue,
								Description: headerSpec.description,
							})
							overrideIdx = len(t.Request.Headers) - 1
							overridden = true
						}
						edited = true
					}
					ui.Row(c).Basis(0).Grow(1).MinWidth(0).PadX(Space2).Gap(Space1).Items(ui.Center).Children(func() {
						badgeText := labels.DefaultHeaderBadge
						badgeBg := theme.Muted
						badgeFg := theme.MutedForeground
						if overridden {
							badgeText = labels.DefaultHeaderEditedBadge
							badgeBg = theme.Primary.WithAlpha(0.14)
							badgeFg = theme.Primary
						}
						ui.Row(c).Shrink(0).PadX(Space1 + 2).PadY(1).Radius(gfx.RadiusFull).Background(badgeBg).Children(func() {
							ui.Text(c, badgeText).FontSize(10).Color(badgeFg).Bold()
						})
						ui.Text(c, headerSpec.description).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).MinWidth(0).Ellipsis()
					})
					ui.Row(c).Width(28).Shrink(0).Center().Children(func() {
						if overridden {
							resetIdx := overrideIdx
							if ui.Button(c.Key("reset"), labels.DefaultHeaderReset).Icon(icons.RefreshCw).IconOnly().Ghost().Size(28, 28).Tooltip(labels.DefaultHeaderReset).Clicked() {
								edited = true
								c.After(func() {
									if resetIdx >= 0 && resetIdx < len(t.Request.Headers) &&
										!t.Request.Headers[resetIdx].Disabled &&
										strings.EqualFold(strings.TrimSpace(t.Request.Headers[resetIdx].Key), headerSpec.key) {
										t.Request.Headers = slices.Delete(t.Request.Headers, resetIdx, resetIdx+1)
										if resetIdx < len(s.headers.rows) {
											s.headers.rows = slices.Delete(s.headers.rows, resetIdx, resetIdx+1)
										}
										t.Dirty = true
									}
								})
							}
						}
					})
				})
				ui.Row(c).FillWidth().Height(1).Background(a.palette.BorderSubtle)
			}
			return edited
		}

		// Skip the first enabled override row for each default header while the
		// default headers section is expanded, since it is edited inline above.
		hooks.skipRow = func(i int) bool {
			for _, spec := range specs {
				if findEnabledHeaderIndex(t.Request.Headers, spec.key) == i {
					return true
				}
			}
			return false
		}
	}

	return a.kvTableWithHooks(c, &s.headers, &t.Request.Headers, "", labels.HeaderName, labels.HeaderValue, labels.Description, labels.AddHeader, hooks)
}
