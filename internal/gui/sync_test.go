package gui

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/syncing"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func scrollDataSettingsBottom(t *testing.T, h *harness) {
	t.Helper()
	if err := h.D.Scroll(gfx.ScrollEvent{X: 800, Y: 580, DeltaY: 600, Precise: true}); err != nil {
		t.Fatal(err)
	}
	h.pump()
}

func clickLastHit(t *testing.T, h *harness, name string) {
	t.Helper()
	hits := h.D.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		if strings.HasPrefix(hits[i].Label, name) {
			b := hits[i].Bounds
			if err := h.D.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no control named %q on screen; have %q", name, h.hitLabels())
}

func TestSettingsEncryptedExportAndRestore(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, err := svc.Collections.Create("Saved API")
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	labels := &h.App.S.Settings
	h.click(labels.Title)
	h.click(labels.Data)
	scrollDataSettingsBottom(t, h)

	// Open Export modal and verify password mismatch stays in modal.
	h.click(labels.Export)
	h.typeInto(labels.BackupPassword, "abcdefgh")
	h.typeInto(labels.ConfirmPassword, "different")
	h.click(labels.ExportConfirm)
	h.pump()
	if !h.App.settings.sync.exportOpen || !h.shows(labels.PasswordMismatch) {
		t.Fatalf("expected password mismatch inline error in export modal; open=%v", h.App.settings.sync.exportOpen)
	}

	// Fix confirm password and export via SaveFile picker.
	h.App.settings.sync.editConfirmPassword = "abcdefgh"
	h.pump()
	backup := filepath.Join(t.TempDir(), "backup.revabak")
	if err := h.D.QueueSaveFile(backup, nil); err != nil {
		t.Fatal(err)
	}
	h.click(labels.ExportConfirm)
	h.waitFor("encrypted export", func() bool {
		_, err := os.Stat(backup)
		return err == nil && !h.App.settings.sync.running && !h.App.settings.sync.exportOpen
	})

	if err := svc.Collections.Delete(col.ID); err != nil {
		t.Fatal(err)
	}

	// Dismiss the export toast sitting over the bottom-right controls before clicking Restore.
	h.pump()
	if h.shows(labels.BackupDone) {
		h.click("Close toast")
		h.pump()
	}
	scrollDataSettingsBottom(t, h)

	// Open Restore modal, pick file, try wrong password first: modal stays open and preserves file path.
	h.click(labels.Restore)
	if err := h.D.QueueOpenFiles([]string{backup}, nil); err != nil {
		t.Fatal(err)
	}
	h.click(labels.BrowseOpen)
	h.pump()
	if h.App.settings.sync.restoreFile != backup {
		t.Fatalf("restoreFile = %q, want %q", h.App.settings.sync.restoreFile, backup)
	}
	h.typeInto(labels.BackupPassword, "wrongpass")
	h.click(labels.RestoreConfirm)
	h.waitFor("wrong password error", func() bool {
		return !h.App.settings.sync.running && h.App.settings.sync.modalError == labels.WrongBackupPassword
	})
	if !h.App.settings.sync.restoreOpen {
		t.Fatal("restore modal closed on wrong password")
	}
	if h.App.settings.sync.restoreFile != backup {
		t.Fatalf("restoreFile lost after wrong password: %q", h.App.settings.sync.restoreFile)
	}

	// Correct the password without re-picking the file and confirm restore.
	h.App.settings.sync.editBackupPassword = "abcdefgh"
	h.pump()
	h.click(labels.RestoreConfirm)
	h.waitFor("restore", func() bool {
		_, ok := svc.Collections.Get(col.ID)
		return ok && !h.App.settings.sync.running && !h.App.settings.sync.restoreOpen
	})
	if _, err := os.Stat(filepath.Join(h.App.settings.dir, "before-restore.revabak")); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsLocalExportDoesNotOverwriteCloudSyncPassword(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	cfg := syncConfig{
		Provider:       "webdav",
		URL:            "https://dav.example.com/backup/",
		File:           "reva/backup.revabak",
		BackupPassword: "cloudpassword",
	}
	if err := storage.WriteJSON(filepath.Join(dir, "sync-config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	svc := fake.New()
	if _, err := svc.Collections.Create("Local API"); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	labels := &h.App.S.Settings
	h.click(labels.Title)
	h.click(labels.Data)
	scrollDataSettingsBottom(t, h)

	backup := filepath.Join(t.TempDir(), "one-off.revabak")
	h.click(labels.Export)
	h.App.settings.sync.exportFile = backup
	h.App.settings.sync.editBackupPassword = "localpassword"
	h.App.settings.sync.editConfirmPassword = "localpassword"
	h.pump()
	h.click(labels.ExportConfirm)
	h.waitFor("one-off export", func() bool {
		_, err := os.Stat(backup)
		return err == nil && !h.App.settings.sync.running && !h.App.settings.sync.exportOpen
	})

	if got := h.App.settings.sync.backupPassword; got != "cloudpassword" {
		t.Fatalf("local export overwrote cloud sync password: got %q, want %q", got, "cloudpassword")
	}
	data, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := syncing.Open(data, "localpassword"); err != nil {
		t.Fatalf("exported backup could not be opened with local password: %v", err)
	}
}

func TestSettingsSyncConfigSaveShowsToast(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	scrollDataSettingsBottom(t, h)
	h.click(h.App.S.Settings.WebDAV)
	h.typeInto(h.App.S.Settings.Address, "https://dav.example.com/backup/")
	h.typeInto(h.App.S.Settings.Username, "alice")
	h.typeInto(h.App.S.Settings.ServerPassword, "secret")
	h.typeInto(h.App.S.Settings.BackupPassword, "abcdefgh")
	h.click(h.App.S.Settings.Save)
	h.waitFor("sync config saved toast", func() bool { return h.shows(h.App.S.Settings.ConfigSaved) })
	s := &h.App.settings.sync
	if s.open {
		t.Fatal("saving server config did not close the dialog")
	}
	if s.config.Provider != "webdav" || s.config.URL != "https://dav.example.com/backup/" || s.config.User != "alice" {
		t.Fatalf("saved sync config = %+v", s.config)
	}
	var saved syncConfig
	if err := storage.ReadJSON(filepath.Join(h.App.settings.dir, "sync-config.json"), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ServerPassword != "secret" || saved.BackupPassword != "abcdefgh" {
		t.Fatalf("passwords were not saved: %+v", saved)
	}
	restarted := newHarness(t)
	restarted.click(restarted.App.S.Settings.Title)
	restarted.click(restarted.App.S.Settings.Data)
	rs := &restarted.App.settings.sync
	if rs.config.URL != s.config.URL || rs.serverPassword != "secret" || rs.backupPassword != "abcdefgh" {
		t.Fatalf("sync config not restored after restart: %+v", rs)
	}
}

func TestSettingsSyncTestConnectionSaveAndSyncAndDisconnect(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	var saved []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "alice" || pass != "super-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case "PROPFIND":
			w.WriteHeader(http.StatusMultiStatus)
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			if saved == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("ETag", "\"v1\"")
			_, _ = w.Write(saved)
		case http.MethodPut:
			saved, _ = io.ReadAll(r.Body)
			w.Header().Set("ETag", "\"v1\"")
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer server.Close()

	svc := fake.New()
	if _, err := svc.Collections.Create("Cloud API"); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	labels := &h.App.S.Settings
	h.click(labels.Title)
	h.click(labels.Data)
	scrollDataSettingsBottom(t, h)
	h.click(labels.WebDAV)

	// 1. Wrong credentials fail TestConnection.
	h.typeInto(labels.Address, server.URL)
	h.typeInto(labels.Username, "alice")
	h.typeInto(labels.ServerPassword, "wrong-secret")
	h.typeInto(labels.BackupPassword, "abcdefgh")
	h.click(labels.TestConnection)
	h.waitFor("failed test connection", func() bool {
		return !h.App.settings.sync.testing && h.App.settings.sync.testSeverity == syncTestError
	})

	// 2. Valid credentials on empty remote report TestSuccessEmpty.
	h.App.settings.sync.editServerPassword = "super-secret"
	h.pump()
	h.click(labels.TestConnection)
	h.waitFor("empty remote test connection", func() bool {
		return !h.App.settings.sync.testing && h.App.settings.sync.testSeverity == syncTestSuccess
	})
	if h.App.settings.sync.testMessage != labels.TestSuccessEmpty {
		t.Fatalf("testMessage = %q, want %q", h.App.settings.sync.testMessage, labels.TestSuccessEmpty)
	}

	// 3. Save & Sync saves config and uploads immediately.
	h.click(labels.SaveAndSync)
	h.waitFor("save and sync upload", func() bool {
		return !h.App.settings.sync.running && len(saved) > 0 && !h.App.settings.sync.open
	})
	if h.App.settings.sync.last.IsZero() {
		t.Fatal("expected last sync timestamp to be recorded")
	}

	// 4. Reopen Edit config: saved passwords stay blank with hint; Test verifies existing remote backup.
	h.click(labels.EditSyncConfig)
	h.pump()
	if !h.shows(labels.PasswordSavedPlaceholder) {
		t.Fatal("expected saved password placeholder when editing existing server")
	}
	h.click(labels.TestConnection)
	h.waitFor("verified remote backup", func() bool {
		return !h.App.settings.sync.testing && h.App.settings.sync.testSeverity == syncTestSuccess
	})
	wantVerified := fmt.Sprintf(labels.TestSuccessWithBackup, 1, 0)
	if h.App.settings.sync.testMessage != wantVerified {
		t.Fatalf("testMessage = %q, want %q", h.App.settings.sync.testMessage, wantVerified)
	}

	// 5. Wrong backup password reports warning while keeping connection status clear.
	h.App.settings.sync.editBackupPassword = "wrong-backup-pass"
	h.pump()
	h.click(labels.TestConnection)
	h.waitFor("password mismatch test", func() bool {
		return !h.App.settings.sync.testing && h.App.settings.sync.testSeverity == syncTestWarning
	})
	if h.App.settings.sync.testMessage != labels.TestPasswordMismatch {
		t.Fatalf("testMessage = %q, want %q", h.App.settings.sync.testMessage, labels.TestPasswordMismatch)
	}

	// 6. Disconnect removes config and baseline cleanly.
	h.click(labels.DisconnectSync)
	h.pump()
	if !h.App.settings.sync.disconnectConfirm {
		t.Fatal("expected disconnect confirmation dialog to open")
	}
	h.click(labels.DisconnectConfirmBtn)
	h.pump()
	if h.App.syncConfigured() {
		t.Fatal("expected syncConfigured() to be false after disconnect")
	}
	if _, err := os.Stat(filepath.Join(h.App.settings.dir, "sync-config.json")); !os.IsNotExist(err) {
		t.Fatalf("sync-config.json should be removed after disconnect, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(h.App.settings.dir, "sync-baseline.revabak")); !os.IsNotExist(err) {
		t.Fatalf("sync-baseline.revabak should be removed after disconnect, err=%v", err)
	}
}

func TestSettingsSyncProviderSwitchDoesNotLeakFields(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	cfg := syncConfig{
		Provider:       "webdav",
		URL:            "https://dav.example.com/backup/",
		User:           "alice",
		File:           "reva/backup.revabak",
		ServerPassword: "secret",
		BackupPassword: "abcdefgh",
	}
	if err := storage.WriteJSON(filepath.Join(dir, "sync-config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	labels := &h.App.S.Settings
	h.click(labels.Title)
	h.click(labels.Data)
	scrollDataSettingsBottom(t, h)
	h.click(labels.EditSyncConfig)
	h.pump()

	// Switch to GitHub Gist inside the modal.
	clickLastHit(t, h, labels.GitHub)
	h.pump()
	s := &h.App.settings.sync
	if s.editProvider != "github" {
		t.Fatalf("editProvider = %q, want github", s.editProvider)
	}
	if s.editURL != "" || s.editFile != "" || s.editUser != "" {
		t.Fatalf("WebDAV fields leaked into GitHub provider: url=%q file=%q user=%q", s.editURL, s.editFile, s.editUser)
	}

	// Switch back to WebDAV and verify original saved fields return.
	clickLastHit(t, h, labels.WebDAV)
	h.pump()
	if s.editURL != cfg.URL || s.editFile != cfg.File || s.editUser != cfg.User {
		t.Fatalf("switching back did not restore WebDAV fields: url=%q file=%q user=%q", s.editURL, s.editFile, s.editUser)
	}
}

func TestSettingsWebDAVSyncUploadsAndRestores(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	var saved []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "MKCOL" {
			w.WriteHeader(http.StatusCreated)
			return
		}
		if r.Method == http.MethodGet {
			if saved == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("ETag", "\"one\"")
			_, _ = w.Write(saved)
			return
		}
		if r.Method == http.MethodPut {
			if r.Header.Get("If-None-Match") != "*" {
				t.Error("initial upload not conditional")
			}
			saved, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer server.Close()
	svc := fake.New()
	col, err := svc.Collections.Create("Sync me")
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	h.click(h.App.S.Settings.Title)
	s := &h.App.settings.sync
	s.config = syncConfig{Provider: "webdav", URL: server.URL, File: "reva/backup.revabak"}
	password := "abcdefgh"
	s.backupPassword = password
	h.App.startSync("sync", "")
	settingsRepaint(t, h)
	h.waitFor("sync upload", func() bool { return !s.running })
	if len(saved) == 0 {
		t.Fatalf("upload failed: %s", s.errorText)
	}
	if _, err := syncing.Open(saved, password); err != nil {
		t.Fatal(err)
	}
	if err := svc.Collections.Delete(col.ID); err != nil {
		t.Fatal(err)
	}
	h.App.startSync("remote-restore", "")
	settingsRepaint(t, h)
	h.waitFor("remote restore", func() bool { _, ok := svc.Collections.Get(col.ID); return !s.running && ok })
}

func TestSettingsBackupSyncLayoutCleanAllStates(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, mode := range []string{"light", "dark"} {
			t.Run(lang+"/"+mode, func(t *testing.T) {
				t.Setenv("REVA_HOME", t.TempDir())
				svc := fake.New()
				settings := model.DefaultSettings()
				settings.Language, settings.Theme = lang, mode
				authMust(t, svc.Settings.Save(settings))

				h := newHarness(t, svc)
				labels := &h.App.S.Settings
				h.click(labels.Title)
				h.click(labels.Data)
				scrollDataSettingsBottom(t, h)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("unconfigured card layout problems: %+v", problems)
				}

				s := &h.App.settings.sync
				s.config = syncConfig{
					Provider:       "webdav",
					URL:            "https://app.koofr.net/dav/Koofr",
					User:           "alice",
					File:           "reva/backup.revabak",
					Auto:           true,
					ServerPassword: "secret",
					BackupPassword: "abcdefgh",
				}
				s.serverPassword = "secret"
				s.backupPassword = "abcdefgh"
				s.last = time.Now()
				settingsRepaint(t, h)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("configured card layout problems: %+v", problems)
				}

				s.errorText = "WebDAV rejected the credentials"
				s.lastFailedAction = "sync"
				settingsRepaint(t, h)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("error banner layout problems: %+v", problems)
				}
				s.errorText = ""

				// Configured modal with all 5 footer actions (Disconnect, Test, Cancel, Save, Save & sync).
				h.App.openSyncConfigDialog("webdav")
				settingsRepaint(t, h)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("configured modal layout problems: %+v", problems)
				}
				s.open = false

				// Remote restore confirmation modal.
				s.confirm = true
				settingsRepaint(t, h)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("remote restore modal layout problems: %+v", problems)
				}
				s.confirm = false

				// Disconnect confirmation modal.
				s.disconnectConfirm = true
				settingsRepaint(t, h)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("disconnect modal layout problems: %+v", problems)
				}
			})
		}
	}
}

func TestRailSyncButtonOpensDataSettingsWhenUnconfigured(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, mode := range []string{"light", "dark"} {
			t.Run(lang+"/"+mode, func(t *testing.T) {
				t.Setenv("REVA_HOME", t.TempDir())
				svc := fake.New()
				settings := model.DefaultSettings()
				settings.Language, settings.Theme = lang, mode
				authMust(t, svc.Settings.Save(settings))

				h := newHarness(t, svc)
				labels := h.App.S.Settings
				syncHit := tabsHit(t, h, labels.SyncNow).Bounds
				settingsHit := tabsHit(t, h, labels.Title).Bounds
				if syncHit.X >= RailWidth || syncHit.Y >= settingsHit.Y {
					t.Fatalf("rail sync button should sit inside rail above settings: sync=%+v settings=%+v", syncHit, settingsHit)
				}
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("workbench rail layout problems: %+v", problems)
				}

				h.click(labels.SyncNow)
				h.pump()
				if h.App.Main != PageSettings || h.App.settings.section != studioData {
					t.Fatalf("unconfigured rail sync opened Main=%v section=%v, want PageSettings/studioData", h.App.Main, h.App.settings.section)
				}
				if !h.shows(labels.BackupSync) {
					t.Fatal("settings Data section did not show Backup & Sync card")
				}
			})
		}
	}
}

func TestRailSyncButtonSyncsImmediatelyWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	var saved []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			if saved == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("ETag", "\"one\"")
			_, _ = w.Write(saved)
		case http.MethodPut:
			saved, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer server.Close()

	cfg := syncConfig{
		Provider:       "webdav",
		URL:            server.URL,
		File:           "reva/backup.revabak",
		BackupPassword: "abcdefgh",
	}
	if err := storage.WriteJSON(filepath.Join(dir, "sync-config.json"), cfg); err != nil {
		t.Fatal(err)
	}

	svc := fake.New()
	if _, err := svc.Collections.Create("Rail Sync API"); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	// Click directly from workbench without visiting Settings first.
	h.click(h.App.S.Settings.SyncNow)
	h.waitFor("rail sync upload", func() bool {
		return len(saved) > 0 && !h.App.settings.sync.running && h.shows(h.App.S.Settings.SyncDone)
	})
	if h.App.Main != PageWorkbench {
		t.Fatalf("configured rail sync navigated away from workbench: Main=%v", h.App.Main)
	}
	if _, err := syncing.Open(saved, cfg.BackupPassword); err != nil {
		t.Fatalf("uploaded backup could not be opened: %v", err)
	}
}
