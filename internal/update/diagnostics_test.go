package update

import (
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestDiagnosticsFromBuildInfo(t *testing.T) {
	info := &debug.BuildInfo{
		GoVersion: "go1.26.0",
		Deps: []*debug.Module{
			{Path: "github.com/robertkrimen/otto", Version: "v0.5.1"},
			{Path: vivaModulePath, Version: "v0.6.7"},
		},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "cbe22619abe05a6ddbd435fc3a43f48242d9513c"},
			{Key: "vcs.modified", Value: "false"},
		},
	}

	got := diagnosticsFrom("0.14.0", "", "windows/amd64", "go1.25.0", info)
	want := Diagnostics{
		Version:  "0.14.0",
		Commit:   "cbe22619abe05a6ddbd435fc3a43f48242d9513c",
		Platform: "windows/amd64",
		Go:       "go1.26.0",
		Viva:     "v0.6.7",
	}
	if got != want {
		t.Fatalf("diagnostics = %+v, want %+v", got, want)
	}
	if s := got.VersionSummary(); s != "0.14.0 · windows/amd64" {
		t.Fatalf("VersionSummary = %q", s)
	}
	if s := got.RuntimeSummary(); s != "go1.26.0 · Viva v0.6.7" {
		t.Fatalf("RuntimeSummary = %q", s)
	}
	if s := got.CommitLine(); s != "Commit: cbe22619abe05a6ddbd435fc3a43f48242d9513c" {
		t.Fatalf("CommitLine = %q", s)
	}
	wantReport := strings.Join([]string{
		"Reva: 0.14.0",
		"Commit: cbe22619abe05a6ddbd435fc3a43f48242d9513c",
		"Platform: windows/amd64",
		"Go: go1.26.0",
		"Viva: v0.6.7",
	}, "\n")
	if report := got.Report(); report != wantReport {
		t.Fatalf("Report =\n%s\nwant:\n%s", report, wantReport)
	}
}

func TestDiagnosticsModifiedDirtyAndReplaceAndFallback(t *testing.T) {
	t.Run("modified vcs and replaced viva", func(t *testing.T) {
		info := &debug.BuildInfo{
			GoVersion: "go1.26.0",
			Deps: []*debug.Module{
				{
					Path:    vivaModulePath,
					Version: "v0.6.0",
					Replace: &debug.Module{
						Path:    vivaModulePath,
						Version: "v0.6.1-0.20261130071236-2656d8cad269",
					},
				},
			},
			Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "abcdef1234567890"},
				{Key: "vcs.modified", Value: "true"},
			},
		}
		got := diagnosticsFrom("0.14.0", "", "darwin/arm64", "go1.26.0", info)
		if got.Commit != "abcdef1234567890-dirty" {
			t.Fatalf("Commit = %q, want dirty suffix", got.Commit)
		}
		if got.Viva != "v0.6.1-0.20261130071236-2656d8cad269" {
			t.Fatalf("Viva = %q, want replaced version", got.Viva)
		}
	})

	t.Run("override commit takes precedence", func(t *testing.T) {
		info := &debug.BuildInfo{
			Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "ignored"},
				{Key: "vcs.modified", Value: "true"},
			},
		}
		got := diagnosticsFrom("0.14.0", "11223344", "linux/amd64", "go1.26.0", info)
		if got.Commit != "11223344" {
			t.Fatalf("Commit = %q, want override 11223344", got.Commit)
		}
	})

	t.Run("nil build info falls back cleanly", func(t *testing.T) {
		got := diagnosticsFrom("", "", "", "", nil)
		want := Diagnostics{
			Version:  unknownValue,
			Commit:   unknownValue,
			Platform: unknownValue,
			Go:       unknownValue,
			Viva:     unknownValue,
		}
		if got != want {
			t.Fatalf("diagnostics = %+v, want %+v", got, want)
		}
	})
}

func TestReadDiagnosticsPopulatesRuntimeFields(t *testing.T) {
	got := ReadDiagnostics()
	if got.Version != Current {
		t.Fatalf("Version = %q, want %q", got.Version, Current)
	}
	wantPlatform := runtime.GOOS + "/" + runtime.GOARCH
	if got.Platform != wantPlatform {
		t.Fatalf("Platform = %q, want %q", got.Platform, wantPlatform)
	}
	if !strings.HasPrefix(got.Go, "go") {
		t.Fatalf("Go = %q, want go* version", got.Go)
	}
	if got.Commit == "" {
		t.Fatal("Commit must not be empty")
	}
	if got.Viva == "" {
		t.Fatal("Viva must not be empty")
	}
}
