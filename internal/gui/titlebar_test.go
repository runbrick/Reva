package gui

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestTitlebarKeepsPlatformInsetsClear(t *testing.T) {
	for _, platform := range []string{"darwin", "windows", "linux"} {
		for _, lang := range []string{"zh", "en"} {
			for _, width := range []int{960, 1280, 1440} {
				t.Run(fmt.Sprintf("%s/%s/%d", platform, lang, width), func(t *testing.T) {
					svc := fake.New()
					a := New(svc)
					a.Platform = platform
					settings := svc.Settings.Get()
					settings.Language = lang
					a.ApplySettings(settings)
					page := ui.NewPage(ui.PageConfig{View: a.Page, Theme: &a.theme})
					d, err := app.NewDriver(desktop.Configure(page, a.windowConfig(app.Config{Width: width, Height: 800})), nil)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(d.Close)
					h := &harness{t: t, App: a, Svc: svc, D: d}
					// Viva app/window_controls_darwin.go reserves 70 px.
					// app/window_controls_viva.go reserves 3*46 = 138 px.
					leading, trailing := float32(0), float32(3*app.WindowControlWidth)
					if platform == "darwin" {
						leading, trailing = 70, 0
					}
					controls := h.App.S.Titlebar
					for _, hit := range h.D.Snapshot().Hits {
						r := hit.Bounds
						if r.Y >= TitlebarHeight || r.Width <= 0 || r.Height <= 0 {
							continue
						}
						if hit.Label == controls.Minimize || hit.Label == controls.Maximize ||
							hit.Label == controls.Restore || hit.Label == controls.Close {
							continue
						}
						if r.X < leading || r.X+r.Width > float32(width)-trailing {
							t.Errorf("%q at %+v overlaps window controls (insets %g, %g)", hit.Label, r, leading, trailing)
						}
					}
					// A simulated macOS layout on another host still has that host's
					// window controls on the right, which cover the simulated strip.
					if platform == "darwin" && runtime.GOOS != "darwin" {
						return
					}
					titlebarClick(t, h, h.App.S.Search.Title)
					if !h.App.search.open {
						t.Fatal("search is not reachable from the titlebar")
					}
				})
			}
		}
	}
}

func TestRailNavigationShowsPages(t *testing.T) {
	h := newHarness(t)
	for _, p := range []MainPage{PageHistory, PageWorkbench} {
		label := h.App.S.Shell.APIs
		if p == PageHistory {
			label = h.App.S.Shell.History
		}
		h.click(label)
		if h.App.Main != p {
			t.Fatalf("Main = %v, want %v", h.App.Main, p)
		}
		text := h.App.S.Request.SendCaption
		switch p {
		case PageHistory:
			text = h.App.S.History.Empty
		}
		found := false
		for _, label := range h.D.Snapshot().Labels {
			if label.Bounds.Y >= TitlebarHeight && label.Value == text {
				found = true
			}
		}
		if !found {
			t.Errorf("page %v did not show %q below titlebar", p, text)
		}
	}
}

func TestTitlebarWindowControlsFollowThemeAndLanguage(t *testing.T) {
	h := newHarness(t)
	config := h.App.windowConfig(app.Config{})
	if config.WindowMode != app.WindowCustomTitlebar || config.TitlebarHeight != TitlebarHeight || config.WindowControls == nil {
		t.Fatal("custom titlebar configuration is incomplete")
	}
	if config.Icon.Size != 1024 || len(config.Icon.RGBA) != 1024*1024*4 {
		t.Fatalf("window icon = %dx%d (%d bytes), want 1024x1024 RGBA", config.Icon.Size, config.Icon.Size, len(config.Icon.RGBA))
	}
	settings := h.Svc.Settings.Get()
	settings.Theme, settings.Language = "light", "zh"
	h.App.ApplySettings(settings)
	light := config.WindowControls()
	if light.Minimize != "最小化" || light.Maximize != "最大化" || light.Restore != "还原" || light.CloseName != "关闭" {
		t.Fatalf("window controls are not Chinese: %+v", light)
	}
	settings.Theme, settings.Language = "dark", "en"
	h.App.ApplySettings(settings)
	dark := config.WindowControls()
	if light.Foreground == dark.Foreground {
		t.Fatal("window control foreground did not follow theme change")
	}
	if dark.Foreground != h.App.theme.MutedForeground || dark.Hover != h.App.theme.Hover ||
		dark.Pressed != h.App.theme.Muted || dark.Close != h.App.theme.Danger || dark.CloseForeground != h.App.theme.DangerForeground {
		t.Fatal("window control style does not use current theme")
	}
	if dark.Minimize != "Minimize" || dark.Maximize != "Maximize" || dark.Restore != "Restore" || dark.CloseName != "Close" {
		t.Fatalf("window controls did not follow English switch: %+v", dark)
	}
}

func TestRailThemeToggleAndNewRequestAfterHistory(t *testing.T) {
	h := newHarness(t)
	h.click(h.App.S.Titlebar.DarkTheme)
	if !h.App.Dark() || h.Svc.Settings.Get().Theme != "dark" {
		t.Fatal("theme button did not persist and apply dark mode")
	}
	h.click(h.App.S.Titlebar.LightTheme)
	if h.App.Dark() || h.Svc.Settings.Get().Theme != "light" {
		t.Fatal("theme button did not persist and apply light mode")
	}
	h.click(h.App.S.Shell.History)
	h.click(h.App.S.Shell.APIs)
	h.click(h.App.S.Tabs.New)
	clickTabsContextItem(t, h, h.App.S.Collections.NewRequest)
	if h.App.Main != PageWorkbench || h.App.Section != SectionAPIs || len(h.App.Tabs()) != 2 || h.App.Active() != h.App.Tabs()[1] {
		t.Fatal("new-request button did not open a new workbench tab")
	}
}

func TestTitlebarGitHubButtonOpensRepoHomepage(t *testing.T) {
	h := newHarness(t)
	var githubX, themeX float32
	var foundGitHub, foundTheme bool
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Bounds.Y >= TitlebarHeight || hit.Bounds.Width <= 0 || hit.Bounds.Height <= 0 {
			continue
		}
		switch hit.Label {
		case h.App.S.Titlebar.GitHub:
			githubX, foundGitHub = hit.Bounds.X, true
		case h.App.S.Titlebar.ThemePicker:
			themeX, foundTheme = hit.Bounds.X, true
		}
	}
	if !foundGitHub || !foundTheme || githubX >= themeX {
		t.Fatalf("GitHub button (found=%t, x=%g) should sit to the left of ThemePicker (found=%t, x=%g)", foundGitHub, githubX, foundTheme, themeX)
	}
	titlebarClick(t, h, h.App.S.Titlebar.GitHub)
	if opened, ok := h.D.LastOpenedURL(); !ok || opened != aboutRepoURL {
		t.Fatalf("opened URL = %q (ok=%t), want %q", opened, ok, aboutRepoURL)
	}
}

// titlebarClick selects a control in the window strip.
func titlebarClick(t *testing.T, h *harness, label string) {
	t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		r := hit.Bounds
		if hit.Label == label && r.Y < TitlebarHeight && r.Width > 0 && r.Height > 0 {
			if err := h.D.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no titlebar hit %q; have %q", label, h.hitLabels())
}

func BenchmarkTitlebarPaint(b *testing.B) {
	a := New(fake.New())
	page := ui.NewPage(ui.PageConfig{View: a.titlebarStrip, Theme: &a.theme})
	d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1280, Height: 800}), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(d.Close)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := d.Resize(1280+i%2, 800); err != nil {
			b.Fatal(err)
		}
	}
}
