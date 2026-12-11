package gui

import (
	"fmt"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/gui/themes"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type studioSettingsSection int

const (
	studioAppearance studioSettingsSection = iota
	studioRequests
	studioData
	studioAbout
)

func (a *App) studioSettingsPage(c ui.C, mode string, appearance, requests, data, about func()) {
	theme, labels := c.Theme(), a.S.Settings
	sections := [...]struct {
		label string
		icon  gfx.Icon
		view  func()
	}{
		{labels.Appearance, icons.Palette, appearance},
		{labels.Requests, icons.Send, requests},
		{labels.Data, icons.HardDrive, data},
		{labels.About, icons.Info, about},
	}
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().PadX(Space4 + Space1).PadY(Space2).Gap(Space3).Items(ui.Center).
			Background(a.palette.Sidebar).Children(func() {
			ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
			ui.Row(c).Size(32, 32).Center().Radius(Space2).
				Background(theme.Primary.WithAlpha(0.14)).Border(1, theme.Primary.WithAlpha(0.32)).Children(func() {
				ui.Icon(c, icons.Settings).Size(16, 16).Color(theme.Primary)
			})
			ui.Text(c, labels.Title).FontSize(theme.Metrics.FontSizeL - 2).Bold()
		})
		ui.Row(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Clip().Children(func() {
			ui.Column(c).Width(Space6 * 8).Shrink(0).FillHeight().Pad(Space3).Gap(Space1).
				Background(a.palette.Sidebar).FocusGroup(ui.FocusVertical).Children(func() {
				for index, section := range sections {
					selected := a.settings.section == studioSettingsSection(index)
					color := theme.MutedForeground
					button := ui.ButtonBase(c.KeyInt(index), section.label).FillWidth().Height(theme.Metrics.ControlHeight).
						Justify(ui.Start).Gap(Space2).PadX(Space3).Radius(Space2).
						Hover(ui.Look{}.Background(theme.Hover)).Pressed(ui.Look{}.Background(theme.Muted)).
						Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
					if selected {
						button.Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32))
						color = theme.Primary
					}
					button.Children(func() {
						ui.Icon(c, section.icon).Size(15, 15).Color(color)
						lbl := ui.Text(c, section.label).Ellipsis()
						if selected {
							lbl.Color(theme.Foreground).Bold()
						} else {
							lbl.Color(theme.MutedForeground)
						}
					})
					if button.Clicked() {
						c.After(func() {
							if a.settings.section != studioSettingsSection(index) {
								a.settings.aboutCopied = false
							}
							a.settings.section = studioSettingsSection(index)
						})
					}
				}
			})
			ui.Divider(c).Vertical()
			section := a.settings.section
			ui.Scroll(c.KeyInt(int(section))).Basis(0).Grow(1).MinWidth(0).FillHeight().MinHeight(0).Scrollbars().Children(func() {
				ui.Column(c).FillWidth().Pad(Space4).Gap(Space3).Children(func() {
					if section != studioAppearance {
						sections[section].view()
						return
					}
					if c.Bounds().Width >= Space6*55 {
						// The theme gallery spans the page: with a dozen presets it needs
						// the width, and the cards below stay in sight.
						a.studioThemePreview(c, mode)
						ui.Row(c).FillWidth().Items(ui.Start).Gap(Space3).Children(func() {
							ui.Column(c.Key("preferences")).Basis(0).Grow(1).MinWidth(0).Gap(Space3).Children(func() {
								appearance()
								a.railVisibilitySettingsCard(c)
								a.traySettingsCard(c)
								requests()
							})
							ui.Column(c.Key("details")).Basis(0).Grow(1).MinWidth(0).Gap(Space3).Children(func() {
								about()
								data()
							})
						})
						return
					}
					appearance()
					a.traySettingsCard(c)
					a.studioThemePreview(c, mode)
					a.railVisibilitySettingsCard(c)
				})
			})
		})
	})
}

func (a *App) ensureThemePreviewLabels() {
	labels := &a.S.Settings
	if a.settings.previewFormat == labels.PreviewTheme && a.settings.previewLang == a.S.Lang &&
		len(a.settings.previewLabels) == len(themes.Presets) {
		return
	}
	a.settings.previewFormat = labels.PreviewTheme
	a.settings.previewLang = a.S.Lang
	previewLabels := make([]string, len(themes.Presets))
	for i, preset := range themes.Presets {
		name := a.themePresetName(preset.ID)
		switch preset.ID {
		case themes.ThemeLight:
			name = labels.Light
		case themes.ThemeDark:
			name = labels.Dark
		}
		previewLabels[i] = fmt.Sprintf(labels.PreviewTheme, name)
	}
	a.settings.previewLabels = previewLabels
}

func (a *App) studioThemePreview(c ui.C, mode string) {
	theme, labels := c.Theme(), &a.S.Settings
	a.ensureThemePreviewLabels()
	isSystem := mode == themes.ThemeSystem
	isDarkNow := a.Dark()
	activeLight := a.lightTheme
	activeDark := a.darkTheme

	studioCardWithAction(c, labels.ThemePreview, icons.Palette, func() {
		if isSystem {
			ui.Text(c, labels.ThemeSystemAutoHint).FontSize(11).Bold().Color(theme.Primary).
				Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).
				Radius(gfx.RadiusFull).PadX(Space2)
		} else {
			ui.Text(c, labels.ThemeGalleryHint).FontSize(11).Muted().
				Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(Space2)
		}
	}, func() {
		cols := 3
		switch width := c.Bounds().Width; {
		case width >= 1000:
			cols = 5
		case width >= 760:
			cols = 4
		}
		a.studioThemePresetGroup(c.Key("light-group"), labels.ThemeLightGroup, icons.Sun, themes.LightPresets, activeLight, !isDarkNow, labels.ThemeActiveBadge, labels.ThemeLightSlotBadge, cols)
		ui.Row(c).FillWidth().Height(1).Background(a.palette.BorderSubtle)
		a.studioThemePresetGroup(c.Key("dark-group"), labels.ThemeDarkGroup, icons.Moon, themes.DarkPresets, activeDark, isDarkNow, labels.ThemeActiveBadge, labels.ThemeDarkSlotBadge, cols)
	})
}

func (a *App) studioThemePresetGroup(c ui.C, title string, icon gfx.Icon, presets []themes.Preset, chosenID string, activeNow bool, activeBadge, slotBadge string, cols int) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space1 + 2).Children(func() {
			iconColor := theme.MutedForeground
			if activeNow {
				iconColor = theme.Primary
			}
			ui.Icon(c, icon).Size(13, 13).Color(iconColor)
			ui.Text(c, title).FontSize(11).Bold().Muted().Grow(1).Ellipsis()
			if activeNow {
				ui.Text(c, activeBadge).FontSize(10).Bold().Color(theme.Primary).
					Background(a.palette.RailActive).Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
			} else {
				ui.Text(c, slotBadge).FontSize(10).Muted().
					Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
			}
		})
		for rowStart := 0; rowStart < len(presets); rowStart += cols {
			ui.Row(c.KeyInt(rowStart)).FillWidth().Gap(Space2).FocusGroup(ui.FocusHorizontal).Children(func() {
				for col := 0; col < cols; col++ {
					index := rowStart + col
					if index >= len(presets) {
						ui.Row(c.KeyInt(col)).Basis(0).Grow(1).MinWidth(0)
						continue
					}
					preset := presets[index]
					presetID := preset.ID
					previewTheme, palette, _ := themes.ResolvePreset(presetID, preset.Dark)
					chosen := chosenID == presetID
					kc := c.Key(presetID)
					hitLabel := a.themePresetName(presetID)
					if idx := themes.PresetIndex(presetID); idx >= 0 && idx < len(a.settings.previewLabels) {
						hitLabel = a.settings.previewLabels[idx]
					}
					tile := ui.Column(kc).Basis(0).Grow(1).MinWidth(0).Pad(Space1+2).Gap(Space1+2).
						Background(a.palette.InputBg).Radius(Space2).Border(1, theme.Border).
						HitWith(ui.ID(kc), hitLabel, gfx.HitOptions{Role: gfx.RoleButton, Selected: chosen}).
						Hover(ui.Look{}.Background(theme.Hover).Border(a.palette.BorderStrong)).
						Pressed(ui.Look{}.Background(theme.Muted)).
						Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
					if chosen && activeNow {
						tile.Border(2, theme.Primary).Background(a.palette.RailActive)
					} else if chosen {
						tile.Border(1.5, theme.Primary.WithAlpha(0.55)).Background(a.palette.RailActive.WithAlpha(0.4))
					}
					tile.Children(func() {
						ui.Slot(c).FillWidth().Height(56).Radius(theme.Metrics.RadiusControl).Border(1, previewTheme.Border).Clip().
							Draw(func(context *ui.DrawContext) { drawStudioThemePreview(context, previewTheme, palette) })
						ui.Row(c).FillWidth().Items(ui.Center).Gap(Space1).Children(func() {
							ui.Slot(c).Size(7, 7).Radius(gfx.RadiusFull).Background(preset.Swatch).Shrink(0)
							ui.Text(c, a.themePresetName(presetID)).FontSize(theme.Metrics.FontSizeS).Bold().Grow(1).MinWidth(0).Ellipsis()
							if chosen {
								ui.Icon(c, icons.Check).Size(12, 12).Color(theme.Primary).Shrink(0)
							}
						})
						ui.Row(c).FillWidth().Items(ui.Center).Gap(Space1).Children(func() {
							ui.Text(c, a.themePresetTag(presetID)).FontSize(10).Muted().Grow(1).MinWidth(0).Ellipsis()
							swatches := []ui.Color{previewTheme.Primary, previewTheme.Success, palette.Warning, previewTheme.Danger, palette.CodeKey, palette.CodeString}
							for i, swatch := range swatches {
								ui.Slot(c.KeyInt(i)).Size(6, 6).Radius(gfx.RadiusFull).Background(swatch).Shrink(0)
							}
						})
					})
					if tile.Clicked() {
						a.selectThemePreset(c, presetID, true)
					}
				}
			})
		}
	})
}

func drawStudioThemePreview(context *ui.DrawContext, theme ui.Theme, palette Palette) {
	frame := context.Rect
	fill := func(left, top, width, height float32, color ui.Color) {
		context.Canvas.Fill(gfx.Rect{X: frame.X + left, Y: frame.Y + top, Width: width, Height: height}, color)
	}
	// App background
	fill(0, 0, frame.Width, frame.Height, theme.Background)
	// Top mini titlebar
	const topH float32 = 14
	fill(0, 0, frame.Width, topH, palette.Rail)
	fill(6, 4, 5, 5, theme.Primary)
	fill(14, 4, 5, 5, palette.CodeKey.WithAlpha(0.75))
	fill(22, 4, 5, 5, palette.CodeString.WithAlpha(0.75))
	fill(0, topH-1, frame.Width, 1, theme.Border)

	// Mini rail + mini sidebar
	const railW float32 = 14
	const sideW float32 = 38
	fill(0, topH, railW, frame.Height-topH, palette.Rail)
	fill(3, topH+6, 8, 6, theme.Primary.WithAlpha(0.35))
	fill(0, topH+7, 2, 4, theme.Primary)
	fill(railW, topH, sideW, frame.Height-topH, palette.Sidebar)
	fill(railW+4, topH+6, sideW-10, 4, theme.Primary.WithAlpha(0.7))
	fill(railW+4, topH+14, sideW-16, 4, palette.CodeKey.WithAlpha(0.6))
	fill(railW+4, topH+22, sideW-12, 4, palette.CodeString.WithAlpha(0.6))

	// Mini workbench cards
	left := railW + sideW + 5
	width := max(0, frame.Width-left-5)
	// URL bar
	fill(left, topH+5, width, 11, theme.Card)
	fill(left+width-22, topH+5, 22, 11, theme.Primary)
	// Code card
	codeTop := topH + 20
	codeH := max(0, frame.Height-codeTop-5)
	fill(left, codeTop, width, codeH, theme.Card)
	fill(left+5, codeTop+6, width*0.35, 4, palette.CodeKey)
	fill(left+10, codeTop+14, width*0.55, 4, palette.CodeString)
	fill(left+5, codeTop+22, width*0.28, 4, palette.CodeNumber)
	fill(left+10, codeTop+30, width*0.42, 4, palette.CodeLiteral)
}
