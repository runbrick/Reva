package update

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

const (
	vivaModulePath = "github.com/vivaui/viva"
	unknownValue   = "unknown"
)

// buildCommit may be set at link time with
// -ldflags "-X github.com/runbrick/reva/internal/update.buildCommit=<sha>".
// When empty, ReadDiagnostics reads vcs.revision from runtime/debug.BuildInfo.
var buildCommit string

// Diagnostics holds build and runtime metadata displayed in Settings > About
// and copied for troubleshooting reports.
type Diagnostics struct {
	Version  string
	Commit   string
	Platform string
	Go       string
	Viva     string
}

// ReadDiagnostics returns build and runtime diagnostics for the running binary.
func ReadDiagnostics() Diagnostics {
	info, _ := debug.ReadBuildInfo()
	return diagnosticsFrom(Current, buildCommit, runtime.GOOS+"/"+runtime.GOARCH, runtime.Version(), info)
}

func diagnosticsFrom(version, overrideCommit, platform, goVersion string, info *debug.BuildInfo) Diagnostics {
	d := Diagnostics{
		Version:  strings.TrimSpace(version),
		Commit:   strings.TrimSpace(overrideCommit),
		Platform: strings.TrimSpace(platform),
		Go:       strings.TrimSpace(goVersion),
		Viva:     unknownValue,
	}
	if d.Version == "" {
		d.Version = unknownValue
	}
	if d.Platform == "" {
		d.Platform = unknownValue
	}
	var modified bool
	if info != nil {
		if v := strings.TrimSpace(info.GoVersion); v != "" {
			d.Go = v
		}
		if d.Commit == "" {
			for _, setting := range info.Settings {
				switch setting.Key {
				case "vcs.revision":
					d.Commit = strings.TrimSpace(setting.Value)
				case "vcs.modified":
					modified = setting.Value == "true"
				}
			}
		}
		for _, dep := range info.Deps {
			if dep == nil || dep.Path != vivaModulePath {
				continue
			}
			if dep.Replace != nil {
				if v := strings.TrimSpace(dep.Replace.Version); v != "" {
					d.Viva = v
				} else if p := strings.TrimSpace(dep.Replace.Path); p != "" {
					d.Viva = p
				}
			} else if v := strings.TrimSpace(dep.Version); v != "" {
				d.Viva = v
			}
			break
		}
	}
	if d.Go == "" {
		d.Go = unknownValue
	}
	if d.Commit == "" {
		d.Commit = unknownValue
	} else if modified {
		d.Commit += "-dirty"
	}
	return d
}

// VersionSummary formats the version and target platform for the About card.
func (d Diagnostics) VersionSummary() string {
	return d.Version + " · " + d.Platform
}

// RuntimeSummary formats the Go toolchain and Viva versions for the About card.
func (d Diagnostics) RuntimeSummary() string {
	return d.Go + " · Viva " + d.Viva
}

// CommitLine formats the commit line shown in the About card.
func (d Diagnostics) CommitLine() string {
	return "Commit: " + d.Commit
}

// Report formats the multi-line plain-text diagnostic summary for the clipboard.
func (d Diagnostics) Report() string {
	return fmt.Sprintf(
		"Reva: %s\nCommit: %s\nPlatform: %s\nGo: %s\nViva: %s",
		d.Version,
		d.Commit,
		d.Platform,
		d.Go,
		d.Viva,
	)
}
