package gui

import (
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

// kvTableState preserves identities through structural edits and keeps the bulk
// editor in sync before callers derive the URL from its rows.
type kvTableState struct {
	rows          []*kvRowState
	next          int
	bulk          bool
	bulkText      ui.Field
	syncedBulk    string
	headers       bool
	highlightVars bool
}

type kvRowState struct {
	id                                        int
	enabled                                   bool
	key, value, description                   ui.Field
	varKey, varValue                          varFieldState
	syncedKey, syncedValue, syncedDescription string
}

func (s *kvTableState) sync(rows []model.KV) bool {
	s.resize(len(rows))
	changed := false
	for i := range rows {
		r, state := &rows[i], s.rows[i]
		if s.highlightVars {
			for _, cell := range []struct {
				field          *varFieldState
				stored, synced *string
			}{
				{&state.varKey, &r.Key, &state.syncedKey},
				{&state.varValue, &r.Value, &state.syncedValue},
			} {
				if text := cell.field.CommittedText(); text != *cell.synced {
					*cell.stored, *cell.synced, changed = text, text, true
					cell.field.markSynced(text)
				} else if *cell.stored != *cell.synced {
					cell.field.SetText(*cell.stored)
					*cell.synced = *cell.stored
				}
			}
			if text := state.description.Text(); text != state.syncedDescription {
				r.Description, state.syncedDescription, changed = text, text, true
			} else if r.Description != state.syncedDescription {
				state.description.SetText(r.Description)
				state.syncedDescription = r.Description
			}
			continue
		}
		for _, cell := range []struct {
			field          *ui.Field
			stored, synced *string
		}{
			{&state.key, &r.Key, &state.syncedKey},
			{&state.value, &r.Value, &state.syncedValue},
			{&state.description, &r.Description, &state.syncedDescription},
		} {
			if text := cell.field.Text(); text != *cell.synced {
				*cell.stored, *cell.synced, changed = text, text, true
			} else if *cell.stored != *cell.synced {
				cell.field.SetText(*cell.stored)
				*cell.synced = *cell.stored
			}
		}
	}
	return changed
}

func (s *kvTableState) syncBulk(rows *[]model.KV) bool {
	if !s.bulk || s.bulkText.Text() == s.syncedBulk {
		return false
	}
	s.syncedBulk = s.bulkText.Text()
	*rows = requestParseBulk(s.syncedBulk, *rows)
	s.rows = nil
	return true
}

func (s *kvTableState) resize(n int) {
	if len(s.rows) > n {
		s.rows = s.rows[:n]
	}
	for len(s.rows) < n {
		s.next++
		s.rows = append(s.rows, &kvRowState{id: s.next})
	}
}

func requestBulkText(rows []model.KV) string {
	var out strings.Builder
	for i, row := range rows {
		if i > 0 {
			out.WriteByte('\n')
		}
		if row.Disabled {
			out.WriteString("// ")
		}
		out.WriteString(row.Key)
		out.WriteString(": ")
		out.WriteString(row.Value)
	}
	return out.String()
}

func requestParseBulk(text string, previous []model.KV) []model.KV {
	var rows []model.KV
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		disabled := strings.HasPrefix(line, "//")
		if disabled {
			line = strings.TrimSpace(strings.TrimPrefix(line, "//"))
		}
		key, value, _ := strings.Cut(line, ":")
		rows = append(rows, model.KV{Key: strings.TrimSpace(key), Value: strings.TrimSpace(value), Disabled: disabled})
	}
	// Match all surviving keys first, so inserting a new row cannot take a
	// later row's note. Duplicate keys retain their notes in occurrence order.
	used, matched := make([]bool, len(previous)), make([]bool, len(rows))
	for index := range rows {
		for i, old := range previous {
			if !used[i] && old.Key == rows[index].Key {
				rows[index].Description, used[i], matched[index] = old.Description, true, true
				break
			}
		}
	}
	// A renamed key at an otherwise unchanged position keeps that row's note.
	for index := range rows {
		if !matched[index] && index < len(previous) && !used[index] {
			rows[index].Description = previous[index].Description
		}
	}
	return rows
}

type kvTableHooks struct {
	toolbarLeft func()
	prependRows func() bool
	skipRow     func(i int) bool
}

// kvTable reports edits, including deferred insertions and deletions. Callers
// deriving the URL also schedule their update with c.After.
func (a *App) kvTable(c ui.C, s *kvTableState, rows *[]model.KV) bool {
	labels := &a.S.Request
	key, value, add := labels.ParamName, labels.ParamValue, labels.AddParam
	if s.headers {
		key, value, add = labels.HeaderName, labels.HeaderValue, labels.AddHeader
	}
	return a.kvTableWithLabels(c, s, rows, "", key, value, labels.Description, add)
}

func (a *App) kvTableWithLabels(c ui.C, s *kvTableState, rows *[]model.KV, title, key, value, description, add string) bool {
	return a.kvTableWithHooks(c, s, rows, title, key, value, description, add, kvTableHooks{})
}

func (a *App) kvTableWithHooks(c ui.C, s *kvTableState, rows *[]model.KV, title, key, value, description, add string, hooks kvTableHooks) bool {
	changed := s.syncBulk(rows)
	changed = s.sync(*rows) || changed
	theme, labels := c.Theme(), &a.S.Request
	rowH := theme.Metrics.ControlHeight
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		toggle := labels.BulkEdit
		if s.bulk {
			toggle = labels.TableEdit
		}
		ui.Flow(c).FillWidth().Gap(Space2).Items(ui.Center).Justify(ui.Between).Children(func() {
			if hooks.toolbarLeft != nil && !s.bulk {
				hooks.toolbarLeft()
			} else if title != "" {
				ui.Text(c, title).FontSize(theme.Metrics.FontSizeS).Bold()
			} else {
				ui.Spacer(c)
			}
			ui.Row(c).Gap(Space1).Items(ui.Center).Children(func() {
				if !s.bulk {
					addBtn := ui.ButtonBase(c, a.S.Common.Add).Height(rowH - Space1).PadX(Space2).Gap(Space1).
						Radius(theme.Metrics.RadiusControl).Background(a.palette.RailActive).Shrink(0).
						Hover(ui.Look{}.Background(theme.Accent).Border(theme.Primary)).
						Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
						ui.Icon(c, icons.Plus).Size(Space3, Space3).Color(theme.Primary)
						ui.Text(c, add).FontSize(theme.Metrics.FontSizeS).Color(theme.Primary).Bold()
					})
					if addBtn.Clicked() {
						changed = true
						c.After(func() { *rows = append(*rows, model.KV{}) })
					}
				}
				if ui.Button(c, toggle).Small().Ghost().PadX(Space2).Shrink(0).Clicked() {
					if !s.bulk {
						s.syncedBulk = requestBulkText(*rows)
						s.bulkText.SetText(s.syncedBulk)
					}
					s.bulk = !s.bulk
				}
			})
		})
		if s.bulk {
			ui.Paragraph(c, labels.BulkHelp, 0).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
			if ui.TextArea(c, &s.bulkText, labels.BulkContent, labels.BulkPlaceholder).Mono().FillWidth().Height(Space6 * 6).Changed() {
				changed = s.syncBulk(rows) || changed
			}
			return
		}
		const checkColW float32 = 44
		ui.Column(c).FillWidth().Children(func() {
			ui.Row(c).FillWidth().Height(28).Items(ui.Center).Background(a.palette.TableHeader).Children(func() {
				ui.Row(c).Width(checkColW).Shrink(0)
				ui.Text(c, key).Basis(0).Grow(1).MinWidth(0).PadX(Space2).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
				ui.Text(c, value).Basis(0).Grow(1).MinWidth(0).PadX(Space2).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
				ui.Text(c, description).Basis(0).Grow(1).MinWidth(0).PadX(Space2).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
				ui.Row(c).Width(28).Shrink(0)
			})
			ui.Row(c).FillWidth().Height(1).Background(theme.Border)
			if hooks.prependRows != nil {
				if hooks.prependRows() {
					changed = true
					s.sync(*rows)
				}
			}
			for i := range *rows {
				if hooks.skipRow != nil && hooks.skipRow(i) {
					continue
				}
				r, state := &(*rows)[i], s.rows[i]
				state.enabled = !r.Disabled
				rowContext := c.KeyInt(state.id)
				row := ui.Row(rowContext).FillWidth().Height(rowH).Items(ui.Center).
					Hit(ui.ID(rowContext.Part("row")), key).Hover(ui.Look{}.Background(theme.Hover))
				row.Children(func() {
					ui.Row(c).Width(checkColW).Shrink(0).Center().Children(func() {
						if ui.Checkbox(c, &state.enabled, "").Label(a.S.Common.Key).Changed() {
							r.Disabled = !state.enabled
							changed = true
						}
					})
					if s.highlightVars {
						cellStyle := varFieldStyle{
							height:   rowH - 2,
							padX:     Space2,
							bgColor:  theme.Card,
							grow:     1,
							hasBasis: true,
							basis:    0,
						}
						if a.varTextField(c.Part("kv-key"), a.Active(), &state.varKey, &r.Key, a.S.Common.Key, key, cellStyle).Changed() {
							state.syncedKey = r.Key
							changed = true
						}
						if a.varTextField(c.Part("kv-val"), a.Active(), &state.varValue, &r.Value, a.S.Common.Value, value, cellStyle).Changed() {
							state.syncedValue = r.Value
							changed = true
						}
					} else {
						if ui.TextField(c, &state.key, a.S.Common.Key, key).Basis(0).Grow(1).Height(rowH-2).Border(0, theme.Border).Radius(0).Background(theme.Card).PadX(Space2).Changed() {
							r.Key, state.syncedKey = state.key.Text(), state.key.Text()
							changed = true
						}
						if ui.TextField(c, &state.value, a.S.Common.Value, value).Basis(0).Grow(1).Height(rowH-2).Border(0, theme.Border).Radius(0).Background(theme.Card).PadX(Space2).Changed() {
							r.Value, state.syncedValue = state.value.Text(), state.value.Text()
							changed = true
						}
					}
					if ui.TextField(c, &state.description, labels.Description, labels.Description).Basis(0).Grow(1).Height(rowH-2).Border(0, theme.Border).Radius(0).Background(theme.Card).PadX(Space2).Changed() {
						r.Description, state.syncedDescription = state.description.Text(), state.description.Text()
						changed = true
					}
					if ui.Button(c, a.S.Common.Delete).Icon(icons.Trash2).IconOnly().Ghost().Size(28, 28).
						Opacity(0).StateFrom(row).Hover(ui.Look{}.Opacity(1)).Focused(ui.Look{}.Opacity(1)).Clicked() {
						changed = true
						c.After(func() { *rows = slices.Delete(*rows, i, i+1); s.rows = slices.Delete(s.rows, i, i+1) })
					}
				})
				ui.Row(c).FillWidth().Height(1).Background(a.palette.BorderSubtle)
			}
		})
	})
	return changed
}
