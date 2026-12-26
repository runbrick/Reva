package gui

import (
	"strings"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

type shortcutAction uint8

const (
	noShortcut shortcutAction = iota
	shortcutSend
	shortcutSave
	shortcutNewTab
	shortcutCloseTab
	shortcutReopenTab
	shortcutNextTab
	shortcutPreviousTab
	shortcutSearch
	shortcutFind
	shortcutSettings
	shortcutCount
)

var shortcutDefaults = [shortcutCount]model.ShortcutBinding{
	shortcutSend:        {Key: "enter", Primary: true},
	shortcutSave:        {Key: "s", Primary: true},
	shortcutNewTab:      {Key: "t", Primary: true},
	shortcutCloseTab:    {Key: "w", Primary: true},
	shortcutReopenTab:   {Key: "t", Primary: true, Shift: true},
	shortcutNextTab:     {Key: "tab"},
	shortcutPreviousTab: {Key: "tab", Shift: true},
	shortcutSearch:      {Key: "k", Primary: true},
	shortcutFind:        {Key: "f", Primary: true},
	shortcutSettings:    {Key: ",", Primary: true},
}

func shortcutFields(s *model.ShortcutSettings) [shortcutCount]*model.ShortcutBinding {
	return [shortcutCount]*model.ShortcutBinding{
		shortcutSend: &s.Send, shortcutSave: &s.Save,
		shortcutNewTab: &s.NewTab, shortcutCloseTab: &s.CloseTab, shortcutReopenTab: &s.ReopenTab,
		shortcutNextTab: &s.NextTab, shortcutPreviousTab: &s.PreviousTab,
		shortcutSearch: &s.Search, shortcutFind: &s.Find, shortcutSettings: &s.Settings,
	}
}

type resolvedShortcut struct {
	chord keymap.Chord
	key   string
	label string
}

type shortcutTable [shortcutCount]resolvedShortcut

var shortcutLabelReplacer = strings.NewReplacer("Cmd+", "⌘ ", "Ctrl+", "Ctrl ", "Alt+", "Alt ", "Shift+", "Shift ")

func resolveShortcut(binding model.ShortcutBinding, mac bool) resolvedShortcut {
	modifiers := gfx.ModifierControl
	if binding.Primary && mac {
		modifiers = gfx.ModifierMeta
	}
	if binding.Alt {
		modifiers |= gfx.ModifierAlt
	}
	if binding.Shift {
		modifiers |= gfx.ModifierShift
	}
	chord, ok := keymap.Parse(modifiers, binding.Key)
	if !ok || !allowedShortcut(chord, mac) {
		return resolvedShortcut{}
	}
	return resolvedShortcut{chord: chord, key: chord.Name(), label: shortcutLabelReplacer.Replace(chord.Label())}
}

// Keep editing/navigation keys and Reva's editor-only shortcuts available to
// their original controls. Require a modifier so typing and focus traversal
// stay independent of the application bindings.
func allowedShortcut(chord keymap.Chord, mac bool) bool {
	modifiers := chord.Modifiers
	if chord.IsMouse() || modifiers&(gfx.ModifierControl|gfx.ModifierMeta) == 0 {
		return false
	}
	if chord.Key == gfx.KeyTab {
		return modifiers&^gfx.ModifierShift == gfx.ModifierControl
	}
	if chord.Key == gfx.KeyEnter || chord.Key >= gfx.KeyF1 && chord.Key <= gfx.KeyF12 {
		return true
	}
	if chord.Char <= ' ' {
		return false
	}
	base := modifiers &^ gfx.ModifierShift
	if mac && base == gfx.ModifierControl {
		return false // AppKit uses Control+letter for editor commands.
	}
	if base == gfx.ModifierControl || base == gfx.ModifierMeta {
		switch chord.Char {
		case 'a', 'c', 'v', 'x', 'y', 'z':
			return false
		case 'j':
			return modifiers&gfx.ModifierShift != 0 // variable completion
		case '/':
			return base != gfx.ModifierControl || modifiers&gfx.ModifierShift != 0 // toggle JSON comment
		case 'h', 'm', 'q':
			return !mac || base != gfx.ModifierMeta // native window/application commands
		}
	}
	return true
}

func (table shortcutTable) conflict(action shortcutAction, chord keymap.Chord) shortcutAction {
	for other := shortcutSend; other < shortcutCount; other++ {
		if other != action && table[other].chord == chord {
			return other
		}
	}
	return noShortcut
}

func resolveShortcuts(overrides model.ShortcutSettings, mac bool) shortcutTable {
	fields := shortcutFields(&overrides)
	var defaults, table shortcutTable
	for action := shortcutSend; action < shortcutCount; action++ {
		defaults[action] = resolveShortcut(shortcutDefaults[action], mac)
		table[action] = resolveShortcut(*fields[action], mac)
		if table[action].key == "" {
			table[action] = defaults[action]
		}
	}
	// If a hand-edited or cross-platform file has collisions, fall back to
	// defaults. Restoring a default can expose another collision, so repeat
	// until the table settles. Every pass removes at least one override.
	for {
		previous := table
		for action := shortcutSend; action < shortcutCount; action++ {
			if table[action] != defaults[action] && previous.conflict(action, previous[action].chord) != noShortcut {
				table[action] = defaults[action]
			}
		}
		if previous == table {
			return table
		}
	}
}

type appShortcuts struct {
	overrides model.ShortcutSettings
	table     shortcutTable
	platform  string
}

func (a *App) applyShortcuts(overrides model.ShortcutSettings) {
	a.shortcuts = appShortcuts{
		overrides: overrides,
		table:     resolveShortcuts(overrides, a.Platform == "darwin"),
		platform:  a.Platform,
	}
}

func (a *App) shortcutFor(action shortcutAction) resolvedShortcut {
	if a.shortcuts.platform != a.Platform || a.shortcuts.table[shortcutSend].key == "" {
		a.applyShortcuts(a.shortcuts.overrides)
	}
	return a.shortcuts.table[action]
}

func (a *App) shortcut(action shortcutAction) bool {
	binding := a.shortcutFor(action)
	return ui.Shortcut(binding.chord.Modifiers, binding.key)
}

func (a *App) shortcutIn(box ui.Box, action shortcutAction) bool {
	binding := a.shortcutFor(action)
	return box.Shortcut(binding.chord.Modifiers, binding.key)
}
