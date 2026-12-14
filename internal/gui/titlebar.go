package gui

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"runtime"
	"sync"

	"github.com/runbrick/reva/assets"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

var (
	windowIconOnce sync.Once
	windowIconVal  app.WindowIcon
)

func appWindowIcon() app.WindowIcon {
	windowIconOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(assets.IconPNG))
		if err != nil {
			return
		}
		b := img.Bounds()
		if b.Dx() == 0 || b.Dx() != b.Dy() {
			return
		}
		nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(nrgba, nrgba.Bounds(), img, b.Min, draw.Src)
		windowIconVal = app.WindowIcon{Size: b.Dx(), RGBA: nrgba.Pix}
	})
	return windowIconVal
}

// titlebarState holds titlebar popover states.
type titlebarState struct {
	collectionsOpen bool
	themeMenuOpen   bool
}

// windowConfig sets the window chrome on base: a custom titlebar Reva paints
// itself.
func (a *App) windowConfig(base app.Config) app.Config {
	base.Icon = appWindowIcon()
	base.WindowMode = app.WindowCustomTitlebar
	base.TitlebarHeight = TitlebarHeight
	base.WindowControls = func() app.WindowControlsStyle {
		theme, s := a.theme, a.S.Titlebar
		return app.WindowControlsStyle{
			Foreground: theme.MutedForeground, Hover: theme.Hover, Pressed: theme.Muted,
			Close: theme.Danger, CloseForeground: theme.DangerForeground,
			Minimize: s.Minimize, Maximize: s.Maximize, Restore: s.Restore, CloseName: s.Close,
		}
	}
	base.OnCloseRequest = a.handleWindowCloseRequest
	return base
}

// titlebarInsets uses Viva's live window insets on the host and its platform
// defaults when previewing another platform. macOS reserves 70 px; Windows and
// Linux reserve three buttons.
func (a *App) titlebarInsets(c ui.C) (leading, trailing float32) {
	if a.Platform == runtime.GOOS {
		return c.TitlebarInsets()
	}
	if a.Platform == "darwin" {
		return 70, 0
	}
	return 0, 3 * app.WindowControlWidth
}

// titlebarStrip keeps content clear of native controls. Only the flexible empty
// space moves the window; Viva supplies dragging and double-click maximize/zoom.
func (a *App) titlebarStrip(c ui.C) {
	theme := c.Theme()
	leading, trailing := a.titlebarInsets(c)
	width := c.Bounds().Width
	ui.Row(c).FillWidth().Height(TitlebarHeight).Shrink(0).Background(a.palette.Rail).
		PadLeft(leading + Space3).PadRight(trailing + Space3).Gap(Space2).Items(ui.Center).
		Children(func() {
			ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
			a.titlebarBrand(c, width)
			a.studioCollectionPicker(c, width)
			a.envSelector(c)
			ui.Row(c).Grow(1).MinWidth(Space2).FillHeight().MovesWindow()
			ui.Row(c).Shrink(1).MinWidth(0).Clip().Children(func() { a.searchBox(c) })
			ui.Row(c).Grow(1).MinWidth(Space2).FillHeight().MovesWindow()
			a.titlebarRightControls(c, width)
			a.declareSettingsEffects(c)
		})
}

func (a *App) titlebarRightControls(c ui.C, width float32) {
	theme, labels := c.Theme(), &a.S.Titlebar
	const controlH float32 = 30
	ui.Row(c).Gap(Space2).Items(ui.Center).Shrink(0).Children(func() {
		if width >= 1120 && a.Main == PageWorkbench && a.Section == SectionAPIs {
			active := !a.hideRequestInspector
			iconColor := theme.MutedForeground
			btn := ui.ButtonBase(c.Key("tb-inspector"), labels.ToggleInspector).Size(controlH, controlH).Shrink(0).
				Radius(theme.Metrics.RadiusControl).Tooltip(labels.ToggleInspector).
				Hover(ui.Look{}.Background(theme.Hover)).Pressed(ui.Look{}.Background(theme.Muted)).
				Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
			if active {
				iconColor = theme.Primary
				btn.Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.28))
			}
			btn.Children(func() {
				ui.Icon(c, icons.Eye).Size(15, 15).Color(iconColor)
			})
			if btn.Clicked() {
				current := a.Svc.Settings.Get()
				current.HideRequestInspector = !current.HideRequestInspector
				a.saveSettingsAfter(c, current)
			}
		}

		githubBtn := ui.ButtonBase(c.Key("tb-github"), labels.GitHub).Size(controlH, controlH).Shrink(0).
			Radius(theme.Metrics.RadiusControl).Tooltip(labels.GitHub).
			Hover(ui.Look{}.Background(theme.Hover)).Pressed(ui.Look{}.Background(theme.Muted)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
			ui.Icon(c, icons.Github).Size(15, 15).Color(theme.MutedForeground)
		})
		if githubBtn.Clicked() {
			c.After(func() { a.openAboutURL(aboutRepoURL) })
		}

		paletteBtn := ui.ButtonBase(c.Key("tb-theme"), labels.ThemePicker).Size(controlH, controlH).Shrink(0).
			Radius(theme.Metrics.RadiusControl).Tooltip(labels.ThemePicker).
			Hover(ui.Look{}.Background(theme.Hover)).Pressed(ui.Look{}.Background(theme.Muted)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
			ui.Icon(c, icons.Palette).Size(15, 15).Color(theme.MutedForeground)
		})
		if paletteBtn.Clicked() {
			a.titlebar.themeMenuOpen = !a.titlebar.themeMenuOpen
		}
		ui.Menu(c, paletteBtn, &a.titlebar.themeMenuOpen, func(menu *ui.MenuItems) {
			a.themeMenuItems(c, menu)
		})

		if width >= 1300 {
			langBtn := ui.ButtonBase(c.Key("tb-lang"), labels.SwitchLanguage).Height(controlH-2).Shrink(0).
				Radius(theme.Metrics.RadiusControl).Border(1, theme.Border).Background(theme.Card).
				PadX(Space2).Tooltip(labels.SwitchLanguage).
				Hover(ui.Look{}.Background(theme.Hover).Border(a.palette.BorderStrong)).
				Pressed(ui.Look{}.Background(theme.Muted)).
				Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
				ui.Text(c, labels.LangToggle).FontSize(min(theme.Metrics.FontSizeS, 11)).Bold()
			})
			if langBtn.Clicked() {
				current := a.Svc.Settings.Get()
				if a.S.Lang == i18n.En {
					current.Language = string(i18n.Zh)
				} else {
					current.Language = string(i18n.En)
				}
				a.saveSettingsAfter(c, current)
			}
		}
	})
}

func (a *App) studioCollectionPicker(c ui.C, width float32) {
	theme, labels := c.Theme(), a.S.Collections
	activeID := a.workspaceCollectionID()
	name := labels.Title
	if collection, found := a.Svc.Collections.Get(activeID); found {
		name = collection.Name
	}
	pickerWidth := Space6 * 7
	if width < 1100 {
		pickerWidth = Space6 * 6
	}
	trigger := ui.ButtonBase(c, labels.Collection).Width(pickerWidth).Height(30).Shrink(0).
		Radius(theme.Metrics.RadiusControl).Border(1, theme.Border).Background(theme.Card).
		PadX(Space2).Gap(Space2).Tooltip(name).Hover(ui.Look{}.Background(theme.Hover).Border(a.palette.BorderStrong)).
		Pressed(ui.Look{}.Background(theme.Muted)).Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
		ui.Text(c, name).FontSize(theme.Metrics.FontSizeS).Grow(1).Ellipsis()
		ui.Icon(c, icons.ChevronDown).Size(12, 12).Color(theme.MutedForeground)
	})
	if trigger.Clicked() {
		a.titlebar.collectionsOpen = !a.titlebar.collectionsOpen
	}
	ui.Menu(c, trigger, &a.titlebar.collectionsOpen, func(menu *ui.MenuItems) {
		menu.WidthRange(Space6*7, Space6*16)
		collections := a.Svc.Collections.List()
		for _, collection := range collections {
			if menu.Item(collection.Name).Chosen(collection.ID == activeID).Clicked() {
				c.After(func() { a.focusWorkspaceCollection(collection.ID) })
			}
		}
		if len(collections) > 0 {
			menu.Separator()
		}
		if menu.Item(labels.NewCollection).Icon(icons.Plus).Clicked() {
			c.After(func() {
				a.SelectSection(SectionAPIs)
				a.collectionNameDialog(collectionCreate, collectionNode{})
			})
		}
	})
}

func (a *App) titlebarBrand(c ui.C, width float32) {
	theme := c.Theme()
	ui.Row(c).Gap(Space2).Items(ui.Center).Shrink(0).PadRight(Space1).Children(func() {
		ui.Row(c).Size(26, 26).Radius(theme.Metrics.RadiusControl).
			Background(theme.Primary.WithAlpha(0.14)).Border(1, theme.Primary.WithAlpha(0.32)).
			Center().Children(func() {
			ui.Icon(c, icons.Reva).Size(16, 16).Color(theme.Primary)
		})
		ui.Text(c, a.S.Common.AppName).Bold().FontSize(theme.Metrics.FontSizeM)
		if width >= 1200 {
			ui.Text(c, "v"+settingsVersion).Mono().FontSize(10).Muted().
				Background(a.palette.Subtle).Border(1, theme.Border).
				Radius(Space1).PadX(Space1).Shrink(0)
		}
		ui.Divider(c).Vertical().Height(18)
	})
}

func (a *App) titlebarThemeButton(c ui.C) {
	label, icon := a.S.Titlebar.DarkTheme, icons.Moon
	if a.Dark() {
		label, icon = a.S.Titlebar.LightTheme, icons.Sun
	}
	if ui.Button(c, label).Icon(icon).IconOnly().Ghost().Tooltip(label).Clicked() {
		c.After(a.toggleTheme)
	}
}
