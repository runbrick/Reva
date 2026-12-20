package gui

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
)

type updateNotesState struct {
	source    string
	parsed    bool
	doc       markdown.Document
	selection ui.TextSelectionState
}

func (s *updateNotesState) sync(text string) {
	if s.parsed && s.source == text {
		return
	}
	s.source = text
	s.parsed = true
	s.doc.Parse(text)
}

func (a *App) updateNotesBox(rawNotes string) {
	theme := ui.PageTheme()
	s := &a.S.Settings
	notes := strings.TrimSpace(rawNotes)

	ui.Column().FillWidth().Gap(Space1).Children(func() {
		ui.Text(s.UpdateNotesTitle).Bold().FontSize(theme.Metrics.FontSizeS).Muted()
		if notes == "" {
			ui.Column().FillWidth().Pad(Space3).
				Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Wrap(s.UpdateNotesEmpty).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
			})
			return
		}
		state := ui.State[updateNotesState]("notes")
		state.sync(notes)

		ui.Column().FillWidth().
			Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Scroll().FillWidth().MaxHeight(Space6 * 10).Scrollbars().Children(func() {
				ui.TextSelectionArea(&state.selection).FillWidth().Pad(Space3).Gap(Space2).Children(func() {
					for i := range state.doc.Blocks {
						block := state.doc.Blocks[i]
						ui.KeyInt(i)
						a.renderUpdateMarkdownBlock(&state.doc, &block)
					}
				})
			})
		})
	})
}

func (a *App) renderUpdateMarkdownBlock(doc *markdown.Document, block *markdown.Block) {
	theme := ui.PageTheme()
	switch block.Kind {
	case markdown.Heading:
		text := markdownPlainText(doc.Spans(block))
		if text == "" {
			return
		}
		fontSize := theme.Metrics.FontSizeM
		if block.Level >= 3 {
			fontSize = theme.Metrics.FontSizeS
		}
		ui.Column().FillWidth().PadTop(Space1).Children(func() {
			ui.Wrap(text).FillWidth().Bold().FontSize(fontSize)
		})
	case markdown.Item:
		text := markdownPlainText(doc.Spans(block))
		if text == "" {
			return
		}
		marker := "•"
		if block.Number > 0 {
			marker = fmt.Sprintf("%d.", block.Number)
		}
		indent := float32(min(block.Level, 4)) * Space3
		ui.Row().FillWidth().PadLeft(indent).Gap(Space2).Items(ui.Start).Children(func() {
			ui.Text(marker).Muted().FontSize(theme.Metrics.FontSizeS).Shrink(0)
			ui.Wrap(text).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS)
		})
	case markdown.Paragraph:
		text := markdownPlainText(doc.Spans(block))
		if text == "" {
			return
		}
		if block.Quote > 0 {
			ui.Row().FillWidth().Gap(Space2).Children(func() {
				ui.Row().Width(2).FillHeight().Background(theme.Primary)
				ui.Wrap(text).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Muted()
			})
			return
		}
		ui.Column().FillWidth().Children(func() {
			ui.Wrap(text).FillWidth().FontSize(theme.Metrics.FontSizeS)
		})
	case markdown.Code:
		ui.Column().FillWidth().Pad(Space2).
			Background(theme.Card).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Wrap(block.Text).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
		})
	case markdown.Rule:
		ui.Divider()
	case markdown.Table:
		cells := doc.Cells(block)
		cols := block.Columns
		if cols <= 0 || len(cells) == 0 {
			return
		}
		rows := len(cells) / cols
		ui.Column().FillWidth().Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
			for r := range rows {
				rowIdx := r
				bg := theme.Card
				if rowIdx == 0 {
					bg = a.palette.TableHeader
				}
				ui.KeyInt(rowIdx)
				ui.Row().FillWidth().PadX(Space2).PadY(Space1).Gap(Space2).Background(bg).Children(func() {
					for col := range cols {
						cellText := markdownPlainText(doc.CellSpans(cells[rowIdx*cols+col]))
						ui.KeyInt(col)
						ui.Column().Grow(1).Basis(0).MinWidth(0).Children(func() {
							w := ui.Wrap(cellText).FillWidth().FontSize(theme.Metrics.FontSizeS)
							if rowIdx == 0 {
								w.Bold()
							} else if col > 0 && strings.Contains(cellText, ".") {
								w.Mono()
							}
						})
					}
				})
			}
		})
	}
}

func markdownPlainText(spans []markdown.Span) string {
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	return strings.TrimSpace(b.String())
}
