package gui

import (
	"fmt"
	"strings"

	"github.com/runbrick/reva/internal/model"
)

func (a *App) openImportedDraft(request model.Request) {
	a.Main, a.Section = PageWorkbench, SectionAPIs
	tab := a.NewTab()
	id := tab.Request.ID
	tab.Request = request.Clone()
	tab.Request.ID = id
	tab.Request.Name = a.defaultRequestName(tab.Request)
	tab.Dirty = true
}

func (a *App) validateDraftDestination(col model.Collection, folderID, name string) string {
	if col.ID == "" {
		return a.S.Breadcrumb.MissingTarget
	}
	items := col.Items
	if folderID != "" {
		folder := model.FindItem(items, folderID)
		if folder == nil || folder.Type != model.ItemFolder {
			return a.S.Breadcrumb.MissingTarget
		}
		items = folder.Items
	}
	for _, item := range items {
		if item.Type == model.ItemRequest && item.Name == name {
			return a.S.Breadcrumb.DuplicateName
		}
	}
	return ""
}

func (a *App) saveDestinationLabel(collectionID, folderID, newName string) string {
	if collectionID == "" {
		if name := strings.TrimSpace(newName); name != "" {
			return name
		}
		return a.S.Breadcrumb.SaveToNew
	}
	col, ok := a.Svc.Collections.Get(collectionID)
	if !ok {
		return a.S.Breadcrumb.MissingTarget
	}
	label := col.Name
	if folderID != "" {
		path := model.ItemPath(col.Items, folderID)
		if len(path) == 0 || path[len(path)-1].Type != model.ItemFolder {
			return a.S.Breadcrumb.MissingTarget
		}
		for _, folder := range path {
			label += " / " + folder.Name
		}
	}
	return label
}

func (a *App) draftSaveLabel(t *Tab) string {
	s := &a.collections
	collectionID, folderID, newName := "", "", ""
	if s.saveOpen && s.saveTab == t {
		collectionID, folderID = s.saveCollection, s.saveFolder
		if s.inlineCollection {
			collectionID, folderID, newName = "", "", s.newCollectionName
		}
	} else {
		collectionID = a.workspaceCollectionID()
	}
	return fmt.Sprintf(a.S.Breadcrumb.SaveTo, a.S.Breadcrumb.Unsaved, a.saveDestinationLabel(collectionID, folderID, newName))
}

func (a *App) environmentLabel(col model.Collection) string {
	if env, ok := a.activeEnvironment(col); ok {
		return env.Name
	}
	return a.S.Env.NoEnvironment
}
