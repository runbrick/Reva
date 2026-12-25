package gui

import (
	"log"
	"path/filepath"
	"slices"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/ui"
)

const pageSessionFile = "page-session.json"

// Store references only. Drafts, credentials and response bodies belong to
// their existing save/discard and history flows.
type pageSession struct {
	Enabled     bool                  `json:"enabled"`
	Page        MainPage              `json:"page,omitempty"`
	Section     Section               `json:"section,omitempty"`
	Settings    studioSettingsSection `json:"settings,omitempty"`
	Environment string                `json:"environment,omitempty"`
	Tabs        []pageTab             `json:"tabs,omitempty"`
	Active      int                   `json:"active,omitempty"`
}

type pageTab struct {
	Collection string                    `json:"collection"`
	Request    string                    `json:"request,omitempty"`
	Folder     string                    `json:"folder,omitempty"`
	Settings   collectionSettingsSection `json:"settings,omitempty"`
}

func readPageSession(dir string) pageSession {
	var session pageSession
	if dir == "" || storage.ReadJSON(filepath.Join(dir, pageSessionFile), &session) != nil {
		return pageSession{}
	}
	return session
}

func (a *App) saveRestorePreference() {
	s := &a.settings
	err := s.dirError
	if err == nil {
		err = storage.WriteJSON(filepath.Join(s.dir, pageSessionFile), pageSession{Enabled: s.restorePages})
	}
	if err != nil {
		s.restorePages = !s.restorePages
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
	}
}

func (a *App) savePageSession() {
	dir, err := storage.Dir()
	// Another instance may have disabled restoration while this one was open.
	if err != nil || !readPageSession(dir).Enabled {
		return
	}
	session := pageSession{Enabled: true, Page: a.Main, Section: a.Section, Settings: a.settings.section, Environment: a.env.selected}
	for i, t := range a.tabs {
		if t.CollectionID == "" {
			continue
		}
		ref := pageTab{Collection: t.CollectionID}
		if t.Kind == collectionSettingsTabKind {
			ref.Folder = t.TargetID
			if d := a.collections.settings[t.ID]; d != nil {
				ref.Settings = d.section
			}
		} else {
			if t.Request.ID == "" {
				continue
			}
			ref.Request = t.Request.ID
		}
		if i <= a.active {
			session.Active = len(session.Tabs)
		}
		session.Tabs = append(session.Tabs, ref)
	}
	if err := storage.WriteJSON(filepath.Join(dir, pageSessionFile), session); err != nil {
		log.Printf("save page session: %v", err)
	}
}

func (a *App) restorePageSession() {
	dir, err := storage.Dir()
	if err != nil || len(a.tabs) != 0 {
		return
	}
	session := readPageSession(dir)
	if !session.Enabled {
		return
	}
	// The store clones a collection on Get. Index each collection once even
	// when many tabs refer to it.
	requests := make(map[string]map[string]*model.Request)
	active := 0
	for i, ref := range session.Tabs {
		if ref.Collection == "" {
			continue
		}
		if ref.Request == "" {
			_, _, ok := a.collectionSettingsTarget(&Tab{CollectionID: ref.Collection, TargetID: ref.Folder})
			if !ok || ref.Settings > collectionSettingsScripts {
				continue
			}
			a.openCollectionSettings(collectionNode{collectionID: ref.Collection, id: ref.Folder}, ref.Settings)
		} else {
			index := requests[ref.Collection]
			if index == nil {
				index = make(map[string]*model.Request)
				requests[ref.Collection] = index
				col, _ := a.Svc.Collections.Get(ref.Collection)
				model.WalkRequests(col.Items, func(r *model.Request) { index[r.ID] = r })
			}
			req := index[ref.Request]
			if req == nil {
				continue
			}
			delete(index, ref.Request)
			t := a.NewTab()
			t.CollectionID, t.Request = ref.Collection, req.Clone()
			a.restoreLatestResult(t)
		}
		if i <= session.Active {
			active = a.active
		}
	}
	a.active = active
	if slices.Contains(Pages, session.Page) {
		a.Main = session.Page
	}
	if session.Section == SectionEnvironments {
		a.Section = SectionEnvironments
	}
	a.env.selected = session.Environment
	if session.Settings >= studioAppearance && session.Settings <= studioAbout {
		a.settings.section = session.Settings
	}
	a.ensureVisibleMain()
}
