package gui

import (
	"strconv"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

// trafficList holds presentation data only. Captured bodies stay in the ring
// except for the entry shown in the inspector.
type trafficList struct {
	list          ui.ListState
	rows          []trafficRow
	revision      uint64
	query, method string
	errorsOnly    bool
	selectedID    string
	keys          map[string]int
	nextKey       int
}

type trafficRow struct {
	key                                  int
	id, label, at, url, status, duration string
	method                               model.Method
	code                                 int
}

func (s *trafficList) label(i int) string { return s.rows[i].label }
func (s *trafficList) key(i int) int      { return s.rows[i].key }

func (s *trafficList) refresh(rev uint64, query, method string, errorsOnly bool) bool {
	if s.keys != nil && rev == s.revision && query == s.query && method == s.method && errorsOnly == s.errorsOnly {
		return false
	}
	if s.keys == nil {
		s.list.Key, s.list.Label = s.key, s.label
	}
	if query != s.query || method != s.method || errorsOnly != s.errorsOnly {
		s.list.ScrollTo(0, ui.ListStart)
	}
	s.revision, s.query, s.method, s.errorsOnly = rev, query, method, errorsOnly
	clear(s.rows)
	s.rows = s.rows[:0]
	return true
}

func (s *trafficList) add(id string, method model.Method, url string, code int, failure string, at time.Time, duration time.Duration) {
	key := s.keys[id]
	if key == 0 {
		s.nextKey++
		key = s.nextKey
	}
	row := trafficRow{key: key, id: id, method: method, url: url, code: code, label: string(method) + " " + url,
		status: strconv.Itoa(code), duration: formatNetDuration(duration)}
	if !at.IsZero() {
		row.at = at.Local().Format("15:04:05")
	}
	if failure != "" {
		row.status, row.code = failure, 0
	}
	s.rows = append(s.rows, row)
}

func (s *trafficList) finish() int {
	s.keys = make(map[string]int, len(s.rows))
	selected := 0
	for i, r := range s.rows {
		s.keys[r.id] = r.key
		if r.id == s.selectedID {
			selected = i
		}
	}
	if len(s.rows) == 0 {
		s.selectedID = ""
		s.list.Select(-1)
		return -1
	}
	s.selectedID = s.rows[selected].id
	s.list.Select(selected)
	return selected
}

func (a *App) trafficRows(s *trafficList, label string) {
	theme := ui.PageTheme()
	ui.List(&s.list, len(s.rows), func(row ui.ListRow) {
		item := &s.rows[row.Index]
		line := row.Element.Height(theme.Metrics.ControlHeight + Space1).PadX(Space2).Gap(Space2).Items(ui.Center).
			Radius(theme.Metrics.RadiusControl).Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
		if item.id == s.selectedID {
			line.Background(a.palette.RailActive)
		}
		line.Children(func() {
			if item.at != "" {
				ui.Text(item.at).Muted().FontSize(theme.Metrics.FontSizeS).Width(4 * Space4)
			}
			a.MethodBadge(item.method).Width(3 * Space4)
			ui.Text(item.url).Grow(1).MinWidth(0).Ellipsis()
			ui.Text(item.status).Width(4 * Space4).Ellipsis().Color(a.palette.StatusColor(theme, item.code)).FontSize(theme.Metrics.FontSizeS)
			ui.Text(item.duration).Width(4 * Space4).Muted().FontSize(theme.Metrics.FontSizeS)
		})
	}).Label(label).FillWidth().Grow(1).MinHeight(0)
	if i := s.list.Selected(); s.list.Changed() && i >= 0 && i < len(s.rows) {
		s.selectedID = s.rows[i].id
	}
}
