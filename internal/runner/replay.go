package runner

import (
	"strings"
	"unicode"
)

const (
	ReplayDataDir  = "<DATA_DIR>"
	ReplayDataFile = "<DATA_FILE>"
)

// ReplayOptions describes the CLI flags for a desktop run. Paths and execution
// values are deliberately absent.
type ReplayOptions struct {
	CollectionID, FolderID, EnvironmentID string
	CustomDataDir, HasDataFile            bool
	StopOnFailure, UseCookieSession       bool
}

// Command returns a template for a POSIX shell or PowerShell. Invalid selection
// IDs produce an empty command so a narrower selection cannot be lost.
func (o ReplayOptions) Command(powerShell bool) string {
	if o.CollectionID == "" {
		return ""
	}
	args := []string{"reva-run"}
	for _, selection := range []struct{ flag, id string }{
		{"--collection", o.CollectionID}, {"--folder", o.FolderID}, {"--environment", o.EnvironmentID},
	} {
		if selection.id == "" {
			continue
		}
		if !validReplayID(selection.id) {
			return ""
		}
		args = append(args, selection.flag, quoteReplayArg(selection.id, powerShell))
	}
	if o.CustomDataDir {
		args = append(args, "--data-dir", quoteReplayArg(ReplayDataDir, powerShell))
	}
	if o.HasDataFile {
		args = append(args, "--data-file", quoteReplayArg(ReplayDataFile, powerShell))
	}
	if o.StopOnFailure {
		args = append(args, "--stop-on-failure")
	}
	if o.UseCookieSession {
		args = append(args, "--cookie-session")
	}
	return strings.Join(args, " ")
}

func validReplayID(id string) bool {
	if id == "." || id == ".." || strings.ContainsAny(id, `/\:<>"|?*`) ||
		strings.HasSuffix(id, ".") || strings.HasSuffix(id, " ") ||
		strings.ContainsFunc(id, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return false
	}
	base := strings.ToUpper(strings.SplitN(id, ".", 2)[0])
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return false
	}
	return !(len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) &&
		base[3] >= '1' && base[3] <= '9')
}

func quoteReplayArg(value string, powerShell bool) string {
	if strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '-' || r == '_' || r == '.')
	}) < 0 {
		return value
	}
	if powerShell {
		return "'" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’").Replace(value) + "'"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
