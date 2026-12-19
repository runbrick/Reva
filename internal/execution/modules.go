package execution

import (
	"errors"
	"net/url"
	"strings"
)

var ErrModuleURL = errors.New("missing or invalid module base URL")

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
