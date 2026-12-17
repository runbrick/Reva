package gui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/syncing"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestSettingsEncryptedExportAndRestore(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, err := svc.Collections.Create("Saved API")
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	if err := h.D.Scroll(gfx.ScrollEvent{X: 800, Y: 580, DeltaY: 180, Precise: true}); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Settings.Export)
	h.typeInto(h.App.S.Settings.BackupPassword, "abcdefgh")
	backup := filepath.Join(t.TempDir(), "backup.revabak")
	if err := h.D.QueueSaveFile(backup, nil); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Settings.Save)
	h.waitFor("encrypted export", func() bool { _, err := os.Stat(backup); return err == nil && !h.App.settings.sync.running })
	if err := svc.Collections.Delete(col.ID); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Settings.Restore)
	h.typeInto(h.App.S.Settings.BackupPassword, "abcdefgh")
	if err := h.D.QueueOpenFiles([]string{backup}, nil); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Settings.Save)
	h.waitFor("restore", func() bool { _, ok := svc.Collections.Get(col.ID); return ok && !h.App.settings.sync.running })
	if _, err := os.Stat(filepath.Join(h.App.settings.dir, "before-restore.revabak")); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsSyncConfigSaveShowsToast(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	if err := h.D.Scroll(gfx.ScrollEvent{X: 800, Y: 580, DeltaY: 600, Precise: true}); err != nil {
		t.Fatal(err)
	}
	h.pump()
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
