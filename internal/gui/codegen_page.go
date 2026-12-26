package gui

import (
	"strings"

	"github.com/runbrick/reva/internal/format"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type generatedCodePage struct {
	request  *codeRequest
	targets  []string
	selected string
	view     responseCodeView
}

func (a *App) openGeneratedCode(t *Tab) {
	r, err := a.exportRequest(t)
	if err != nil {
		return
	}
	page := &generatedCodePage{request: r, targets: r.targets()}
	page.selectTarget(page.targets[0])
	a.breadcrumb.code = page
}

func (p *generatedCodePage) selectTarget(target string) {
	if p.selected == target {
		return
	}
	p.selected = target
	value := p.request.render(target)
	runs := lexScript(value)
	kinds := [...]format.TokenKind{scriptKeyword: format.Literal, scriptString: format.String, scriptNumber: format.Number, scriptComment: format.Comment, scriptAPI: format.Key, scriptPunctuation: format.Punctuation}
	tokens := make([][]format.Token, len(runs))
	for i, line := range runs {
		for _, run := range line {
			tokens[i] = append(tokens[i], format.Token{Start: run.start, End: run.end, Kind: kinds[run.kind]})
		}
	}
	p.view.set(value, tokens)
}

func (a *App) generatedCodeDialog() {
	p := a.breadcrumb.code
	if p == nil {
		return
	}
	labels, theme := a.S.Breadcrumb, ui.PageTheme()
	bounds := ui.PageBounds()
	ui.Part("generate-code")
	closePage := func() { a.breadcrumb.code = nil }
	dialog := ui.Dialog(ui.DialogSpec{
		Title: labels.GenerateCode, Width: min(Space6*48, bounds.Width-2*Space6), Height: min(Space6*34, bounds.Height-2*Space6),
		Scope: partID("scope"), DismissID: partID("dismiss"), CloseID: partID("close"), NoClose: true,
	}).Header(func() {
		ui.Row().FillWidth().Items(ui.Center).Justify(ui.End).Gap(Space2).Children(func() {
			if ui.Button(labels.CopyCode).Icon(icons.Copy).Small().Outline().Clicked() {
				code := p.view.snapshot.Value
				if err := app.SetClipboardText(code); err != nil {
					a.Toast(a.S.Tabs.CopyError, err.Error(), ui.ToastError)
				} else {
					if p.selected == codeTargets[0] {
						a.ignoreClipboardCurl(code)
					}
					a.Toast(labels.CodeCopied, "", ui.ToastSuccess)
				}
			}
			if ui.Button(a.S.Common.Close).Icon(icons.X).IconOnly().Ghost().Tooltip(a.S.Common.Close).Clicked() {
				ui.After(closePage)
			}
		})
	}).Body(func() {
		ui.Row().Fill().Children(func() {
			ui.Scroll().Width(Space6 * 9).FillHeight().Background(a.palette.Sidebar).Children(func() {
				ui.Column().FillWidth().Pad(Space2).Gap(Space1).Children(func() {
					for i, name := range p.targets {
						ui.KeyInt(i)
						selected := name == p.selected
						button := ui.ButtonBase(name).FillWidth().Height(theme.Metrics.ControlHeight).Radius(theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
						if selected {
							button.Background(a.palette.RailActive)
						}
						button.Children(func() {
							ui.Row().Fill().Items(ui.Center).PadX(Space2).Gap(Space2).Children(func() {
								icon := icons.CodeXml
								if strings.HasPrefix(name, "Shell") {
									icon = icons.SquareTerminal
								}
								color := theme.Foreground
								if selected {
									color = theme.Primary
								}
								ui.Icon(icon).Size(Space4, Space4).Color(color)
								ui.Text(name).FontSize(theme.Metrics.FontSizeS).Color(color).Grow(1).Ellipsis()
							})
						})
						if button.Clicked() {
							p.selectTarget(name)
						}
					}
				})
			})
			ui.Column().Grow(1).MinWidth(0).FillHeight().Background(a.palette.InputBg).Children(func() {
				p.view.declare(labels.GenerateCode, a.palette, false, nil)
			})
		})
	}).Footer(func() {
		ui.Row().FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
			if len(p.targets) == 1 {
				ui.Text(labels.CurlOnly).Muted().FontSize(theme.Metrics.FontSizeS)
			}
			ui.Text(labels.CodeSensitive).Muted().FontSize(theme.Metrics.FontSizeS)
		})
	})
	if dialog.Dismissed() {
		ui.After(closePage)
	}
}
