package model

// ShortcutSettings stores overrides only. Keeping it a value lets settings
// copies and snapshot comparisons include the bindings without sharing state.
type ShortcutSettings struct {
	Send        ShortcutBinding `json:"send,omitzero"`
	Save        ShortcutBinding `json:"save,omitzero"`
	NewTab      ShortcutBinding `json:"newTab,omitzero"`
	CloseTab    ShortcutBinding `json:"closeTab,omitzero"`
	ReopenTab   ShortcutBinding `json:"reopenTab,omitzero"`
	NextTab     ShortcutBinding `json:"nextTab,omitzero"`
	PreviousTab ShortcutBinding `json:"previousTab,omitzero"`
	Search      ShortcutBinding `json:"search,omitzero"`
	Find        ShortcutBinding `json:"find,omitzero"`
	Settings    ShortcutBinding `json:"settings,omitzero"`
}

// ShortcutBinding uses the platform's primary modifier when Primary is set
// (Command on macOS and Control elsewhere), and physical Control otherwise.
// An empty Key inherits the application's default for that action.
type ShortcutBinding struct {
	Key     string `json:"key"`
	Primary bool   `json:"primary,omitempty"`
	Alt     bool   `json:"alt,omitempty"`
	Shift   bool   `json:"shift,omitempty"`
}
