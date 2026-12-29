package gui

import (
	"fmt"
	"strings"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

const maxWindowClosePreviewItems = 5

type windowCloseState struct {
	open         bool
	chooseAction bool
	allow        func()
	savingTabID  int
}

func (s *windowCloseState) reset() {
	s.open = false
	s.chooseAction = false
	s.allow = nil
	s.savingTabID = 0
}

type unsavedItem struct {
	label string
	tabID int
	envID string
}

func (a *App) unsavedItems() []unsavedItem {
	var items []unsavedItem
	for _, tab := range a.tabs {
		a.syncCollectionSettingsDirty(tab)
		if tab.Dirty {
			items = append(items, unsavedItem{label: a.requestTabTitle(tab), tabID: tab.ID})
		}
	}
	for _, d := range a.env.drafts {
		d.table.sync(d.variables)
		if !d.dirty() {
			continue
		}
		name := strings.TrimSpace(d.name)
		if name == "" {
			name = strings.TrimSpace(d.saved.Name)
		}
		if name == "" {
			name = a.S.Env.Title
		}
		items = append(items, unsavedItem{
			label: fmt.Sprintf("%s (%s)", name, a.S.Env.Title),
			envID: d.id,
		})
	}
	return items
}

func (a *App) hasUnsavedChanges() bool {
	return len(a.unsavedItems()) > 0
}

func (a *App) requestHasSavedTarget(t *Tab) bool {
	if t == nil || t.Kind != requestTabKind || t.CollectionID == "" {
		return false
	}
	col, ok := a.Svc.Collections.Get(t.CollectionID)
	if !ok {
		return false
	}
	found := false
	model.WalkRequests(col.Items, func(r *model.Request) {
		if r.ID == t.Request.ID {
			found = true
		}
	})
	return found
}

// handleWindowCloseRequest presents the available actions for the main window.
func (a *App) handleWindowCloseRequest(allow func()) {
	if allow == nil || a.windowClose.allow != nil {
		return
	}
	if !a.hasUnsavedChanges() {
		if a.canCloseToTray() {
			a.hideToTray()
		} else {
			allow()
		}
		return
	}
	a.openWindowCloseDialog(allow, true)
}

// handleQuitRequest is used when the user has explicitly chosen to quit.
func (a *App) handleQuitRequest(allow func()) {
	if allow == nil {
		return
	}
	if a.windowClose.allow != nil {
		a.showFromTray()
		return
	}
	if !a.hasUnsavedChanges() {
		allow()
		return
	}
	a.showFromTray()
	a.openWindowCloseDialog(allow, false)
}

func (a *App) openWindowCloseDialog(allow func(), chooseAction bool) {
	a.tabBarState.confirm = false
	a.windowClose = windowCloseState{open: true, chooseAction: chooseAction, allow: allow}
	a.invalidateTray()
}

func (a *App) windowCloseDialog() {
	s := &a.windowClose
	if !s.open {
		if s.savingTabID != 0 {
			if !a.collections.saveOpen || a.collections.saveTab == nil || a.collections.saveTab.ID != s.savingTabID {
				s.reset()
			}
		} else {
			s.allow = nil
		}
		return
	}
	items := a.unsavedItems()
	if s.chooseAction {
		a.windowCloseActions(len(items) > 0)
		return
	}
	if len(items) == 0 {
		allow := s.allow
		s.reset()
		if allow != nil {
			ui.After(allow)
		}
		return
	}
	theme, text := ui.PageTheme(), a.S.Titlebar
	ui.Modal(&s.open, text.CloseConfirmTitle, ui.ModalSpec{Width: Space6 * 22}, func() {
		ui.Column().FillWidth().Gap(Space3).Children(func() {
			ui.Wrap(text.CloseConfirmMessage).FillWidth()
			ui.Column().FillWidth().Pad(Space3).Gap(Space1).
				Radius(theme.Metrics.RadiusControl).Background(theme.Muted).Border(1, theme.Border).Children(func() {
				shown := min(len(items), maxWindowClosePreviewItems)
				for i := range shown {
					ui.KeyInt(i)
					ui.Row().FillWidth().Children(func() {
						ui.Text("• " + items[i].label).FillWidth().Ellipsis().FontSize(theme.Metrics.FontSizeS)
					})
				}
				if len(items) > shown {
					ui.Text(fmt.Sprintf(text.CloseConfirmMore, len(items)-shown)).
						FontSize(theme.Metrics.FontSizeS).Muted()
				}
			})
		})
	}, func() {
		if ui.Button(text.CloseCancel).Outline().Clicked() {
			s.reset()
		}
		if ui.Button(text.CloseDiscardExit).Danger().Clicked() {
			ui.After(a.discardAndExit)
		}
		if ui.Button(text.CloseSaveExit).Clicked() {
			ui.After(a.saveAndExit)
		}
	})
	if !s.open && s.savingTabID == 0 {
		s.reset()
	}
}

func (a *App) windowCloseActions(unsaved bool) {
	s, labels := &a.windowClose, a.S.Titlebar
	background := a.canCloseToTray()
	description := labels.CloseExitDescription
	if background {
		description = labels.CloseBackgroundDescription
	}
	status := labels.CloseNothingToSave
	if unsaved {
		status = labels.CloseUnsavedChanges
	}
	ui.Modal(&s.open, labels.CloseWindowTitle, ui.ModalSpec{Description: description, Width: Space6 * 22}, func() {
		ui.Wrap(status).FillWidth().Muted()
	}, func() {
		if ui.Button(labels.CloseCancel).Outline().Clicked() {
			s.reset()
		}
		ui.Spacer().Grow(1)
		if background && ui.Button(labels.CloseKeepRunning).Outline().Clicked() {
			s.reset()
			ui.After(a.hideToTray)
		}
		if ui.Button(labels.CloseExit).Danger().Clicked() {
			if unsaved {
				s.chooseAction = false
			} else {
				ui.After(a.discardAndExit)
			}
		}
	})
	if !s.open {
		s.reset()
	}
}

func (a *App) discardAndExit() {
	allow := a.windowClose.allow
	a.windowClose.reset()
	if allow != nil {
		allow()
	}
}

func (a *App) saveAndExit() {
	a.windowClose.open = false
	a.continueSaveAndExit()
}

func (a *App) continueSaveAndExit() {
	s := &a.windowClose
	if s.allow == nil {
		return
	}
	// 1. Save dirty environment drafts.
	for _, d := range a.env.drafts {
		d.table.sync(d.variables)
		if !d.dirty() {
			continue
		}
		if strings.TrimSpace(d.name) == "" {
			a.env.selected, a.env.err, a.env.rename = d.id, a.S.Env.NameRequired, true
			a.SelectSection(SectionEnvironments)
			s.reset()
			return
		}
		env := d.environment()
		if err := a.Svc.Environments.Save(env); err != nil {
			a.envError(err)
			a.env.selected = d.id
			a.SelectSection(SectionEnvironments)
			s.reset()
			return
		}
		d.name, d.saved, a.env.err, a.env.rename = env.Name, env, "", false
	}

	// 2. Save dirty collection/folder settings tabs.
	for i, tab := range a.tabs {
		if tab.Kind != collectionSettingsTabKind {
			continue
		}
		a.syncCollectionSettingsDirty(tab)
		if !tab.Dirty {
			continue
		}
		a.saveCollectionSettings(tab)
		a.syncCollectionSettingsDirty(tab)
		if tab.Dirty {
			a.Main, a.Section, a.active = PageWorkbench, SectionAPIs, i
			s.reset()
			return
		}
	}

	// 3. Save dirty already-saved request tabs in place.
	for i, tab := range a.tabs {
		if tab.Kind != requestTabKind || !tab.Dirty || !a.requestHasSavedTarget(tab) {
			continue
		}
		a.RequestSave(tab)
		if tab.Dirty {
			a.Main, a.Section, a.active = PageWorkbench, SectionAPIs, i
			s.reset()
			return
		}
	}

	// 4. Prompt to save remaining brand-new unsaved request tabs one by one.
	for i, tab := range a.tabs {
		if tab.Kind != requestTabKind || !tab.Dirty {
			continue
		}
		a.Main, a.Section, a.active = PageWorkbench, SectionAPIs, i
		a.RequestSave(tab)
		if a.collections.saveOpen && a.collections.saveTab == tab {
			s.savingTabID = tab.ID
			return
		}
		if tab.Dirty {
			s.reset()
			return
		}
	}

	allow := s.allow
	s.reset()
	if allow != nil {
		allow()
	}
}
