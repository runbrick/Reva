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

func (a *App) updateNotesBox(c ui.C, rawNotes string) {
	theme := c.Theme()
	s := &a.S.Settings
	notes := strings.TrimSpace(rawNotes)

	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		ui.Text(c, s.UpdateNotesTitle).Bold().FontSize(theme.Metrics.FontSizeS).Muted()
		if notes == "" {
			ui.Column(c).FillWidth().Pad(Space3).
				Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Wrap(c, s.UpdateNotesEmpty).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
			})
			return
		}
		state := ui.State[updateNotesState](c, "notes")
		state.sync(notes)

		ui.Column(c).FillWidth().
			Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(Space6 * 10).Scrollbars().Children(func() {
				ui.TextSelectionArea(c, &state.selection).FillWidth().Pad(Space3).Gap(Space2).Children(func() {
					for i := range state.doc.Blocks {
						block := state.doc.Blocks[i]
						a.renderUpdateMarkdownBlock(c.KeyInt(i), &state.doc, &block)
					}
				})
			})
		})
	})
}

func (a *App) renderUpdateMarkdownBlock(c ui.C, doc *markdown.Document, block *markdown.Block) {
	theme := c.Theme()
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
		ui.Column(c).FillWidth().PadTop(Space1).Children(func() {
			ui.Wrap(c, text).FillWidth().Bold().FontSize(fontSize)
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
		ui.Row(c).FillWidth().PadLeft(indent).Gap(Space2).Items(ui.Start).Children(func() {
			ui.Text(c, marker).Muted().FontSize(theme.Metrics.FontSizeS).Shrink(0)
			ui.Wrap(c, text).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS)
		})
	case markdown.Paragraph:
		text := markdownPlainText(doc.Spans(block))
		if text == "" {
			return
		}
		if block.Quote > 0 {
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				ui.Row(c).Width(2).FillHeight().Background(theme.Primary)
				ui.Wrap(c, text).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Muted()
			})
			return
		}
		ui.Column(c).FillWidth().Children(func() {
			ui.Wrap(c, text).FillWidth().FontSize(theme.Metrics.FontSizeS)
		})
	case markdown.Code:
		ui.Column(c).FillWidth().Pad(Space2).
			Background(theme.Card).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Wrap(c, block.Text).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
		})
	case markdown.Rule:
		ui.Divider(c)
	case markdown.Table:
		cells := doc.Cells(block)
		cols := block.Columns
		if cols <= 0 || len(cells) == 0 {
			return
		}
		rows := len(cells) / cols
		ui.Column(c).FillWidth().Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
			for r := range rows {
				rowIdx := r
				bg := theme.Card
				if rowIdx == 0 {
					bg = a.palette.TableHeader
				}
				ui.Row(c.KeyInt(rowIdx)).FillWidth().PadX(Space2).PadY(Space1).Gap(Space2).Background(bg).Children(func() {
					for col := range cols {
						cellText := markdownPlainText(doc.CellSpans(cells[rowIdx*cols+col]))
						ui.Column(c.KeyInt(col)).Grow(1).Basis(0).MinWidth(0).Children(func() {
							w := ui.Wrap(c, cellText).FillWidth().FontSize(theme.Metrics.FontSizeS)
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
