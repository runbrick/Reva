package gui

import (
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type requestPreviewState struct {
	open, choosingEnv bool
	tabID             int
	variable, envID   string
	definition        varDefinitionState
}

func (a *App) openRequestPreview(t *Tab) {
	if t == nil || t.Kind != requestTabKind || t.Request.Method == model.MethodGRPC || isWebSocket(t.Request) {
		return
	}
	a.request.preview = requestPreviewState{open: true, tabID: t.ID}
}

func (a *App) requestPreviewButton(t *Tab, compact bool, height float32) {
	theme := ui.PageTheme()
	labels := i18n.RequestPreviewFor(a.S.Lang)
	ui.Key("request-preview")
	button := ui.ButtonBase(labels.Title).Height(height).Shrink(0).PadX(Space2).Gap(Space1).Items(ui.Center).
		Tooltip(labels.Title).Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
	button.Children(func() {
		ui.Icon(icons.Eye).Size(Space4, Space4).Color(theme.MutedForeground)
		if !compact {
			ui.Text(labels.Open).FontSize(theme.Metrics.FontSizeS)
		}
	})
	if button.Clicked() {
		ui.After(func() { a.openRequestPreview(t) })
	}
}

func (a *App) requestPreviewDialog(t *Tab) {
	s := &a.request.preview
	if !s.open || s.tabID != t.ID {
		return
	}
	labels := i18n.RequestPreviewFor(a.S.Lang)
	col, _ := a.tabCollection(t)
	env, hasEnv := a.activeScopedEnvironment(col)
	title := labels.Title
	var sections []requestPreviewSection
	switch {
	case s.variable != "":
		title = labels.EditTitle
	case s.choosingEnv:
		title = labels.ChooseEnvironment
	default:
		sections = a.requestPreviewSummary(t, labels)
	}

	ui.Key("request-preview-dialog")
	ui.Modal(&s.open, title, ui.ModalSpec{Width: Space6 * 24}, func() {
		switch {
		case s.variable != "":
			name := labels.Hidden
			if previewName(s.variable) {
				name = "{{" + s.variable + "}}"
			}
			ui.Key("definition")
			ui.Column().FillWidth().Gap(Space2).Children(func() {
				ui.Wrap(name).Bold().FillWidth()
				a.varDefinitionFields(t, &s.definition, varInfo{Name: s.variable})
			})
		case s.choosingEnv:
			ui.Key("environment")
			a.requestPreviewEnvironmentChoice(s, col, labels)
		default:
			ui.Key("summary")
			height := min(Space6*19, ui.PageBounds().Height-Space6*8)
			ui.Scroll().FillWidth().Height(height).Scrollbars().Gap(Space3).Children(func() {
				for _, section := range sections {
					ui.Key(section.label)
					ui.Row().FillWidth().Gap(Space3).Children(func() {
						ui.Wrap(section.label).Width(Space6 * 6).Shrink(0).Muted().FontSize(ui.PageTheme().Metrics.FontSizeS)
						ui.Column().Grow(1).MinWidth(0).Gap(Space1).Children(func() {
							for i, line := range section.lines {
								ui.KeyInt(i)
								a.requestPreviewLine(s, line, labels)
							}
							if section.label == labels.Environment && (!hasEnv || len(a.visibleEnvironments(col)) > 1) {
								if ui.Button(labels.ChooseEnvironment).Small().Outline().Clicked() {
									ui.After(func() { s.choosingEnv, s.envID = true, env.env.ID })
								}
							}
						})
					})
				}
			})
		}
	}, func() {
		if s.variable != "" || s.choosingEnv {
			if ui.Button(labels.Back).Outline().Clicked() {
				ui.After(func() {
					s.variable, s.choosingEnv = "", false
					s.definition = varDefinitionState{}
				})
			}
			if s.choosingEnv && ui.Button(labels.Apply).Primary().Disabled(s.envID == env.env.ID).Clicked() {
				ui.After(func() {
					a.selectEnvironment(col.ID, s.envID)
					s.choosingEnv = false
				})
			}
			return
		}
		if ui.Button(a.S.Common.Close).Outline().Clicked() {
			s.open = false
		}
		if ui.Button(labels.Copy).Icon(icons.Copy).Primary().Clicked() {
			if err := app.SetClipboardText(requestPreviewText(sections)); err != nil {
				a.Toast(labels.CopyError, "", ui.ToastError)
			} else {
				a.Toast(labels.Copied, "", ui.ToastSuccess)
			}
		}
	})
	if !s.open {
		*s = requestPreviewState{}
	}
}

func (a *App) requestPreviewLine(s *requestPreviewState, line requestPreviewLine, labels i18n.RequestPreview) {
	if line.variable == "" {
		ui.Wrap(line.text).FillWidth()
		return
	}
	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Wrap(line.text).Grow(1).MinWidth(0)
		if ui.Button(labels.Define).Label(labels.Define + " " + line.text).Small().Outline().Clicked() {
			ui.After(func() {
				s.variable = line.variable
				s.definition = varDefinitionState{}
			})
		}
	})
}

func (a *App) requestPreviewEnvironmentChoice(s *requestPreviewState, col model.Collection, labels i18n.RequestPreview) {
	envs := a.visibleEnvironments(col)
	ids := make([]string, 1, len(envs)+1)
	for _, env := range envs {
		ids = append(ids, env.ID)
	}
	ui.Select(&s.envID, ids, func(id string) string {
		if env, ok := a.resolveEnvironment(col, id); ok {
			return a.varEnvironmentLabel(env)
		}
		return a.S.Env.NoEnvironment
	}).Label(labels.ChooseEnvironment).FillWidth()
}

func requestPreviewText(sections []requestPreviewSection) string {
	var result strings.Builder
	for i, section := range sections {
		if i > 0 {
			result.WriteString("\n\n")
		}
		result.WriteString(section.label)
		for _, line := range section.lines {
			result.WriteByte('\n')
			result.WriteString(line.text)
		}
	}
	return result.String()
}
