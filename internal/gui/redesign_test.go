package gui

import (
	"fmt"
	"testing"

	"github.com/runbrick/reva/internal/gui/themes"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
)

func TestRedesignSixThemeGalleryAndLayoutClean(t *testing.T) {
	h := studioFixture(t, "zh", themes.ThemeLight)
	studioResize(t, h, 1440, 900)

	h.click(h.App.S.Settings.Title)
	labels := &h.App.S.Settings

	for _, preset := range themes.Presets {
		name := h.App.themePresetName(preset.ID)
		switch preset.ID {
		case themes.ThemeLight:
			name = labels.Light
		case themes.ThemeDark:
			name = labels.Dark
		}
		tileLabel := fmt.Sprintf(labels.PreviewTheme, name)
		h.click(tileLabel)
		saved := h.Svc.Settings.Get()
		wantMode := themes.ThemeLight
		if preset.Dark {
			wantMode = themes.ThemeDark
			if saved.DarkTheme != preset.ID {
				t.Fatalf("clicking %q saved DarkTheme=%q, want %q", tileLabel, saved.DarkTheme, preset.ID)
			}
		} else if saved.LightTheme != preset.ID {
			t.Fatalf("clicking %q saved LightTheme=%q, want %q", tileLabel, saved.LightTheme, preset.ID)
		}
		if saved.Theme != wantMode || h.App.activeThemeID != preset.ID {
			t.Fatalf("clicking %q saved Theme=%q active=%q, want mode=%q active=%q", tileLabel, saved.Theme, h.App.activeThemeID, wantMode, preset.ID)
		}
		if h.App.Dark() != preset.Dark {
			t.Fatalf("theme %q: Dark() = %v, want %v", preset.ID, h.App.Dark(), preset.Dark)
		}
		if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
			t.Fatalf("layout problems on settings (%s): %+v", preset.ID, problems)
		}
	}

	// Switch back to Workbench under Emerald Terminal and verify layout is clean.
	h.click(h.App.S.Shell.APIs)
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems on workbench (emerald): %+v", problems)
	}
}

func TestRedesignSystemThemeFollowsConfiguredLightAndDarkPresets(t *testing.T) {
	h := studioFixture(t, "zh", themes.ThemeLight)
	studioResize(t, h, 1440, 900)
	h.D.SetSystemAppearance(app.AppearanceLight)

	h.click(h.App.S.Settings.Title)
	labels := &h.App.S.Settings

	// Configure Catppuccin Latte as Light preset and Tokyo Night as Dark preset.
	h.click(fmt.Sprintf(labels.PreviewTheme, labels.ThemeLatte))
	h.click(fmt.Sprintf(labels.PreviewTheme, labels.ThemeTokyo))
	saved := h.Svc.Settings.Get()
	if saved.LightTheme != themes.ThemeLatte || saved.DarkTheme != themes.ThemeTokyo {
		t.Fatalf("saved presets = (%q, %q), want (latte, tokyo)", saved.LightTheme, saved.DarkTheme)
	}

	// Switch appearance mode to Follow System.
	h.click(labels.System)
	if got := h.Svc.Settings.Get().Theme; got != themes.ThemeSystem {
		t.Fatalf("Theme = %q, want system", got)
	}
	if h.App.Dark() || h.App.activeThemeID != themes.ThemeLatte {
		t.Fatalf("system-light resolved to dark=%v active=%q, want light/latte", h.App.Dark(), h.App.activeThemeID)
	}

	// OS switches to Dark -> automatically picks configured Tokyo Night.
	h.D.SetSystemAppearance(app.AppearanceDark)
	settingsRepaint(t, h)
	if !h.App.Dark() || h.App.activeThemeID != themes.ThemeTokyo || h.Svc.Settings.Get().Theme != themes.ThemeSystem {
		t.Fatalf("system-dark resolved to dark=%v active=%q mode=%q, want dark/tokyo/system", h.App.Dark(), h.App.activeThemeID, h.Svc.Settings.Get().Theme)
	}

	// While in Follow System, changing Light preset configures LightTheme without leaving system mode.
	h.click(fmt.Sprintf(labels.PreviewTheme, labels.Light))
	if s := h.Svc.Settings.Get(); s.Theme != themes.ThemeSystem || s.LightTheme != themes.ThemeLight || h.App.activeThemeID != themes.ThemeTokyo {
		t.Fatalf("changing light preset under system-dark: mode=%q light=%q active=%q", s.Theme, s.LightTheme, h.App.activeThemeID)
	}

	// Changing Dark preset under system-dark updates DarkTheme immediately while staying in system mode.
	h.click(fmt.Sprintf(labels.PreviewTheme, labels.ThemeEmerald))
	if s := h.Svc.Settings.Get(); s.Theme != themes.ThemeSystem || s.DarkTheme != themes.ThemeEmerald || h.App.activeThemeID != themes.ThemeEmerald {
		t.Fatalf("changing dark preset under system-dark: mode=%q dark=%q active=%q", s.Theme, s.DarkTheme, h.App.activeThemeID)
	}

	// OS switches back to Light -> automatically picks newly configured Linear Light.
	h.D.SetSystemAppearance(app.AppearanceLight)
	settingsRepaint(t, h)
	if h.App.Dark() || h.App.activeThemeID != themes.ThemeLight {
		t.Fatalf("system-light after update resolved to dark=%v active=%q, want light/light", h.App.Dark(), h.App.activeThemeID)
	}

	// Toggling the rail Sun/Moon button flips between configured Light and Dark presets.
	h.click(h.App.S.Titlebar.DarkTheme)
	if !h.App.Dark() || h.App.activeThemeID != themes.ThemeEmerald || h.Svc.Settings.Get().Theme != themes.ThemeDark {
		t.Fatalf("rail toggle to dark: dark=%v active=%q mode=%q, want true/emerald/dark", h.App.Dark(), h.App.activeThemeID, h.Svc.Settings.Get().Theme)
	}
	h.click(h.App.S.Titlebar.LightTheme)
	if h.App.Dark() || h.App.activeThemeID != themes.ThemeLight || h.Svc.Settings.Get().Theme != themes.ThemeLight {
		t.Fatalf("rail toggle to light: dark=%v active=%q mode=%q, want false/light/light", h.App.Dark(), h.App.activeThemeID, h.Svc.Settings.Get().Theme)
	}

	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after system theme flow: %+v", problems)
	}
}

func TestRedesignTitlebarControlsAndStatusBarThemePicker(t *testing.T) {
	h := studioFixture(t, "zh", themes.ThemeDark)
	studioResize(t, h, 1586, 992)

	// Toggle inspector off and back on via titlebar icon button.
	if !h.shows(h.App.S.Request.Details) {
		t.Fatal("wide workbench should show inspector initially")
	}
	titlebarClick(t, h, h.App.S.Titlebar.ToggleInspector)
	if h.shows(h.App.S.Request.Details) || !h.Svc.Settings.Get().HideRequestInspector {
		t.Fatal("titlebar inspector toggle did not hide inspector")
	}
	titlebarClick(t, h, h.App.S.Titlebar.ToggleInspector)
	if !h.shows(h.App.S.Request.Details) || h.Svc.Settings.Get().HideRequestInspector {
		t.Fatal("titlebar inspector toggle did not restore inspector")
	}

	// Switch theme via titlebar Palette menu.
	titlebarClick(t, h, h.App.S.Titlebar.ThemePicker)
	collectionsOption(h, h.App.S.Settings.ThemeTokyo)
	h.pump()
	if got := h.Svc.Settings.Get(); got.Theme != themes.ThemeDark || got.DarkTheme != themes.ThemeTokyo || h.App.activeThemeID != themes.ThemeTokyo {
		t.Fatalf("titlebar theme picker saved theme=%q dark=%q active=%q, want dark/tokyo/tokyo", got.Theme, got.DarkTheme, h.App.activeThemeID)
	}

	// Switch to a light preset via titlebar Palette menu; status bar does not duplicate the theme picker.
	if h.shows(h.App.themePresetName(h.App.activeThemeID)) {
		t.Fatal("status bar should not display the theme picker")
	}
	titlebarClick(t, h, h.App.S.Titlebar.ThemePicker)
	collectionsOption(h, h.App.S.Settings.ThemeLatte)
	h.pump()
	if got := h.Svc.Settings.Get(); got.Theme != themes.ThemeLight || got.LightTheme != themes.ThemeLatte || h.App.activeThemeID != themes.ThemeLatte || h.App.Dark() {
		t.Fatalf("titlebar theme picker saved theme=%q light=%q active=%q (dark=%v), want light/latte/latte (dark=false)", got.Theme, got.LightTheme, h.App.activeThemeID, h.App.Dark())
	}

	// Quick language toggle in titlebar.
	titlebarClick(t, h, h.App.S.Titlebar.SwitchLanguage)
	if h.App.S.Lang != i18n.En || h.Svc.Settings.Get().Language != "en" {
		t.Fatalf("titlebar language toggle did not switch to English: lang=%q", h.App.S.Lang)
	}
}

func TestRedesignInspectorShowsVariableResolutionAndEnvPrecedence(t *testing.T) {
	h := studioFixture(t, "en", themes.ThemeDark)
	studioResize(t, h, 1586, 992)

	// Set a request URL with one resolved variable and check inspector.
	settings := h.Svc.Settings.Get()
	settings.ActiveEnvID = "prod"
	authMust(t, h.Svc.Settings.Save(settings))
	h.App.Active().Request.URL = "{{baseURL}}/orders/{{missingVar}}"
	studioResize(t, h, 1586, 992)

	if !h.shows(h.App.S.Shell.InspectorVariables) {
		t.Fatal("inspector missing active variables card")
	}
	if !h.shows("{{baseURL}}") || !h.shows("{{missingVar}}") {
		t.Fatal("inspector did not list referenced variables")
	}

	// Open Environments page and verify precedence bar renders cleanly.
	h.click(h.App.S.Shell.Environments)
	if !h.shows(h.App.S.Env.PrecedenceTitle) || !h.shows(h.App.S.Env.PrecedenceGlobal) {
		t.Fatal("environments page missing variable precedence bar")
	}
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems on environments page: %+v", problems)
	}
}

func TestRedesignStatusBarProxyNavigationAndCookies(t *testing.T) {
	h := studioFixture(t, "en", themes.ThemeNord)
	studioResize(t, h, 1440, 900)

	if !h.shows(h.App.S.Shell.StatusProxyDirect) {
		t.Fatal("status bar missing direct proxy indicator")
	}
	h.click(h.App.S.Shell.StatusProxyDirect)
	if h.App.Main != PageSettings || h.App.settings.section != studioRequests {
		t.Fatalf("clicking proxy status did not open Settings > Requests: main=%v section=%v", h.App.Main, h.App.settings.section)
	}

	// Configure a proxy URL and verify status bar reflects active proxy.
	s := h.Svc.Settings.Get()
	s.ProxyURL = "http://127.0.0.1:8080"
	authMust(t, h.Svc.Settings.Save(s))
	h.App.ApplySettings(s)
	studioResize(t, h, 1440, 900)
	if !h.shows(h.App.S.Shell.StatusProxyActive) {
		t.Fatal("status bar did not update to active proxy indicator")
	}

	// Status bar reflects session cookies indicator; sidebar Cookies button opens Cookie Manager.
	if !h.shows(h.App.S.Shell.StatusCookiesOff) {
		t.Fatal("status bar missing cookies status indicator")
	}
	h.click(h.App.S.Shell.APIs)
	h.click(h.App.S.Response.Cookies)
	if !h.App.ensureP1().cookiesUI.open {
		t.Fatal("clicking sidebar Cookies button did not open Cookie Manager")
	}
}

func TestRedesignThemeAliasesNormalize(t *testing.T) {
	if got := themes.Mode("obsidian"); got != themes.ThemeDark {
		t.Fatalf("Mode(obsidian) = %q, want %q", got, themes.ThemeDark)
	}
	if got := themes.Mode("porcelain"); got != themes.ThemeLight {
		t.Fatalf("Mode(porcelain) = %q, want %q", got, themes.ThemeLight)
	}
	for _, id := range []string{themes.ThemeNord, themes.ThemeTokyo, themes.ThemeLatte, themes.ThemeEmerald} {
		if got := themes.Mode(id); got != id {
			t.Fatalf("Mode(%q) = %q, want %q", id, got, id)
		}
		if got := themes.Mode("studio:" + id); got != id {
			t.Fatalf("Mode(studio:%s) = %q, want %q", id, got, id)
		}
	}
	// Ensure DefaultSettings still produces a valid theme.
	s := model.DefaultSettings()
	if themes.Mode(s.Theme) == "" {
		t.Fatal("DefaultSettings().Theme normalized to empty")
	}
}
