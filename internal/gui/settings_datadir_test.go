package gui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/runbrick/reva/internal/globals"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/singleinstance"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/headless"
)

func isolateUserConfigDir(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv(storage.EnvHome, "")
	switch runtime.GOOS {
	case "windows":
		t.Setenv("AppData", base)
	case "darwin":
		t.Setenv("HOME", base)
	default:
		t.Setenv("XDG_CONFIG_HOME", base)
	}
	dir, err := storage.DefaultDir()
	if err != nil {
		t.Fatalf("storage.DefaultDir: %v", err)
	}
	return dir
}

func newDiskHarness(t *testing.T, dir string) *harness {
	t.Helper()
	disk, err := store.Open(dir)
	if err != nil {
		t.Fatalf("store.Open(%q): %v", dir, err)
	}
	svc := fake.New()
	svc.History = disk.History()
	svc.Collections = disk.Collections()
	svc.Environments = disk.Environments()
	svc.Settings = disk.Settings()
	return newHarness(t, svc)
}

func TestSettingsDataDirMigrateViaFolderPicker(t *testing.T) {
	defaultDir := isolateUserConfigDir(t)
	h := newDiskHarness(t, defaultDir)

	col, err := h.Svc.Collections.Create("Orders API")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Svc.Environments.Create("Staging"); err != nil {
		t.Fatal(err)
	}
	st := h.Svc.Settings.Get()
	st.HistoryLimit = 200
	if err := h.Svc.Settings.Save(st); err != nil {
		t.Fatal(err)
	}
	if gs, err := globals.Open(defaultDir); err != nil {
		t.Fatal(err)
	} else if err := gs.Set("token", "abc123"); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(defaultDir, "scripts", "util.js")
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptPath, []byte("module.exports = 1;"), 0o600); err != nil {
		t.Fatal(err)
	}

	targetDir := filepath.Join(t.TempDir(), "RevaMoved")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	h.click(h.App.S.Settings.ChangeFolder)

	if err := h.D.QueueOpenDirectory(targetDir, nil); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Settings.DataDirBrowse)
	if h.App.settings.dataDir.target != targetDir {
		t.Fatalf("target = %q, want %q", h.App.settings.dataDir.target, targetDir)
	}

	h.click(h.App.S.Settings.DataDirApplyMigrate)
	h.waitFor("data dir migration", func() bool {
		return !h.App.settings.dataDir.running && !h.App.settings.dataDir.open
	})

	if !storage.SamePath(h.App.settings.dir, targetDir) {
		t.Fatalf("active settings.dir = %q, want %q", h.App.settings.dir, targetDir)
	}
	resolved, err := storage.Dir()
	if err != nil || !storage.SamePath(resolved, targetDir) {
		t.Fatalf("storage.Dir() = %q, %v; want %q", resolved, err, targetDir)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, storage.DataDirConfigFile)); err != nil {
		t.Fatalf("expected bootstrap pointer file in default dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, storage.DataDirConfigFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("bootstrap pointer file must not be copied into target dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "scripts", "util.js")); err != nil {
		t.Fatalf("expected scripts/util.js migrated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "globals.json")); err != nil {
		t.Fatalf("expected globals.json migrated: %v", err)
	}

	// Verify active services now read/write the new directory.
	if _, ok := h.App.Svc.Collections.Get(col.ID); !ok {
		t.Fatal("migrated collection missing from reloaded service")
	}
	if h.App.Svc.Settings.Get().HistoryLimit != 200 {
		t.Fatalf("migrated HistoryLimit = %d, want 200", h.App.Svc.Settings.Get().HistoryLimit)
	}
	newCol, err := h.App.Svc.Collections.Create("Created After Migrate")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "collections", newCol.ID+".json")); err != nil {
		t.Fatalf("new collection not written to targetDir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, "collections", newCol.ID+".json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new collection unexpectedly written to old defaultDir: %v", err)
	}

	// Verify UI updated with custom badge and new path.
	h.pump()
	if !h.shows(h.App.S.Settings.DataDirCustomBadge) {
		t.Fatal("custom data directory badge not shown")
	}
	if !settingsShowsWrapped(h, targetDir) {
		t.Fatalf("new data directory %q not displayed", targetDir)
	}
}

func TestSettingsDataDirMigrateAndRemoveOld(t *testing.T) {
	defaultDir := isolateUserConfigDir(t)
	h := newDiskHarness(t, defaultDir)

	if _, err := h.Svc.Collections.Create("Cleanup Col"); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(defaultDir, "notes.txt")
	if err := os.WriteFile(unrelated, []byte("user note"), 0o600); err != nil {
		t.Fatal(err)
	}

	targetDir := filepath.Join(t.TempDir(), "RevaCleanTarget")
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	h.click(h.App.S.Settings.ChangeFolder)
	h.App.settings.dataDir.target = targetDir
	h.pump()
	h.click(h.App.S.Settings.DataDirRemoveOld)
	if !h.App.settings.dataDir.removeOld {
		t.Fatal("removeOld checkbox was not checked")
	}

	h.click(h.App.S.Settings.DataDirApplyMigrate)
	h.waitFor("migrate and cleanup", func() bool {
		return !h.App.settings.dataDir.running && !h.App.settings.dataDir.open
	})

	if _, err := os.Stat(filepath.Join(defaultDir, "collections")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old collections removed from defaultDir, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, storage.DataDirConfigFile)); err != nil {
		t.Fatalf("expected data-dir.json preserved in defaultDir: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("expected unrelated user file preserved in defaultDir: %v", err)
	}
	if cols := h.App.Svc.Collections.List(); len(cols) != 1 || cols[0].Name != "Cleanup Col" {
		t.Fatalf("migrated collections = %+v", cols)
	}
}

func TestSettingsDataDirSwitchOnlyAndResetDefault(t *testing.T) {
	defaultDir := isolateUserConfigDir(t)
	otherDir := filepath.Join(t.TempDir(), "ExistingWorkspace")

	// Seed defaultDir with light theme and "DefaultCol".
	h := newDiskHarness(t, defaultDir)
	if _, err := h.Svc.Collections.Create("DefaultCol"); err != nil {
		t.Fatal(err)
	}

	// Seed otherDir separately with dark theme and "OtherCol".
	otherStore, err := store.Open(otherDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := otherStore.Collections().Create("OtherCol"); err != nil {
		t.Fatal(err)
	}
	otherSettings := model.DefaultSettings()
	otherSettings.Theme = "dark"
	if err := otherStore.Settings().Save(otherSettings); err != nil {
		t.Fatal(err)
	}

	// Open Change dialog and switch (without migrating) to otherDir.
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	h.click(h.App.S.Settings.ChangeFolder)
	h.App.settings.dataDir.target = otherDir
	h.pump()
	h.click(h.App.S.Settings.DataDirModeSwitch)
	h.pump()
	if !settingsShowsWrapped(h, h.App.S.Settings.DataDirHintExisting) {
		t.Fatal("expected existing-data hint in switch mode")
	}
	h.click(h.App.S.Settings.DataDirApplySwitch)
	h.waitFor("switch to otherDir", func() bool {
		return !h.App.settings.dataDir.running && !h.App.settings.dataDir.open
	})

	cols := h.App.Svc.Collections.List()
	if len(cols) != 1 || cols[0].Name != "OtherCol" {
		t.Fatalf("collections after switch = %+v, want [OtherCol]", cols)
	}
	if !h.App.Dark() {
		t.Fatal("expected dark theme from otherDir settings after switch")
	}

	// Now use "Use default" inside the dialog to switch back to defaultDir.
	h.click(h.App.S.Settings.ChangeFolder)
	h.click(h.App.S.Settings.DataDirUseDefault)
	h.click(h.App.S.Settings.DataDirModeSwitch)
	h.click(h.App.S.Settings.DataDirApplySwitch)
	h.waitFor("switch back to default", func() bool {
		return !h.App.settings.dataDir.running && !h.App.settings.dataDir.open
	})

	if !storage.SamePath(h.App.settings.dir, defaultDir) {
		t.Fatalf("dir after reset = %q, want %q", h.App.settings.dir, defaultDir)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, storage.DataDirConfigFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s removed after reset, err=%v", storage.DataDirConfigFile, err)
	}
	cols = h.App.Svc.Collections.List()
	if len(cols) != 1 || cols[0].Name != "DefaultCol" {
		t.Fatalf("collections after reset = %+v, want [DefaultCol]", cols)
	}
	if h.App.Dark() {
		t.Fatal("expected light theme restored from defaultDir")
	}
}

func TestSettingsDataDirValidationAndInUseErrors(t *testing.T) {
	defaultDir := isolateUserConfigDir(t)
	h := newDiskHarness(t, defaultDir)

	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	h.click(h.App.S.Settings.ChangeFolder)

	// Same directory rejected.
	h.App.settings.dataDir.target = defaultDir
	collectionsPaint(h)
	h.click(h.App.S.Settings.DataDirApplyMigrate)
	if h.App.settings.dataDir.errorText != h.App.S.Settings.DataDirErrSame {
		t.Fatalf("same dir error = %q, want %q", h.App.settings.dataDir.errorText, h.App.S.Settings.DataDirErrSame)
	}

	// Nested directory rejected.
	h.App.settings.dataDir.target = filepath.Join(defaultDir, "sub")
	collectionsPaint(h)
	h.click(h.App.S.Settings.DataDirApplyMigrate)
	if h.App.settings.dataDir.errorText != h.App.S.Settings.DataDirErrNested {
		t.Fatalf("nested dir error = %q, want %q", h.App.settings.dataDir.errorText, h.App.S.Settings.DataDirErrNested)
	}

	// Target locked by another instance fails cleanly without copying files.
	busyDir := filepath.Join(t.TempDir(), "BusyTarget")
	h.App.ConfigureDataDirLock(func(string) (func(), func(), error) {
		return nil, nil, singleinstance.ErrAlreadyRunning
	})
	h.App.settings.dataDir.target = busyDir
	collectionsPaint(h)
	h.click(h.App.S.Settings.DataDirApplyMigrate)
	h.waitFor("in-use error", func() bool {
		return !h.App.settings.dataDir.running && h.App.settings.dataDir.errorText != ""
	})
	if h.App.settings.dataDir.errorText != h.App.S.Settings.DataDirErrInUse {
		t.Fatalf("in-use error = %q, want %q", h.App.settings.dataDir.errorText, h.App.S.Settings.DataDirErrInUse)
	}
	if _, err := os.Stat(busyDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("busy target dir should not have been created: %v", err)
	}
}

func TestSettingsDataDirEnvOverrideDisablesChange(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(storage.EnvHome, dir)
	h := newHarness(t)
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)

	if !settingsShowsWrapped(h, h.App.S.Settings.DataDirEnvOverride) {
		t.Fatal("env override explanation is not shown")
	}
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Settings.ChangeFolder {
			t.Fatal("ChangeFolder button must not be shown when REVA_HOME is set")
		}
	}
}

func TestSettingsDataDirLayoutClean(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, themeName := range []string{"light", "dark"} {
			t.Run(lang+"/"+themeName, func(t *testing.T) {
				defaultDir := isolateUserConfigDir(t)
				st := model.DefaultSettings()
				st.Language = lang
				st.Theme = themeName
				if err := storage.WriteJSON(filepath.Join(defaultDir, "settings.json"), st); err != nil {
					t.Fatal(err)
				}
				h := newDiskHarness(t, defaultDir)

				h.click(h.App.S.Settings.Title)
				h.click(h.App.S.Settings.Data)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("data settings page layout problems: %+v", problems)
				}

				h.click(h.App.S.Settings.ChangeFolder)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("change data dir modal layout problems (migrate): %+v", problems)
				}

				// Switch mode + populated target inspection banner.
				existingDir := filepath.Join(t.TempDir(), "Existing")
				if _, err := store.Open(existingDir); err != nil {
					t.Fatal(err)
				}
				if err := storage.WriteJSON(filepath.Join(existingDir, "settings.json"), model.DefaultSettings()); err != nil {
					t.Fatal(err)
				}
				h.App.settings.dataDir.target = existingDir
				h.pump()
				filterTextFieldScroll := func(problems []headless.LayoutProblem) []headless.LayoutProblem {
					var kept []headless.LayoutProblem
					for _, p := range problems {
						// Single-line TextField naturally scrolls horizontally for very long temp paths.
						if p.Kind == "clipped" && p.Text == existingDir {
							continue
						}
						kept = append(kept, p)
					}
					return kept
				}
				if problems := filterTextFieldScroll(headless.CheckLayout(h.D.Snapshot())); len(problems) > 0 {
					t.Fatalf("change data dir modal layout problems (overwrite warning): %+v", problems)
				}

				h.click(h.App.S.Settings.DataDirModeSwitch)
				if problems := filterTextFieldScroll(headless.CheckLayout(h.D.Snapshot())); len(problems) > 0 {
					t.Fatalf("change data dir modal layout problems (switch): %+v", problems)
				}
				h.click(h.App.S.Settings.Cancel)

				// Also verify wide Appearance overview where data() renders in a half-width column.
				if err := h.D.Resize(1440, 900); err != nil {
					t.Fatal(err)
				}
				h.click(h.App.S.Settings.Appearance)
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("wide settings overview layout problems: %+v", problems)
				}
			})
		}
	}
}
