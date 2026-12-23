package gui

import (
	"bytes"
	"fmt"
	"strconv"
	"weak"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/responsejson"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

const responseBaselineLimit = 1024 * 1024

type responseEnvironment struct {
	id, name string
	known    bool
}

// Tie the environment to the completed response without retaining its body
// if another result (for example a history restore) replaces it.
type responseOrigin struct {
	response weak.Pointer[model.Response]
	env      responseEnvironment
}

// The baseline follows the request tab even when a streaming result causes
// the response view to be rebuilt.
type tabResponseContext struct {
	origin  responseOrigin
	compare responseCompareState
}

func (t *Tab) displayedResponseEnvironment() responseEnvironment {
	origin := t.responseContext.origin
	if t.Response != nil && origin.response.Value() == t.Response {
		return origin.env
	}
	return responseEnvironment{}
}

func (e responseEnvironment) label(noEnvironment string, labels *i18n.ResponseCompare) string {
	switch {
	case !e.known:
		return labels.Unknown
	case e.id == "":
		return noEnvironment
	case e.name == "":
		return labels.Unnamed
	default:
		return e.name
	}
}

type responseBaseline struct {
	body      []byte
	status    int
	truncated bool
	env       responseEnvironment
}

type responseCompareState struct {
	baseline                    *responseBaseline
	open, ready                 bool
	diff                        responsejson.Diff
	baselineIssue, currentIssue responseCompareIssue
}

func (s *responseCompareState) resetResult() {
	*s = responseCompareState{baseline: s.baseline, open: s.open}
}

type responseCompareIssue int

const (
	compareOK responseCompareIssue = iota
	compareMissing
	compareTruncated
	compareJSONLimit
	compareInvalid
	comparePinLimit
)

func (issue responseCompareIssue) label(labels *i18n.ResponseCompare) string {
	switch issue {
	case compareMissing:
		return labels.Missing
	case compareTruncated:
		return labels.Truncated
	case compareJSONLimit:
		return labels.JSONLimit
	case compareInvalid:
		return labels.Invalid
	case comparePinLimit:
		return labels.PinLimit
	default:
		return ""
	}
}

func responsePinIssue(r *model.Response) responseCompareIssue {
	switch {
	case len(r.Body) == 0:
		return compareMissing
	case len(r.Body) > responseBaselineLimit:
		return comparePinLimit
	default:
		return compareOK
	}
}

func (s *responseCompareState) pin(r *model.Response, env responseEnvironment) {
	if responsePinIssue(r) == compareOK {
		*s = responseCompareState{
			open: s.open,
			baseline: &responseBaseline{
				body: bytes.Clone(r.Body), status: r.StatusCode, truncated: r.Truncated, env: env,
			},
		}
	}
}

func (s *responseCompareState) update(r *model.Response) {
	if s.ready {
		return
	}
	s.ready = true
	base := s.baseline
	left, right := base.body, r.Body
	// Avoid parsing unavailable bodies while still reporting any independent
	// problem on the opposite side.
	if base.truncated {
		left = nil
	}
	if r.Truncated {
		right = nil
	}
	diff, leftErr, rightErr := responsejson.CompareBodies(left, right)
	s.diff = diff
	s.baselineIssue = responseBodyIssue(leftErr, base.truncated, len(base.body))
	s.currentIssue = responseBodyIssue(rightErr, r.Truncated, len(r.Body))
}

func responseBodyIssue(err error, truncated bool, size int) responseCompareIssue {
	switch {
	case truncated:
		return compareTruncated
	case size == 0:
		return compareMissing
	case responsejson.IsDocumentLimit(err):
		return compareJSONLimit
	case err != nil:
		return compareInvalid
	default:
		return compareOK
	}
}

func (a *App) responseCompareButton(t *Tab, v *responseView) {
	if t.sse != nil {
		return
	}
	labels := i18n.ResponseCompareFor(a.S.Lang)
	if v.compare.baseline != nil {
		if ui.Button(labels.Open).Small().Ghost().Shrink(0).Clicked() {
			v.compare.open = true
		}
		return
	}
	issue := responsePinIssue(t.Response)
	button := ui.Button(labels.Pin).Small().Ghost().Shrink(0).Disabled(issue != compareOK)
	if issue != compareOK {
		button.Tooltip(issue.label(labels))
	}
	if button.Clicked() {
		ui.After(func() { v.compare.pin(t.Response, t.displayedResponseEnvironment()) })
	}
}

func (a *App) responseCompareModal(t *Tab, v *responseView) {
	s := v.compare
	if !s.open || s.baseline == nil || t.sse != nil {
		return
	}
	s.update(t.Response)
	labels := i18n.ResponseCompareFor(a.S.Lang)
	pinIssue := responsePinIssue(t.Response)
	ui.Key("response-compare")
	ui.Modal(&s.open, labels.Title, ui.ModalSpec{Width: Space6 * 24, Height: Space6 * 19}, func() {
		ui.Column().Fill().Gap(Space2).Children(func() {
			current := t.displayedResponseEnvironment()
			ui.Paragraph(fmt.Sprintf(labels.BaselineEnv, s.baseline.env.label(a.S.Env.NoEnvironment, labels)), 2).FillWidth().Muted()
			ui.Paragraph(fmt.Sprintf(labels.CurrentEnv, current.label(a.S.Env.NoEnvironment, labels)), 2).FillWidth().Muted()
			status := fmt.Sprintf(labels.SameStatus, s.baseline.status)
			if s.baseline.status != t.Response.StatusCode {
				status = fmt.Sprintf(labels.ChangedStatus, s.baseline.status, t.Response.StatusCode)
			}
			ui.Text(status).Bold()
			a.responseCompareBody(v, labels)
			if pinIssue == comparePinLimit {
				ui.Paragraph(labels.PinLimit, 0).Color(a.palette.Warning)
			}
		})
	}, func() {
		if ui.Button(labels.Clear).Outline().Clicked() {
			ui.After(func() { *s = responseCompareState{} })
		}
		replace := ui.Button(labels.Replace).Outline().Disabled(pinIssue != compareOK)
		if pinIssue != compareOK {
			replace.Tooltip(pinIssue.label(labels))
		}
		if replace.Clicked() {
			ui.After(func() { s.pin(t.Response, t.displayedResponseEnvironment()) })
		}
		if ui.Button(a.S.Common.Close).Clicked() {
			s.open = false
		}
	})
}

func (a *App) responseCompareBody(v *responseView, labels *i18n.ResponseCompare) {
	s := v.compare
	if s.baselineIssue != compareOK || s.currentIssue != compareOK {
		if s.baselineIssue != compareOK {
			ui.Paragraph(fmt.Sprintf(labels.BaselineIssue, s.baselineIssue.label(labels)), 0).Color(a.palette.Warning)
		}
		if s.currentIssue != compareOK {
			ui.Paragraph(fmt.Sprintf(labels.CurrentIssue, s.currentIssue.label(labels)), 0).Color(a.palette.Warning)
		}
		return
	}
	if s.diff.Total() == 0 {
		ui.Text(labels.SameBody)
		return
	}
	counts := s.diff.Counts
	ui.Text(fmt.Sprintf(labels.Counts, counts[responsejson.Added], counts[responsejson.Removed], counts[responsejson.Modified]))
	if s.diff.Total() > len(s.diff.Rows) {
		ui.Text(fmt.Sprintf(labels.LimitedRows, len(s.diff.Rows))).Muted()
	}
	ui.Scroll().FillWidth().Grow(1).Scrollbars().Children(func() {
		ui.Column().FillWidth().Gap(Space2).Children(func() {
			for _, row := range s.diff.Rows {
				ui.Key("change" + row.Pointer)
				a.responseCompareRow(v, labels, row)
			}
		})
	})
}

func (a *App) responseCompareRow(v *responseView, labels *i18n.ResponseCompare, row responsejson.Change) {
	path := row.Pointer
	if path == "" {
		path = labels.Root
	} else if !strconv.CanBackquote(path) {
		path = strconv.Quote(path)
	}
	pattern := [...]string{labels.Added, labels.Removed, labels.Modified}
	theme := ui.PageTheme()
	ui.Column().FillWidth().Pad(Space2).Gap(Space1).Background(a.palette.Subtle).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Paragraph(fmt.Sprintf(pattern[row.Kind], path), 0).Bold().FillWidth()
		if row.Before != "" {
			ui.Paragraph("− "+row.Before, 3).FillWidth().Mono().Muted()
		}
		if row.After != "" {
			ui.Paragraph("+ "+row.After, 3).FillWidth().Mono()
		}
		if row.Kind != responsejson.Removed && ui.Button(fmt.Sprintf(labels.Locate, path)).Small().Ghost().Ellipsis().Clicked() {
			ui.After(func() {
				if v.locateResponseChange(row.Pointer) {
					v.compare.open = false
				} else {
					a.Toast(labels.Title, labels.LocateFailed, ui.ToastError)
				}
			})
		}
	})
}

func (v *responseView) locateResponseChange(pointer string) bool {
	start, end, ok := responsejson.Locate(v.pretty, pointer)
	mode := responsePretty
	if !ok || v.prettyLimited || !v.json {
		start, end, ok = responsejson.Locate(v.raw, pointer)
		mode = responseRaw
	}
	if !ok {
		return false
	}
	v.section, v.mode = responseBody, mode
	v.syncCodeView()
	v.code.selectMatch(text.Span{Start: start, End: end})
	return true
}
