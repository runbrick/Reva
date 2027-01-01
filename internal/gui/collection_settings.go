package gui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/ui"
)

type collectionSettingsSection uint8

const (
	collectionSettingsGeneral collectionSettingsSection = iota
	collectionSettingsAuthentication
	collectionSettingsVariables
	collectionSettingsEnvironments
	collectionSettingsScripts
)

// Each open target owns an independent draft. The baseline contains only fields
// this editor can change, never a stale collection tree to write back on Save.
type collectionSettingsDraft struct {
	section                       collectionSettingsSection
	name, savedName               string
	auth, savedAuth               model.Auth
	variables, savedVariables     []model.KV
	preScript, savedPreScript     string
	testScript, savedTestScript   string
	preScripts, savedPreScripts   []model.Script
	testScripts, savedTestScripts []model.Script
	scripts                       scriptEditorsState
	editor                        authEditorState
	table                         kvTableState
	shareExport                   collectionShareExportState
	missing, saveFailed, isModule bool
}

func (a *App) collectionSettingsTarget(t *Tab) (model.Collection, *model.Item, bool) {
	col, ok := a.Svc.Collections.Get(t.CollectionID)
	if !ok {
		return col, nil, false
	}
	if t.TargetID == "" {
		return col, nil, true
	}
	item := model.FindItem(col.Items, t.TargetID)
	return col, item, item != nil && item.Type == model.ItemFolder
}

func (a *App) openCollectionSettings(n collectionNode, section collectionSettingsSection) *Tab {
	a.Main, a.Section = PageWorkbench, SectionAPIs
	for i, t := range a.tabs {
		if t.Kind == collectionSettingsTabKind && t.CollectionID == n.collectionID && t.TargetID == n.id {
			a.active = i
			a.collections.settings[t.ID].section = section
			return t
		}
	}
	a.nextID++
	t := &Tab{ID: a.nextID, Kind: collectionSettingsTabKind, CollectionID: n.collectionID, TargetID: n.id}
	if a.collections.settings == nil {
		a.collections.settings = make(map[int]*collectionSettingsDraft)
	}
	a.collections.settings[t.ID] = &collectionSettingsDraft{section: section}
	a.reloadCollectionSettings(t)
	a.tabs = append(a.tabs, t)
	a.active = len(a.tabs) - 1
	return t
}

func (a *App) reloadCollectionSettings(t *Tab) {
	d := a.collections.settings[t.ID]
	col, item, ok := a.collectionSettingsTarget(t)
	d.missing = !ok
	if !ok {
		return // retain a deleted target's draft; never recreate it
	}
	d.name, d.auth = col.Name, col.Auth
	d.variables = slices.Clone(col.Variables)
	d.preScript, d.testScript = col.PreScript, col.TestScript
	d.preScripts, d.testScripts = col.PreScriptList(), col.TestScriptList()
	if len(d.preScripts) == 0 {
		d.preScripts = []model.Script{{ID: storage.NewID(), Name: a.S.Scripts.UntitledScript, Enabled: true}}
	}
	if len(d.testScripts) == 0 {
		d.testScripts = []model.Script{{ID: storage.NewID(), Name: a.S.Scripts.UntitledScript, Enabled: true}}
	}
	d.isModule = false
	if item != nil {
		d.name, d.auth, d.variables = item.Name, item.Auth, nil
		d.preScript, d.testScript = "", ""
		d.preScripts, d.testScripts = nil, nil
		d.isModule = item.ModuleID != ""
	}
	d.savedName, d.savedAuth = d.name, d.auth
	d.savedVariables = slices.Clone(d.variables)
	d.savedPreScript, d.savedTestScript = d.preScript, d.testScript
	d.savedPreScripts, d.savedTestScripts = slices.Clone(d.preScripts), slices.Clone(d.testScripts)
	d.editor, d.table, d.scripts = authEditorState{}, kvTableState{}, scriptEditorsState{}
	d.saveFailed, t.Dirty = false, false
}

func (a *App) syncCollectionSettingsDirty(t *Tab) {
	if t.Kind != collectionSettingsTabKind {
		return
	}
	d := a.collections.settings[t.ID]
	d.table.syncBulk(&d.variables)
	d.table.sync(d.variables)
	t.Dirty = d.name != d.savedName || d.auth != d.savedAuth || !slices.Equal(d.variables, d.savedVariables) ||
		d.preScript != d.savedPreScript || d.testScript != d.savedTestScript ||
		!slices.Equal(d.preScripts, d.savedPreScripts) || !slices.Equal(d.testScripts, d.savedTestScripts)
}

func (a *App) saveCollectionSettings(t *Tab) {
	d := a.collections.settings[t.ID]
	col, item, ok := a.collectionSettingsTarget(t)
	d.missing = !ok
	if !ok || !d.valid() {
		return
	}
	a.syncCollectionSettingsDirty(t)
	if !t.Dirty {
		return
	}
	if item == nil {
		if d.name != d.savedName {
			col.Name = strings.TrimSpace(d.name)
		}
		if d.auth != d.savedAuth {
			col.Auth = d.auth
		}
		if !slices.Equal(d.variables, d.savedVariables) {
			col.Variables = slices.Clone(d.variables)
		}
		if d.preScript != d.savedPreScript || !slices.Equal(d.preScripts, d.savedPreScripts) {
			col.SetPreScripts(d.preScripts)
		}
		if d.testScript != d.savedTestScript || !slices.Equal(d.testScripts, d.savedTestScripts) {
			col.SetTestScripts(d.testScripts)
		}
	} else {
		col.Items = cloneCollectionItems(col.Items)
		item = model.FindItem(col.Items, t.TargetID)
		if d.name != d.savedName {
			item.Name = strings.TrimSpace(d.name)
		}
		if d.auth != d.savedAuth {
			item.Auth = d.auth
		}
	}
	if err := a.Svc.Collections.Save(col); err != nil {
		d.saveFailed = true
		return // backend errors may contain credentials; show fixed localized text
	}
	a.reloadCollectionSettings(t)
	a.refreshCollections()
	a.Toast(a.S.Collections.SettingsSaved, "", ui.ToastSuccess)
}

func (d *collectionSettingsDraft) valid() bool {
	return strings.TrimSpace(d.name) != ""
}

func (a *App) collectionSettingsName(t *Tab) string {
	d := a.collections.settings[t.ID]
	name := d.savedName
	col, item, ok := a.collectionSettingsTarget(t)
	if ok {
		name = col.Name
		if item != nil {
			name = item.Name
		}
	}
	return name
}

func (a *App) collectionSettingsIsModule(t *Tab) bool {
	if t == nil || t.TargetID == "" || a.Svc.Settings.Get().DisableModuleURLs {
		return false
	}
	if _, item, ok := a.collectionSettingsTarget(t); ok {
		return item != nil && item.ModuleID != ""
	}
	if d := a.collections.settings[t.ID]; d != nil {
		return d.isModule
	}
	return false
}

func (a *App) collectionSettingsTitle(t *Tab) string {
	format := a.S.Collections.SettingsTitle
	if t.TargetID != "" {
		if a.collectionSettingsIsModule(t) {
			format = a.S.Collections.ModuleSettingsTitle
		} else {
			format = a.S.Collections.FolderSettingsTitle
		}
	}
	return fmt.Sprintf(format, a.collectionSettingsName(t))
}

func (a *App) collectionSettingsSectionLabel(section collectionSettingsSection) string {
	switch section {
	case collectionSettingsAuthentication:
		return a.S.Collections.Authentication
	case collectionSettingsVariables:
		return a.S.Collections.Variables
	case collectionSettingsEnvironments:
		return a.S.Collections.Environments
	case collectionSettingsScripts:
		return a.S.Scripts.Title
	default:
		return a.S.Collections.General
	}
}

func (a *App) collectionSettingsPane(t *Tab) {
	d, labels, theme := a.collections.settings[t.ID], &a.S.Collections, ui.PageTheme()
	col, item, ok := a.collectionSettingsTarget(t)
	d.missing = !ok
	if ok {
		d.isModule = item != nil && item.ModuleID != ""
	}
	isModule := d.isModule && !a.Svc.Settings.Get().DisableModuleURLs
	a.syncCollectionSettingsDirty(t)
	width := max(ui.PageBounds().Width-RailWidth-a.sideSplit.Pos-Space2, 0)
	var saveBtn ui.Box
	ui.Column().Width(width).Basis(0).Grow(1).MinHeight(0).PadX(Space4).PadTop(Space2).Gap(Space2).Children(func() {
		ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			headerIcon := icons.Folder
			if isModule {
				headerIcon = icons.Package
			}
			ui.Icon(headerIcon).Size(Space4, Space4).Color(theme.MutedForeground)
			if d.section == collectionSettingsGeneral {
				ui.TextField(&d.name, labels.Name, labels.NamePlaceholder).Grow(1).MinWidth(0).MaxWidth(15 * Space6).Disabled(d.missing)
				ui.Row().Basis(0).Grow(1)
			} else {
				ui.Text(a.collectionSettingsName(t)).Bold().Ellipsis().Grow(1).MinWidth(0)
			}
			if t.Dirty {
				ui.Text(labels.Unsaved).Color(theme.Primary).FontSize(theme.Metrics.FontSizeS)
			}
			if ui.Button(labels.DiscardReload).Small().Ghost().Tooltip(labels.DiscardHelp).Shrink(0).Disabled(d.missing).Clicked() {
				ui.After(func() { a.reloadCollectionSettings(t) })
			}
			saveBtn = ui.Button(labels.Save).Small().Icon(icons.Save).Shrink(0).Disabled(d.missing || !t.Dirty || !d.valid())
			if saveBtn.Clicked() {
				ui.After(func() { a.saveCollectionSettings(t) })
			}
		})
		if d.missing {
			ui.Wrap(labels.SettingsMissing).Color(theme.Danger)
		}
		if d.saveFailed {
			ui.Wrap(labels.SettingsSaveFailed).Color(theme.Danger)
		}
		sections := []collectionSettingsSection{collectionSettingsGeneral}
		if t.TargetID == "" {
			sections = append(sections, collectionSettingsVariables, collectionSettingsEnvironments)
		}
		sections = append(sections, collectionSettingsAuthentication)
		if t.TargetID == "" {
			sections = append(sections, collectionSettingsScripts)
		}
		ui.Row().FillWidth().Gap(Space2).FocusGroup(ui.FocusHorizontal).Children(func() {
			for _, section := range sections {
				ui.KeyInt(int(section))
				tab := ui.TabBase(&d.section, section, a.collectionSettingsSectionLabel(section)).
					Height(theme.Metrics.ControlHeight + Space2).PadX(Space2).
					Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
				fg := theme.MutedForeground
				if d.section == section {
					fg = theme.Primary
				}
				tab.Children(func() {
					ui.Text(a.collectionSettingsSectionLabel(section)).Color(fg)
					if d.section == section {
						ui.Row().Absolute().Left(0).Right(0).Bottom(0).Height(Space1 / 2).Background(theme.Primary)
					}
				})
			}
		})
		ui.Divider()
		if d.section == collectionSettingsGeneral {
			a.collectionOverview(t, col, item, ok, isModule)
			return
		}
		ui.Scroll().FillWidth().Basis(0).Grow(1).MinHeight(0).Scrollbars().Label(labels.SettingsContent).Children(func() {
			ui.Column().FillWidth().Gap(Space3).Children(func() {
				switch d.section {
				case collectionSettingsAuthentication:
					folder := t.TargetID != ""
					a.authEditor(&d.auth, &d.editor, folder, folder)
					if folder && (d.auth.Type == "" || d.auth.Type == model.AuthInherit) && ok {
						a.authPreview(&d.editor, col, t.TargetID)
					}
				case collectionSettingsVariables:
					if t.TargetID == "" {
						a.kvTable(&d.table, &d.variables)
					}
				case collectionSettingsEnvironments:
					if t.TargetID == "" && !d.missing {
						ui.Wrap(labels.EnvironmentsHelp).Muted().FillWidth()
						if ui.Button(a.S.Env.Manage).Outline().Icon(icons.Layers).Self(ui.Start).Clicked() {
							ui.After(func() { a.openEnvironment(t.CollectionID, "") })
						}
					}
				case collectionSettingsScripts:
					if t.TargetID == "" && !d.missing {
						a.scriptEditors(&d.scripts, &d.preScripts, &d.testScripts, a.S.Scripts.CollectionHelp, func() {
							if len(d.preScripts) > 0 {
								d.preScript = d.preScripts[0].Source
							}
							if len(d.testScripts) > 0 {
								d.testScript = d.testScripts[0].Source
							}
							t.Dirty = true
						})
					}
				}
			})
		})
	})
	a.syncCollectionSettingsDirty(t)
	if saveBtn.N() != nil {
		saveBtn.Disabled(d.missing || !t.Dirty || !d.valid())
	}
	a.collectionShareExportDialog(t, d)
	if a.shortcut(shortcutSave) {
		ui.After(func() { a.saveCollectionSettings(t) })
	}
}

// Count saved request nodes, including HTTP GraphQL bodies, but never folders.
// The overview and tree use the same definition and never include editor drafts.
func collectionRequestCounts(items []model.Item) (http, websocket, grpc int) {
	for _, item := range items {
		if item.Type == model.ItemRequest && item.Request != nil {
			switch {
			case isWebSocket(*item.Request):
				websocket++
			case item.Request.Method == model.MethodGRPC:
				grpc++
			default:
				http++
			}
		}
		httpCount, wsCount, grpcCount := collectionRequestCounts(item.Items)
		http, websocket, grpc = http+httpCount, websocket+wsCount, grpc+grpcCount
	}
	return
}

func (a *App) collectionOverview(t *Tab, col model.Collection, item *model.Item, exists, isModule bool) {
	// C.Bounds is the window, so subtract the shell's actual sidebar allocation.
	// Wide panes have independent scroll areas; narrow panes keep one reading order.
	width := ui.PageBounds().Width - RailWidth - a.sideSplit.Pos - Space2 - 2*Space4
	if width < 30*Space6 {
		ui.Scroll().FillWidth().Basis(0).Grow(1).MinHeight(0).Scrollbars().Label(a.S.Collections.SettingsContent).Children(func() {
			ui.Column().FillWidth().Gap(Space6).PadBottom(Space4).PadRight(Space3).Children(func() {
				a.collectionOverviewActions(t, col, item, exists)
				a.collectionOverviewGuide(t.TargetID != "", isModule)
			})
		})
		return
	}
	ui.Row().FillWidth().Basis(0).Grow(1).MinHeight(0).Gap(2 * Space6).Children(func() {
		ui.Key("api")
		ui.Scroll().Basis(0).Grow(1).MinWidth(0).FillHeight().MinHeight(0).Scrollbars().Label(a.S.Collections.APISection).Children(func() {
			a.collectionOverviewActions(t, col, item, exists)
		})
		ui.Key("guide")
		ui.Scroll().Basis(0).Grow(1).MinWidth(0).FillHeight().MinHeight(0).Scrollbars().Label(a.S.Collections.GuideSection).Children(func() {
			a.collectionOverviewGuide(t.TargetID != "", isModule)
		})
	})
}

func (a *App) collectionOverviewActions(t *Tab, col model.Collection, item *model.Item, exists bool) {
	s, theme := a.S.Collections, ui.PageTheme()
	items := col.Items
	if item != nil {
		items = item.Items
	}
	http, ws, grpc := collectionRequestCounts(items)
	n := collectionNode{collectionID: t.CollectionID, id: t.TargetID, name: col.Name, branch: true}
	if item != nil {
		n.name = item.Name
		n.module = item.ModuleID != ""
	}
	ui.Column().FillWidth().Gap(Space2).PadBottom(Space4).PadRight(Space3).Children(func() {
		ui.Text(s.APISection).Muted().FontSize(theme.Metrics.FontSizeS)
		ui.Divider()
		if t.TargetID == "" && ui.Button(s.RunCollection).Small().Outline().Icon(icons.Play).Self(ui.Start).Disabled(!exists).Clicked() {
			ui.After(func() { a.openCollectionRunner(t.CollectionID) })
		}
		for i, count := range []int{http, ws, grpc} {
			ui.KeyInt(i)
			ui.Row().FillWidth().PadY(Space2).Gap(Space3).Items(ui.Center).Children(func() {
				icon, protocol, action := icons.Send, "HTTP", s.NewRequest
				switch i {
				case 1:
					icon, protocol, action = icons.Activity, "WebSocket", s.NewWebSocket
				case 2:
					icon, protocol, action = icons.Binary, "gRPC", a.S.GRPC.NewRequest
				}
				ui.Icon(icon).Size(Space6, Space6).Color(theme.MutedForeground)
				ui.Column().Grow(1).MinWidth(0).Gap(Space1).Children(func() {
					ui.Text(protocol)
					ui.Text(fmt.Sprintf(s.RequestCount, count)).Muted().FontSize(theme.Metrics.FontSizeS)
				})
				if ui.Button(action).Icon(icons.Plus).IconOnly().Ghost().Disabled(!exists).Clicked() {
					ui.After(func() {
						switch i {
						case 1:
							a.newWebSocket(n)
						case 2:
							a.newGRPCRequest(n)
						default:
							a.newCollectionRequest(n)
						}
					})
				}
			})
		}
		ui.Text(s.OrganizeSection).Muted().FontSize(theme.Metrics.FontSizeS).PadTop(Space4)
		ui.Divider()
		ui.Row().FillWidth().PadY(Space2).Gap(Space3).Items(ui.Center).Children(func() {
			ui.Icon(icons.Folder).Size(Space6, Space6).Color(theme.MutedForeground)
			ui.Text(s.NewFolder).Grow(1)
			if ui.Button(s.NewFolder).Icon(icons.Plus).IconOnly().Ghost().Disabled(!exists).Clicked() {
				ui.After(func() { a.collectionNameDialog(collectionFolder, n) })
			}
		})
		if t.TargetID == "" {
			a.collectionShareExportEntry(t, exists)
			ui.Divider()
			ui.Row().FillWidth().PadY(Space2).Gap(Space3).Items(ui.Center).Children(func() {
				ui.Icon(icons.Download).Size(Space6, Space6).Color(theme.MutedForeground)
				ui.Column().Grow(1).MinWidth(0).Gap(Space1).Children(func() {
					ui.Text(s.NativeJSON)
					ui.Wrap(s.NativeJSONHelp).Muted().FontSize(theme.Metrics.FontSizeS)
				})
				if ui.Button(s.Export).Icon(icons.ChevronRight).IconOnly().Ghost().Disabled(!exists).Clicked() {
					ui.After(func() { a.exportCollection(t.CollectionID) })
				}
			})
			ui.Text(s.DangerSection).Muted().FontSize(theme.Metrics.FontSizeS).PadTop(Space4)
			ui.Divider()
			ui.Row().FillWidth().PadY(Space2).Gap(Space3).Items(ui.Center).Children(func() {
				ui.Icon(icons.TriangleAlert).Size(Space6, Space6).Color(theme.Danger)
				ui.Column().Grow(1).MinWidth(0).Gap(Space1).Children(func() {
					ui.Text(s.DeleteCollection)
					ui.Wrap(s.DeleteCollectionHelp).Muted().FontSize(theme.Metrics.FontSizeS)
				})
				if ui.Button(s.DeleteCollection).Small().Danger().Icon(icons.Trash2).Shrink(0).Disabled(!exists).Clicked() {
					ui.After(func() { a.collectionNameDialog(collectionDelete, n) })
				}
			})
		}
	})
}

func (a *App) collectionOverviewGuide(folder, isModule bool) {
	s, theme := a.S.Collections, ui.PageTheme()
	ui.Column().FillWidth().Gap(Space3).PadBottom(Space4).PadRight(Space3).Children(func() {
		ui.Text(s.GuideSection).Muted().FontSize(theme.Metrics.FontSizeS)
		ui.Divider()
		ui.Wrap(s.GuideIntro)
		for i, section := range [][2]string{{s.GuideScopeTitle, s.GuideScope}, {s.GuideVariablesTitle, s.GuideVariables}, {s.GuideAuthTitle, s.GuideAuth}, {s.GuideEditingTitle, s.GuideEditing}} {
			ui.KeyInt(i)
			ui.Column().FillWidth().Gap(Space2).Children(func() {
				ui.Text(section[0]).Bold().FontSize(theme.Metrics.FontSizeM + Space1)
				body := section[1]
				if i == 0 {
					if isModule {
						body = s.GuideModuleScope
					} else if folder {
						body = s.GuideFolderScope
					}
				}
				ui.Wrap(body).Color(theme.MutedForeground)
			})
		}
	})
}
