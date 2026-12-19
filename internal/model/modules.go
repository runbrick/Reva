package model

import "strings"

const DefaultModule = "default"

type ModuleURL struct {
	EnvironmentID string `json:"environmentId"`
	ModuleID      string `json:"moduleId"`
	URL           string `json:"url"`
}

func (c Collection) RequestModule(req Request) string {
	if req.ModuleID != "" {
		return req.ModuleID
	}
	for _, item := range c.Items {
		if item.ModuleID != "" && FindItem(item.Items, req.ID) != nil {
			return item.ModuleID
		}
	}
	return DefaultModule
}

func (c Collection) ModulePrefix(req Request, env string) string {
	if c.EnvironmentScope == nil || env == "" {
		return ""
	}
	id := c.RequestModule(req)
	if id != DefaultModule {
		found := false
		for _, item := range c.Items {
			if item.ModuleID == id && item.Type == ItemFolder {
				found = true
				break
			}
		}
		if !found {
			return ""
		}
	}
	return strings.TrimSpace(c.EnvironmentScope.Prefix(env, id))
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
