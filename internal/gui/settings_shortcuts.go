package gui

import (
	"fmt"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

type shortcutEditor struct {
	initialized bool
	stored      model.ShortcutSettings
	base        model.ShortcutSettings
	draft       model.ShortcutSettings
	table       shortcutTable
	rowError    string
	labelLang   i18n.Lang
	editLabels  [shortcutCount]string
	resetLabels [shortcutCount]string

	open      bool
	action    shortcutAction
	candidate model.ShortcutBinding
	preview   string
	problem   string
	control   ui.Handlers
}

func (a *App) shortcutLabels() [shortcutCount]string {
	s := &a.S.Shortcuts
	return [shortcutCount]string{
		shortcutSend: s.Send, shortcutSave: s.Save,
		shortcutNewTab: s.NewTab, shortcutCloseTab: s.CloseTab, shortcutReopenTab: s.ReopenTab,
		shortcutNextTab: s.NextTab, shortcutPreviousTab: s.PreviousTab,
		shortcutSearch: s.Search, shortcutFind: s.Find, shortcutSettings: s.Settings,
	}
}

func (a *App) shortcutsPage() {
	editor, labels := &a.settings.shortcuts, &a.S.Shortcuts
	mac := a.Platform == "darwin"
	stored := a.settings.current.Shortcuts
	if !editor.initialized || !editor.open && editor.draft == editor.base && editor.stored != stored {
		editor.initialized = true
		editor.stored = stored
		base := stored
		table := resolveShortcuts(base, mac)
		fields := shortcutFields(&base)
		for action := shortcutSend; action < shortcutCount; action++ {
			resolved := resolveShortcut(*fields[action], mac)
			if table[action] != resolved {
				*fields[action] = model.ShortcutBinding{}
			}
		}
		editor.base, editor.draft, editor.table = base, base, table
	}
	names := a.shortcutLabels()
	if editor.labelLang != a.S.Lang {
		editor.labelLang = a.S.Lang
		for action := shortcutSend; action < shortcutCount; action++ {
			editor.editLabels[action] = fmt.Sprintf(labels.Edit, names[action])
			editor.resetLabels[action] = fmt.Sprintf(labels.ResetAction, names[action])
		}
	}
	fields := shortcutFields(&editor.draft)
	dirty := editor.draft != editor.base
	save := a.shortcut(shortcutSave)
	const smallSettings = Space6 * 31
	settingsCard(labels.Title, func() {
		ui.Column().FillWidth().Gap(Space2).Children(func() {
			ui.Wrap(labels.Description).FillWidth().Muted()
			ui.Flow().FillWidth().Gap(Space2).Children(func() {
				if ui.Button(a.S.Common.Save).Disabled(!dirty).Clicked() || save && dirty {
					ui.After(a.saveShortcutSettings)
				}
				if ui.Button(labels.Discard).Secondary().Disabled(!dirty).Clicked() {
					editor.setDraft(editor.base, mac)
				}
				if ui.Button(labels.ResetAll).Secondary().Disabled(editor.draft == (model.ShortcutSettings{})).Clicked() {
					editor.setDraft(model.ShortcutSettings{}, mac)
				}
			})
			if editor.rowError != "" {
				ui.Wrap(editor.rowError).FillWidth().Color(ui.PageTheme().Danger)
			}
			for action := shortcutSend; action < shortcutCount; action++ {
				ui.KeyInt(int(action))
				ui.Column().FillWidth().Gap(Space1).Children(func() {
					ui.Divider()
					row := ui.Row().FillWidth().Gap(Space2).Items(ui.Center)
					if ui.PageBounds().Width < smallSettings {
						row = ui.Column().FillWidth().Gap(Space1)
					}
					row.Children(func() {
						name := names[action]
						ui.Wrap(name).Grow(1).MinWidth(0)
						ui.Flow().Gap(Space2).Children(func() {
							if ui.Button(editor.editLabels[action]).Secondary().Children(func() {
								ui.Text(editor.table[action].label).Mono()
							}).Clicked() {
								editor.open = true
								editor.action = action
								editor.candidate = model.ShortcutBinding{}
								editor.preview, editor.problem, editor.rowError = "", "", ""
							}
							if ui.Button(editor.resetLabels[action]).Secondary().Disabled(fields[action].Key == "").
								Children(func() { ui.Text(labels.Reset) }).Clicked() {
								defaultChord := resolveShortcut(shortcutDefaults[action], mac).chord
								if conflict := editor.table.conflict(action, defaultChord); conflict != noShortcut {
									editor.rowError = fmt.Sprintf(labels.Conflict, names[conflict])
								} else {
									a.updateShortcutDraft(action, model.ShortcutBinding{})
								}
							}
						})
					})
				})
			}
		})
	})
}

func (editor *shortcutEditor) setDraft(draft model.ShortcutSettings, mac bool) {
	editor.draft = draft
	editor.table = resolveShortcuts(draft, mac)
	editor.rowError = ""
}

func (a *App) updateShortcutDraft(action shortcutAction, binding model.ShortcutBinding) {
	editor := &a.settings.shortcuts
	draft := editor.draft
	*shortcutFields(&draft)[action] = binding
	editor.setDraft(draft, a.Platform == "darwin")
}

func (a *App) saveShortcutSettings() {
	editor := &a.settings.shortcuts
	settings := a.Svc.Settings.Get()
	settings.Shortcuts = editor.draft
	if a.saveSettings(settings) {
		editor.stored, editor.base = editor.draft, editor.draft
		editor.rowError = ""
	}
}

func (a *App) shortcutRecordingDialog() {
	editor, labels := &a.settings.shortcuts, &a.S.Shortcuts
	if !editor.open {
		return
	}
	if editor.control.Key == nil {
		editor.control = ui.Handlers{Role: gfx.RoleButton, Key: a.recordShortcut}
	}
	names := a.shortcutLabels()
	ui.Modal(&editor.open, fmt.Sprintf(labels.Record, names[editor.action]), ui.ModalSpec{Width: Space6 * 19},
		func() {
			theme := ui.PageTheme()
			ui.Wrap(labels.RecordHint).FillWidth().Muted()
			preview := editor.preview
			if preview == "" {
				preview = labels.PressKeys
			}
			surface := ui.Stack().FillWidth().Height(theme.Metrics.ControlHeight).
				Background(theme.Muted).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl)
			surface.Children(func() {
				ui.Control(preview, &editor.control).Fill().AutoFocus().Radius(theme.Metrics.RadiusControl).
					Focus(ui.Look{}.Ring(2, theme.Ring))
				ui.Row().Fill().Center().Children(func() { ui.Text(preview).Mono() })
			})
			if editor.problem != "" {
				ui.Wrap(editor.problem).FillWidth().Color(theme.Danger)
			}
		}, func() {
			if ui.Button(a.S.Common.Cancel).Secondary().Clicked() {
				editor.open = false
			}
			if ui.Button(labels.Use).Disabled(editor.candidate.Key == "").Clicked() {
				a.updateShortcutDraft(editor.action, editor.candidate)
				editor.open = false
			}
		})
}

// Viva delivers printable chords through Config.OnShortcut and named keys to
// the modal's focused control. The modal also suspends page-wide shortcuts.
func (a *App) recordPrintableShortcut(event gfx.KeyEvent) gfx.EventResult {
	if event.Text == " " && event.Modifiers&^gfx.ModifierShift == 0 {
		return gfx.EventResult{} // Space still activates the dialog's buttons.
	}
	return a.recordShortcut(event)
}

func (a *App) recordShortcut(event gfx.KeyEvent) gfx.EventResult {
	editor := &a.settings.shortcuts
	if !editor.open || event.Release || event.Key == gfx.KeyEscape ||
		event.Key == gfx.KeyTab && event.Modifiers&^gfx.ModifierShift == 0 {
		return gfx.EventResult{}
	}
	if event.Repeat || event.Key.IsModifier() {
		return gfx.EventResult{Handled: true}
	}
	editor.candidate = model.ShortcutBinding{}
	editor.preview = ""
	editor.problem = a.S.Shortcuts.Invalid
	chord, ok := keymap.FromEvent(event)
	mac := a.Platform == "darwin"
	primary := gfx.ModifierControl
	if mac {
		primary = gfx.ModifierMeta
	}
	base := chord.Modifiers &^ (gfx.ModifierAlt | gfx.ModifierShift)
	if !ok || (base != primary && base != gfx.ModifierControl) || !allowedShortcut(chord, mac) {
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	editor.preview = shortcutLabelReplacer.Replace(chord.Label())
	if conflict := editor.table.conflict(editor.action, chord); conflict != noShortcut {
		editor.problem = fmt.Sprintf(a.S.Shortcuts.Conflict, a.shortcutLabels()[conflict])
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	editor.problem = ""
	editor.candidate = model.ShortcutBinding{
		Key: chord.Name(), Primary: base == primary && chord.Key != gfx.KeyTab,
		Alt: chord.Modifiers&gfx.ModifierAlt != 0, Shift: chord.Modifiers&gfx.ModifierShift != 0,
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}
