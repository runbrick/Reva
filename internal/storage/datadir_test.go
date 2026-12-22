package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func isolateDefaultConfigDir(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv(EnvHome, "")
	switch runtime.GOOS {
	case "windows":
		t.Setenv("AppData", base)
	case "darwin":
		t.Setenv("HOME", base)
	default:
		t.Setenv("XDG_CONFIG_HOME", base)
	}
	dir, err := DefaultDir()
	if err != nil {
		t.Fatalf("DefaultDir: %v", err)
	}
	return dir
}

func TestCustomDirPersistenceAndReset(t *testing.T) {
	defaultDir := isolateDefaultConfigDir(t)

	got, err := ResolveDir()
	if err != nil || !SamePath(got, defaultDir) {
		t.Fatalf("ResolveDir() = %q, %v; want %q", got, err, defaultDir)
	}

	custom := filepath.Join(t.TempDir(), "custom-reva")
	if err := SetCustomDir(custom); err != nil {
		t.Fatalf("SetCustomDir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, DataDirConfigFile)); err != nil {
		t.Fatalf("expected %s in default dir: %v", DataDirConfigFile, err)
	}

	readCustom, err := CustomDir()
	if err != nil || !SamePath(readCustom, custom) {
		t.Fatalf("CustomDir() = %q, %v; want %q", readCustom, err, custom)
	}
	got, err = Dir()
	if err != nil || !SamePath(got, custom) {
		t.Fatalf("Dir() = %q, %v; want %q", got, err, custom)
	}

	// Setting back to defaultDir removes the bootstrap pointer file.
	if err := SetCustomDir(defaultDir); err != nil {
		t.Fatalf("SetCustomDir(defaultDir): %v", err)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, DataDirConfigFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s removed on reset, got err=%v", DataDirConfigFile, err)
	}
	got, err = ResolveDir()
	if err != nil || !SamePath(got, defaultDir) {
		t.Fatalf("ResolveDir() after reset = %q, %v; want %q", got, err, defaultDir)
	}
}

func TestEnvHomeOverridesCustomDir(t *testing.T) {
	isolateDefaultConfigDir(t)
	custom := filepath.Join(t.TempDir(), "custom")
	if err := SetCustomDir(custom); err != nil {
		t.Fatalf("SetCustomDir: %v", err)
	}

	envDir := filepath.Join(t.TempDir(), "env-home")
	t.Setenv(EnvHome, envDir)
	if !IsEnvOverridden() {
		t.Fatal("IsEnvOverridden() = false, want true")
	}
	got, err := ResolveDir()
	if err != nil || got != envDir {
		t.Fatalf("ResolveDir() = %q, %v; want %q", got, err, envDir)
	}
}

func TestValidateDataDirChange(t *testing.T) {
	isolateDefaultConfigDir(t)
	root := t.TempDir()
	src := filepath.Join(root, "current")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(root, "a-file")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		dst  string
		want error
	}{
		{"empty", "   ", ErrEmptyPath},
		{"relative", filepath.Join("rel", "dir"), ErrNotAbsolute},
		{"same", src, ErrSameDir},
		{"nested", filepath.Join(src, "child"), ErrNestedDir},
		{"parent", root, ErrParentDir},
		{"file", filePath, ErrNotDirectory},
		{"valid-new", filepath.Join(root, "next"), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateDataDirChange(src, tc.dst)
			if tc.want != nil {
				if !errors.Is(err, tc.want) {
					t.Fatalf("ValidateDataDirChange(%q, %q) err = %v, want %v", src, tc.dst, err, tc.want)
				}
				return
			}
			if err != nil || !SamePath(got, tc.dst) {
				t.Fatalf("ValidateDataDirChange(%q, %q) = %q, %v; want %q", src, tc.dst, got, err, tc.dst)
			}
		})
	}

	t.Run("env-override", func(t *testing.T) {
		t.Setenv(EnvHome, src)
		if _, err := ValidateDataDirChange(src, filepath.Join(root, "other")); !errors.Is(err, ErrEnvOverride) {
			t.Fatalf("want ErrEnvOverride, got %v", err)
		}
	})
}

func TestMigrateDataAndRemoveOldData(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	if err := os.MkdirAll(filepath.Join(src, "collections"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "environments"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "scripts", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, HistoryResponsesDir), 0o755); err != nil {
		t.Fatal(err)
	}

	write := func(rel, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, rel), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("settings.json", `{"version":1,"theme":"dark"}`)
	write("history.json", `[]`)
	response := filepath.Join(HistoryResponsesDir, "5f095253020e60ed.json")
	write(response, `{"statusCode":200,"body":"b2s="}`)
	write("globals.json", `{"version":1,"variables":[]}`)
	write("mock_servers.json", `{"version":1,"servers":[]}`)
	write("sync-config.json", `{"provider":"webdav"}`)
	write(filepath.Join("collections", "c1.json"), `{"id":"c1"}`)
	write(filepath.Join("collections", ".c1.json.123.tmp"), `temp`)
	write(filepath.Join("environments", "e1.json"), `{"id":"e1"}`)
	write(filepath.Join("scripts", "lib", "helper.js"), `module.exports = 42;`)
	write(DataDirConfigFile, `{"version":1,"dataDir":"should-not-copy"}`)
	write("unrelated.txt", `keep me untouched`)

	if err := MigrateData(src, dst); err != nil {
		t.Fatalf("MigrateData: %v", err)
	}

	for _, rel := range []string{
		"settings.json",
		"history.json",
		response,
		"globals.json",
		"mock_servers.json",
		"sync-config.json",
		filepath.Join("collections", "c1.json"),
		filepath.Join("environments", "e1.json"),
		filepath.Join("scripts", "lib", "helper.js"),
	} {
		srcBytes, err := os.ReadFile(filepath.Join(src, rel))
		if err != nil {
			t.Fatalf("read src %s: %v", rel, err)
		}
		dstBytes, err := os.ReadFile(filepath.Join(dst, rel))
		if err != nil {
			t.Fatalf("read dst %s: %v", rel, err)
		}
		if string(dstBytes) != string(srcBytes) {
			t.Fatalf("dst %s = %q, want %q", rel, dstBytes, srcBytes)
		}
	}

	for _, skipped := range []string{
		DataDirConfigFile,
		"unrelated.txt",
		filepath.Join("collections", ".c1.json.123.tmp"),
	} {
		if _, err := os.Stat(filepath.Join(dst, skipped)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s NOT to be copied to dst, err=%v", skipped, err)
		}
	}

	if err := RemoveOldData(src); err != nil {
		t.Fatalf("RemoveOldData: %v", err)
	}
	for _, removed := range []string{"settings.json", "history.json", "collections", "environments", "scripts", HistoryResponsesDir} {
		if _, err := os.Stat(filepath.Join(src, removed)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s removed from src, err=%v", removed, err)
		}
	}
	for _, preserved := range []string{DataDirConfigFile, "unrelated.txt"} {
		if _, err := os.Stat(filepath.Join(src, preserved)); err != nil {
			t.Fatalf("expected %s preserved in src, err=%v", preserved, err)
		}
	}
}

func TestInspectDir(t *testing.T) {
	root := t.TempDir()

	missing := InspectDir(filepath.Join(root, "missing"))
	if missing.Exists || missing.IsDir || missing.HasRevaData {
		t.Fatalf("missing dir status = %+v", missing)
	}

	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := InspectDir(file); !st.Exists || !st.IsFile || st.IsDir {
		t.Fatalf("file status = %+v", st)
	}

	emptyDir := filepath.Join(root, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if st := InspectDir(emptyDir); !st.Exists || !st.IsDir || !st.Empty || st.HasRevaData {
		t.Fatalf("empty dir status = %+v", st)
	}

	// Only data-dir.json should still count as having no Reva user data.
	if err := os.WriteFile(filepath.Join(emptyDir, DataDirConfigFile), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := InspectDir(emptyDir); st.HasRevaData || !st.Empty {
		t.Fatalf("pointer-only dir status = %+v", st)
	}

	// Adding a collection marks HasRevaData = true.
	if err := os.MkdirAll(filepath.Join(emptyDir, "collections"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(emptyDir, "collections", "a.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := InspectDir(emptyDir); !st.HasRevaData || st.Empty {
		t.Fatalf("populated dir status = %+v", st)
	}
}
