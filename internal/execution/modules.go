package execution

import (
	"errors"
	"net/url"
	"strings"

	"github.com/runbrick/reva/internal/model"
)

var ErrModuleURL = errors.New("missing or invalid module base URL")

// ModulePrefix is shared by manual sends, runners, cURL and schema requests.
func ModulePrefix(settings model.Settings, col model.Collection, req model.Request, env string) string {
	if settings.DisableModuleURLs || !IsModulePath(req.URL) {
		return ""
	}
	return col.ModulePrefix(req, env)
}

func IsModulePath(raw string) bool { return strings.HasPrefix(strings.TrimSpace(raw), "/") }

func ValidModuleURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && !strings.ContainsAny(u.Host, "{}")
}

// JoinModuleURL preserves escaped paths, query order and any base path.
func JoinModuleURL(prefix, raw string) (string, error) {
	if !IsModulePath(raw) {
		return raw, nil
	}
	raw = strings.TrimSpace(raw)
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || strings.ContainsAny(prefix, "?#") || strings.HasPrefix(raw, "//") {
		return "", ErrModuleURL
	}
	return strings.TrimRight(prefix, "/") + raw, nil
}
