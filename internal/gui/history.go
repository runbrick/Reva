package gui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// historyState owns the page's filters, selection and cached display strings.
type historyState struct {
	revision             uint64
	entries              []model.HistoryEntry
	search, cachedSearch string
	method, cachedMethod int
	status, cachedStatus int
	list                 ui.ListState
	index                []historyRow
	rows                 []*historyRow
	keys                 map[string]int
	nextKey              int
	day                  time.Time
	strings              i18n.History
	ready, confirmClear  bool
}

type historyRow struct {
	key                                                 int
	header                                              bool
	entry                                               *model.HistoryEntry
	dayRow                                              *historyRow
	url, method                                         string
	label, status, at, duration, headers, body, preview string
}

func (s *historyState) rowKey(i int) int      { return s.rows[i].key }
func (s *historyState) rowLabel(i int) string { return s.rows[i].label }
func (s *historyState) rowHeader(i int) bool  { return s.rows[i].header }

var historyMethods = [...]model.Method{"", model.MethodGet, model.MethodPost, model.MethodPut, model.MethodPatch, model.MethodDelete}

func (s *historyState) matches(row *historyRow, query string) bool {
	entry := row.entry
	if query != "" && !strings.Contains(row.url, query) && !strings.Contains(row.method, query) {
		return false
	}
	if s.method > 0 && s.method < len(historyMethods) && entry.Request.Method != historyMethods[s.method] {
		return false
	}
	if s.method == len(historyMethods) {
		for _, method := range historyMethods[1:] {
			if entry.Request.Method == method {
				return false
			}
		}
	}
	failed := entry.Error != "" || entry.StatusCode == 0
	if s.status == 5 {
		return failed
	}
	return s.status == 0 || !failed && entry.StatusCode/100 == s.status+1
}

func (s *historyState) rebuild(entries []model.HistoryEntry, text i18n.History, now time.Time) {
	localDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	changed := !s.ready || !s.day.Equal(localDay) || s.strings != text || len(s.index) != len(entries)
	// Unversioned services may replace an entry without changing its ID.
	// Rebind actions to the latest snapshot even when the summary is identical.
	if !changed && len(entries) > 0 && s.index[0].entry != &entries[0] {
		for i := range entries {
			old, next := s.index[i].entry, &entries[i]
			if old.ID != next.ID || old.At != next.At || old.Request.URL != next.Request.URL || old.Request.Method != next.Request.Method || old.StatusCode != next.StatusCode || old.Error != next.Error || old.Duration != next.Duration {
				changed = true
				break
			}
		}
		if !changed {
			for i := range entries {
				row := &s.index[i]
				row.entry = &entries[i]
				row.headers, row.body, row.preview = "", "", ""
			}
		}
	}
	if !changed && s.cachedSearch == s.search && s.cachedMethod == s.method && s.cachedStatus == s.status {
		return
	}
	selectedID := ""
	if i := s.list.Selected(); i >= 0 && i < len(s.rows) && !s.rows[i].header {
		selectedID = s.rows[i].entry.ID
	}
	if changed {
		s.buildIndex(entries, text, now)
		s.ready, s.day, s.strings = true, localDay, text
		s.list.Key, s.list.Label, s.list.Header = s.rowKey, s.rowLabel, s.rowHeader
	}
	s.cachedSearch, s.cachedMethod, s.cachedStatus = s.search, s.method, s.status
	clear(s.rows)
	s.rows = s.rows[:0]
	query := strings.ToLower(s.search)
	selected := -1
	var day *historyRow
	for i := range s.index {
		row := &s.index[i]
		if !s.matches(row, query) {
			continue
		}
		if day != row.dayRow {
			day = row.dayRow
			s.rows = append(s.rows, day)
		}
		if row.entry.ID == selectedID {
			selected = len(s.rows)
		}
		s.rows = append(s.rows, row)
	}
	s.list.Select(selected)
	if selected < 0 {
		s.list.ScrollTo(0, ui.ListStart)
	}
}

// Format and normalize each immutable snapshot once. Changing filters only
// rebuilds the visible pointer list, preserving row identities and details.
func (s *historyState) buildIndex(entries []model.HistoryEntry, text i18n.History, now time.Time) {
	s.index = make([]historyRow, len(entries))
	s.rows = make([]*historyRow, 0, len(entries)+1)
	previousKeys := s.keys
	s.keys = make(map[string]int, len(entries)*2)
	key := func(id string) int {
		k, ok := previousKeys[id]
		if !ok {
			s.nextKey++
			k = s.nextKey
		}
		s.keys[id] = k
		return k
	}
	var dayRow *historyRow
	today, yesterday := now.Format(time.DateOnly), now.AddDate(0, 0, -1).Format(time.DateOnly)
	lastDay := ""
	for i := range entries {
		entry := &entries[i]

		at := entry.At.In(now.Location())
		day := at.Format(time.DateOnly)
		if day != lastDay {
			label := at.Format(text.DateFormat)
			switch day {
			case today:
				label = text.Today
			case yesterday:
				label = text.Yesterday
			}
			dayRow = &historyRow{key: key("day:" + day), header: true, label: label}
			lastDay = day
		}
		status := strconv.Itoa(entry.StatusCode)
		if entry.Error != "" || entry.StatusCode == 0 {
			status = text.Error
		}
		s.index[i] = historyRow{key: key("entry:" + entry.ID), entry: entry, dayRow: dayRow,
			url: strings.ToLower(entry.Request.URL), method: strings.ToLower(string(entry.Request.Method)),
			label: string(entry.Request.Method) + " " + entry.Request.URL, status: status,
			at: at.Format(text.TimeFormat), duration: entry.Duration.String()}
	}
}

// historyPane remains an alias for callers of the original pane.
func (a *App) historyPane() { a.historyPage() }

func (a *App) historyViewTabLabel(tab historyViewTab) string {
	switch tab {
	case historyTabNetLog:
		return a.S.P1.HistoryTabNetLog
	case historyTabStats:
		return a.S.P1.HistoryTabStats
	default:
		return a.S.P1.HistoryTabHistory
	}
}

func (a *App) historyPage() {
	s, text, theme := &a.history, a.S.History, ui.PageTheme()
	var entries []model.HistoryEntry
	ui.Column().Fill().Children(func() {
		ui.Row().FillWidth().PadX(Space4 + Space1).PadY(Space3).Items(ui.Center).Gap(Space3).
			Background(a.palette.Sidebar).Children(func() {
			ui.Row().Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
			ui.Row().Size(34, 34).Center().Radius(theme.Metrics.RadiusControl).
				Background(theme.Primary.WithAlpha(0.14)).Border(1, theme.Primary.WithAlpha(0.32)).Children(func() {
				ui.Icon(icons.History).Size(17, 17).Color(theme.Primary)
			})
			ui.Text(text.Title).Bold().FontSize(theme.Metrics.FontSizeL - 2)
			ui.Choice(&a.p1.historyTab, historyViewTabs, a.historyViewTabLabel)
			ui.Spacer()
			if a.p1.historyTab == historyTabList {
				revision := snapshotRevision(a.Svc.History)
				if revision == 0 {
					if s.revision != 0 {
						s.ready = false
						s.revision = 0
					}
					s.entries = nil
					entries = a.Svc.History.List()
				} else {
					if s.revision != revision {
						s.ready = false
						s.revision = revision
						s.entries = a.Svc.History.List()
					}
					entries = s.entries
				}

				if ui.Button(text.Clear).Icon(icons.Trash2).Small().Danger().Disabled(len(entries) == 0).Clicked() {
					s.confirmClear = true
				}
			}
		})
		ui.Column().FillWidth().Basis(0).Grow(1).MinHeight(0).Pad(Space4).Gap(Space3).Children(func() {
			if a.p1.historyTab == historyTabNetLog {
				a.netlogView()
				return
			}
			if a.p1.historyTab == historyTabStats {
				a.statsView()
				return
			}
			field := ui.TextField(&s.search, text.Search, text.SearchPlaceholder).Icon(icons.Search).Action(icons.X, text.ClearSearch).FillWidth().Background(a.palette.InputBg)
			if field.ActionClicked() {
				s.search = ""
			}
			a.historyFilters()
			s.rebuild(entries, text, time.Now())
			wide := ui.PageBounds().Width >= 75*Space4
			s.list.RowWidth = max(42*Space4, ui.PageBounds().Width-RailWidth-2*Space4)
			if wide {
				s.list.RowWidth = max(42*Space4, s.list.RowWidth-21*Space4)
			}
			var content ui.Box
			if wide {
				content = ui.Row().FillWidth().Grow(1).MinHeight(0).Gap(Space4)
			} else {
				content = ui.Column().FillWidth().Grow(1).MinHeight(0).Gap(Space4)
			}
			content.Children(func() {
				ui.Column().Grow(1).MinWidth(0).MinHeight(0).FillWidth().
					Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Clip().
					Children(func() { a.historyTable() })
				var detail ui.Box
				if wide {
					detail = ui.Column().Width(20 * Space4).FillHeight()
				} else {
					detail = ui.Column().FillWidth().Height(15 * Space4)
				}
				detail.Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Pad(Space4).Gap(Space3).Children(func() { a.historyDetail() })
			})
		})
	})
	ui.Modal(&s.confirmClear, text.ConfirmTitle, ui.ModalSpec{}, func() { ui.Paragraph(text.ConfirmBody, 0) }, func() {
		if ui.Button(text.Cancel).Outline().Clicked() {
			s.confirmClear = false
		}
		if ui.Button(text.ConfirmClear).Danger().Clicked() {
			ui.After(func() {
				if err := a.Svc.History.Clear(); err != nil {
					a.Toast(text.Error, err.Error(), ui.ToastError)
					return
				}
				s.confirmClear = false
			})
		}
	})
}

func (a *App) historyFilters() {
	s, text := &a.history, a.S.History
	ui.Flow().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Text(text.Method).Muted().Width(4 * Space4)
		for i := range len(historyMethods) + 1 {
			label := text.AllMethods
			if i > 0 && i < len(historyMethods) {
				label = string(historyMethods[i])
			} else if i == len(historyMethods) {
				label = text.Other
			}
			ui.KeyInt(i)
			chip := ui.Button(label).Small()
			if s.method != i {
				chip.Outline()
			}
			if chip.Clicked() {
				s.method = i
			}
		}
	})
	ui.Flow().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Text(text.Status).Muted().Width(4 * Space4)
		for i, label := range [...]string{text.AllStatuses, text.Success, text.Redirect, text.ClientError, text.ServerError, text.Error} {
			ui.KeyInt(i)
			chip := ui.Button(label).Small()
			if s.status != i {
				chip.Outline()
			}
			if chip.Clicked() {
				s.status = i
			}
		}
	})
}

func (a *App) historyTable() {
	s, text, theme := &a.history, a.S.History, ui.PageTheme()
	if len(s.rows) == 0 {
		empty := text.Empty
		if len(s.index) > 0 {
			empty = text.NoMatches
		}
		ui.Column().Fill().Center().Gap(Space3).Children(func() {
			ui.Icon(icons.History).Size(2*Space6, 2*Space6).Color(theme.MutedForeground)
			ui.Paragraph(empty, 0).Muted().FillWidth()
		})
		return
	}
	ui.Row().FillWidth().Height(theme.Metrics.ControlHeight).Clip().Children(func() {
		ui.Row().Width(s.list.RowWidth).Height(theme.Metrics.ControlHeight).PadX(Space3).Gap(Space2).Background(a.palette.TableHeader).ScrollWith(&s.list).Children(func() {
			ui.Text(text.Time).Width(5 * Space4).Muted()
			ui.Text(text.Method).Width(4 * Space4).Muted()
			ui.Text(text.URL).Grow(1).MinWidth(6 * Space4).Muted()
			ui.Text(text.Status).Width(4 * Space4).Muted()
			ui.Text(text.Duration).Width(5 * Space4).Muted()
			ui.Text(text.Actions).Width(7 * Space4).Muted()
		})
	})
	ui.List(&s.list, len(s.rows), a.historyRow).Label(text.Title).FillWidth().Grow(1)
	if i, ok := s.list.Submitted(); ok && i >= 0 && i < len(s.rows) && !s.rows[i].header {
		a.openHistory(*s.rows[i].entry, false)
	}
}

func (a *App) historyRow(row ui.ListRow) {
	item, theme, text := a.history.rows[row.Index], ui.PageTheme(), a.S.History
	if row.Header {
		row.Element.Background(a.palette.TableHeader).PadX(Space3).PadY(Space2).Children(func() { ui.Text(item.label).Muted().Bold().FontSize(theme.Metrics.FontSizeS) })
		return
	}
	entry := item.entry
	box := row.Element.Height(theme.Metrics.ControlHeight + Space2).PadX(Space3).Gap(Space2).Items(ui.Center).
		Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(1, theme.Ring))
	if row.Selected() {
		box.Background(theme.Accent)
	}
	box.Children(func() {
		ui.Text(item.at).Width(5 * Space4).Muted().FontSize(theme.Metrics.FontSizeS)
		a.MethodBadge(entry.Request.Method).Width(4 * Space4)
		ui.Text(entry.Request.URL).Grow(1).MinWidth(6 * Space4).Ellipsis()
		code := entry.StatusCode
		if entry.Error != "" {
			code = 0
		}
		ui.Text(item.status).Width(4 * Space4).Color(a.palette.StatusColor(theme, code)).FontSize(theme.Metrics.FontSizeS)
		ui.Text(item.duration).Width(5 * Space4).Muted().FontSize(theme.Metrics.FontSizeS)
		actions := ui.Row().Width(7 * Space4).Gap(Space1).Opacity(0).StateFrom(box).Hover(ui.Look{}.Opacity(1)).Focused(ui.Look{}.Opacity(1))
		if row.Selected() {
			actions.Opacity(1)
		}
		actions.Children(func() {
			if ui.Button(text.Open).Icon(icons.ExternalLink).Small().IconOnly().Ghost().Width(2 * Space4).Clicked() {
				ui.After(func() { a.openHistory(*entry, false) })
			}
			if ui.Button(text.CopyURL).Icon(icons.Copy).Small().IconOnly().Ghost().Width(2 * Space4).Clicked() {
				ui.After(func() { a.copyHistoryURL(entry.Request.URL) })
			}
			if ui.Button(text.Delete).Icon(icons.Trash2).Small().IconOnly().Ghost().Width(2 * Space4).Color(theme.Danger).Clicked() {
				ui.After(func() { a.deleteHistory(entry.ID) })
			}
		})
	})
	ui.ContextMenu(box, func(menu *ui.MenuItems) {
		if menu.Item(text.Open).Icon(icons.ExternalLink).Clicked() {
			ui.After(func() { a.openHistory(*entry, false) })
		}
		if menu.Item(text.CopyURL).Icon(icons.Copy).Clicked() {
			ui.After(func() { a.copyHistoryURL(entry.Request.URL) })
		}
		if menu.Item(text.Delete).Icon(icons.Trash2).Destructive().Clicked() {
			ui.After(func() { a.deleteHistory(entry.ID) })
		}
	})
}

// Format details only on selection, once per row and locale.
func (item *historyRow) prepareDetail(text i18n.History) {
	if item.body != "" {
		return
	}
	entry := item.entry
	headers := strings.Builder{}
	for _, header := range entry.Request.Headers {
		if header.Disabled || header.Key == "" {
			continue
		}
		if headers.Len() > 0 {
			headers.WriteByte('\n')
		}
		headers.WriteString(header.Key)
		headers.WriteString(": ")
		headers.WriteString(header.Value)
	}
	headerText := headers.String()
	if headerText == "" {
		headerText = text.NoHeaders
	}
	body, preview := text.NoBody, ""
	b := entry.Request.Body
	switch b.Mode {
	case model.BodyJSON, model.BodyRaw:
		body = fmt.Sprintf(text.BodyText, b.Mode, len(b.Text))
		// Bound a detail preview; opening always restores the complete request.
		preview = b.Text
		if len(preview) > 512 {
			n := 0
			for offset := range preview {
				if n == 512 {
					preview = preview[:offset]
					break
				}
				n++
			}
		}
	case model.BodyBinary:
		body = fmt.Sprintf(text.BodyFile, b.FilePath)
	case model.BodyFormData:
		n := 0
		for _, f := range b.Form {
			if !f.Disabled {
				n++
			}
		}
		body = fmt.Sprintf(text.BodyFields, n)
	case model.BodyURLEncoded:
		n := 0
		for _, f := range b.URLEncoded {
			if !f.Disabled {
				n++
			}
		}
		body = fmt.Sprintf(text.BodyFields, n)
	}
	item.headers, item.body, item.preview = headerText, body, preview
}

func (a *App) historyDetail() {
	s, text, theme := &a.history, a.S.History, ui.PageTheme()
	ui.Text(text.Detail).Bold()
	i := s.list.Selected()
	if i < 0 || i >= len(s.rows) || s.rows[i].header {
		ui.Paragraph(text.SelectEntry, 0).Muted().FillWidth()
		return
	}
	s.rows[i].prepareDetail(text)
	item := s.rows[i]
	ui.Scroll().FillWidth().Grow(1).MinHeight(0).Scrollbars().Children(func() {
		ui.Column().FillWidth().Gap(Space2).Children(func() {
			a.MethodBadge(item.entry.Request.Method)
			ui.Paragraph(item.entry.Request.URL, 3).FillWidth()
			code := item.entry.StatusCode
			if item.entry.Error != "" {
				code = 0
			}
			ui.Row().FillWidth().Gap(Space2).Children(func() {
				ui.Text(text.Status).Muted().FontSize(theme.Metrics.FontSizeS)
				ui.Text(item.status).Color(a.palette.StatusColor(theme, code))
				ui.Spacer()
				ui.Text(text.Duration).Muted().FontSize(theme.Metrics.FontSizeS)
				ui.Text(item.duration)
			})
			if item.entry.Error != "" {
				ui.Paragraph(item.entry.Error, 0).FillWidth().Color(theme.Danger)
			}
			ui.Text(item.entry.At.Local().Format(text.DateFormat + " " + text.TimeFormat)).Muted().FontSize(theme.Metrics.FontSizeS)
			ui.Divider()
			ui.Text(text.Headers).Bold().FontSize(theme.Metrics.FontSizeS)
			ui.Paragraph(item.headers, 8).FillWidth()
			ui.Text(text.Body).Bold().FontSize(theme.Metrics.FontSizeS)
			ui.Paragraph(item.body, 2).FillWidth().Muted()
			if item.preview != "" {
				ui.Paragraph(item.preview, 5).FillWidth().Mono()
			}
		})
	})
	ui.Row().FillWidth().Gap(Space2).Children(func() {
		if ui.Button(text.Open).Icon(icons.ExternalLink).Outline().Clicked() {
			ui.After(func() { a.openHistory(*item.entry, false) })
		}
		if ui.Button(text.Resend).Icon(icons.Send).Clicked() {
			ui.After(func() { a.openHistory(*item.entry, true) })
		}
	})
}

func (a *App) openHistory(entry model.HistoryEntry, resend bool) {
	a.openRequestSnapshot(entry.Request)
	tab := a.Active()
	if resend {
		a.Send(tab)
		return
	}
	tab.Err = entry.Error
	if history, ok := a.Svc.History.(service.HistoryResults); ok {
		response, err := history.Response(entry.ID)
		if err != nil {
			a.Toast(a.S.History.Error, err.Error(), ui.ToastError)
			return
		}
		tab.Response = response
	}
}

func (a *App) saveHistoryResult(tab *Tab, entry model.HistoryEntry) error {
	history, ok := a.Svc.History.(service.HistoryResults)
	if !ok {
		return a.Svc.History.Add(entry)
	}
	response := tab.Response
	// Session responses can echo temporary cookies. SSE events have their own
	// live result model and aren't represented by a regular HTTP response.
	if tab.job.cookieSession != nil || tab.sse != nil {
		response = nil
	}
	if tab.scenario.active {
		// Keep the base request's restored result independent of case executions.
		entry.Request.ID = ""
		return a.Svc.History.Add(entry)
	}
	return history.AddResult(entry, tab.CollectionID, response)
}

func (a *App) restoreLatestResult(tab *Tab) {
	history, ok := a.Svc.History.(service.HistoryResults)
	if !ok || tab.CollectionID == "" || tab.Request.ID == "" {
		return
	}
	response, requestError, err := history.LatestResult(tab.CollectionID, tab.Request.ID)
	if err != nil {
		a.Toast(a.S.History.Error, err.Error(), ui.ToastError)
		return
	}
	tab.Response, tab.Err = response, requestError
}

func (a *App) copyHistoryURL(url string) {
	if err := app.SetClipboardText(url); err != nil {
		a.Toast(a.S.History.CopyError, err.Error(), ui.ToastError)
	}
}

func (a *App) deleteHistory(id string) {
	if err := a.Svc.History.Delete(id); err != nil {
		a.Toast(a.S.History.Error, err.Error(), ui.ToastError)
	}
}
