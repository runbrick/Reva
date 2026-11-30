package gui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/storage"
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
	extraToolElasticsearch
	extraToolInfluxDB
	extraToolRedis
	extraToolKafka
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

	// Middleware clients
	mwLoaded   bool
	mwProfiles []toolbox.MiddlewareProfile
	mwProfile  toolbox.MiddlewareProfile
	mwMethod   string
	mwPath     string
	mwMode     string
	mwTopic    string
	mwAction   toolbox.KafkaAction
	mwPayload  string
	mwOutput   string
	mwErr      string
	mwJob      *middlewareWork
	mwEffect   *ui.EffectState[string, *middlewareWork]
}

type middlewareWork struct {
	kind    toolbox.MiddlewareKind
	profile toolbox.MiddlewareProfile
	method  string
	path    string
	mode    string
	topic   string
	action  toolbox.KafkaAction
	payload string
}

var extraToolItems = []extraToolKind{
	extraToolCron, extraToolDiff, extraToolSQL, extraToolMarkdown,
}

var middlewareToolItems = []extraToolKind{
	extraToolElasticsearch, extraToolInfluxDB, extraToolRedis, extraToolKafka,
}

var influxModes = []string{"query", "write"}
var kafkaActions = []toolbox.KafkaAction{toolbox.KafkaMetadata, toolbox.KafkaProduce, toolbox.KafkaFetch}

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
	case extraToolElasticsearch:
		return "Elasticsearch"
	case extraToolInfluxDB:
		return "InfluxDB"
	case extraToolRedis:
		return "Redis"
	case extraToolKafka:
		return "Kafka"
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
	case extraToolElasticsearch:
		return icons.Search
	case extraToolInfluxDB:
		return icons.Activity
	case extraToolRedis:
		return icons.HardDrive
	case extraToolKafka:
		return icons.Layers
	default:
		return icons.Package
	}
}

func (a *App) declareToolboxExtra(c ui.C) {
	s := &a.toolboxExtra
	if s.mwJob != nil {
		if s.mwEffect == nil {
			s.mwEffect = ui.NewEffectKeyed(runMiddlewareWork).Sequential()
		}
		ui.Effect(c.Key("toolbox-mw"), s.mwEffect, s.mwJob)
		if out, err, ok := s.mwEffect.Take(); ok {
			s.mwJob = nil
			if err != nil {
				s.mwErr = err.Error()
				s.mwOutput = ""
			} else {
				s.mwErr = ""
				s.mwOutput = out
			}
		}
	}
}

func runMiddlewareWork(ctx context.Context, w *middlewareWork) (string, error) {
	switch w.kind {
	case toolbox.MiddlewareElasticsearch:
		return toolbox.ExecuteElasticsearch(ctx, w.profile, w.method, w.path, w.payload)
	case toolbox.MiddlewareInfluxDB:
		return toolbox.ExecuteInfluxDB(ctx, w.profile, w.mode, w.payload)
	case toolbox.MiddlewareRedis:
		return toolbox.ExecuteRedis(ctx, w.profile, w.payload)
	case toolbox.MiddlewareKafka:
		return toolbox.ExecuteKafka(ctx, w.profile, w.action, w.topic, w.payload)
	default:
		return "", fmt.Errorf("unknown middleware %q", w.kind)
	}
}

// toolboxExtraNavGroups renders the P3 Extra Tools and Middleware Clients groups
// inside the existing Toolbox left navigation column.
func (a *App) toolboxExtraNavGroups(c ui.C) {
	l := a.S.P3
	a.toolboxExtraGroup(c.Key("p3-extras"), l.ToolboxExtras, extraToolItems)
	a.toolboxExtraGroup(c.Key("p3-middleware"), l.ToolboxMiddleware, middlewareToolItems)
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
	case extraToolElasticsearch:
		s.loadMiddlewareDefault(toolbox.MiddlewareElasticsearch, "http://127.0.0.1:9200")
		if s.mwMethod == "" {
			s.mwMethod = "GET"
		}
		if s.mwPath == "" {
			s.mwPath = "/_cluster/health"
		}
	case extraToolInfluxDB:
		s.loadMiddlewareDefault(toolbox.MiddlewareInfluxDB, "http://127.0.0.1:8086")
		if s.mwMode == "" {
			s.mwMode = "query"
		}
	case extraToolRedis:
		s.loadMiddlewareDefault(toolbox.MiddlewareRedis, "127.0.0.1:6379")
		if s.mwPayload == "" {
			s.mwPayload = "PING"
		}
	case extraToolKafka:
		s.loadMiddlewareDefault(toolbox.MiddlewareKafka, "127.0.0.1:9092")
		if s.mwAction == "" {
			s.mwAction = toolbox.KafkaMetadata
		}
	}
}

func (s *toolboxExtraState) loadMiddlewareDefault(kind toolbox.MiddlewareKind, defaultEndpoint string) {
	if !s.mwLoaded {
		s.mwLoaded = true
		if loaded, err := toolbox.LoadMiddlewareProfiles(""); err == nil {
			s.mwProfiles = loaded
		}
	}
	for _, p := range s.mwProfiles {
		if p.Kind == kind {
			s.mwProfile = p
			return
		}
	}
	s.mwProfile = toolbox.MiddlewareProfile{
		ID:       storage.NewID(),
		Name:     string(kind),
		Kind:     kind,
		Endpoint: defaultEndpoint,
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
			case extraToolElasticsearch, extraToolInfluxDB, extraToolRedis, extraToolKafka:
				a.toolboxMiddlewareView(c)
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

func (a *App) toolboxMiddlewareView(c ui.C) {
	s, theme, l := &a.toolboxExtra, c.Theme(), a.S.P3
	kind := toolbox.MiddlewareElasticsearch
	switch s.selected {
	case extraToolInfluxDB:
		kind = toolbox.MiddlewareInfluxDB
	case extraToolRedis:
		kind = toolbox.MiddlewareRedis
	case extraToolKafka:
		kind = toolbox.MiddlewareKafka
	}
	s.mwProfile.Kind = kind

	ui.Row(c).FillWidth().Gap(Space2).Children(func() {
		ui.TextField(c, &s.mwProfile.Endpoint, l.MWEndpoint, l.MWEndpoint).Mono().Grow(1)
		if ui.Button(c, l.MWSaveProfile).Icon(icons.Save).Outline().Clicked() {
			c.After(func() {
				updated := false
				for i := range s.mwProfiles {
					if s.mwProfiles[i].Kind == kind {
						s.mwProfiles[i] = s.mwProfile
						updated = true
						break
					}
				}
				if !updated {
					s.mwProfiles = append(s.mwProfiles, s.mwProfile)
				}
				if err := toolbox.SaveMiddlewareProfiles("", s.mwProfiles); err != nil {
					a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
				} else {
					a.Toast(l.MWProfileSaved, "", ui.ToastSuccess)
				}
			})
		}
	})

	switch kind {
	case toolbox.MiddlewareElasticsearch:
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.TextField(c, &s.mwMethod, l.MWMethod, "GET").Width(Space6 * 4)
			ui.TextField(c, &s.mwPath, l.MWPath, "/_cluster/health").Mono().Grow(1)
		})
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.TextField(c, &s.mwProfile.Username, l.MWUsername, l.MWUsername).Grow(1)
			ui.TextField(c, &s.mwProfile.Password, l.MWPassword, l.MWPassword).Secure().Grow(1)
			ui.TextField(c, &s.mwProfile.Token, l.MWToken, l.MWToken).Secure().Grow(1)
		})
		ui.TextArea(c, &s.mwPayload, l.MWQueryBody, `{"query":{"match_all":{}}}`).Mono().FillWidth().Height(Space6 * 4)
	case toolbox.MiddlewareInfluxDB:
		ui.Choice(c, &s.mwMode, influxModes, func(m string) string {
			if m == "write" {
				return l.MWModeWrite
			}
			return l.MWModeQuery
		})
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.TextField(c, &s.mwProfile.Org, l.MWOrg, l.MWOrg).Grow(1)
			ui.TextField(c, &s.mwProfile.Bucket, l.MWBucket, l.MWBucket).Grow(1)
			ui.TextField(c, &s.mwProfile.Token, l.MWToken, l.MWToken).Secure().Grow(1)
		})
		ui.TextArea(c, &s.mwPayload, l.MWQueryBody, `from(bucket:"metrics") |> range(start: -1h)`).Mono().FillWidth().Height(Space6 * 4)
	case toolbox.MiddlewareRedis:
		ui.TextField(c, &s.mwProfile.Password, l.MWPassword, l.MWPassword).Secure().FillWidth()
		ui.TextField(c, &s.mwPayload, l.MWCommand, "PING").Mono().FillWidth()
	case toolbox.MiddlewareKafka:
		ui.Choice(c, &s.mwAction, kafkaActions, func(act toolbox.KafkaAction) string {
			switch act {
			case toolbox.KafkaProduce:
				return l.MWActionProduce
			case toolbox.KafkaFetch:
				return l.MWActionFetch
			default:
				return l.MWActionMetadata
			}
		})
		ui.TextField(c, &s.mwTopic, l.MWTopic, "events").Mono().FillWidth()
		if s.mwAction == toolbox.KafkaProduce {
			ui.TextArea(c, &s.mwPayload, l.MWQueryBody, `{"event":"ping"}`).Mono().FillWidth().Height(Space6 * 4)
		}
	}

	busy := s.mwJob != nil
	ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		if ui.Button(c, l.MWExecute).Icon(icons.Play).Disabled(busy).Clicked() {
			work := &middlewareWork{
				kind:    kind,
				profile: s.mwProfile,
				method:  strings.TrimSpace(s.mwMethod),
				path:    strings.TrimSpace(s.mwPath),
				mode:    s.mwMode,
				topic:   strings.TrimSpace(s.mwTopic),
				action:  s.mwAction,
				payload: s.mwPayload,
			}
			c.After(func() {
				s.mwErr = ""
				s.mwJob = work
			})
		}
		if busy {
			ui.Spinner(c)
		}
	})

	if s.mwErr != "" {
		ui.Wrap(c, s.mwErr).Color(theme.Danger)
	}
	if s.mwOutput != "" {
		ui.Text(c, l.MWResult).Bold()
		ui.TextArea(c, &s.mwOutput, l.MWResult, "").Mono().FillWidth().Height(Space6 * 6).Background(theme.Card)
	}
}
