package gui

import (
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
	TitlebarHeight      float32 = 44
	RailWidth           float32 = 56
	SidebarWidth        float32 = 280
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
	return ui.Text(c, string(method)).FontSize(10).Mono().Bold().Color(color).Shrink(0)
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
