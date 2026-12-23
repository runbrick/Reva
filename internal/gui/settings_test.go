package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/update"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestSettingsCheckUpdates(t *testing.T) {
	majorVersion, _, _ := strings.Cut(settingsVersion, ".")
	major, err := strconv.Atoi(majorVersion)
	if err != nil {
		t.Fatal(err)
	}
	nextVersion := strconv.Itoa(major+1) + ".0.0"
	const releaseURL = "https://github.com/runbrick/Reva/releases/tag/v"
	for _, tc := range []struct {
		name    string
		release update.Release
		err     error
		want    string
	}{
		{"new release", update.Release{Version: nextVersion, URL: releaseURL + nextVersion}, nil, "New version available"},
		{"current release", update.Release{Version: settingsVersion, URL: releaseURL + settingsVersion}, nil, "You're up to date"},
		{"no release", update.Release{}, update.ErrNoRelease, "No published release yet"},
		{"rate limited", update.Release{}, &update.RateLimitError{Status: "403 Forbidden"}, "GitHub API rate limit exceeded. Please try again later."},
		{"offline", update.Release{}, errors.New("connection failed"), "connection failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			h := newHarness(t)
			h.App.ConfigureUpdates(func() { t.Error("manual update unexpectedly quit Reva") }, false)
			h.App.settings.check = func(context.Context) (update.Release, error) { return tc.release, tc.err }
			h.click(h.App.S.Settings.Title)
			h.click("English")
			h.click(h.App.S.Settings.About)
			h.click(h.App.S.Settings.CheckUpdates)
			h.waitFor(tc.want, func() bool { return h.shows(tc.want) })
			if tc.name == "new release" {
				if !settingsShowsWrapped(h, h.App.S.Settings.UpdateManualOnly) {
					t.Fatal("missing package did not explain the manual fallback")
				}
				h.click(h.App.S.Settings.OpenRelease)
				if opened, ok := h.D.LastOpenedURL(); !ok || opened != tc.release.URL {
					t.Fatalf("opened URL %q (ok=%t), want %q", opened, ok, tc.release.URL)
				}
			}
		})
	}
}

func TestSettingsCheckUpdatesShowsRateLimitResetTimeInBothLanguages(t *testing.T) {
	resetAt := time.Date(2026, 12, 7, 13, 45, 0, 0, time.Local)
	formattedTime := resetAt.Local().Format("15:04")
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Language = lang
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			h.App.settings.check = func(context.Context) (update.Release, error) {
				return update.Release{}, &update.RateLimitError{Status: "403 Forbidden", ResetAt: resetAt}
			}
			h.click(h.App.S.Settings.Title)
			h.click(h.App.S.Settings.About)
			h.click(h.App.S.Settings.CheckUpdates)
			want := fmt.Sprintf(h.App.S.Settings.UpdateRateLimitedAt, formattedTime)
			h.waitFor(want, func() bool { return settingsShowsWrapped(h, want) })
		})
	}
}

func TestSettingsInstallUpdateConfirmsRetriesAndQuitsOnlyOnSuccess(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	settings := svc.Settings.Get()
	settings.Language = "en"
	if err := svc.Settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	state := &h.App.settings
	version, _, _ := strings.Cut(settingsVersion, ".")
	major, err := strconv.Atoi(version)
	if err != nil {
		t.Fatal(err)
	}
	state.check = func(context.Context) (update.Release, error) {
		return update.Release{Version: strconv.Itoa(major+1) + ".0.0"}, nil
	}
	var quit atomic.Bool
	h.App.ConfigureUpdates(func() { quit.Store(true) }, false)
	started := make(chan struct{}, 1)
	result := make(chan error, 1)
	state.install = func(ctx context.Context, _ func(update.InstallProgress)) error {
		started <- struct{}{}
		select {
		case err := <-result:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s := h.App.S.Settings
	h.click(s.Title)
	h.click(s.About)
	h.click(s.CheckUpdates)
	h.waitFor(s.UpdateAvailable, func() bool { return h.shows(s.UpdateAvailable) })
	h.click(s.DownloadUpdate)
	if !settingsShowsWrapped(h, s.RestartWarning) {
		t.Fatal("confirmation did not warn about the restart")
	}
	h.click(s.Cancel)
	if state.installing != nil || quit.Load() {
		t.Fatal("cancelling confirmation started installation")
	}
	h.click(s.DownloadUpdate)
	h.click(s.InstallUpdate)
	h.waitFor(s.UpdateConnecting, func() bool { return !state.updateConfirm && h.shows(s.UpdateConnecting) })
	<-started
	if quit.Load() {
		t.Fatal("app quit while downloading")
	}
	result <- errors.New("checksum mismatch")
	h.waitFor(s.InstallFailed, func() bool { return settingsShowsWrapped(h, s.InstallFailed) })
	if !state.updateConfirm {
		t.Fatal("install failure did not reopen the update modal")
	}
	if quit.Load() {
		t.Fatal("app quit after a failed install")
	}
	h.click(s.InstallUpdate)
	if state.installing == nil {
		t.Fatalf("retry did not start: confirmation open=%t, hits=%v", state.updateConfirm, h.hitLabels())
	}
	if state.updateConfirm {
		t.Fatal("retry kept the update modal open")
	}
	result <- nil
	h.waitFor("quit after helper launch", quit.Load)
}

func TestSettingsInstallUpdateShowsProgressBarAndTransitionsStages(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Language = lang
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			state := &h.App.settings
			version, _, _ := strings.Cut(settingsVersion, ".")
			major, err := strconv.Atoi(version)
			if err != nil {
				t.Fatal(err)
			}
			state.check = func(context.Context) (update.Release, error) {
				return update.Release{Version: strconv.Itoa(major+1) + ".0.0"}, nil
			}
			var quit atomic.Bool
			h.App.ConfigureUpdates(func() { quit.Store(true) }, false)

			progressCh := make(chan update.InstallProgress, 4)
			resultCh := make(chan error, 2)
			started := make(chan struct{}, 2)
			state.install = func(ctx context.Context, onProgress func(update.InstallProgress)) error {
				started <- struct{}{}
				for {
					select {
					case p := <-progressCh:
						onProgress(p)
					case err := <-resultCh:
						return err
					case <-ctx.Done():
						return ctx.Err()
					}
				}
			}

			findProgressBar := func() (gfx.Hit, bool) {
				for _, hit := range h.D.Snapshot().Hits {
					if hit.Role == gfx.RoleProgressBar && hit.Label == h.App.S.Settings.UpdateProgress {
						return hit, true
					}
				}
				return gfx.Hit{}, false
			}

			s := h.App.S.Settings
			h.click(s.Title)
			h.click(s.About)
			h.click(s.CheckUpdates)
			h.waitFor(s.UpdateAvailable, func() bool { return state.checked && h.shows(s.UpdateAvailable+" v") })
			h.click(s.DownloadUpdate)
			h.click(s.InstallUpdate)
			<-started

			// Initial state before bytes arrive: indeterminate progress bar + connecting text.
			h.waitFor("indeterminate update progress bar", func() bool {
				bar, ok := findProgressBar()
				return ok && !bar.Range.Set && h.shows(s.UpdateConnecting)
			})
			settingsAssertMinimizedUpdateProgress(t, h)

			// Mid-download: determinate bar at 25% with formatted byte counter.
			const totalBytes = 2 * 1024 * 1024
			progressCh <- update.InstallProgress{Stage: update.StageDownloading, Downloaded: 512 * 1024, Total: totalBytes}
			h.waitFor("25% download progress", func() bool {
				bar, ok := findProgressBar()
				return ok && bar.Range.Set && bar.Range.Now >= 24.9 && bar.Range.Now <= 25.1 &&
					h.shows(s.UpdateDownloading) && h.shows("512.00 KB / 2.00 MB · 25%")
			})
			settingsAssertMinimizedUpdateProgress(t, h)

			// Preparing / verifying stage: bar reaches 100% with preparing text.
			progressCh <- update.InstallProgress{Stage: update.StagePreparing, Downloaded: totalBytes, Total: totalBytes}
			h.waitFor("preparing update stage", func() bool {
				bar, ok := findProgressBar()
				return ok && bar.Range.Set && bar.Range.Now >= 99.9 && h.shows(s.UpdatePreparing) && h.shows("100%")
			})
			settingsAssertMinimizedUpdateProgress(t, h)

			// Failure clears the progress bar, reopens the modal and shows the error; retrying resets progress to indeterminate.
			resultCh <- errors.New("network interrupted")
			h.waitFor(s.InstallFailed, func() bool {
				_, ok := findProgressBar()
				return !ok && state.updateConfirm && settingsShowsWrapped(h, s.InstallFailed)
			})

			h.click(s.InstallUpdate)
			<-started
			h.waitFor("reset progress bar on retry", func() bool {
				bar, ok := findProgressBar()
				return ok && !bar.Range.Set && h.shows(s.UpdateConnecting) && !state.updateConfirm
			})
			settingsAssertMinimizedUpdateProgress(t, h)

			resultCh <- nil
			h.waitFor("quit after retry succeeds", quit.Load)
		})
	}
}

func settingsAssertMinimizedUpdateProgress(t *testing.T, h *harness) {
	t.Helper()
	s := h.App.S.Settings
	if h.App.settings.updateConfirm {
		t.Fatal("update modal stayed open while downloading")
	}
	if settingsShowsWrapped(h, s.InstallingUpdate) {
		t.Fatal("installing message is still shown in the modal")
	}
	snapshot := h.D.Snapshot()
	found := false
	for _, hit := range snapshot.Hits {
		if hit.Role == gfx.RoleProgressBar && hit.Label == s.UpdateProgress {
			found = true
			height := float32(snapshot.Height)
			if hit.Bounds.Y < height-StatusBarHeight || hit.Bounds.Y+hit.Bounds.Height > height+1 {
				t.Fatalf("update progress bar %+v is not inside the status bar (height %v)", hit.Bounds, snapshot.Height)
			}
		}
	}
	if !found {
		t.Fatal("update progress bar is missing from the status bar")
	}
}

func TestSettingsAutoUpdatePreferenceDefaultAndSaves(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	if h.Svc.Settings.Get().DisableAutoUpdate {
		t.Fatal("default settings disabled auto update")
	}
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.About)
	settingsAssertChecked(t, h, h.App.S.Settings.AutoUpdate, true)

	h.click(h.App.S.Settings.AutoUpdate)
	if !h.Svc.Settings.Get().DisableAutoUpdate {
		t.Fatal("turning off auto update did not save DisableAutoUpdate")
	}
	settingsAssertChecked(t, h, h.App.S.Settings.AutoUpdate, false)

	h.click(h.App.S.Settings.AutoUpdate)
	if h.Svc.Settings.Get().DisableAutoUpdate {
		t.Fatal("turning on auto update did not re-enable auto update")
	}
	settingsAssertChecked(t, h, h.App.S.Settings.AutoUpdate, true)
}

func TestSettingsAllowMultipleInstancesDefaultAndSaves(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	if h.Svc.Settings.Get().AllowMultipleInstances {
		t.Fatal("default settings allowed multiple instances")
	}
	h.click(h.App.S.Settings.Title)
	settingsAssertChecked(t, h, h.App.S.Settings.AllowMultipleInstances, false)

	h.click(h.App.S.Settings.AllowMultipleInstances)
	if !h.Svc.Settings.Get().AllowMultipleInstances {
		t.Fatal("enabling AllowMultipleInstances did not save")
	}
	settingsAssertChecked(t, h, h.App.S.Settings.AllowMultipleInstances, true)

	h.click(h.App.S.Settings.AllowMultipleInstances)
	if h.Svc.Settings.Get().AllowMultipleInstances {
		t.Fatal("disabling AllowMultipleInstances did not save")
	}
	settingsAssertChecked(t, h, h.App.S.Settings.AllowMultipleInstances, false)
}

func TestSettingsStartupUpdateAutoPromptsWhenEnabled(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	settings := svc.Settings.Get()
	settings.Language = "en"
	if err := svc.Settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	version, _, _ := strings.Cut(settingsVersion, ".")
	major, err := strconv.Atoi(version)
	if err != nil {
		t.Fatal(err)
	}
	nextVersion := strconv.Itoa(major+1) + ".0.0"

	h := newHarness(t, svc)
	h.App.ConfigureUpdates(func() {}, false)
	h.App.settings.install = func(context.Context, func(update.InstallProgress)) error { return nil }
	h.App.settings.check = func(context.Context) (update.Release, error) {
		return update.Release{Version: nextVersion, URL: "https://github.com/runbrick/Reva/releases/tag/v" + nextVersion}, nil
	}
	h.App.EnableStartupUpdateCheck()
	settingsRepaint(t, h)

	h.waitFor("auto update modal", func() bool {
		return h.App.settings.updateConfirm && settingsShowsWrapped(h, h.App.S.Settings.RestartWarning)
	})
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Settings.DownloadUpdate && hit.Bounds.X < RailWidth {
			t.Fatal("rail download button should not appear when auto update is enabled")
		}
	}
}

func TestSettingsStartupUpdateShowsRailDownloadButtonWhenDisabled(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	settings := svc.Settings.Get()
	settings.Language = "en"
	settings.DisableAutoUpdate = true
	if err := svc.Settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	version, _, _ := strings.Cut(settingsVersion, ".")
	major, err := strconv.Atoi(version)
	if err != nil {
		t.Fatal(err)
	}
	nextVersion := strconv.Itoa(major+1) + ".0.0"
	releaseURL := "https://github.com/runbrick/Reva/releases/tag/v" + nextVersion

	h := newHarness(t, svc)
	h.App.ConfigureUpdates(func() {}, false)
	h.App.settings.check = func(context.Context) (update.Release, error) {
		return update.Release{Version: nextVersion, URL: releaseURL}, nil
	}
	h.App.EnableStartupUpdateCheck()
	settingsRepaint(t, h)

	var railDownload, railTheme gfx.Rect
	h.waitFor("rail download button", func() bool {
		railDownload, railTheme = gfx.Rect{}, gfx.Rect{}
		for _, hit := range h.D.Snapshot().Hits {
			if hit.Bounds.X < RailWidth && hit.Bounds.Y >= TitlebarHeight {
				switch hit.Label {
				case h.App.S.Settings.DownloadUpdate:
					railDownload = hit.Bounds
				case h.App.S.Titlebar.DarkTheme, h.App.S.Titlebar.LightTheme:
					railTheme = hit.Bounds
				}
			}
		}
		return railDownload.Width > 0 && railTheme.Width > 0
	})
	if h.App.settings.updateConfirm {
		t.Fatal("update modal opened automatically when auto update is disabled")
	}
	if railDownload.Y+railDownload.Height > railTheme.Y {
		t.Fatalf("rail download button %+v is not positioned above theme button %+v", railDownload, railTheme)
	}
	if err := h.D.Click(railDownload.X+railDownload.Width/2, railDownload.Y+railDownload.Height/2); err != nil {
		t.Fatal(err)
	}
	if !h.App.settings.updateConfirm || !settingsShowsWrapped(h, h.App.S.Settings.UpdateManualOnly) {
		t.Fatal("clicking rail download button did not open the update modal")
	}
	h.click(h.App.S.Settings.OpenRelease)
	if opened, ok := h.D.LastOpenedURL(); !ok || opened != releaseURL {
		t.Fatalf("opened URL %q (ok=%t), want %q", opened, ok, releaseURL)
	}
}

func TestSettingsLanguageAppliesAndSavesImmediately(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click("English")
	if h.App.S.Lang != i18n.En || !h.shows("Theme preview") {
		t.Fatal("switching language did not immediately show English settings")
	}
	if got := h.Svc.Settings.Get().Language; got != "en" {
		t.Fatalf("saved language = %q, want en", got)
	}
	h.App.ApplySettings(h.Svc.Settings.Get())
	settingsRepaint(t, h)
	settingsAssertSelected(t, h, "English")
	h.click("中文")
	if h.App.S.Lang != i18n.Zh || !h.shows(h.App.S.Settings.ThemePreview) {
		t.Fatal("switching back did not show Chinese settings")
	}
	if got := h.Svc.Settings.Get().Language; got != "zh" {
		t.Fatalf("saved language = %q, want zh", got)
	}
	h.App.ApplySettings(h.Svc.Settings.Get())
	settingsRepaint(t, h)
	settingsAssertSelected(t, h, "中文")
}

func TestSettingsThemeAppliesAndSavesImmediately(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Dark)
	if !h.App.Dark() {
		t.Fatal("dark theme did not apply immediately")
	}
	if got := h.Svc.Settings.Get().Theme; got != "dark" {
		t.Fatalf("saved theme = %q, want dark", got)
	}
	h.App.ApplySettings(h.Svc.Settings.Get())
	settingsRepaint(t, h)
	settingsAssertSelected(t, h, h.App.S.Settings.Dark)
	h.click(h.App.S.Settings.Light)
	if h.App.Dark() || h.Svc.Settings.Get().Theme != "light" {
		t.Fatal("light theme did not apply and save immediately")
	}
	h.App.ApplySettings(h.Svc.Settings.Get())
	settingsRepaint(t, h)
	settingsAssertSelected(t, h, h.App.S.Settings.Light)
}

func TestSettingsFontSizeAppliesSavesAndSurvivesThemeSync(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	mediumSize := h.App.theme.Metrics.FontSizeM
	h.click(h.App.S.Settings.Title)
	settingsAssertSelected(t, h, h.App.S.Settings.FontSizeMedium)

	h.click(h.App.S.Settings.FontSizeSmall)
	smallSize := h.App.theme.Metrics.FontSizeM
	if smallSize >= mediumSize || h.Svc.Settings.Get().FontSize != "small" {
		t.Fatalf("small font size did not apply and save: size=%v (medium=%v), saved=%q", smallSize, mediumSize, h.Svc.Settings.Get().FontSize)
	}
	h.App.ApplySettings(h.Svc.Settings.Get())
	settingsRepaint(t, h)
	settingsAssertSelected(t, h, h.App.S.Settings.FontSizeSmall)

	h.click(h.App.S.Settings.FontSizeLarge)
	largeSize := h.App.theme.Metrics.FontSizeM
	if largeSize <= mediumSize || h.Svc.Settings.Get().FontSize != "large" {
		t.Fatalf("large font size did not apply and save: size=%v (medium=%v), saved=%q", largeSize, mediumSize, h.Svc.Settings.Get().FontSize)
	}
	h.App.ApplySettings(h.Svc.Settings.Get())
	settingsRepaint(t, h)
	settingsAssertSelected(t, h, h.App.S.Settings.FontSizeLarge)

	// Switching theme or system appearance must keep the chosen font size.
	h.click(h.App.S.Settings.System)
	h.D.SetSystemAppearance(app.AppearanceDark)
	settingsRepaint(t, h)
	if h.App.theme.Metrics.FontSizeM != largeSize {
		t.Fatalf("system appearance sync reset font size: got %v, want %v", h.App.theme.Metrics.FontSizeM, largeSize)
	}

	h.click(h.App.S.Settings.FontSizeMedium)
	if h.App.theme.Metrics.FontSizeM != mediumSize || h.Svc.Settings.Get().FontSize != "medium" {
		t.Fatalf("medium font size did not restore default: size=%v, saved=%q", h.App.theme.Metrics.FontSizeM, h.Svc.Settings.Get().FontSize)
	}
}

func TestSettingsFolderClickModeAppliesAndPersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(storage.EnvHome, dir)
	local, err := store.Open(dir)
	authMust(t, err)
	svc := fake.New()
	svc.Settings = local.Settings()
	col, err := svc.Collections.Create("Payments")
	authMust(t, err)
	folder, err := svc.Collections.AddFolder(col.ID, "", "Invoices")
	authMust(t, err)
	r := model.NewRequest("list-invoices")
	_, err = svc.Collections.SaveRequest(col.ID, folder.ID, r)
	authMust(t, err)
	h := newHarness(t, svc)
	labels := h.App.S.Settings
	h.click(labels.Title)
	settingsAssertSelected(t, h, labels.FolderDoubleClick)
	h.click(labels.FolderSingleClick)
	settingsAssertSelected(t, h, labels.FolderSingleClick)
	h.click(h.App.S.Shell.APIs)
	h.click(h.App.S.Collections.ExpandAll)

	b := collectionsRowHit(h, folder.Name).Bounds
	x, y := b.X+collectionFolderIconSize/2, b.Y+b.Height/2
	authMust(t, h.D.Click(x, y))
	if collectionsTreeHasItem(h, r.ID) {
		t.Fatal("single click did not collapse the folder after changing the setting")
	}
	authMust(t, h.D.DoubleClick(x, y))
	if !collectionsTreeHasItem(h, r.ID) {
		t.Fatal("second click undid the folder expansion in single-click mode")
	}

	reopened, err := store.Open(dir)
	authMust(t, err)
	if !reopened.Settings().Get().SingleClickFolders {
		t.Fatal("single-click mode was not saved to disk")
	}
	h.click(labels.Title)
	h.click(labels.FolderDoubleClick)
	settingsAssertSelected(t, h, labels.FolderDoubleClick)
	h.click(h.App.S.Shell.APIs)
	authMust(t, h.D.Click(x, y))
	if !collectionsTreeHasItem(h, r.ID) {
		t.Fatal("single click collapsed the folder after restoring double-click mode")
	}
	authMust(t, h.D.DoubleClick(x, y))
	if collectionsTreeHasItem(h, r.ID) {
		t.Fatal("double click did not collapse the folder after restoring its mode")
	}
}

func TestSettingsFontSizesLayoutBothLanguages(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	for _, lang := range []string{"zh", "en"} {
		for _, size := range []string{"small", "medium", "large"} {
			t.Run(lang+"/"+size, func(t *testing.T) {
				svc := fake.New()
				s := model.DefaultSettings()
				s.Language, s.FontSize = lang, size
				if err := svc.Settings.Save(s); err != nil {
					t.Fatal(err)
				}
				h := newHarness(t, svc)
				h.click(h.App.S.Settings.Title)
				if !h.shows(h.App.S.Settings.FontSize) {
					t.Fatalf("settings page does not show %q", h.App.S.Settings.FontSize)
				}
				settingsAssertLayout(t, h)
				if err := h.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				settingsAssertLayout(t, h)
			})
		}
	}
}

func TestSettingsSystemThemeFollowsAppearance(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	h.D.SetSystemAppearance(app.AppearanceLight)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.System)
	if h.App.Dark() || h.Svc.Settings.Get().Theme != "system" {
		t.Fatal("follow system did not immediately apply and save")
	}
	h.App.ApplySettings(h.Svc.Settings.Get())
	for _, appearance := range []app.Appearance{app.AppearanceDark, app.AppearanceLight} {
		h.D.SetSystemAppearance(appearance)
		settingsRepaint(t, h)
		if h.App.Dark() != (appearance == app.AppearanceDark) || h.D.NativeAppearance() != appearance {
			t.Fatalf("appearance %v did not update application and native theme", appearance)
		}
		settingsAssertSelected(t, h, h.App.S.Settings.System)
		if h.Svc.Settings.Get().Theme != "system" {
			t.Fatal("system appearance change overwrote the saved preference")
		}
	}
	// An explicit choice stops following changes to the OS appearance.
	h.click(h.App.S.Settings.Light)
	h.D.SetSystemAppearance(app.AppearanceDark)
	settingsRepaint(t, h)
	if h.App.Dark() {
		t.Fatal("explicit light theme followed system appearance")
	}
}

func TestSettingsHistoryLimitsSaveAndPreserveOtherSettings(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	original := model.DefaultSettings()
	original.ActiveEnvID = "selected-environment"
	if err := svc.Settings.Save(original); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Requests)
	for _, limit := range []int{50, 100, 200, 500, 1000} {
		h.click(h.App.S.Settings.HistoryLimit)
		h.click(strconv.Itoa(limit))
		want := original
		want.HistoryLimit = limit
		if got := h.Svc.Settings.Get(); got != want {
			t.Fatalf("saved settings = %+v, want %+v", got, want)
		}
		h.App.ApplySettings(h.Svc.Settings.Get())
		settingsRepaint(t, h)
		settingsAssertLimit(t, h, strconv.Itoa(limit))
	}
}

func TestSettingsRequestDefaultsSaveImmediately(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	want := model.DefaultSettings()
	want.ActiveEnvID = "selected-environment"
	if err := svc.Settings.Save(want); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Requests)
	timeoutLabel := func(seconds int) string {
		if seconds == model.NoTimeout {
			return h.App.S.Settings.NoTimeout
		}
		return strconv.Itoa(seconds)
	}
	assertSaved := func() {
		t.Helper()
		if got := svc.Settings.Get(); got != want {
			t.Fatalf("saved settings = %+v, want %+v", got, want)
		}
		h.App.ApplySettings(svc.Settings.Get())
		settingsRepaint(t, h)
		settingsAssertValue(t, h, h.App.S.Settings.Timeout, timeoutLabel(want.RequestTimeoutSec))
		settingsAssertChecked(t, h, h.App.S.Settings.FollowRedirects, !want.NoFollowRedirects)
		settingsAssertChecked(t, h, h.App.S.Settings.VerifyTLS, !want.InsecureTLS)
	}
	for _, seconds := range []int{10, 30, 60, 120, 300, model.NoTimeout} {
		h.click(h.App.S.Settings.Timeout)
		h.click(timeoutLabel(seconds))
		want.RequestTimeoutSec = seconds
		assertSaved()
	}
	for range 2 {
		h.click(h.App.S.Settings.FollowRedirects)
		want.NoFollowRedirects = !want.NoFollowRedirects
		assertSaved()
		h.click(h.App.S.Settings.VerifyTLS)
		want.InsecureTLS = !want.InsecureTLS
		assertSaved()
		if settingsShowsWrapped(h, h.App.S.Settings.TLSWarning) != want.InsecureTLS {
			t.Fatal("TLS warning does not match certificate verification preference")
		}
	}
}

func TestSettingsLegacyZeroTimeoutDisplaysEffectiveDefault(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	s := model.DefaultSettings()
	s.RequestTimeoutSec = 0
	if err := svc.Settings.Save(s); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Requests)
	settingsAssertValue(t, h, h.App.S.Settings.Timeout, "60")
	h.click(h.App.S.Settings.FollowRedirects)
	if svc.Settings.Get().RequestTimeoutSec != 0 {
		t.Fatal("changing another preference rewrote the inherited timeout")
	}
}

func TestSettingsReopeningShowsCurrentValues(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click("English")
	h.click("Dark")
	h.click("Requests")
	h.click("History limit")
	h.click("500")
	h.click(h.App.S.Shell.APIs)
	if h.shows("Data directory") {
		t.Fatal("navigating to APIs did not leave settings")
	}
	h.click("Settings")
	settingsAssertLimit(t, h, "500")
	h.click("Appearance")
	settingsAssertSelected(t, h, "Dark")
	settingsAssertSelected(t, h, "English")

	// Read the service again when opening, including changes from another feature.
	h.click(h.App.S.Shell.APIs)
	s := h.Svc.Settings.Get()
	s.Theme, s.HistoryLimit = "light", 1000
	if err := h.Svc.Settings.Save(s); err != nil {
		t.Fatal(err)
	}
	h.click("Settings")
	settingsAssertSelected(t, h, "Light")
	h.click("Requests")
	settingsAssertLimit(t, h, "1000")
}

func TestSettingsShortcutOpensPage(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	if h.shows(h.App.S.Settings.ThemePreview) {
		t.Fatal("settings page is open before the shortcut")
	}
	if handled, err := h.D.ShortcutChord(ui.Primary, ','); err != nil || !handled {
		t.Fatalf("settings shortcut: handled = %t, error = %v", handled, err)
	}
	if h.App.Main != PageSettings || !h.shows(h.App.S.Settings.ThemePreview) {
		t.Fatal("settings shortcut did not open the page")
	}
	h.App.Main = PageHistory
	settingsRepaint(t, h)
	if handled, err := h.D.ShortcutChord(ui.Primary, ','); err != nil || !handled || h.App.Main != PageSettings {
		t.Fatalf("shortcut from History: handled = %t, error = %v, page = %v", handled, err, h.App.Main)
	}
}

func TestSettingsSaveErrorShowsToastAndKeepsPreferences(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	svc.Settings = &settingsSaveFailure{Settings: svc.Settings.(*fake.Settings)}
	h := newHarness(t, svc)
	h.click(h.App.S.Settings.Title)
	for _, label := range []string{h.App.S.Settings.Dark, "English", h.App.S.Settings.FollowRedirects, h.App.S.Settings.VerifyTLS} {
		if label == h.App.S.Settings.FollowRedirects {
			h.click(h.App.S.Settings.Requests)
		}
		h.click(label)
		if !h.shows(h.App.S.Common.Error) || !h.shows("settings cannot be saved") {
			t.Fatal("save failure did not show an error toast")
		}
		if h.Svc.Settings.Get() != model.DefaultSettings() || h.App.S.Lang != i18n.Zh ||
			h.App.Dark() {
			t.Fatal("failed save changed the active or persisted settings")
		}
	}
	settingsAssertChecked(t, h, h.App.S.Settings.FollowRedirects, true)
	settingsAssertChecked(t, h, h.App.S.Settings.VerifyTLS, true)
	h.click(h.App.S.Settings.Appearance)
	settingsAssertSelected(t, h, h.App.S.Settings.Light)
	settingsAssertSelected(t, h, "中文")
}

func TestSettingsDataDirectoryAndOpenFolder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(storage.EnvHome, dir)
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	if !settingsShowsWrapped(h, dir) {
		t.Fatalf("data directory is not displayed: %+v", h.D.Snapshot().Texts)
	}
	for range 2 {
		h.click(h.App.S.Settings.OpenFolder)
		h.waitFor("folder reveal", func() bool {
			path, ok := h.D.LastRevealedPath()
			return ok && path == dir && h.App.settings.reveal == nil
		})
	}
}

func TestSettingsDataDirectoryErrorIsShown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(storage.EnvHome, filepath.Join(path, "data"))
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	if h.App.settings.dirError == nil || !settingsShowsWrapped(h, h.App.settings.dirError.Error()) {
		t.Fatal("data directory failure is not displayed")
	}
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Settings.OpenFolder {
			t.Fatal("folder button is shown for an unavailable directory")
		}
	}
}

func TestSettingsOpenFolderErrorShowsToast(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	t.Setenv(storage.EnvHome, dir)
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Settings.OpenFolder)
	h.waitFor("folder error", func() bool { return h.App.settings.reveal == nil })
	if !h.shows(h.App.S.Common.Error) || !settingsShowsWrapped(h, dir) {
		t.Fatal("folder reveal failure did not show an error toast")
	}
}

func TestSettingsPageBothLanguagesAndThemes(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	for _, lang := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				svc := fake.New()
				s := model.DefaultSettings()
				s.Language, s.Theme = lang, theme
				if err := svc.Settings.Save(s); err != nil {
					t.Fatal(err)
				}
				h := newHarness(t, svc)
				h.click(h.App.S.Settings.Title)
				for _, label := range []string{h.App.S.Settings.Appearance, h.App.S.Settings.Requests,
					h.App.S.Settings.ThemePreview, h.App.S.Settings.Data} {
					if !h.shows(label) {
						t.Errorf("settings page does not show %q", label)
					}
				}
				settingsAssertLayout(t, h)
				h.click(h.App.S.Settings.About)
				for _, label := range []string{h.App.S.Settings.About, h.App.S.Common.AppName, settingsVersion} {
					if !h.shows(label) {
						t.Errorf("scrolling settings does not show %q", label)
					}
				}
				settingsAssertLayout(t, h)
			})
		}
	}
}

func TestSettingsBuildInfoDisplaysAndCopiesDiagnostics(t *testing.T) {
	diag := update.Diagnostics{
		Version:  settingsVersion,
		Platform: "windows/amd64",
		Go:       "go1.26.0",
		Viva:     "v0.6.7",
	}
	wantReport := strings.Join([]string{
		"Reva: " + settingsVersion,
		"Platform: windows/amd64",
		"Go: go1.26.0",
		"Viva: v0.6.7",
	}, "\n")

	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			svc := fake.New()
			s := model.DefaultSettings()
			s.Language = lang
			if err := svc.Settings.Save(s); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			h.App.settings.diagnostics = diag

			labels := h.App.S.Settings
			h.click(labels.Title)
			h.click(labels.About)

			for _, want := range []string{
				labels.BuildInfo,
				labels.Version,
				"v" + settingsVersion,
				labels.AboutPlatform,
				"Windows · x86-64",
				labels.AboutFramework,
				"Viva v0.6.7",
				labels.Runtime,
				"go1.26.0",
				labels.AboutUpdateTitle,
				labels.AboutProjectTitle,
			} {
				if !h.shows(want) {
					t.Errorf("About page does not show %q", want)
				}
			}
			if !settingsShowsWrapped(h, labels.AboutTagline) {
				t.Errorf("About page does not show tagline %q", labels.AboutTagline)
			}
			if h.shows("Commit:") {
				t.Error("About page should not show Commit")
			}
			settingsAssertLayout(t, h)

			h.click(labels.CopyDiagnostics)
			if got := h.D.Clipboard(); got != wantReport {
				t.Fatalf("clipboard =\n%s\nwant:\n%s", got, wantReport)
			}
			if !h.shows(labels.DiagnosticsCopied) {
				t.Fatalf("copying diagnostics did not show toast %q", labels.DiagnosticsCopied)
			}
			if !h.shows(labels.AboutCopied) {
				t.Fatalf("copy button did not update to %q", labels.AboutCopied)
			}
			// Returning to About resets the copy button back to its default label.
			h.click(labels.Appearance)
			h.click(labels.About)
			if !h.shows(labels.CopyDiagnostics) {
				t.Fatalf("revisiting About did not reset copy button to %q", labels.CopyDiagnostics)
			}
		})
	}
}

func TestSettingsAboutLinksOpenExternalURLs(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	labels := h.App.S.Settings
	h.click(labels.Title)
	h.click(labels.About)

	for _, tc := range []struct {
		label string
		url   string
	}{
		{labels.AboutRepo, aboutRepoURL},
		{labels.AboutIssues, aboutIssuesURL},
		{labels.AboutReleases, aboutReleasesURL},
		{labels.AboutViva, aboutVivaURL},
	} {
		// Ensure link card is visible in viewport (scroll down if needed).
		found := false
		for range 6 {
			for _, hit := range h.D.Snapshot().Hits {
				if hit.Label == tc.label && hit.Role == gfx.RoleLink {
					found = true
					break
				}
			}
			if found {
				break
			}
			if err := h.D.Scroll(gfx.ScrollEvent{X: 800, Y: 500, DeltaY: -240, Precise: true}); err != nil {
				t.Fatal(err)
			}
		}
		if !found {
			t.Fatalf("About link card %q not found", tc.label)
		}
		h.click(tc.label)
		if opened, ok := h.D.LastOpenedURL(); !ok || opened != tc.url {
			t.Fatalf("clicking %q opened URL %q (ok=%t), want %q", tc.label, opened, ok, tc.url)
		}
	}
}

func TestFormatAboutFacts(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"0.14.0", "v0.14.0"},
		{"v0.14.0", "v0.14.0"},
		{"unknown", "unknown"},
		{"", ""},
	} {
		if got := formatAboutVersion(tc.in); got != tc.want {
			t.Errorf("formatAboutVersion(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, tc := range []struct {
		in, want string
	}{
		{"windows/amd64", "Windows · x86-64"},
		{"darwin/arm64", "macOS · arm64"},
		{"linux/386", "Linux · x86"},
		{"freebsd/amd64", "FreeBSD · x86-64"},
		{"unknown", "unknown"},
	} {
		if got := formatAboutPlatform(tc.in); got != tc.want {
			t.Errorf("formatAboutPlatform(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, tc := range []struct {
		in, want string
	}{
		{"v0.6.7", "Viva v0.6.7"},
		{"unknown", "Viva"},
		{"", "Viva"},
	} {
		if got := formatAboutFramework(tc.in); got != tc.want {
			t.Errorf("formatAboutFramework(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSettingsDefaultDiagnosticsCopiesRuntimeReport(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	labels := h.App.S.Settings
	h.click(labels.Title)
	h.click(labels.About)
	h.click(labels.CopyDiagnostics)

	clip := h.D.Clipboard()
	want := update.ReadDiagnostics().Report()
	if clip != want {
		t.Fatalf("diagnostics clipboard =\n%s\nwant:\n%s", clip, want)
	}
	if !strings.Contains(clip, "Reva: "+settingsVersion+"\n") ||
		!strings.Contains(clip, "\nPlatform: ") ||
		!strings.Contains(clip, "\nGo: go") ||
		!strings.Contains(clip, "\nViva: ") {
		t.Fatalf("diagnostics clipboard missing expected fields:\n%s", clip)
	}
	if strings.Contains(clip, "Commit:") {
		t.Fatalf("diagnostics clipboard should not contain Commit:\n%s", clip)
	}
}

func TestSettingsBuildInfoLayoutLongValuesAcrossSizesAndFonts(t *testing.T) {
	diag := update.Diagnostics{
		Version:  settingsVersion,
		Platform: "windows/amd64",
		Go:       "go1.26.0",
		Viva:     "v0.6.1-0.20261130071236-2656d8cad269",
	}
	for _, lang := range []string{"zh", "en"} {
		for _, size := range []string{"small", "medium", "large"} {
			t.Run(lang+"/"+size, func(t *testing.T) {
				t.Setenv(storage.EnvHome, t.TempDir())
				svc := fake.New()
				s := model.DefaultSettings()
				s.Language, s.FontSize = lang, size
				if err := svc.Settings.Save(s); err != nil {
					t.Fatal(err)
				}
				h := newHarness(t, svc)
				h.App.settings.diagnostics = diag
				h.click(h.App.S.Settings.Title)

				// Wide Appearance view keeps only appearance cards (no redundant About).
				if err := h.D.Resize(1400, 800); err != nil {
					t.Fatal(err)
				}
				if h.shows(h.App.S.Settings.BuildInfo) {
					t.Fatalf("wide appearance page unexpectedly showed %q", h.App.S.Settings.BuildInfo)
				}
				settingsAssertLayout(t, h)

				// Dedicated About section at wide, default, and minimum window sizes.
				h.click(h.App.S.Settings.About)
				if !h.shows(h.App.S.Settings.BuildInfo) {
					t.Fatalf("About section does not show %q", h.App.S.Settings.BuildInfo)
				}
				settingsAssertLayout(t, h)
				if err := h.D.Resize(1280, 800); err != nil {
					t.Fatal(err)
				}
				settingsAssertLayout(t, h)
				if err := h.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				settingsAssertLayout(t, h)
			})
		}
	}
}

func TestSettingsAppearanceExcludesOtherSectionsAtWideWidth(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			svc := fake.New()
			s := model.DefaultSettings()
			s.Language = lang
			if err := svc.Settings.Save(s); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			labels := h.App.S.Settings
			h.click(labels.Title)
			if err := h.D.Resize(1600, 960); err != nil {
				t.Fatal(err)
			}

			// Appearance shows only theme preview, appearance, navigation rail, and system tray.
			for _, want := range []string{
				labels.ThemePreview,
				labels.Theme,
				labels.NavigationRail,
			} {
				if !h.shows(want) {
					t.Errorf("wide Appearance page missing %q", want)
				}
			}
			assertNoRedundant := func() {
				t.Helper()
				for _, redundant := range []string{
					labels.Timeout,
					labels.HistoryLimit,
					labels.DataDirectory,
					labels.BackupSync,
					labels.BuildInfo,
					labels.AboutUpdateTitle,
					labels.AboutProjectTitle,
				} {
					if h.shows(redundant) {
						t.Errorf("wide Appearance page redundantly shows %q", redundant)
					}
				}
			}
			assertNoRedundant()
			settingsAssertLayout(t, h)

			// Scroll down to verify System tray is reachable and no other section sits below the fold.
			settingsScrollBy(t, h, 400)
			if !h.shows(labels.SystemTray) {
				t.Errorf("wide Appearance page missing %q after scrolling", labels.SystemTray)
			}
			assertNoRedundant()

			// Each dedicated section owns its own cards and lays out cleanly at wide width.
			h.click(labels.Requests)
			for _, want := range []string{labels.Timeout, labels.HistoryLimit} {
				if !h.shows(want) {
					t.Errorf("Requests section missing %q", want)
				}
			}
			if h.shows(labels.ThemePreview) || h.shows(labels.BuildInfo) || h.shows(labels.DataDirectory) {
				t.Error("Requests section leaked cards from another settings section")
			}
			settingsAssertLayout(t, h)

			h.click(labels.Data)
			for _, want := range []string{labels.DataDirectory, labels.BackupSync} {
				if !h.shows(want) {
					t.Errorf("Data section missing %q", want)
				}
			}
			if h.shows(labels.ThemePreview) || h.shows(labels.Timeout) || h.shows(labels.BuildInfo) {
				t.Error("Data section leaked cards from another settings section")
			}
			settingsAssertLayout(t, h)

			h.click(labels.About)
			for _, want := range []string{labels.BuildInfo, labels.AboutUpdateTitle, labels.AboutProjectTitle} {
				if !h.shows(want) {
					t.Errorf("About section missing %q", want)
				}
			}
			if h.shows(labels.ThemePreview) || h.shows(labels.Timeout) || h.shows(labels.DataDirectory) {
				t.Error("About section leaked cards from another settings section")
			}
			settingsAssertLayout(t, h)
		})
	}
}

func TestSettingsRailOpensSettings(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Language = lang
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			for _, hit := range h.D.Snapshot().Hits {
				bounds := hit.Bounds
				if hit.Label == h.App.S.Shell.Settings && bounds.X < RailWidth && bounds.Y >= TitlebarHeight {
					if err := h.D.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
						t.Fatal(err)
					}
					if h.App.Main != PageSettings || !h.shows(h.App.S.Settings.Appearance) {
						t.Fatal("Settings rail item did not open the Settings page")
					}
					return
				}
			}
			t.Fatal("Settings rail item is missing")
		})
	}
}

func TestSettingsPageScrollsAtMinimumWindowSize(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click("English")
	if err := h.D.Resize(960, 600); err != nil {
		t.Fatal(err)
	}
	settingsAssertLayout(t, h)
	h.click(h.App.S.Settings.Requests)
	h.click(h.App.S.Settings.VerifyTLS)
	if !settingsShowsWrapped(h, h.App.S.Settings.TLSWarning) {
		t.Fatal("TLS warning is not visible at the minimum window size")
	}
	h.click(h.App.S.Settings.About)
	settingsAssertLayout(t, h)
	if !h.shows(settingsVersion) {
		t.Fatal("About is not reachable at the minimum window size")
	}
	h.click(h.App.S.Settings.Data)
	for i := 0; i < 10; i++ {
		for _, hit := range h.D.Snapshot().Hits {
			if hit.Label == h.App.S.Settings.OpenFolder {
				h.click(h.App.S.Settings.OpenFolder)
				h.waitFor("folder reveal in a small window", func() bool {
					_, ok := h.D.LastRevealedPath()
					return ok && h.App.settings.reveal == nil
				})
				return
			}
		}
		if err := h.D.Scroll(gfx.ScrollEvent{X: 800, Y: 500, DeltaY: -240, Precise: true}); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("Open folder is not reachable by scrolling at the minimum window size")
}

// settingsScrollBy scrolls the settings page by dy logical pixels, so a card
// below the fold (the theme gallery now takes the top of the page) is on screen.
func settingsScrollBy(t *testing.T, h *harness, dy float32) {
	t.Helper()
	const x, y float32 = 900, 500
	authMust(t, h.D.Move(x, y))
	authMust(t, h.D.Scroll(gfx.ScrollEvent{X: x, Y: y, DeltaY: dy}))
	h.pump()
}

func settingsAssertLayout(t *testing.T, h *harness) {
	t.Helper()
	snapshot := h.D.Snapshot()
	// A clipped line at the scroll boundary can be attributed to a titlebar
	// control by CheckLayout, which searches hits using its unclipped position.
	var pageHits []gfx.Hit
	for _, hit := range snapshot.Hits {
		if hit.Bounds.X >= RailWidth && hit.Bounds.Y >= TitlebarHeight {
			pageHits = append(pageHits, hit)
		}
	}
	snapshot.Hits = pageHits
	for _, problem := range headless.CheckLayout(snapshot) {
		// The settings feature owns the main page; the shell owns the rail and titlebar.
		if problem.Bounds.X >= RailWidth && problem.Bounds.Y >= TitlebarHeight {
			t.Errorf("settings layout: %+v", problem)
		}
	}
}

type settingsSaveFailure struct{ *fake.Settings }

func settingsShowsWrapped(h *harness, text string) bool {
	var painted strings.Builder
	for _, label := range h.D.Snapshot().Labels {
		painted.WriteString(label.Value)
	}
	// Wrapping may consume whitespace at a line boundary.
	return strings.Contains(strings.Join(strings.Fields(painted.String()), ""),
		strings.Join(strings.Fields(text), ""))
}

func (s *settingsSaveFailure) Save(model.Settings) error {
	return errors.New("settings cannot be saved")
}

func settingsAssertSelected(t *testing.T, h *harness, label string) {
	t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label && (hit.Selected || hit.Checked) {
			return
		}
	}
	t.Fatalf("%q is not selected", label)
}

func settingsAssertLimit(t *testing.T, h *harness, value string) {
	t.Helper()
	settingsAssertValue(t, h, h.App.S.Settings.HistoryLimit, value)
}

func settingsAssertValue(t *testing.T, h *harness, label, value string) {
	t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label && hit.Value == value {
			return
		}
	}
	t.Fatalf("%q does not show %q", label, value)
}

func settingsAssertChecked(t *testing.T, h *harness, label string, checked bool) {
	t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label && hit.Checked == checked {
			return
		}
	}
	t.Fatalf("%q does not have checked = %t", label, checked)
}

func settingsRepaint(t *testing.T, h *harness) {
	t.Helper()
	snapshot := h.D.Snapshot()
	if err := h.D.Resize(snapshot.Width, snapshot.Height); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkSettingsPagePaint(b *testing.B) {
	b.Setenv(storage.EnvHome, b.TempDir())
	a := New(fake.New())
	a.openSettings()
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme})
	canvas := &gfx.Canvas{}
	canvas.SetMeasurer(func(value string, size, weight float32) float32 {
		return float32(len(value)) * size / 2
	})
	paint := func() {
		canvas.Reset()
		canvas.BeginFrame()
		page.Draw(canvas, ui.Rect{Width: 1280, Height: 800}, a.settingsPage)
		canvas.EndFrame()
	}
	for range 10 {
		paint()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		paint()
	}
}
