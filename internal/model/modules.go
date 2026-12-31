package model

import "strings"

const DefaultModule = "default"

type ModuleURL struct {
	EnvironmentID string `json:"environmentId"`
	ModuleID      string `json:"moduleId"`
	URL           string `json:"url"`
}

// RequestModule is the module whose folder holds the request, or DefaultModule.
func (c Collection) RequestModule(req Request) string {
	for _, item := range c.Items {
		if item.ModuleID != "" && item.Type == ItemFolder && FindItem(item.Items, req.ID) != nil {
			return item.ModuleID
		}
	}
	return DefaultModule
}

// ModulePrefix is the base URL of the request's module in env. A module without
// its own URL uses the default module's.
func (c Collection) ModulePrefix(req Request, env string) string {
	if c.EnvironmentScope == nil || env == "" {
		return ""
	}
	if prefix := strings.TrimSpace(c.EnvironmentScope.Prefix(env, c.RequestModule(req))); prefix != "" {
		return prefix
	}
	return strings.TrimSpace(c.EnvironmentScope.Prefix(env, DefaultModule))
}

// Prefix returns the stored text, including whitespace while editing.
func (s *CollectionEnvironmentScope) Prefix(env, id string) string {
	for _, row := range s.ModuleURLs {
		if row.EnvironmentID == env && row.ModuleID == id {
			return row.URL
		}
	}
	return ""
}
