package gui

import (
	"fmt"
	"time"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/toolbox"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type extraToolKind int

const (
	extraToolNone extraToolKind = iota
	extraToolCron
	extraToolDiff
	extraToolSQL
	extraToolMarkdown
)

type toolboxExtraState struct {
	selected extraToolKind

	// Cron
	cronExpr   string
	cronResult *toolbox.CronResult
	cronErr    string

	// Diff
	diffLeft   string
	diffRight  string
	diffResult *toolbox.DiffResult

	// SQL
	sqlInput  string
	sqlOutput string

	// Markdown
	mdInput  string
	mdBlocks []toolbox.MarkdownBlock
}

var extraToolItems = []extraToolKind{
	extraToolCron, extraToolDiff, extraToolSQL, extraToolMarkdown,
}

func (a *App) extraToolName(kind extraToolKind) string {
	l := a.S.P3
	switch kind {
	case extraToolCron:
		return l.ToolCron
	case extraToolDiff:
		return l.ToolDiff
	case extraToolSQL:
		return l.ToolSQLFormat
	case extraToolMarkdown:
		return l.ToolMarkdown
	default:
		return ""
	}
}

func extraToolIcon(kind extraToolKind) gfx.Icon {
	switch kind {
	case extraToolCron:
		return icons.Clock
	case extraToolDiff:
		return icons.ListFilter
	case extraToolSQL:
		return icons.Braces
	case extraToolMarkdown:
		return icons.BookOpen
	default:
		return icons.Package
	}
}

// toolboxExtraNavGroups renders the P3 Extra Tools group
// inside the existing Toolbox left navigation column.
func (a *App) toolboxExtraNavGroups(c ui.C) {
	l := a.S.P3
	a.toolboxExtraGroup(c.Key("p3-extras"), l.ToolboxExtras, extraToolItems)
}

func (a *App) toolboxExtraGroup(c ui.C, title string, items []extraToolKind) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		ui.Text(c, title).Bold().PadX(Space2)
		for start := 0; start < len(items); start += 4 {
			row := c.KeyInt(start)
			ui.Row(row).FillWidth().Gap(Space1).Children(func() {
				for _, kind := range items[start:min(start+4, len(items))] {
					tc := row.KeyInt(int(kind))
					name := a.extraToolName(kind)
					selected := a.toolboxExtra.selected == kind
					iconColor := theme.MutedForeground
					textColor := theme.Foreground
					tile := ui.Column(tc).Size(Space4*5+Space2, Space6*3).Shrink(0).Gap(Space2).Center().
						Radius(theme.Metrics.RadiusControl).HitWith(ui.ID(tc), name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).Tooltip(name).
						Hover(ui.Look{}.Background(theme.Hover)).Pressed(ui.Look{}.Background(theme.Muted)).
						Focus(ui.Look{}.Ring(3, theme.Ring)).Transition()
					if selected {
						tile.Background(a.palette.RailActive)
						iconColor = theme.AccentForeground
						textColor = theme.AccentForeground
					}
					tile.Children(func() {
						ui.Icon(tc, extraToolIcon(kind)).Size(Space6, Space6).Color(iconColor)
						ui.Text(tc, name).FontSize(theme.Metrics.FontSizeS).Color(textColor).Ellipsis()
					})
					if tile.Clicked() {
						k := kind
						tc.After(func() {
							a.selectExtraTool(k)
						})
					}
				}
			})
		}
	})
}

func (a *App) selectExtraTool(kind extraToolKind) {
	s := &a.toolboxExtra
	s.selected = kind
	switch kind {
	case extraToolCron:
		if s.cronExpr == "" {
			s.cronExpr = "*/15 9-17 * * MON-FRI"
		}
	}
}

func (a *App) toolboxExtraEditor(c ui.C) {
	s, theme := &a.toolboxExtra, c.Theme()
	ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
		ui.Column(c).FillWidth().MaxWidth(Space6 * 40).Pad(Space4).Gap(Space3).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				ui.Icon(c, extraToolIcon(s.selected)).Size(Space6, Space6).Color(theme.MutedForeground)
				ui.Text(c, a.extraToolName(s.selected)).FontSize(theme.Metrics.FontSizeL).Bold().Grow(1)
			})
			ui.Divider(c)
			switch s.selected {
			case extraToolCron:
				a.toolboxCronView(c)
			case extraToolDiff:
				a.toolboxDiffView(c)
			case extraToolSQL:
				a.toolboxSQLView(c)
			case extraToolMarkdown:
				a.toolboxMarkdownView(c)
			}
		})
	})
}

func (a *App) toolboxCronView(c ui.C) {
	s, theme, l := &a.toolboxExtra, c.Theme(), a.S.P3
	ui.Wrap(c, l.CronHint).FontSize(theme.Metrics.FontSizeS).Muted()
	ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.TextField(c, &s.cronExpr, l.CronExpr, "*/15 9-17 * * MON-FRI").Mono().Grow(1)
		if ui.Button(c, a.S.Toolbox.Run).Clicked() {
			c.After(func() {
				res, err := toolbox.ParseCron(s.cronExpr, time.Now(), 10)
				if err != nil {
					s.cronErr = err.Error()
					s.cronResult = nil
				} else {
					s.cronErr = ""
					s.cronResult = &res
				}
			})
		}
	})
	if s.cronErr != "" {
		ui.Wrap(c, s.cronErr).Color(theme.Danger)
	}
	if s.cronResult != nil {
		ui.Text(c, s.cronResult.Description).Mono().Muted()
		ui.Text(c, l.CronNextRuns).Bold()
		ui.Column(c).FillWidth().Pad(Space2).Gap(Space1).Background(theme.Card).
			Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
			for i, t := range s.cronResult.NextRuns {
				ui.Text(c.KeyInt(i), fmt.Sprintf("%2d. %s", i+1, t.Format(time.RFC3339))).Mono()
			}
		})
	}
}

func (a *App) toolboxDiffView(c ui.C) {
	s, theme, l := &a.toolboxExtra, c.Theme(), a.S.P3
	ui.Row(c).FillWidth().Gap(Space2).Children(func() {
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			ui.Text(c, l.DiffLeft).Bold()
			ui.TextArea(c, &s.diffLeft, l.DiffLeft, "").Mono().FillWidth().Height(Space6 * 6)
		})
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			ui.Text(c, l.DiffRight).Bold()
			ui.TextArea(c, &s.diffRight, l.DiffRight, "").Mono().FillWidth().Height(Space6 * 6)
		})
	})
	if ui.Button(c, l.DiffCompare).Clicked() {
		c.After(func() {
			res := toolbox.DiffText(s.diffLeft, s.diffRight)
			s.diffResult = &res
		})
	}
	if s.diffResult != nil {
		ui.Text(c, fmt.Sprintf("%s: +%d / -%d / =%d", l.DiffSummary, s.diffResult.Added, s.diffResult.Removed, s.diffResult.Unchanged)).Bold()
		ui.Column(c).FillWidth().Pad(Space2).Gap(Space1).Background(theme.Card).
			Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
			limit := min(len(s.diffResult.Lines), 200)
			for i := 0; i < limit; i++ {
				line := s.diffResult.Lines[i]
				prefix := "  "
				col := theme.Foreground
				if line.Op == toolbox.DiffAdded {
					prefix = "+ "
					col = theme.Primary
				} else if line.Op == toolbox.DiffRemoved {
					prefix = "- "
					col = theme.Danger
				}
				ui.Text(c.KeyInt(i), prefix+line.Text).Mono().Color(col)
			}
		})
	}
}

func (a *App) toolboxSQLView(c ui.C) {
	s, theme, l := &a.toolboxExtra, c.Theme(), a.S.P3
	ui.Text(c, l.SQLInput).Bold()
	ui.TextArea(c, &s.sqlInput, l.SQLInput, "select id, name from users where active = 1").Mono().FillWidth().Height(Space6 * 5)
	if ui.Button(c, l.SQLFormatBtn).Clicked() {
		c.After(func() { s.sqlOutput = toolbox.FormatSQL(s.sqlInput) })
	}
	if s.sqlOutput != "" {
		ui.Text(c, a.S.Toolbox.Output).Bold()
		ui.TextArea(c, &s.sqlOutput, a.S.Toolbox.Output, "").Mono().FillWidth().Height(Space6 * 6).Background(theme.Card)
	}
}

func (a *App) toolboxMarkdownView(c ui.C) {
	s, theme, l := &a.toolboxExtra, c.Theme(), a.S.P3
	ui.Row(c).FillWidth().Gap(Space3).Children(func() {
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			ui.Text(c, l.MarkdownInput).Bold()
			if ui.TextArea(c, &s.mdInput, l.MarkdownInput, "# Heading\n\n- Item 1\n- Item 2").Mono().FillWidth().Height(Space6 * 10).Changed() {
				s.mdBlocks = toolbox.ParseMarkdown(s.mdInput)
			}
		})
		ui.Column(c).Grow(1).Gap(Space2).Pad(Space3).Background(theme.Card).
			Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
			ui.Text(c, l.MarkdownPreview).FontSize(theme.Metrics.FontSizeS).Muted()
			ui.Divider(c)
			for i, blk := range s.mdBlocks {
				bc := c.KeyInt(i)
				switch blk.Kind {
				case toolbox.MDHeading:
					size := theme.Metrics.FontSizeL
					if blk.Level == 1 {
						size = theme.Metrics.FontSizeL + Space1
					}
					ui.Text(bc, blk.Text).FontSize(size).Bold()
				case toolbox.MDCodeBlock:
					ui.Paragraph(bc, blk.Text, 20).Mono().FillWidth().Pad(Space2).
						Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
				case toolbox.MDListItem:
					ui.Wrap(bc, "• "+blk.Text).FillWidth()
				case toolbox.MDQuote:
					ui.Row(bc).FillWidth().PadLeft(Space2).Background(theme.Muted).Radius(theme.Metrics.RadiusControl).Children(func() {
						ui.Wrap(bc, blk.Text).FillWidth().Muted().Pad(Space1)
					})
				case toolbox.MDRule:
					ui.Divider(bc)
				default:
					ui.Wrap(bc, blk.Text).FillWidth()
				}
			}
		})
	})
}
