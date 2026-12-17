package gui

import (
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	breadcrumbMaxVisible       = 4
	breadcrumbActionSize       = float32(26)
	breadcrumbSegmentHeight    = float32(24)
	breadcrumbAncestorMaxWidth = float32(180)
	breadcrumbCurrentMaxWidth  = float32(260)
)

type breadcrumbSegmentKind uint8

const (
	breadcrumbUnsaved breadcrumbSegmentKind = iota
	breadcrumbCollection
	breadcrumbFolder
	breadcrumbRequest
)

type breadcrumbSegment struct {
	kind         breadcrumbSegmentKind
	label        string
	tooltip      string
	collectionID string
	itemID       string
}

type breadcrumbState struct {
	segments     []breadcrumbSegment
	moreOpen     bool
	ellipsisOpen bool
	editingTabID int
	editingName  string
	renameKey    func(gfx.KeyEvent) gfx.EventResult
}

func (s *breadcrumbState) onRenameKey(event gfx.KeyEvent) gfx.EventResult {
	if !event.Release && event.Modifiers == 0 && event.Key == gfx.KeyEscape {
		s.editingTabID = 0
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func (a *App) resolveBreadcrumb(t *Tab) ([]breadcrumbSegment, bool) {
	s := &a.breadcrumb
	s.segments = s.segments[:0]
	if t == nil {
		return s.segments, false
	}
	labels := a.S.Breadcrumb
	if t.Kind == collectionSettingsTabKind {
		col, item, ok := a.collectionSettingsTarget(t)
		if !ok {
			s.segments = append(s.segments, breadcrumbSegment{
				kind:         breadcrumbFolder,
				label:        a.collectionSettingsName(t),
				collectionID: t.CollectionID,
				itemID:       t.TargetID,
			})
			return s.segments, false
		}
		s.segments = append(s.segments, breadcrumbSegment{
			kind:         breadcrumbCollection,
			label:        col.Name,
			tooltip:      labels.OpenCollection,
			collectionID: col.ID,
		})
		if item != nil {
			for _, node := range model.ItemPath(col.Items, item.ID) {
				s.segments = append(s.segments, breadcrumbSegment{
					kind:         breadcrumbFolder,
					label:        node.Name,
					tooltip:      labels.OpenFolder,
					collectionID: col.ID,
					itemID:       node.ID,
				})
			}
		}
		return s.segments, true
	}

	if t.CollectionID != "" {
		if col, ok := a.Svc.Collections.Get(t.CollectionID); ok {
			if path := model.ItemPath(col.Items, t.Request.ID); len(path) > 0 {
				s.segments = append(s.segments, breadcrumbSegment{
					kind:         breadcrumbCollection,
					label:        col.Name,
					tooltip:      labels.OpenCollection,
					collectionID: col.ID,
				})
				for _, node := range path[:len(path)-1] {
					s.segments = append(s.segments, breadcrumbSegment{
						kind:         breadcrumbFolder,
						label:        node.Name,
						tooltip:      labels.OpenFolder,
						collectionID: col.ID,
						itemID:       node.ID,
					})
				}
				name := t.Request.Name
				if name == "" {
					name = path[len(path)-1].Name
				}
				if name == "" {
					name = a.requestTabTitle(t)
				}
				s.segments = append(s.segments, breadcrumbSegment{
					kind:         breadcrumbRequest,
					label:        name,
					tooltip:      labels.RenameTooltip,
					collectionID: col.ID,
					itemID:       t.Request.ID,
				})
				return s.segments, true
			}
		}
	}

	s.segments = append(s.segments,
		breadcrumbSegment{
			kind:    breadcrumbUnsaved,
			label:   labels.Unsaved,
			tooltip: labels.UnsavedTooltip,
		},
		breadcrumbSegment{
			kind:    breadcrumbRequest,
			label:   a.requestTabTitle(t),
			tooltip: labels.RenameTooltip,
		},
	)
	return s.segments, false
}

func breadcrumbPathText(segments []breadcrumbSegment) string {
	if len(segments) == 0 {
		return ""
	}
	var b strings.Builder
	for i, seg := range segments {
		if i > 0 {
			b.WriteString(" / ")
		}
		b.WriteString(seg.label)
	}
	return b.String()
}

func (a *App) breadcrumbBar(c ui.C, t *Tab) {
	if t == nil {
		return
	}
	s := &a.breadcrumb
	if s.editingTabID != 0 && s.editingTabID != t.ID {
		s.editingTabID = 0
	}
	segments, saved := a.resolveBreadcrumb(t)
	theme, labels := c.Theme(), a.S.Breadcrumb

	ui.Column(c.Key("breadcrumb-strip")).FillWidth().Shrink(0).Background(theme.Card).Children(func() {
		ui.Row(c).FillWidth().Height(BreadcrumbBarHeight-1).PadX(Space3).Gap(Space2).Items(ui.Center).
			HitWith(ui.ID(c.Part("breadcrumb-region")), labels.Region, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).
			Children(func() {
				a.breadcrumbTrail(c, t, segments)
				a.breadcrumbActions(c, t, segments, saved)
			})
		ui.Row(c).FillWidth().Height(1).Background(theme.Border)
	})
}

func (a *App) breadcrumbTrail(c ui.C, t *Tab, segments []breadcrumbSegment) {
	s, theme := &a.breadcrumb, c.Theme()
	last := len(segments) - 1
	hideFrom, hideTo := 0, 0
	if len(segments) > breadcrumbMaxVisible {
		hideFrom, hideTo = 1, len(segments)-(breadcrumbMaxVisible-1)
	}

	ui.Row(c).Grow(1).MinWidth(0).Items(ui.Center).Gap(Space1).Children(func() {
		for i, seg := range segments {
			if i >= hideFrom && i < hideTo {
				if i == hideFrom {
					a.breadcrumbEllipsis(c, segments[hideFrom:hideTo])
					ui.Text(c, "/").FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
				}
				continue
			}
			if i == last {
				a.breadcrumbCurrentSegment(c, t, seg)
			} else {
				a.breadcrumbAncestorSegment(c, i, t, seg)
				ui.Text(c, "/").FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
			}
		}
		if s.editingTabID == t.ID {
			if ui.Shortcut(c, 0, "escape") {
				s.editingTabID = 0
			}
		}
	})
}

func (a *App) breadcrumbEllipsis(c ui.C, hidden []breadcrumbSegment) {
	s, labels := &a.breadcrumb, a.S.Breadcrumb
	trigger := ui.Button(c.Key("breadcrumb-ellipsis"), labels.MoreSegments).
		Icon(icons.Ellipsis).IconOnly().Ghost().
		Size(breadcrumbSegmentHeight, breadcrumbSegmentHeight).
		Tooltip(labels.MoreSegments).Shrink(0)
	if trigger.Clicked() {
		s.ellipsisOpen = !s.ellipsisOpen
	}
	ui.Menu(c, trigger, &s.ellipsisOpen, func(menu *ui.MenuItems) {
		for _, seg := range hidden {
			seg := seg
			if menu.Item(seg.label).Icon(icons.Folder).Clicked() {
				c.After(func() { a.navigateBreadcrumb(seg.collectionID, seg.itemID) })
			}
		}
	})
}

func (a *App) breadcrumbAncestorSegment(c ui.C, index int, t *Tab, seg breadcrumbSegment) {
	theme := c.Theme()
	id := ui.ID(c.KeyInt(index))
	link := ui.Row(c).MinWidth(0).MaxWidth(breadcrumbAncestorMaxWidth).Height(breadcrumbSegmentHeight).
		PadX(Space1).Items(ui.Center).Radius(theme.Metrics.RadiusControl).
		HitWith(id, seg.label, gfx.HitOptions{Role: gfx.RoleLink}).
		Hover(ui.Look{}.Background(theme.Hover)).
		Pressed(ui.Look{}.Background(theme.Muted)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
	if seg.tooltip != "" {
		link.Tooltip(seg.tooltip)
	}
	link.Children(func() {
		ui.Text(c, seg.label).FontSize(theme.Metrics.FontSizeS).
			Color(theme.MutedForeground).MinWidth(0).Ellipsis().
			StateFrom(link).Hover(ui.Look{}.Color(theme.Foreground))
	})
	if link.Clicked() {
		switch seg.kind {
		case breadcrumbUnsaved:
			c.After(func() { a.RequestSave(t) })
		case breadcrumbCollection, breadcrumbFolder:
			colID, itemID := seg.collectionID, seg.itemID
			c.After(func() { a.navigateBreadcrumb(colID, itemID) })
		}
	}
}

func (a *App) breadcrumbCurrentSegment(c ui.C, t *Tab, seg breadcrumbSegment) {
	s, theme, labels := &a.breadcrumb, c.Theme(), a.S.Breadcrumb
	if t.Kind == requestTabKind && s.editingTabID == t.ID {
		if s.renameKey == nil {
			s.renameKey = s.onRenameKey
		}
		ui.Row(c.Key("rename-row")).MinWidth(0).Gap(Space1).Items(ui.Center).Children(func() {
			field := ui.TextField(c.Key("rename-input"), &s.editingName, labels.Rename, a.S.Collections.RequestNamePlaceholder).
				Height(28).Width(220).AutoFocus().OnKey(s.renameKey)
			if field.Submitted() {
				c.After(func() { a.commitBreadcrumbRename(t) })
			}
			if ui.Button(c.Key("rename-ok"), labels.ConfirmRename).Icon(icons.Check).IconOnly().Ghost().
				Size(breadcrumbSegmentHeight, breadcrumbSegmentHeight).Tooltip(labels.ConfirmRename).Shrink(0).Clicked() {
				c.After(func() { a.commitBreadcrumbRename(t) })
			}
			if ui.Button(c.Key("rename-cancel"), labels.CancelRename).Icon(icons.X).IconOnly().Ghost().
				Size(breadcrumbSegmentHeight, breadcrumbSegmentHeight).Tooltip(labels.CancelRename).Shrink(0).Clicked() {
				c.After(func() { s.editingTabID = 0 })
			}
		})
		return
	}
	if t.Kind == requestTabKind {
		btn := ui.Row(c).MinWidth(0).MaxWidth(breadcrumbCurrentMaxWidth).Height(breadcrumbSegmentHeight).
			PadX(Space1).Items(ui.Center).Radius(theme.Metrics.RadiusControl).
			HitWith(ui.ID(c.Part("current")), seg.label, gfx.HitOptions{Role: gfx.RoleButton}).
			Hover(ui.Look{}.Background(theme.Hover)).
			Pressed(ui.Look{}.Background(theme.Muted)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().
			Tooltip(labels.RenameTooltip)
		btn.Children(func() {
			ui.Text(c, seg.label).FontSize(theme.Metrics.FontSizeS).
				Color(theme.Foreground).Weight(gfx.WeightMedium).MinWidth(0).Ellipsis()
		})
		if btn.Clicked() {
			c.After(func() { a.startBreadcrumbRename(t) })
		}
		return
	}
	ui.Row(c).MinWidth(0).MaxWidth(breadcrumbCurrentMaxWidth).Height(breadcrumbSegmentHeight).
		PadX(Space1).Items(ui.Center).Children(func() {
		ui.Text(c, seg.label).FontSize(theme.Metrics.FontSizeS).
			Color(theme.Foreground).Weight(gfx.WeightMedium).MinWidth(0).Ellipsis()
	})
}

func (a *App) breadcrumbActions(c ui.C, t *Tab, segments []breadcrumbSegment, saved bool) {
	s, labels := &a.breadcrumb, a.S.Breadcrumb
	saveLabel := labels.Save
	canSave := t.Dirty || !saved
	if t.Kind == collectionSettingsTabKind {
		d := a.collections.settings[t.ID]
		saveLabel = labels.SaveSettings
		canSave = d != nil && !d.missing && t.Dirty && d.valid(t.TargetID == "")
	}
	ui.Row(c.Key("breadcrumb-actions")).Gap(Space1).Items(ui.Center).Shrink(0).Children(func() {
		if ui.Button(c.Key("breadcrumb-save"), saveLabel).
			Icon(icons.Save).IconOnly().Ghost().
			Size(breadcrumbActionSize, breadcrumbActionSize).
			Tooltip(saveLabel).Disabled(!canSave).Clicked() {
			c.After(func() { a.RequestSave(t) })
		}
		more := ui.Button(c.Key("breadcrumb-more"), labels.More).
			Icon(icons.Ellipsis).IconOnly().Ghost().
			Size(breadcrumbActionSize, breadcrumbActionSize).
			Tooltip(labels.More)
		if more.Clicked() {
			s.moreOpen = !s.moreOpen
		}
		pathText := breadcrumbPathText(segments)
		ui.Menu(c, more, &s.moreOpen, func(menu *ui.MenuItems) {
			if t.Kind == requestTabKind {
				if menu.Item(labels.Rename).Icon(icons.Pencil).Clicked() {
					c.After(func() { a.startBreadcrumbRename(t) })
				}
				if saved && menu.Item(labels.Locate).Icon(icons.FolderOpen).Clicked() {
					colID, reqID := t.CollectionID, t.Request.ID
					c.After(func() { a.revealCollectionNode(colID, reqID) })
				}
				if menu.Item(labels.CopyPath).Icon(icons.Copy).Disabled(pathText == "").Clicked() {
					c.After(func() { a.copyBreadcrumbPath(pathText) })
				}
				menu.Separator()
				if !isWebSocket(t.Request) && t.Request.Method != model.MethodGRPC {
					if menu.Item(a.S.Request.CopyCURL).Icon(icons.SquareTerminal).Clicked() {
						c.After(func() { a.copyRequestCURL(t) })
					}
				}
				if menu.Item(a.S.Tabs.CopyURL).Icon(icons.Link).Disabled(t.Request.URL == "").Clicked() {
					rawURL := t.Request.URL
					c.After(func() {
						if err := app.SetClipboardText(rawURL); err != nil {
							a.Toast(a.S.Tabs.CopyError, err.Error(), ui.ToastError)
						}
					})
				}
				if menu.Item(a.S.Tabs.Duplicate).Icon(icons.FilePlus).Clicked() {
					c.After(func() {
						dup := a.NewTab()
						dup.Request = t.Request.Clone()
						dup.Request.ID = storage.NewID()
						dup.CollectionID, dup.Dirty = t.CollectionID, true
					})
				}
				if saved {
					menu.Separator()
					if menu.Item(labels.OpenCollection).Icon(icons.Settings).Clicked() {
						colID := t.CollectionID
						c.After(func() { a.navigateBreadcrumb(colID, "") })
					}
				}
				return
			}
			if saved && menu.Item(labels.Locate).Icon(icons.FolderOpen).Clicked() {
				colID, targetID := t.CollectionID, t.TargetID
				c.After(func() { a.revealCollectionNode(colID, targetID) })
			}
			if menu.Item(labels.CopyPath).Icon(icons.Copy).Disabled(pathText == "").Clicked() {
				c.After(func() { a.copyBreadcrumbPath(pathText) })
			}
			if saved && t.TargetID == "" {
				menu.Separator()
				if menu.Item(a.S.Collections.RunCollection).Icon(icons.Play).Clicked() {
					colID := t.CollectionID
					c.After(func() { a.openCollectionRunner(colID) })
				}
			}
		})
	})
}

func (a *App) startBreadcrumbRename(t *Tab) {
	if t == nil || t.Kind != requestTabKind {
		return
	}
	name := t.Request.Name
	if name == "" && t.CollectionID != "" {
		if col, ok := a.Svc.Collections.Get(t.CollectionID); ok {
			if item := model.FindItem(col.Items, t.Request.ID); item != nil {
				name = item.Name
			}
		}
	}
	a.breadcrumb.editingTabID = t.ID
	a.breadcrumb.editingName = name
	a.breadcrumb.moreOpen = false
	a.breadcrumb.ellipsisOpen = false
}

func (a *App) commitBreadcrumbRename(t *Tab) {
	s := &a.breadcrumb
	if t == nil || t.Kind != requestTabKind || s.editingTabID != t.ID {
		return
	}
	name := strings.TrimSpace(s.editingName)
	s.editingTabID = 0
	if name == "" || name == t.Request.Name {
		return
	}
	if t.CollectionID != "" {
		if col, ok := a.Svc.Collections.Get(t.CollectionID); ok && model.FindItem(col.Items, t.Request.ID) != nil {
			if a.collectionError(a.Svc.Collections.RenameItem(t.CollectionID, t.Request.ID, name)) {
				return
			}
			for _, tab := range a.tabs {
				if tab.Kind == requestTabKind && tab.CollectionID == t.CollectionID && tab.Request.ID == t.Request.ID {
					tab.Request.Name = name
				}
			}
			a.refreshCollections()
			return
		}
	}
	t.Request.Name = name
	t.Dirty = true
}

func (a *App) copyBreadcrumbPath(pathText string) {
	if pathText == "" {
		return
	}
	if err := app.SetClipboardText(pathText); err != nil {
		a.Toast(a.S.Tabs.CopyError, err.Error(), ui.ToastError)
		return
	}
	a.Toast(a.S.Breadcrumb.PathCopied, pathText, ui.ToastSuccess)
}

func (a *App) revealCollectionNode(colID, itemID string) {
	col, ok := a.Svc.Collections.Get(colID)
	if !ok {
		return
	}
	a.Main, a.Section = PageWorkbench, SectionAPIs
	a.selectWorkspaceCollection(colID)
	a.refreshCollections()
	s := &a.collections
	s.workspaceID = colID
	s.filter = ""
	if itemID != "" {
		for _, item := range model.ItemPath(col.Items, itemID) {
			if item.Type == model.ItemFolder {
				s.closed[colID+"/"+item.ID] = false
			}
		}
	}
	s.flattenVisible()
	for i, n := range s.visible {
		if n.collectionID == colID && n.id == itemID {
			s.selected = n
			s.tree.ScrollTo(i, ui.ListCenter)
			return
		}
	}
	for _, n := range s.all {
		if n.collectionID == colID && n.id == "" {
			s.selected = n
			s.tree.ScrollTo(0, ui.ListStart)
			return
		}
	}
}

func (a *App) navigateBreadcrumb(colID, folderID string) {
	a.revealCollectionNode(colID, folderID)
	a.openCollectionSettings(collectionNode{collectionID: colID, id: folderID}, collectionSettingsGeneral)
}
