package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/runbrick/reva/internal/auth"
	"github.com/runbrick/reva/internal/format"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/importer"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type requestSection uint8

const (
	requestParams requestSection = iota
	requestHeaders
	requestBody
	requestAuth
	requestScripts
	requestSettings
)

var requestSections = []requestSection{requestParams, requestHeaders, requestBody, requestAuth, requestScripts, requestSettings}
var requestFileModes = []bool{false, true}
var requestAPIKeyLocations = []model.APIKeyIn{model.APIKeyInHeader, model.APIKeyInQuery}

// requestState keeps section selection and table identities separately per tab.
type requestState struct {
	tabs           map[int]*requestTabState
	cookies        manualCookieState
	fileDropTarget gfx.ID
	fileDropOver   bool
}

type requestTabState struct {
	auth                           authEditorState
	section                        requestSection
	params, headers, encoded, form kvTableState
	defaultHeaders                 defaultHeadersState
	jsonBody                       requestJSONEditor
	xmlBody                        requestJSONEditor
	rawXMLContentType, rawXMLText  string
	rawXMLChecked, rawIsXML        bool
	url                            string
	urlField                       varFieldState
	requestID                      string
	menu                           bool
	downloadJob                    *sendJob
	downloadPath                   string
	pickJob                        *requestDownloadPick
	pick                           *ui.EffectState[string, *requestDownloadPick]
	writeJob                       *requestDownload
	write                          *ui.EffectState[struct{}, *requestDownload]
	timeout                        string
	timeoutValue                   int
	graphQLBody, graphQLQuery      string
	graphQLVariables               string
	graphQLRaw, graphQLError       bool
	graphQLSchema                  graphQLSchemaState
	editorEnhance                  EditorEnhanceState
	captions                       [requestSettings + 1]requestSectionCaption
}

type requestSectionCaption struct {
	label, accessible, countLabel string
	count                         int
}

type requestDownload struct {
	path string
	body []byte
}

type requestDownloadPick struct {
	options app.SaveFileOptions
	body    []byte
}

func (a *App) requestTab(t *Tab) *requestTabState {
	if a.request.tabs == nil {
		a.request.tabs = make(map[int]*requestTabState)
	}
	s := a.request.tabs[t.ID]
	// OpenRequest can replace the request in an existing empty tab. Preserve
	// its authored URL and Params: sending merges them after expansion, where
	// raw placeholders may become equal or introduce URL delimiters. Parsing
	// or materializing query rows here could silently change that behavior.
	// Only explicit URL/table edits synchronize the two representations.
	if s == nil || s.requestID != t.Request.ID {
		s = &requestTabState{url: t.Request.URL, requestID: t.Request.ID, timeoutValue: t.Request.Options.TimeoutMs}
		if version, _ := soapBodyInfo(&t.Request); version != soapNone {
			s.section = requestBody
		}
		if s.timeoutValue > 0 {
			s.timeout = strconv.Itoa(s.timeoutValue)
		}
		s.headers.headers = true
		s.params.highlightVars = true
		s.headers.highlightVars = true
		s.encoded.highlightVars = true
		s.pick = ui.NewEffectKeyed(func(_ context.Context, job *requestDownloadPick) (string, error) {
			return app.SaveFile(job.options)
		})
		s.write = ui.NewEffectKeyed(func(_ context.Context, job *requestDownload) (struct{}, error) {
			return struct{}{}, os.WriteFile(job.path, job.body, 0600)
		})
		a.request.tabs[t.ID] = s
	}
	// Closing a tab releases its editor state on the next declaration.
	for id := range a.request.tabs {
		if !slices.ContainsFunc(a.tabs, func(tab *Tab) bool { return tab.ID == id }) {
			delete(a.request.tabs, id)
		}
	}
	return s
}

func (a *App) prepareRequestTab(t *Tab) (*requestTabState, bool) {
	s := a.requestTab(t)
	pastedCurl := false
	if s.url != t.Request.URL {
		if a.tryImportPastedCurl(t, s) {
			pastedCurl = true
		} else {
			requestParamsFromURL(&t.Request)
			s.url = t.Request.URL
		}
	}
	bulkChanged := s.params.syncBulk(&t.Request.Params)
	if s.params.sync(t.Request.Params) || bulkChanged {
		t.Dirty = true
		requestURLFromParams(&t.Request)
		s.url = t.Request.URL
	}
	return s, pastedCurl
}

func (a *App) requestBodyPane(c ui.C, t *Tab, s *requestTabState) {
	ui.Column(c).Fill().Children(func() {
		a.requestSectionTabs(c, t, s)
		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Pad(Space3).Gap(Space2).Children(func() {
				switch s.section {
				case requestParams:
					labels := a.S.Request
					if a.kvTableWithLabels(c, &s.params, &t.Request.Params, labels.QueryParameters, labels.ParamName, labels.ParamValue, labels.Description, labels.AddParam) {
						t.Dirty = true
						requestURLFromParams(&t.Request)
						s.url = t.Request.URL
						c.After(func() {
							t.Dirty = true
							requestURLFromParams(&t.Request)
							s.url = t.Request.URL
						})
					}
				case requestHeaders:
					if a.requestHeadersSection(c, t, s) {
						t.Dirty = true
					}
				case requestBody:
					a.requestBodySection(c, t, s)
				case requestAuth:
					a.requestAuthSection(c, t)
				case requestScripts:
					a.scriptsSection(c, t)
				case requestSettings:
					a.requestSettingsSection(c, t, s)
				}
			})
		})
	})
}

func (a *App) requestPane(c ui.C, t *Tab) {
	s, pastedCurl := a.prepareRequestTab(t)
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).FillWidth().PadX(Space3).PadY(Space2).Background(c.Theme().Card).Children(func() {
			a.requestURLBar(c, t, s, pastedCurl)
		})
		ui.Divider(c)
		a.requestBodyPane(c, t, s)
	})
	if ui.Shortcut(c, ui.Primary, "enter") && !t.Sending && !s.graphQLError {
		a.Send(t)
	}
	if ui.Shortcut(c, ui.Primary, "s") {
		c.After(func() { a.RequestSave(t) })
	}
}

func requestMethodLabel(m model.Method) string { return string(m) }

func (a *App) requestSectionLabel(section requestSection) string {
	s := &a.S.Request
	switch section {
	case requestParams:
		return s.Params
	case requestHeaders:
		return s.Headers
	case requestBody:
		return s.Body
	case requestAuth:
		return s.Auth
	case requestSettings:
		return s.Settings
	default:
		return s.Scripts
	}
}

func (a *App) requestBodyModeLabel(mode model.BodyMode) string {
	s := &a.S.Request
	switch mode {
	case model.BodyJSON:
		return "JSON"
	case model.BodyRaw:
		return s.Raw
	case model.BodyFormData:
		return s.FormData
	case model.BodyURLEncoded:
		return s.URLEncoded
	case model.BodyBinary:
		return s.Binary
	default:
		return s.None
	}
}

func (a *App) requestBodySection(c ui.C, t *Tab, s *requestTabState) {
	b := &t.Request.Body
	theme := c.Theme()
	ui.Row(c).Pad(3).Gap(2).Background(a.palette.InputBg).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).
		FocusGroup(ui.FocusHorizontal).Children(func() {
		for _, mode := range model.BodyModes {
			pill := ui.RadioBase(c.Key(string(mode)), &b.Mode, mode, a.requestBodyModeLabel(mode)).
				PadX(Space3).Height(theme.Metrics.ControlHeight - 6).Radius(theme.Metrics.RadiusControl - 2).
				Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
			if pill.Changed() {
				t.Dirty = true
				if b.Mode != model.BodyJSON && b.ContentType == graphQLBodyTag {
					b.ContentType = ""
				}
			}
			fg := theme.MutedForeground
			if b.Mode == mode {
				fg = theme.Foreground
				pill.Background(theme.Card).Border(1, theme.Border)
			}
			pill.Children(func() {
				lbl := ui.Text(c, a.requestBodyModeLabel(mode)).Color(fg).FontSize(theme.Metrics.FontSizeS)
				if b.Mode == mode {
					lbl.Bold()
				}
			})
		}
	})
	a.request.fileDropTarget = gfx.ID{}
	switch b.Mode {
	case model.BodyJSON:
		if b.ContentType == graphQLBodyTag && a.graphQLBodySection(c, t, s) {
			return
		}
		bodyBox := ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			a.editorEnhanceToolbar(c.Key("json-enhance"), &s.editorEnhance, &b.Text, "JSON", true, func() {
				var out bytes.Buffer
				if err := json.Indent(&out, []byte(b.Text), "", "  "); err != nil {
					a.Toast(a.S.Request.InvalidJSON, err.Error(), ui.ToastError)
				} else if text := out.String(); text != b.Text {
					b.Text, t.Dirty = text, true
				}
			}, func() { t.Dirty = true })
			if s.jsonBody.declare(c, a, t, &b.Text, a.S.Request.BodyText, a.palette, s.editorEnhance.Folded) {
				t.Dirty = true
			}
		})
		if bodyBox.Shortcut(ui.Primary, "f") {
			s.editorEnhance.FindOpen = true
		}
	case model.BodyRaw:
		a.soapBodyControls(c, t)
		if !s.rawXMLChecked || s.rawXMLContentType != b.ContentType || s.rawXMLText != b.Text {
			s.rawXMLChecked = true
			s.rawXMLContentType, s.rawXMLText = b.ContentType, b.Text
			s.rawIsXML = format.IsXML(b.ContentType, []byte(b.Text))
		}
		isXML := s.rawIsXML
		bodyBox := ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.Text(c, a.S.Request.ContentType).FontSize(c.Theme().Metrics.FontSizeS).Muted().Shrink(0)
				if ui.TextField(c, &b.ContentType, a.S.Request.ContentType, "text/plain").Grow(1).Changed() {
					t.Dirty = true
				}
			})
			var badge string
			var onFormat func()
			if isXML {
				badge = "XML"
				onFormat = func() {
					if pretty, err := format.PrettyXML([]byte(b.Text)); err != nil {
						a.Toast(a.S.Request.InvalidXML, err.Error(), ui.ToastError)
					} else if pretty != b.Text {
						b.Text, t.Dirty = pretty, true
					}
				}
			}
			a.editorEnhanceToolbar(c.Key("raw-enhance"), &s.editorEnhance, &b.Text, badge, isXML, onFormat, func() { t.Dirty = true })
			if isXML {
				if s.xmlBody.declareXML(c, a, t, &b.Text, a.S.Request.BodyText, a.palette, s.editorEnhance.Folded) {
					t.Dirty = true
				}
			} else if ui.TextArea(c, &b.Text, a.S.Request.BodyText, a.S.Request.BodyTextPlaceholder).Mono().FillWidth().Height(Space6 * 6).Changed() {
				t.Dirty = true
			}
		})
		if bodyBox.Shortcut(ui.Primary, "f") {
			s.editorEnhance.FindOpen = true
		}
	case model.BodyURLEncoded:
		if a.kvTable(c, &s.encoded, &b.URLEncoded) {
			t.Dirty = true
		}
	case model.BodyFormData:
		a.requestFileDropBar(c.Key("form-drop"), t)
		a.requestFormSection(c, t, &s.form)
	case model.BodyBinary:
		a.requestFileDropBar(c.Key("bin-drop"), t)
		a.requestFileField(c, t, &b.FilePath)
	}
}

func (a *App) requestFileModeLabel(file bool) string {
	if file {
		return a.S.Request.File
	}
	return a.S.Request.Text
}

func (a *App) requestFormSection(c ui.C, t *Tab, s *kvTableState) {
	rows := &t.Request.Body.Form
	s.resize(len(*rows))
	for i := range *rows {
		r, state := &(*rows)[i], s.rows[i]
		state.enabled = !r.Disabled
		ui.Row(c.KeyInt(state.id)).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			if ui.Checkbox(c, &state.enabled, "").Label(a.S.Request.Enabled).Changed() {
				r.Disabled, t.Dirty = !state.enabled, true
			}
			if a.varTextField(c.Part("form-key"), t, &state.varKey, &r.Key, a.S.Common.Key, a.S.Common.Key, varFieldStyle{
				height: c.Theme().Metrics.ControlHeight, padX: Space3, radius: c.Theme().Metrics.RadiusControl,
				borderWidth: 1, borderColor: c.Theme().Input, bgColor: c.Theme().Background, grow: 1,
			}).Changed() {
				t.Dirty = true
			}
			if ui.Choice(c, &r.File, requestFileModes, a.requestFileModeLabel).Changed() {
				t.Dirty = true
			}
			if r.File {
				a.requestFileField(c, t, &r.Value)
			} else if a.varTextField(c.Part("form-val"), t, &state.varValue, &r.Value, a.S.Common.Value, a.S.Common.Value, varFieldStyle{
				height: c.Theme().Metrics.ControlHeight, padX: Space3, radius: c.Theme().Metrics.RadiusControl,
				borderWidth: 1, borderColor: c.Theme().Input, bgColor: c.Theme().Background, grow: 1,
			}).Changed() {
				t.Dirty = true
			}
			if ui.Button(c, a.S.Common.Delete).Clicked() {
				c.After(func() {
					*rows = slices.Delete(*rows, i, i+1)
					s.rows = slices.Delete(s.rows, i, i+1)
					t.Dirty = true
				})
			}
		})
	}
	if ui.Button(c, a.S.Common.Add).Clicked() {
		c.After(func() { *rows = append(*rows, model.FormField{}); t.Dirty = true })
	}
}

func (a *App) requestFileField(c ui.C, t *Tab, path *string) {
	ui.Row(c).FillWidth().Grow(1).Gap(Space2).Children(func() {
		if ui.TextField(c, path, a.S.Request.FilePath, a.S.Request.FilePathPlaceholder).Grow(1).Changed() {
			t.Dirty = true
		}
		if ui.Button(c, a.S.Request.Browse).Clicked() {
			c.After(func() {
				paths, err := app.OpenFiles(app.OpenFileOptions{Title: a.S.Request.Browse})
				if err != nil && !errors.Is(err, app.ErrCanceled) {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
				} else if len(paths) > 0 && paths[0] != *path {
					*path, t.Dirty = paths[0], true
				}
			})
		}
	})
}

func (a *App) requestAuthTypeLabel(kind model.AuthType) string {
	s := &a.S.Request
	switch kind {
	case model.AuthInherit:
		return s.AuthInherit
	case model.AuthBearer:
		return s.Bearer
	case model.AuthBasic:
		return s.Basic
	case model.AuthAPIKey:
		return s.APIKey
	case "", model.AuthNone:
		return s.None
	default:
		return s.AuthUnsupported
	}
}

func (a *App) requestAPIKeyInLabel(in model.APIKeyIn) string {
	if in == model.APIKeyInQuery {
		return a.S.Request.InQuery
	}
	return a.S.Request.InHeader
}

func (a *App) requestAuthSection(c ui.C, t *Tab) {
	s := &a.requestTab(t).auth
	if a.authEditor(c, &t.Request.Auth, s, true, false) {
		t.Dirty = true
	}
	if t.Request.Auth.Type == model.AuthInherit {
		col, _ := a.Svc.Collections.Get(t.CollectionID)
		a.authPreview(c, s, col, t.Request.ID)
	}
}

// Split the raw URL before parsing its query: url.Parse rejects variable hosts
// such as https://{{host}}. The path and fragment retain their exact spelling.
func requestURLParts(raw string) (base, query, fragment string) {
	base, fragment, hasFragment := strings.Cut(raw, "#")
	if hasFragment {
		fragment = "#" + fragment
	}
	base, query, _ = strings.Cut(base, "?")
	return base, query, fragment
}

func requestParamsFromURL(req *model.Request) {
	_, query, _ := requestURLParts(req.URL)
	var rows []model.KV
	used := make([]bool, len(req.Params))
	for part := range strings.SplitSeq(query, "&") {
		if part == "" {
			continue
		}
		key, value, _ := strings.Cut(part, "=")
		key, err := url.QueryUnescape(key)
		if err != nil {
			return
		} // Keep rows while an escape is still being typed.
		value, err = url.QueryUnescape(value)
		if err != nil {
			return
		}
		row := model.KV{Key: key, Value: value}
		for i, old := range req.Params {
			if !used[i] && !old.Disabled && old.Key == key {
				row.Description, used[i] = old.Description, true
				break
			}
		}
		rows = append(rows, row)
	}
	for _, row := range req.Params {
		if row.Disabled || row.Key == "" {
			rows = append(rows, row)
		}
	}
	req.Params = rows
}

func requestQueryEscape(value string) string {
	// Escape literal text, but leave whole variable tokens byte-for-byte intact.
	var out strings.Builder
	for {
		start := strings.Index(value, "{{")
		if start < 0 {
			out.WriteString(url.QueryEscape(value))
			break
		}
		end := strings.Index(value[start+2:], "}}")
		if end < 0 {
			out.WriteString(url.QueryEscape(value))
			break
		}
		end += start + 4
		out.WriteString(url.QueryEscape(value[:start]))
		out.WriteString(value[start:end])
		value = value[end:]
	}
	return out.String()
}

func requestURLFromParams(req *model.Request) {
	base, _, fragment := requestURLParts(req.URL)
	var query strings.Builder
	for _, row := range req.Params {
		if row.Disabled || row.Key == "" {
			continue
		}
		if query.Len() > 0 {
			query.WriteByte('&')
		}
		query.WriteString(requestQueryEscape(row.Key))
		query.WriteByte('=')
		query.WriteString(requestQueryEscape(row.Value))
	}
	if query.Len() > 0 {
		base += "?" + query.String()
	}
	req.URL = base + fragment
}

func (a *App) tryImportPastedCurl(t *Tab, s *requestTabState) bool {
	pasted := t.Request.URL
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s.url)), "curl") || importer.Detect(pasted) != importer.KindCurl {
		return false
	}
	if _, err := importer.Curl(pasted); err != nil {
		return false
	}
	t.Request.URL = s.url
	a.openImportCurl(pasted)
	return true
}

func (a *App) requestURLBar(c ui.C, t *Tab, s *requestTabState, pastedCurl bool) {
	theme, labels := c.Theme(), &a.S.Request
	const height float32 = 36
	ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(Space6*8).Height(height).Items(ui.Center).
			Background(a.palette.InputBg).Border(1, theme.Border).Radius(8).Clip().Children(func() {
			method := ui.Select(c, &t.Request.Method, model.Methods, requestMethodLabel).Label(labels.Method).
				Width(Space6*4).Height(height).Border(0, theme.Border).Radius(0).Shrink(0)
			color := a.palette.MethodColor(t.Request.Method)
			method.Color(color).Background(a.palette.InputBg)
			if method.Changed() {
				t.Dirty = true
			}
			ui.Divider(c).Vertical().Height(height)
			field := a.varTextField(c.Part("url"), t, &s.urlField, &t.Request.URL, labels.URL, "https://", varFieldStyle{
				height:   height,
				padX:     Space3,
				radius:   0,
				bgColor:  a.palette.InputBg,
				minWidth: Space6 * 4,
				grow:     1,
			})
			if field.Changed() && !pastedCurl {
				if !a.tryImportPastedCurl(t, s) {
					t.Dirty = true
					requestParamsFromURL(&t.Request)
					s.url = t.Request.URL
				}
			}
			if field.Submitted() && !t.Sending && !s.graphQLError {
				a.Send(t)
			}
		})
		ui.Row(c).Height(height).Items(ui.Center).Shrink(0).Radius(8).Background(theme.Primary).Children(func() {
			if t.Sending {
				if ui.Button(c.Key("cancel"), labels.Cancel).Icon(icons.X).Height(height).Clicked() {
					a.Cancel(t)
				}
			} else if ui.Button(c.Key("send"), labels.Send).Label(labels.SendAccessible).Icon(icons.Send).Height(height).Disabled(s.graphQLError).Clicked() {
				a.Send(t)
			}
			ui.Divider(c).Vertical().Height(Space6).Background(theme.PrimaryForeground.WithAlpha(0.25))
			more := ui.ButtonBase(c.Key("send-menu"), labels.SendMenu).Size(28, height).
				Radius(8).Hover(ui.Look{}.Background(theme.Primary.WithAlpha(0.85))).
				Focus(ui.Look{}.Ring(2, theme.Ring)).Children(func() {
				ui.Icon(c, icons.ChevronDown).Size(12, 12).Color(theme.PrimaryForeground)
			})
			if more.Clicked() {
				s.menu = !s.menu
			}
			ui.Menu(c, more, &s.menu, func(menu *ui.MenuItems) {
				if menu.Item(labels.SendDownload).Icon(icons.Download).Disabled(t.Sending || s.graphQLError).Clicked() {
					c.After(func() {
						a.Send(t)
						if t.Sending {
							s.downloadJob, s.downloadPath = t.job, ""
						}
					})
				}
				if menu.Item(a.S.Import.ClipboardCurl).Icon(icons.SquareTerminal).Clicked() {
					c.After(a.importCurlFromClipboard)
				}
				menu.Separator()
				if menu.Item(labels.Save).Icon(icons.Save).Clicked() {
					c.After(func() { a.RequestSave(t) })
				}
			})
		})
		save := ui.Button(c, labels.Save).Icon(icons.Save).Outline().Height(height).Shrink(0).Tooltip(labels.Save)
		if c.Bounds().Width-a.sideSplit.Pos-RailWidth < Space6*28 {
			save.IconOnly()
		}
		if save.Clicked() {
			c.After(func() { a.RequestSave(t) })
		}
	})
}

func (a *App) requestSectionTabs(c ui.C, t *Tab, s *requestTabState) {
	ui.Row(c).FillWidth().Height(TabBarHeight).Shrink(0).PadX(Space3).Items(ui.Center).
		Background(a.palette.Subtle).Children(func() {
		ui.Scroll(c).Basis(0).Grow(1).MinWidth(0).FillHeight().Sideways().Children(func() {
			a.requestSectionTabList(c, t, s)
		})
	})
	ui.Divider(c)
}

func requestHasBody(b model.Body) bool {
	switch b.Mode {
	case model.BodyJSON, model.BodyRaw:
		return strings.TrimSpace(b.Text) != ""
	case model.BodyBinary:
		return strings.TrimSpace(b.FilePath) != ""
	case model.BodyURLEncoded:
		for _, row := range b.URLEncoded {
			if !row.Disabled && row.Key != "" {
				return true
			}
		}
	case model.BodyFormData:
		for _, row := range b.Form {
			if !row.Disabled && row.Key != "" {
				return true
			}
		}
	}
	return false
}

func (a *App) requestSectionTabList(c ui.C, t *Tab, s *requestTabState) {
	theme := c.Theme()
	ui.Row(c).Gap(2).Items(ui.Center).FocusGroup(ui.FocusHorizontal).Children(func() {
		for _, section := range requestSections {
			count := 0
			var rows []model.KV
			switch section {
			case requestParams:
				rows = t.Request.Params
			case requestHeaders:
				rows = t.Request.Headers
			}
			for _, row := range rows {
				if !row.Disabled && row.Key != "" {
					count++
				}
			}
			hasBody := section == requestBody && requestHasBody(t.Request.Body)
			label := a.requestSectionLabel(section)
			caption := &s.captions[section]
			if caption.label != label || caption.count != count {
				caption.label, caption.count, caption.accessible = label, count, label
				if count > 0 {
					caption.countLabel = strconv.Itoa(count)
					caption.accessible += " " + caption.countLabel
				}
			}
			tab := ui.TabBase(c.KeyInt(int(section)), &s.section, section, caption.accessible).
				Height(TabBarHeight).PadX(Space1 + 2).Gap(Space1).
				Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
			fg := theme.MutedForeground
			if s.section == section {
				fg = theme.Primary
			}
			tab.Children(func() {
				title := ui.Text(c, label).Color(fg).FontSize(theme.Metrics.FontSizeS)
				if s.section == section {
					title.Bold()
				}
				if hasBody {
					statusDot(c, a.palette.Warning)
				} else if count > 0 {
					ui.Text(c, caption.countLabel).Color(theme.Primary).Background(a.palette.RailActive).FontSize(10).Mono().
						PadX(Space1).Radius(theme.Metrics.RadiusControl)
				}
				if s.section == section {
					ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(2).Background(theme.Primary)
				}
			})
		}
	})
}

var requestToggles = []model.Toggle{model.ToggleInherit, model.ToggleOn, model.ToggleOff}

func (a *App) requestToggleLabel(toggle model.Toggle) string {
	switch toggle {
	case model.ToggleOn:
		return a.S.Request.On
	case model.ToggleOff:
		return a.S.Request.Off
	default:
		return a.S.Request.Inherit
	}
}

func (a *App) requestSettingsSection(c ui.C, t *Tab, s *requestTabState) {
	labels, options, theme := &a.S.Request, &t.Request.Options, c.Theme()
	a.requestCookieControls(c)
	if options.TimeoutMs != s.timeoutValue {
		s.timeoutValue = options.TimeoutMs
		s.timeout = ""
		if s.timeoutValue > 0 {
			s.timeout = strconv.Itoa(s.timeoutValue)
		}
	}
	inherited := (model.RequestOptions{}).Resolve(a.Svc.Settings.Get())
	placeholder := strconv.Itoa(inherited.TimeoutMs)
	if inherited.TimeoutMs == model.NoTimeout {
		placeholder = a.S.Settings.NoTimeout
	}
	ui.Text(c, labels.Timeout).Bold()
	if ui.TextField(c, &s.timeout, labels.Timeout, placeholder).FillWidth().Changed() {
		text := strings.TrimSpace(s.timeout)
		value, err := strconv.Atoi(text)
		if text == "" || err == nil && value > 0 {
			if text == "" {
				value = 0
			}
			options.TimeoutMs, s.timeoutValue, t.Dirty = value, value, true
		}
	}
	ui.Text(c, labels.TimeoutHelp).Muted().FontSize(theme.Metrics.FontSizeS)
	ui.Row(c).FillWidth().Gap(Space4).Items(ui.Center).Children(func() {
		ui.Text(c, labels.FollowRedirects).Grow(1)
		if ui.Choice(c, &options.FollowRedirects, requestToggles, a.requestToggleLabel).Label(labels.FollowRedirects).Changed() {
			t.Dirty = true
		}
	})
	ui.Row(c).FillWidth().Gap(Space4).Items(ui.Center).Children(func() {
		ui.Text(c, labels.VerifyTLS).Grow(1)
		if ui.Choice(c, &options.VerifyTLS, requestToggles, a.requestToggleLabel).Label(labels.VerifyTLS).Changed() {
			t.Dirty = true
		}
	})
	a.requestProxyControls(c, t)
}

// This is declared with the editor, and uses completed sends from the shell.
// Visiting another request tab still finishes any pending download.
func (a *App) requestDownloads(c ui.C) {
	for _, tab := range a.tabs {
		state := a.request.tabs[tab.ID]
		if state == nil {
			continue
		}
		if state.downloadJob != nil {
			if tab.job != state.downloadJob {
				state.downloadJob = nil
			} else if !tab.Sending {
				state.downloadJob = nil
				if tab.Response != nil {
					if state.downloadPath != "" {
						state.writeJob = &requestDownload{path: state.downloadPath, body: tab.Response.Body}
					} else {
						opts := requestDownloadSaveOptions(a.S.Request.SendDownload, a.S.Request.DownloadName, a.S.Request.DownloadAllFiles, tab.Response, tab.Request.URL)
						state.pickJob = &requestDownloadPick{options: opts, body: tab.Response.Body}
					}
				}
			}
		}
		tc := c.KeyInt(tab.ID)
		if state.pickJob != nil {
			ui.Effect(tc.Part("download-pick"), state.pick, state.pickJob)
			if path, err, ok := state.pick.Take(); ok {
				body := state.pickJob.body
				state.pickJob = nil
				if errors.Is(err, app.ErrCanceled) {
					continue
				}
				if err != nil {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					continue
				}
				if path != "" {
					state.downloadPath = path
					state.writeJob = &requestDownload{path: path, body: body}
				}
			}
		}
		if state.writeJob != nil {
			ui.Effect(tc.Part("download-write"), state.write, state.writeJob)
			if _, err, ok := state.write.Take(); ok {
				state.writeJob = nil
				if err != nil {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
				}
			}
		}
	}
}

// requestCURL receives an already resolved copy, leaving the stored request
// untouched. Arguments use POSIX shell quoting, including embedded apostrophes.
func requestCURL(req model.Request) string {
	command, _ := requestCURLChecked(req)
	return command
}

func (a *App) copyRequestCURL(t *Tab) {
	command, err := a.requestCURLFor(t)
	if err != nil {
		return
	}
	a.ignoreClipboardCurl(command)
	if err := app.SetClipboardText(command); err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
	}
}

func (a *App) requestCURLFor(t *Tab) (string, error) {
	req := t.Request.Clone()
	cfg, _, err := a.effectiveAuth(t)
	if err != nil {
		return "", a.authFailure(t, true)
	}
	req.Auth = cfg
	req = vars.Apply(req, a.VarsFor(t))
	if err := auth.Validate(req.Auth); err != nil {
		return "", a.authFailure(t, false)
	}
	command, err := requestCURLChecked(req)
	if err != nil {
		t.Err = a.S.Request.CURLFailed
		a.Toast(a.S.Common.Error, t.Err, ui.ToastError)
		return "", errors.New(t.Err)
	}
	return command, nil
}

func requestCURLChecked(req model.Request) (string, error) {
	base, rawQuery, fragment := requestURLParts(req.URL)
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", err
	}
	// Match the backend's URL/Params multiset merge before query auth Set.
	type pair struct{ key, value string }
	remaining := make(map[pair]int)
	for key, values := range query {
		for _, value := range values {
			remaining[pair{key, value}]++
		}
	}
	for _, row := range req.Params {
		if row.Disabled {
			continue
		}
		p := pair{row.Key, row.Value}
		if remaining[p] > 0 {
			remaining[p]--
		} else {
			query.Add(row.Key, row.Value)
		}
	}
	if err := auth.ApplyQuery(query, req.Auth); err != nil {
		return "", err
	}
	req.URL = base
	if encoded := query.Encode(); encoded != "" {
		req.URL += "?" + encoded
	}
	req.URL += fragment
	headers := make(http.Header)
	for _, row := range req.Headers {
		if !row.Disabled && row.Key != "" {
			headers.Add(row.Key, row.Value)
		}
	}
	if err := auth.ApplyHeaders(headers, req.Auth); err != nil {
		return "", err
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	var out strings.Builder
	out.WriteString("curl -X ")
	out.WriteString(quote(string(req.Method)))
	header := func(key, value string) { out.WriteString(" -H "); out.WriteString(quote(key + ": " + value)) }
	hasContentType := false
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		for _, value := range headers[key] {
			if value == "" {
				// curl's semicolon form sends an explicitly empty header.
				out.WriteString(" -H ")
				out.WriteString(quote(key + ";"))
			} else {
				header(key, value)
			}
		}
		hasContentType = hasContentType || strings.EqualFold(key, "Content-Type")
	}
	out.WriteByte(' ')
	out.WriteString(quote(req.URL))
	body := req.Body
	data := func(flag, value string) {
		out.WriteByte(' ')
		out.WriteString(flag)
		out.WriteByte(' ')
		out.WriteString(quote(value))
	}
	switch body.Mode {
	case model.BodyJSON, model.BodyRaw:
		if !hasContentType {
			contentType := body.ContentType
			if body.Mode == model.BodyJSON {
				contentType = "application/json"
			} else if contentType == "" {
				contentType = "text/plain"
			}
			header("Content-Type", contentType)
		}
		data("--data-raw", body.Text)
	case model.BodyBinary:
		if !hasContentType {
			header("Content-Type", "application/octet-stream")
		}
		data("--data-binary", "@"+body.FilePath)
	case model.BodyURLEncoded:
		values := make(url.Values)
		for _, row := range body.URLEncoded {
			if !row.Disabled && row.Key != "" {
				values.Add(row.Key, row.Value)
			}
		}
		if !hasContentType {
			header("Content-Type", "application/x-www-form-urlencoded")
		}
		data("--data-raw", values.Encode())
	case model.BodyFormData:
		for _, row := range body.Form {
			if row.Disabled || row.Key == "" {
				continue
			}
			if row.File {
				data("--form", row.Key+"=@"+row.Value)
			} else {
				data("--form-string", row.Key+"="+row.Value)
			}
		}
	}
	return out.String(), nil
}
