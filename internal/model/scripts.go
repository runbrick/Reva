package model

import "slices"

// Script is one ordered JavaScript operation for a request or collection.
// Enabled controls whether Source participates in a send. ID is stable so UI
// editor state can follow a script when the list is reordered.
type Script struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Enabled bool   `json:"enabled"`
	Source  string `json:"source,omitempty"`
}

func scriptList(items []Script, legacy, legacyID string) []Script {
	if len(items) != 0 {
		out := slices.Clone(items)
		// Code written against the legacy field may still edit it after a
		// request has been materialized in the UI. Keep that edit visible in
		// the first enabled item while the new list remains authoritative for
		// normal saves and execution.
		if legacy != "" && legacy != firstEnabledSource(out) {
			for i := range out {
				if out[i].Enabled {
					out[i].Source = legacy
					break
				}
			}
		}
		return out
	}
	if legacy == "" {
		return nil
	}
	return []Script{{ID: legacyID, Enabled: true, Source: legacy}}
}

// PreScriptList returns the configured request-before-send scripts. Old files
// with only PreScript are exposed as one enabled script.
func (r Request) PreScriptList() []Script {
	return scriptList(r.PreScripts, r.PreScript, "legacy-pre")
}

// TestScriptList returns the configured request-after-response scripts. Old
// files with only TestScript are exposed as one enabled script.
func (r Request) TestScriptList() []Script {
	return scriptList(r.TestScripts, r.TestScript, "legacy-test")
}

// PreScriptList returns the configured collection-before-send scripts.
func (c Collection) PreScriptList() []Script {
	return scriptList(c.PreScripts, c.PreScript, "legacy-collection-pre")
}

// TestScriptList returns the configured collection-after-response scripts.
func (c Collection) TestScriptList() []Script {
	return scriptList(c.TestScripts, c.TestScript, "legacy-collection-test")
}

// NormalizeScripts materializes legacy fields into lists. SetPreScripts and
// SetTestScripts keep the legacy mirrors updated when the lists are saved.
func (r *Request) NormalizeScripts() {
	if r == nil {
		return
	}
	if len(r.PreScripts) == 0 {
		r.PreScripts = r.PreScriptList()
	}
	if len(r.TestScripts) == 0 {
		r.TestScripts = r.TestScriptList()
	}
}

// SetPreScripts stores the list and mirrors its first enabled source into the
// legacy field for older readers. New readers execute the list.
func (r *Request) SetPreScripts(items []Script) {
	if r == nil {
		return
	}
	r.PreScripts = slices.Clone(items)
	r.PreScript = firstEnabledSource(items)
}

// SetTestScripts stores the list and mirrors its first enabled source into the
// legacy field for older readers.
func (r *Request) SetTestScripts(items []Script) {
	if r == nil {
		return
	}
	r.TestScripts = slices.Clone(items)
	r.TestScript = firstEnabledSource(items)
}

// NormalizeScripts materializes legacy collection fields into lists.
func (c *Collection) NormalizeScripts() {
	if c == nil {
		return
	}
	if len(c.PreScripts) == 0 {
		c.PreScripts = c.PreScriptList()
	}
	if len(c.TestScripts) == 0 {
		c.TestScripts = c.TestScriptList()
	}
}

// SetPreScripts stores collection before-send scripts and keeps the legacy
// field readable by older Reva versions.
func (c *Collection) SetPreScripts(items []Script) {
	if c == nil {
		return
	}
	c.PreScripts = slices.Clone(items)
	c.PreScript = firstEnabledSource(items)
}

// SetTestScripts stores collection after-response scripts and keeps the legacy
// field readable by older Reva versions.
func (c *Collection) SetTestScripts(items []Script) {
	if c == nil {
		return
	}
	c.TestScripts = slices.Clone(items)
	c.TestScript = firstEnabledSource(items)
}

func firstEnabledSource(items []Script) string {
	for _, item := range items {
		if item.Enabled && item.Source != "" {
			return item.Source
		}
	}
	return ""
}
