package gui

import (
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/gui/themes"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	Space1 float32 = 4
	Space2 float32 = 8
	Space3 float32 = 12
	Space4 float32 = 16
	Space6 float32 = 24
)

const (
	TitlebarHeight      float32 = 40
	RailWidth           float32 = Space6 * 2
	SidebarWidth        float32 = Space6 * 11
	TabBarHeight        float32 = 38
	BreadcrumbBarHeight float32 = 36
	StatusBarHeight     float32 = 22
)

type Palette = themes.Palette

func (a *App) Palette() *Palette { return &a.palette }

const studioInspectorWidth float32 = 280

func (a *App) studioInspectorFits(c ui.C) bool {
	minWorkbench := Space6 * 29
	if a.workbenchLayout != model.WorkbenchLayoutVertical {
		minWorkbench = Space6 * 38
	}
	return c.Bounds().Width-a.sideSplit.Pos-RailWidth >= studioInspectorWidth+minWorkbench
}

func (a *App) MethodBadge(c ui.C, method model.Method) ui.Box {
	color := a.palette.MethodColor(method)
	return ui.Row(c).Width(42).Shrink(0).Items(ui.Center).Children(func() {
		ui.Text(c, string(method)).FontSize(10).Mono().Bold().Color(color).Ellipsis()
	})
}

func (a *App) compactMethodBadge(c ui.C, method model.Method) ui.Box {
	color := a.palette.MethodColor(method)
	return ui.Text(c, string(method)).FontSize(c.Theme().Metrics.FontSizeS - 1).Mono().Bold().Color(color).
		PadX(Space1).PadY(1).Background(color.WithAlpha(0.1)).Radius(Space1).Shrink(0)
}

// workbenchTab keeps the request and response strips aligned, including
// when the available pane width wraps the tabs onto a second line.
func (a *App) workbenchTab(c ui.C, tab ui.Box, label string, selected bool, badge func()) {
	theme := c.Theme()
	inset := Space2
	if a.workbenchLayout == model.WorkbenchLayoutVertical || min(a.mainSplitH.Pos, a.responsePaneWidth(c)) >= Space6*22 {
		inset = Space3
	}
	tab.Height(TabBarHeight).PadX(inset).Gap(Space1).
		Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
	tab.Children(func() {
		title := ui.Text(c, label).FontSize(theme.Metrics.FontSizeS)
		if selected {
			title.Color(theme.Primary).Bold()
			ui.Slot(c).Absolute().Left(inset - Space1).Right(inset - Space1).Bottom(0).Height(2).Radius(1).Background(theme.Primary)
		} else {
			title.Muted()
		}
		if badge != nil {
			badge()
		}
	})
}

func statusDot(c ui.C, color ui.Color) {
	ui.Slot(c).Size(Space2-1, Space2-1).Radius(gfx.RadiusFull).Background(color).Shrink(0)
}

func (a *App) themePresetName(id string) string {
	s := &a.S.Settings
	switch themes.Mode(id) {
	case themes.ThemeDark:
		return s.ThemeObsidian
	case themes.ThemeNord:
		return s.ThemeNord
	case themes.ThemeTokyo:
		return s.ThemeTokyo
	case themes.ThemeLatte:
		return s.ThemeLatte
	case themes.ThemeEmerald:
		return s.ThemeEmerald
	case themes.ThemeSolarized:
		return s.ThemeSolarized
	case themes.ThemeGitHub:
		return s.ThemeGitHub
	case themes.ThemeRosePine:
		return s.ThemeRosePine
	case themes.ThemeDracula:
		return s.ThemeDracula
	case themes.ThemeOneDark:
		return s.ThemeOneDark
	case themes.ThemeGruvbox:
		return s.ThemeGruvbox
	case themes.ThemeMonokai:
		return s.ThemeMonokai
	case themes.ThemeSystem:
		return s.System
	default:
		return s.ThemePorcelain
	}
}

func (a *App) themePresetTag(id string) string {
	s := &a.S.Settings
	switch themes.Mode(id) {
	case themes.ThemeDark:
		return s.ThemeObsidianTag
	case themes.ThemeNord:
		return s.ThemeNordTag
	case themes.ThemeTokyo:
		return s.ThemeTokyoTag
	case themes.ThemeLatte:
		return s.ThemeLatteTag
	case themes.ThemeEmerald:
		return s.ThemeEmeraldTag
	case themes.ThemeSolarized:
		return s.ThemeSolarizedTag
	case themes.ThemeGitHub:
		return s.ThemeGitHubTag
	case themes.ThemeRosePine:
		return s.ThemeRosePineTag
	case themes.ThemeDracula:
		return s.ThemeDraculaTag
	case themes.ThemeOneDark:
		return s.ThemeOneDarkTag
	case themes.ThemeGruvbox:
		return s.ThemeGruvboxTag
	case themes.ThemeMonokai:
		return s.ThemeMonokaiTag
	default:
		return s.ThemePorcelainTag
	}
}

func (a *App) themePresetSwatch(id string) ui.Color {
	resolved := themes.Mode(id)
	if resolved == themes.ThemeSystem {
		if a.Dark() {
			resolved = themes.ThemeDark
		} else {
			resolved = themes.ThemeLight
		}
	}
	for _, p := range themes.Presets {
		if p.ID == resolved {
			return p.Swatch
		}
	}
	return a.theme.Primary
}

// themeModeControl paints the appearance switch (light / dark / follow system)
// as a segmented control with an icon per mode and saves the choice at once.
func (a *App) themeModeControl(c ui.C, mode string) {
	theme := c.Theme()
	options := []struct {
		mode  string
		label string
		icon  gfx.Icon
	}{
		{mode: themes.ThemeLight, label: a.S.Settings.Light, icon: icons.Sun},
		{mode: themes.ThemeDark, label: a.S.Settings.Dark, icon: icons.Moon},
		{mode: themes.ThemeSystem, label: a.S.Settings.System, icon: icons.Monitor},
	}
	ui.Row(c).Shrink(0).Pad(2).Gap(2).Radius(theme.Metrics.RadiusControl).
		Background(a.palette.Subtle).Border(1, theme.Border).
		FocusGroup(ui.FocusHorizontal).Children(func() {
		for _, option := range options {
			chosen := mode == option.mode
			kc := c.Key("theme-mode-" + option.mode)
			button := ui.ButtonBase(kc, option.label).Height(theme.Metrics.ControlHeight-8).
				PadX(Space3).Gap(Space1+2).Items(ui.Center).Radius(theme.Metrics.RadiusControl-2).
				HitWith(ui.ID(kc), option.label, gfx.HitOptions{Role: gfx.RoleButton, Selected: chosen}).
				Hover(ui.Look{}.Background(theme.Hover)).
				Pressed(ui.Look{}.Background(theme.Muted)).
				Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
			if chosen {
				button.Background(theme.Card).Border(1, theme.Border)
			}
			button.Children(func() {
				iconColor := theme.MutedForeground
				if chosen {
					iconColor = theme.Primary
				}
				ui.Icon(c, option.icon).Size(14, 14).Color(iconColor).Shrink(0)
				label := ui.Text(c, option.label).FontSize(theme.Metrics.FontSizeS)
				if chosen {
					label.Color(theme.Foreground).Bold()
				} else {
					label.Color(theme.MutedForeground)
				}
			})
			if button.Clicked() {
				a.applyThemeMode(c, option.mode)
			}
		}
	})
}

func (a *App) applyThemeMode(c ui.C, mode string) {
	current := a.Svc.Settings.Get()
	current.LightTheme = themes.LightPreset(current.LightTheme, current.Theme)
	current.DarkTheme = themes.DarkPreset(current.DarkTheme, current.Theme)
	current.Theme = themes.Appearance(mode)
	a.saveSettingsAfter(c, current)
}

// selectThemePreset saves presetID into the matching light or dark theme slot.
// When keepSystem is true and the user is in Follow System mode, Theme stays
// "system" so both light and dark system presets can be configured freely.
func (a *App) selectThemePreset(c ui.C, presetID string, keepSystem bool) {
	current := a.Svc.Settings.Get()
	current.LightTheme = themes.LightPreset(current.LightTheme, current.Theme)
	current.DarkTheme = themes.DarkPreset(current.DarkTheme, current.Theme)
	norm := themes.Mode(presetID)
	wasSystem := themes.Appearance(current.Theme) == themes.ThemeSystem
	if themes.IsDarkPreset(norm) {
		current.DarkTheme = norm
		if !keepSystem || !wasSystem {
			current.Theme = themes.ThemeDark
		}
	} else {
		current.LightTheme = norm
		if !keepSystem || !wasSystem {
			current.Theme = themes.ThemeLight
		}
	}
	a.saveSettingsAfter(c, current)
}

func (a *App) themeMenuItems(c ui.C, menu *ui.MenuItems) {
	active := a.activeThemeID
	for _, preset := range themes.LightPresets {
		presetID := preset.ID
		label := a.themePresetName(presetID)
		desc := a.themePresetTag(presetID)
		if menu.Item(label).Description(desc).Chosen(active == presetID).Clicked() {
			a.selectThemePreset(c, presetID, false)
		}
	}
	menu.Separator()
	for _, preset := range themes.DarkPresets {
		presetID := preset.ID
		label := a.themePresetName(presetID)
		desc := a.themePresetTag(presetID)
		if menu.Item(label).Description(desc).Chosen(active == presetID).Clicked() {
			a.selectThemePreset(c, presetID, false)
		}
	}
	menu.Separator()
	if menu.Item(a.S.Settings.System).Chosen(a.themeMode == themes.ThemeSystem).Clicked() {
		a.applyThemeMode(c, themes.ThemeSystem)
	}
}
