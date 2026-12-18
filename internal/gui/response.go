package gui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/runbrick/reva/internal/format"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

const responseDisplayLimit = 2 * 1024 * 1024

var responseSections = []responseSection{responseBody, responseHeaders, responseCookies, responseTimeline, responseTrace, responseTests}
var responseStreamSections = []responseSection{responseEvents, responseBody, responseHeaders, responseCookies, responseTimeline, responseTrace, responseTests}
var responseModes = []responseMode{responsePretty, responseRaw, responsePreview}

type responseSection int

const (
	responseBody responseSection = iota
	responseHeaders
	responseCookies
	responseTimeline
	responseTrace
	responseTests
	responseEvents
)

type responseMode int

const (
	responsePretty responseMode = iota
	responseRaw
	responsePreview
)

// responseView keeps each request tab's selection and most recent immutable
// response. Repainting, switching sections or visiting another tab reuses it.
type responseView struct {
	section                     responseSection
	mode                        responseMode
	source                      *model.Response
	raw, pretty, duration, size string
	rawLimited, prettyLimited   bool
	json, xml                   bool
	testsCount                  int
	testsPattern, testsLabel    string
	traceCount                  int
	tracePattern, traceLabel    string
	rawTokens, prettyTokens     [][]format.Token
	prettyFolds                 []format.JSONFold
	code                        responseCodeView
	wrap, find                  bool
	query, searched, searchBody string
	matches                     []text.Span
	match                       int
	count, countPattern         string
	countIndex, countTotal      int
	findKey                     func(gfx.KeyEvent) gfx.EventResult
	filter                      responseFilterState
	previewText                 string
	previewHTML                 bool
	previewImage                gfx.Bitmap
	cookieExpires               []string
	phaseTimes                  []string
	phaseTimePattern            string
	phaseShares                 []float32
	openLink                    func(string)
}

// responseState is the response viewer's UI state. Owned by the response PR.
type responseState struct {
	views map[int]*responseView
}

// prepare runs only when the shell installs a new response pointer.
func (v *responseView) prepare(r *model.Response) {
	if v.source == r {
		return
	}
	v.source = r
	v.filter = responseFilterState{query: v.filter.query}
	body := r.Body
	v.rawLimited = len(body) > responseDisplayLimit
	if v.rawLimited {
		end := responseDisplayLimit
		for end > 0 && !utf8.RuneStart(body[end]) {
			end--
		}
		body = body[:end]
	}
	v.raw = string(body)
	v.pretty, v.prettyLimited = v.raw, v.rawLimited
	// Format the received body before limiting its display, so a large valid
	// JSON or XML response still shows an indented prefix in Pretty mode.
	// Invalid or incomplete payloads fall back to the original text.
	v.json = format.IsJSON(r.Header("Content-Type"), r.Body)
	v.xml = !v.json && format.IsXML(r.Header("Content-Type"), r.Body)
	v.duration, v.size = format.Duration(r.Duration), format.ByteSize(r.Size)
	v.prettyFolds = nil
	switch {
	case v.json:
		if pretty, err := format.PrettyJSON(r.Body); err == nil {
			v.pretty, v.prettyLimited = responseDisplayText(pretty)
			v.prettyFolds = format.JSONFolds(v.pretty)
		}
		v.rawTokens = format.TokenizeJSON(v.raw)
		v.prettyTokens = v.rawTokens
		if v.pretty != v.raw {
			v.prettyTokens = format.TokenizeJSON(v.pretty)
		}
	case v.xml:
		if pretty, err := format.PrettyXML(r.Body); err == nil {
			v.pretty, v.prettyLimited = responseDisplayText(pretty)
		}
		if v.rawLimited && format.ValidXML(r.Body) {
			v.rawTokens = format.TokenizeXMLDraft(v.raw)
		} else {
			v.rawTokens = format.TokenizeXML(v.raw)
		}
		v.prettyTokens = v.rawTokens
		if v.pretty != v.raw {
			if v.prettyLimited {
				v.prettyTokens = format.TokenizeXMLDraft(v.pretty)
			} else {
				v.prettyTokens = format.TokenizeXML(v.pretty)
			}
		}
	default:
		v.rawTokens = nil
		v.prettyTokens = nil
	}
	v.code = responseCodeView{onOpenLink: v.openLink}
	v.searchBody = ""
	v.searched = ""
	v.matches = nil
	v.match = 0
	v.previewText, v.previewImage = "", gfx.Bitmap{}
	contentType := strings.ToLower(r.Header("Content-Type"))
	v.previewHTML = strings.HasPrefix(contentType, "text/html")
	if v.previewHTML {
		v.previewText = format.HTMLText(v.raw)
	} else if strings.HasPrefix(contentType, "image/") {
		v.previewImage = responseImage(r.Body)
	}
	v.cookieExpires = make([]string, len(r.Cookies))
	for i, cookie := range r.Cookies {
		if !cookie.Expires.IsZero() {
			v.cookieExpires[i] = cookie.Expires.UTC().Format(time.RFC3339)
		}
	}
	v.phaseTimes = make([]string, len(r.Timeline))
	v.phaseTimePattern = ""
	v.phaseShares = make([]float32, len(r.Timeline))
	var total time.Duration
	for _, phase := range r.Timeline {
		total += max(phase.Duration, 0)
	}
	for i, phase := range r.Timeline {
		if total > 0 {
			v.phaseShares[i] = float32(float64(max(phase.Duration, 0)) / float64(total))
		}
	}
	if v.findKey == nil {
		v.findKey = v.onFindKey
	}
}

// responseImage converts standard-library image formats to Viva's immutable
// premultiplied BGRA bitmap once. Bound decoded dimensions before allocating.
func responseImage(body []byte) gfx.Bitmap {
	config, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 16*1024*1024 {
		return gfx.Bitmap{}
	}
	source, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return gfx.Bitmap{}
	}
	w, h := config.Width, config.Height
	pixels := make([]byte, w*h*4)
	bounds := source.Bounds()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, a := source.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			i := (y*w + x) * 4
			pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = byte(b>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	return gfx.Bitmap{Pix: pixels, Width: w, Height: h, Stride: w * 4}
}

func responseDisplayText(value string) (string, bool) {
	if len(value) <= responseDisplayLimit {
		return value, false
	}
	end := responseDisplayLimit
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return strings.Clone(value[:end]), true
}

func (a *App) pruneResponseViews() {
	for id := range a.response.views {
		open := false
		for _, tab := range a.tabs {
			if tab.ID == id {
				open = true
				break
			}
		}
		if !open {
			delete(a.response.views, id)
		}
	}
}

// responsePane declares the response of t: status, duration, size, headers
// and body (pretty / raw).
func (a *App) responsePane(c ui.C, t *Tab) {
	streaming := t.sse != nil && t.sse.status != 0
	if t.Response != nil && (streaming || !t.Sending && t.Err == "") {
		a.responseResult(c, t)
		return
	}
	if !streaming && !t.Sending && t.Err == "" {
		a.responsePlaceholder(c)
		return
	}
	ui.Column(c).Fill().Pad(Space4).Gap(Space2).Background(a.palette.Surface).Children(func() {
		switch {
		case streaming:
			a.responseSSE(c, t)
		case t.Sending:
			ui.Row(c).Gap(Space2).Items(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, a.S.Response.Sending).Muted()
			})
		case t.Err != "":
			ui.Row(c).Gap(Space2).Items(ui.Center).Children(func() {
				ui.Icon(c, icons.CircleX).Size(Space4, Space4).Color(c.Theme().Danger)
				ui.Text(c, a.S.Response.ErrorTitle).Bold().Color(c.Theme().Danger)
			})
			ui.Scroll(c).FillWidth().Grow(1).Scrollbars().Children(func() {
				ui.Column(c).FillWidth().Gap(Space3).Children(func() {
					message := t.Err
					if t.failedRedirects != nil {
						message = i18n.ResponseRedirectsFor(a.S.Lang).RequestFailed
					}
					ui.Paragraph(c, message, 0).Color(c.Theme().Danger)
					if t.tlsVerifyErr && t.failedRedirects == nil {
						a.responseTLSErrorHelp(c.Key("tls-error-help"), t)
					}
					if t.failedRedirects != nil {
						a.responseRedirects(c.Key("failed-redirects"), t.failedRedirects)
					} else if t.failedTrace != nil {
						a.responseTraceContent(c.Key("failed-trace"), nil, t.failedTrace)
					}
				})
			})
		}
	})
}

func (a *App) responseTLSErrorHelp(c ui.C, t *Tab) {
	theme, s := c.Theme(), &a.S.Response
	verifyOn := t.Request.Options.Resolve(a.Svc.Settings.Get()).VerifyTLS != model.ToggleOff
	ui.Column(c).FillWidth().Pad(Space3).Gap(Space2).Background(a.palette.Subtle).
		Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Icon(c, icons.TriangleAlert).Size(Space4, Space4).Color(a.palette.Warning)
			ui.Text(c, s.TLSErrorTitle).Bold().FontSize(theme.Metrics.FontSizeS)
		})
		ui.Paragraph(c, s.TLSErrorHint, 0).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
		ui.Flow(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			if verifyOn {
				if ui.Button(c.Key("tls-disable-retry"), s.TLSDisableAndRetry).Icon(icons.RefreshCw).Small().Clicked() {
					c.After(func() {
						t.Request.Options.VerifyTLS = model.ToggleOff
						t.Dirty = true
						a.Send(t)
					})
				}
			}
			if ui.Button(c.Key("tls-open-settings"), s.TLSOpenSettings).Icon(icons.Settings).Small().Outline().Clicked() {
				c.After(func() {
					a.settings.section = studioRequests
					a.openSettings()
				})
			}
		})
	})
}

func (a *App) responsePlaceholder(c ui.C) {
	theme := c.Theme()
	ui.Row(c).FillWidth().Height(TabBarHeight).Shrink(0).PadX(Space4).Gap(Space2).
		Items(ui.Center).Background(a.palette.Subtle).Children(func() {
		ui.Icon(c, icons.Braces).Size(Space4, Space4).Color(theme.MutedForeground)
		ui.Text(c, a.S.Response.Title).FontSize(theme.Metrics.FontSizeS).Bold()
	})
	ui.Divider(c)
	shortcut := a.S.Response.SendShortcut
	if a.Platform == "darwin" {
		shortcut = a.S.Response.MacSendShortcut
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Gap(Space2).Children(func() {
		ui.Row(c).Size(Space6*2, Space6*2).Radius(gfx.RadiusFull).Background(a.palette.RailActive).
			Center().Children(func() { ui.Icon(c, icons.Send).Size(Space6, Space6).Color(theme.Primary) })
		ui.Paragraph(c, a.S.Response.EmptyHint, 0).TextCenter().FontSize(theme.Metrics.FontSizeS).Muted()
		ui.Text(c, shortcut).Mono().FontSize(theme.Metrics.FontSizeS).Muted().PadX(Space2).PadY(2).
			Radius(theme.Metrics.RadiusControl).Background(a.palette.Subtle).Border(1, theme.Border)
	})
}

func (a *App) responsePaneWidth(c ui.C) float32 {
	avail := max(c.Bounds().Width-a.sideSplit.Pos-RailWidth-splitDividerThickness, 0)
	if a.workbenchLayout != model.WorkbenchLayoutVertical {
		span := a.mainSplitH.Span
		if span <= 0 {
			span = avail
		}
		if a.mainSplitH.Pos > 0 && a.mainSplitH.Pos < span {
			return max(span-a.mainSplitH.Pos-splitDividerThickness, 0)
		}
		return max(span-splitDividerThickness, 0) / 2
	}
	return avail
}

func (a *App) responseResult(c ui.C, t *Tab) {
	if a.response.views == nil {
		a.response.views = make(map[int]*responseView)
	}
	v := a.response.views[t.ID]
	if v == nil {
		v = &responseView{}
		a.response.views[t.ID] = v
	}
	if v.openLink == nil {
		v.openLink = a.openResponseLink
	}
	sections := responseSections
	if t.sse != nil && t.sse.status != 0 {
		sections = responseStreamSections
		if v.source != t.Response {
			v.section = responseEvents
		}
	} else if v.section == responseEvents {
		v.section = responseBody
	}
	v.prepare(t.Response)
	if v.phaseTimePattern != a.S.Response.PhaseDuration {
		v.phaseTimePattern = a.S.Response.PhaseDuration
		for i, phase := range t.Response.Timeline {
			v.phaseTimes[i] = fmt.Sprintf(v.phaseTimePattern, float64(phase.Duration)/float64(time.Millisecond))
		}
	}
	if v.testsPattern != a.S.Response.TestsCount || v.testsCount != len(t.Tests) {
		v.testsPattern, v.testsCount = a.S.Response.TestsCount, len(t.Tests)
		v.testsLabel = fmt.Sprintf(v.testsPattern, v.testsCount)
	}
	if hops := responseTraceHopCount(t.Response); v.tracePattern != a.S.Response.TraceCount || v.traceCount != hops {
		v.tracePattern, v.traceCount = a.S.Response.TraceCount, hops
		v.traceLabel = fmt.Sprintf(v.tracePattern, v.traceCount)
	}
	theme := c.Theme()
	statusColor := a.palette.StatusColor(theme, t.Response.StatusCode)
	labels := &a.S.Response
	stacked := a.responsePaneWidth(c) < 560
	renderMeta := func() {
		ui.Row(c).MaxWidth(Space6*9).MinWidth(Space6*2).PadX(Space2).PadY(Space1).Gap(Space1).Items(ui.Center).
			Hit(ui.ID(c.Part("response-status")), t.Response.Status).Tooltip(t.Response.Status).
			Radius(gfx.RadiusFull).Background(statusColor.WithAlpha(0.14)).Children(func() {
			statusDot(c, statusColor)
			ui.Text(c, t.Response.Status).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Bold().Color(statusColor).Ellipsis()
		})
		ui.Text(c, v.duration).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Shrink(0)
		ui.Text(c, v.size).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Shrink(0)
		if stacked {
			ui.Spacer(c)
		} else {
			ui.Divider(c).Vertical().Height(Space4)
		}
		a.responseCopyButton(c, t.Response)
	}
	if stacked {
		ui.Column(c).FillWidth().Shrink(0).Background(a.palette.Subtle).Children(func() {
			a.responseTabs(c, v, sections, true)
			ui.Row(c).FillWidth().Height(1).Background(a.palette.BorderSubtle)
			ui.Row(c).FillWidth().Height(theme.Metrics.ControlHeight).PadX(Space2).Gap(Space2).Items(ui.Center).Children(renderMeta)
		})
	} else {
		ui.Row(c).FillWidth().Shrink(0).PadX(Space2).Gap(Space2).Items(ui.Center).
			Background(a.palette.Subtle).Children(func() {
			a.responseTabs(c, v, sections, false)
			renderMeta()
		})
	}
	ui.Divider(c)
	if t.Response.Truncated {
		ui.Paragraph(c, labels.Truncated, 0).Pad(Space2).Color(a.palette.Warning)
	}
	if v.section == responseBody {
		a.responseWorkbench(c, t, v)
		return
	}
	ui.Column(c).FillWidth().Grow(1).PadX(Space4).PadY(Space2).Gap(Space2).Children(func() {
		switch v.section {
		case responseEvents:
			a.responseSSE(c, t)
		case responseHeaders:
			a.responseHeaderTable(c, t.Response)
		case responseCookies:
			a.responseCookieTable(c, v)
		case responseTimeline:
			a.responseTimelineChart(c, v)
		case responseTrace:
			a.responseTraceSection(c, t.Response)
		case responseTests:
			a.testsSection(c, t)
		}
	})
}

func (a *App) responseTabs(c ui.C, v *responseView, sections []responseSection, stacked bool) {
	labels := &a.S.Response
	tabs := ui.Flow(c).FocusGroup(ui.FocusHorizontal)
	if stacked {
		tabs.FillWidth().PadX(Space2)
	} else {
		tabs.Basis(0).Grow(1).MinWidth(0)
	}
	tabs.Children(func() {
		for _, section := range sections {
			label := labels.Body
			switch section {
			case responseEvents:
				label = labels.SSEEvents
			case responseHeaders:
				label = labels.Headers
			case responseCookies:
				label = labels.Cookies
			case responseTimeline:
				label = labels.Timeline
			case responseTrace:
				label = labels.Trace
				if v.traceCount > 1 {
					label = v.traceLabel
				}
			case responseTests:
				label = labels.Tests
				if v.testsCount > 0 {
					label = v.testsLabel
				}
			}
			tab := ui.TabBase(c.KeyInt(int(section)), &v.section, section, label)
			a.workbenchTab(c, tab, label, v.section == section, nil)
		}
	})
}

func (a *App) responseCopy(c ui.C, body string) {
	c.After(func() {
		if err := app.SetClipboardText(body); err != nil {
			a.Toast(a.S.Response.CopyError, err.Error(), ui.ToastError)
		}
	})
}

func (a *App) responseCopyButton(c ui.C, r *model.Response) {
	if ui.Button(c, a.S.Response.Copy).Icon(icons.Copy).IconOnly().Ghost().Tooltip(a.S.Response.Copy).Clicked() {
		a.responseCopy(c, string(r.Body))
	}
}

func (a *App) responseWorkbench(c ui.C, t *Tab, v *responseView) {
	ui.Row(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).Grow(1).FillHeight().Children(func() { a.responseBodyView(c, t, v) })
	})
	a.responseFilterModal(c.Key("json-filter"), v)
}

func (a *App) responseBodyView(c ui.C, t *Tab, v *responseView) {
	pane := ui.Column(c).FillWidth().Grow(1)
	if pane.Shortcut(ui.Primary, "f") && v.mode != responsePreview {
		v.find = true
	}
	if pane.Shortcut(ui.Primary, "a") && v.mode != responsePreview && v.code.editor != nil {
		v.code.editor.SetSelection(text.Range{End: v.code.editor.RuneCount()})
	}
	if pane.Shortcut(ui.Primary, "c") && v.mode != responsePreview && v.code.editor != nil {
		if selected := v.code.selectedText(); selected != "" {
			a.responseCopy(c, selected)
		}
	}
	pane.Children(func() { a.responseBodyContent(c, t, v) })
}

func (a *App) responseModeLabel(mode responseMode) string {
	switch mode {
	case responseRaw:
		return a.S.Response.Raw
	case responsePreview:
		return a.S.Response.Preview
	default:
		return a.S.Response.Pretty
	}
}

func (v *responseView) syncCodeView() (body string, limited bool) {
	tokens, folds := v.prettyTokens, v.prettyFolds
	body, limited = v.pretty, v.prettyLimited
	if v.mode == responseRaw {
		body, tokens, limited, folds = v.raw, v.rawTokens, v.rawLimited, nil
	}
	if v.code.onOpenLink == nil {
		v.code.onOpenLink = v.openLink
	}
	v.code.setWithOptions(body, tokens, folds, v.json, v.xml)
	return body, limited
}

func (a *App) openResponseLink(rawURL string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	req := model.NewRequest(storage.NewID())
	req.Method = model.MethodGet
	req.URL = rawURL
	requestParamsFromURL(&req)
	t := a.NewTab()
	t.Request = req
	a.Main = PageWorkbench
	if a.Section == SectionEnvironments {
		a.Section = SectionAPIs
	}
}

func (a *App) responseBodyContent(c ui.C, t *Tab, v *responseView) {
	theme := c.Theme()
	if v.mode != responsePreview {
		v.syncCodeView()
	}
	paneWidth := a.responsePaneWidth(c)
	compactTools := paneWidth < 540
	ultraCompact := paneWidth < 360
	barPadX, barGap := Space3, Space2
	pillPadX, btnSize := float32(8), float32(26)
	if compactTools {
		barPadX, barGap = Space2, Space1
	}
	if ultraCompact {
		pillPadX, btnSize = 6, 22
	}
	ui.Flow(c).FillWidth().Shrink(0).PadX(barPadX).PadY(Space1).Gap(barGap).LineGap(Space1).Items(ui.Center).Justify(ui.Between).
		Background(theme.Card).Children(func() {
		ui.Row(c).Gap(barGap).Items(ui.Center).Children(func() {
			ui.Row(c).Pad(2).Gap(2).Shrink(0).Background(a.palette.InputBg).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).
				FocusGroup(ui.FocusHorizontal).Children(func() {
				for _, mode := range responseModes {
					label := a.responseModeLabel(mode)
					pill := ui.RadioBase(c.KeyInt(int(mode)), &v.mode, mode, label).
						PadX(pillPadX).Height(22).Radius(Space1).Shrink(0).
						Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
					fg := theme.MutedForeground
					if v.mode == mode {
						fg = theme.Foreground
						pill.Background(theme.Card).Border(1, theme.Border)
					}
					pill.Children(func() {
						lbl := ui.Text(c, label).FontSize(11).Color(fg)
						if v.mode == mode {
							lbl.Bold()
						}
					})
				}
			})
			if !ultraCompact {
				if v.json {
					ui.Text(c, "JSON").FontSize(10).Mono().Bold().Muted().PadX(6).
						Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).Shrink(0)
				} else if v.xml {
					ui.Text(c, "XML").FontSize(10).Mono().Bold().Muted().PadX(6).
						Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).Shrink(0)
				}
			}
		})
		ui.Row(c).Gap(barGap).Items(ui.Center).Children(func() {
			if ui.Button(c, a.S.Response.Wrap).Icon(icons.WrapText).IconOnly().Ghost().Size(btnSize, btnSize).Tooltip(a.S.Response.Wrap).Disabled(v.mode == responsePreview).Shrink(0).Clicked() {
				v.wrap = !v.wrap
			}
			if v.mode == responsePretty && v.json && v.code.hasFolds() {
				if ui.Button(c, a.S.Response.CollapseAll).Icon(icons.ChevronsDownUp).IconOnly().Ghost().Size(btnSize, btnSize).
					Tooltip(a.S.Response.CollapseAll).Disabled(v.code.allCollapsed()).Shrink(0).Clicked() {
					v.code.collapseAll()
				}
				if ui.Button(c, a.S.Response.ExpandAll).Icon(icons.ChevronsUpDown).IconOnly().Ghost().Size(btnSize, btnSize).
					Tooltip(a.S.Response.ExpandAll).Disabled(!v.code.anyCollapsed()).Shrink(0).Clicked() {
					v.code.expandAll()
				}
			}
			filterLabel := i18n.ResponseFilterFor(a.S.Lang).Open
			filterBtn := ui.Button(c, filterLabel).Shrink(0).Tooltip(filterLabel)
			if compactTools {
				filterBtn.Icon(icons.ListFilter).IconOnly().Ghost().Size(btnSize, btnSize)
			} else {
				filterBtn.Small().Outline()
			}
			if filterBtn.Clicked() {
				v.filter.open = true
			}
			if ui.Button(c, a.S.Response.Search).Icon(icons.Search).IconOnly().Ghost().Size(btnSize, btnSize).Tooltip(a.S.Response.Search).Disabled(v.mode == responsePreview).Shrink(0).Clicked() {
				v.find = !v.find
			}
		})
	})
	if v.mode == responsePreview {
		ui.Column(c).FillWidth().Grow(1).Pad(Space3).Children(func() { a.responsePreviewView(c, v) })
		return
	}
	body, limited := v.syncCodeView()
	v.code.setFoldLabels(a.S.Response.CollapseLine, a.S.Response.ExpandLine)
	v.code.setLinkLabels(a.S.Response.OpenLink, a.S.Response.OpenLinkHint)
	if limited {
		ui.Paragraph(c, a.S.Response.DisplayLimit, 0).Pad(Space2).Muted()
	}
	if v.find {
		a.responseFindBar(c, v)
	}
	v.updateSearch(body)
	var marks []text.Span
	if v.find {
		marks = v.matches
	}
	// Recessed prototype .code-view container inside response card
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).PadX(Space3).PadBottom(Space2).Children(func() {
		ui.Column(c).Fill().Background(a.palette.InputBg).Border(1, a.palette.BorderSubtle).Radius(8).Clip().Children(func() {
			v.code.declare(c, a.S.Response.CodeBody, a.palette, v.wrap, marks)
		})
	})
}

func (v *responseView) updateSearch(body string) {
	if v.searched == v.query && v.searchBody == body {
		return
	}
	v.searched, v.searchBody, v.match = v.query, body, 0
	v.matches = v.matches[:0]
	if v.query == "" {
		return
	}
	for from := 0; from <= len(body); {
		at := strings.Index(body[from:], v.query)
		if at < 0 {
			break
		}
		at += from
		v.matches = append(v.matches, text.Span{Start: at, End: at + len(v.query)})
		from = at + len(v.query)
	}
	if len(v.matches) > 0 {
		v.code.selectMatch(v.matches[0])
	}
}

func (v *responseView) stepMatch(delta int) {
	if len(v.matches) == 0 {
		return
	}
	v.match = (v.match + delta + len(v.matches)) % len(v.matches)
	v.code.selectMatch(v.matches[v.match])
}

func (v *responseView) onFindKey(event gfx.KeyEvent) gfx.EventResult {
	command, ok := components.FindBarCommandForKey(event, true)
	if !ok {
		return gfx.EventResult{}
	}
	switch command {
	case components.FindBarNext:
		v.stepMatch(1)
	case components.FindBarPrevious:
		v.stepMatch(-1)
	case components.FindBarCloseCommand:
		v.find = false
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) responseFindBar(c ui.C, v *responseView) {
	ui.Row(c).FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
		ui.TextField(c, &v.query, a.S.Response.SearchHint, a.S.Response.SearchHint).Icon(icons.Search).Grow(1).AutoFocus().OnKey(v.findKey)
		v.updateSearch(v.code.snapshot.Value)

		if ui.Button(c, a.S.Response.PreviousMatch).Icon(icons.ChevronUp).IconOnly().Ghost().Disabled(len(v.matches) == 0).Clicked() {
			v.stepMatch(-1)
		}
		if ui.Button(c, a.S.Response.NextMatch).Icon(icons.ChevronDown).IconOnly().Ghost().Disabled(len(v.matches) == 0).Clicked() {
			v.stepMatch(1)
		}
		if len(v.matches) == 0 {
			ui.Text(c, a.S.Response.NoMatches).Muted()
		} else {
			if v.countPattern != a.S.Response.MatchCount || v.countIndex != v.match || v.countTotal != len(v.matches) {
				v.countPattern, v.countIndex, v.countTotal = a.S.Response.MatchCount, v.match, len(v.matches)
				v.count = fmt.Sprintf(v.countPattern, v.match+1, len(v.matches))
			}
			ui.Text(c, v.count).Muted()
		}
		if ui.Button(c, a.S.Response.CloseSearch).Icon(icons.X).IconOnly().Ghost().Clicked() {
			v.find = false
		}
	})
}

func (a *App) responsePreviewView(c ui.C, v *responseView) {
	ui.Scroll(c).FillWidth().Grow(1).Scrollbars().Children(func() {
		switch {
		case v.previewHTML:
			if v.previewText == "" {
				ui.Text(c, a.S.Response.EmptyPreview).Muted()
			} else {
				ui.Paragraph(c, v.previewText, 0).FillWidth()
			}
		case len(v.previewImage.Pix) > 0:
			width := min(float32(v.previewImage.Width), c.Bounds().Width-Space6*2)
			ui.Image(c, v.previewImage).Size(width, width*float32(v.previewImage.Height)/float32(v.previewImage.Width))
		default:
			ui.Row(c).Gap(Space2).Items(ui.Center).Children(func() {
				ui.Icon(c, icons.Eye).Size(Space4, Space4).Color(c.Theme().MutedForeground)
				ui.Text(c, a.S.Response.PreviewUnavailable).Muted()
			})
		}
	})
}

func (a *App) responseHeaderTable(c ui.C, r *model.Response) {
	ui.Scroll(c).FillWidth().Grow(1).Scrollbars().Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Gap(Space4).Pad(Space2).Background(a.palette.TableHeader).Children(func() {
				ui.Text(c, a.S.Response.HeaderName).Basis(0).Grow(2).MaxWidth(Space6 * 8).Bold().Ellipsis()
				ui.Text(c, a.S.Response.HeaderValue).Basis(0).Grow(3).Bold().Ellipsis()
			})
			ui.Divider(c)
			for i, header := range r.Headers {
				ui.Row(c.KeyInt(i)).FillWidth().Gap(Space4).PadX(Space2).Children(func() {
					ui.Paragraph(c, header.Key, 0).Basis(0).Grow(2).MaxWidth(Space6 * 8).Mono()
					ui.Paragraph(c, header.Value, 0).Basis(0).Grow(3).Mono()
				})
			}
			if len(r.Headers) == 0 {
				ui.Text(c, a.S.Response.NoHeaders).Muted()
			}
		})
	})
}

func (a *App) responseCookieTable(c ui.C, v *responseView) {
	if len(v.source.Cookies) == 0 {
		a.responseEmpty(c, icons.Cookie, a.S.Response.NoCookies)
		return
	}
	theme := c.Theme()
	if a.responsePaneWidth(c) < 640 {
		ui.Scroll(c).FillWidth().Grow(1).Scrollbars().Children(func() {
			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				for i, cookie := range v.source.Cookies {
					expires := v.cookieExpires[i]
					if expires == "" {
						expires = a.S.Response.SessionCookie
					}
					ui.Column(c.KeyInt(i)).FillWidth().Pad(Space2).Gap(Space1).
						Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
						ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
							ui.Text(c, cookie.Name).FontSize(theme.Metrics.FontSizeS).Mono().Bold().Shrink(0)
							ui.Text(c, cookie.Value).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Grow(1).MinWidth(0).Ellipsis()
						})
						ui.Row(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
							ui.Text(c, cookie.Domain).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Shrink(0)
							ui.Text(c, cookie.Path).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Shrink(0)
							ui.Text(c, expires).FontSize(theme.Metrics.FontSizeS).Mono().Muted().Grow(1).MinWidth(0).Ellipsis()
						})
						ui.Row(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
							ui.Text(c, a.S.Response.CookieHTTPOnly+": "+a.responseBool(cookie.HTTPOnly)).FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
							ui.Text(c, a.S.Response.CookieSecure+": "+a.responseBool(cookie.Secure)).FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
						})
					})
				}
			})
		})
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).Sideways().Scrollbars().Children(func() {
		ui.Column(c).FillWidth().MinWidth(Space6 * 43).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Pad(Space2).Gap(Space3).Background(a.palette.TableHeader).Children(func() {
				for i, label := range []string{a.S.Response.HeaderName, a.S.Response.HeaderValue, a.S.Response.CookieDomain, a.S.Response.CookiePath, a.S.Response.CookieExpires, a.S.Response.CookieHTTPOnly, a.S.Response.CookieSecure} {
					ui.Text(c, label).Width(responseCookieWidth(i)).Bold()
				}
			})
			for i, cookie := range v.source.Cookies {
				ui.Row(c.KeyInt(i)).FillWidth().PadX(Space2).Gap(Space3).Children(func() {
					expires := v.cookieExpires[i]
					if expires == "" {
						expires = a.S.Response.SessionCookie
					}
					for j, value := range []string{cookie.Name, cookie.Value, cookie.Domain, cookie.Path, expires, a.responseBool(cookie.HTTPOnly), a.responseBool(cookie.Secure)} {
						ui.Paragraph(c, value, 0).Width(responseCookieWidth(j)).Mono()
					}
				})
			}
		})
	})
}

func responseCookieWidth(column int) float32 {
	switch column {
	case 0, 2:
		return Space6 * 5
	case 1:
		return Space6 * 7
	case 4:
		return Space6 * 9
	default:
		return Space6 * 4
	}
}

func (a *App) responseBool(value bool) string {
	if value {
		return a.S.Response.Yes
	}
	return a.S.Response.No
}

func (a *App) responseEmpty(c ui.C, icon gfx.Icon, label string) {
	ui.Row(c).FillWidth().Gap(Space2).Pad(Space4).Items(ui.Center).Children(func() {
		ui.Icon(c, icon).Size(Space6, Space6).Color(c.Theme().MutedForeground)
		ui.Text(c, label).Muted()
	})
}

func (a *App) responseTimelineChart(c ui.C, v *responseView) {
	if len(v.source.Timeline) == 0 && len(v.source.Redirects) == 0 {
		a.responseEmpty(c, icons.Activity, a.S.Response.NoTimeline)
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).Scrollbars().Children(func() {
		ui.Column(c).FillWidth().Gap(Space3).Pad(Space2).Children(func() {
			if len(v.source.Redirects) != 0 {
				a.responseRedirects(c.Key("redirects"), v.source)
				if len(v.source.Timeline) == 0 {
					return
				}
				ui.Divider(c)
			}
			for i, phase := range v.source.Timeline {
				ui.Row(c.KeyInt(i)).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
					ui.Text(c, a.responsePhaseLabel(phase.Kind)).Width(Space6 * 6)
					ui.Progress(c, v.phaseShares[i]).Grow(1).Height(Space3)
					ui.Text(c, v.phaseTimes[i]).Width(Space6 * 5).Mono()
				})
			}
			ui.Divider(c)
			ui.Row(c).FillWidth().Gap(Space3).Children(func() {
				ui.Text(c, a.S.Response.Total).Bold()
				ui.Spacer(c)
				ui.Text(c, v.duration).Bold().Mono()
			})
		})
	})
}

func (a *App) responsePhaseLabel(kind model.PhaseKind) string {
	switch kind {
	case model.PhaseDNS:
		return a.S.Response.PhaseDNS
	case model.PhaseConnect:
		return a.S.Response.PhaseConnect
	case model.PhaseTLS:
		return a.S.Response.PhaseTLS
	case model.PhaseSend:
		return a.S.Response.PhaseSend
	case model.PhaseWait:
		return a.S.Response.PhaseWait
	case model.PhaseDownload:
		return a.S.Response.PhaseDownload
	default:
		return a.S.Response.PhaseOther
	}
}
