package gui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/outline"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// collectionsState is the collections pane's and save dialog's UI state.
// Owned by the collections PR.
type collectionsState struct {
	revision                        uint64
	tree                            ui.TreeState
	all, visible, filtered          []collectionNode
	expanded                        map[string]bool
	expansionDir                    string
	keys                            map[string]int
	nextKey                         int
	ready                           bool
	label                           func(int) string
	collectionIDs                   []string
	collectionNames                 map[string]string
	settingsFormat                  string
	countFormat                     string
	filter, appliedFilter           string
	workspaceID                     string
	rootEnd                         collectionNode
	dropIndent                      float32
	dropSibling                     int
	dropWhere                       ui.TreeDrop
	dropOnGuide                     bool
	addOpen                         bool
	selected                        collectionNode
	activeCollection, activeRequest string
	activeSettings                  bool
	settings                        map[int]*collectionSettingsDraft
	runner                          collectionRunnerState

	dialogOpen bool
	dialog     collectionDialog
	target     collectionNode
	name       string

	saveOpen                             bool
	saveTab                              *Tab
	saveName, saveCollection, saveFolder string
	saveError                            string
	inlineCollection                     bool
	newCollectionName                    string
	folderCollection                     string
	folderIDs                            []string
	folderNames                          map[string]string
	collectionLabel, folderLabel         func(string) string
}

type collectionNode struct {
	collectionID, id, parentID, name string
	settings                         string
	countLabel                       string
	method                           model.Method
	depth, key                       int
	requests                         int
	module, branch                   bool
}

type collectionDialog uint8

const (
	collectionCreate collectionDialog = iota
	collectionFolder
	collectionModule
	collectionRename
	collectionDelete
)

const collectionFolderIconSize float32 = 14
const collectionTreePadding float32 = 6

func collectionTreeGuides(indent float32, depth int) {
	// Viva caps the displayed depth at 31. Align guides with ancestor icons.
	depth = min(depth, 31)
	left := collectionFolderIconSize/2 - float32(depth)*indent
	for level := range depth {
		ui.KeyInt(level)
		ui.Slot().Absolute().Left(left + float32(level)*indent).
			Top(0).Bottom(0).Width(1).Background(ui.PageTheme().Border)
	}
}

func collectionTreeRowHeight(theme *ui.Theme) float32 {
	switch {
	case theme.Metrics.FontSizeS <= 11:
		return Space6
	case theme.Metrics.FontSizeS >= 14:
		return Space6 + Space1 + 2
	default:
		return Space6 + Space1
	}
}

func (a *App) collectionMethodBadge(method model.Method) ui.Box {
	fontSize := max(ui.PageTheme().Metrics.FontSizeS-1, 10)
	minWidth := float32(38)
	switch {
	case fontSize <= 10:
		minWidth = 34
	case fontSize >= 13:
		minWidth = 46
	}
	color := a.palette.MethodColor(method)
	return ui.Row().MinWidth(minWidth).Shrink(0).Items(ui.Center).Children(func() {
		ui.Text(string(method)).FontSize(fontSize).Mono().Bold().Color(color).Shrink(0)
	})
}

// The temporary drop row uses key zero. Real item keys start at one.
func (s *collectionsState) treeRow(i int) collectionNode {
	if i == len(s.visible) {
		return s.rootEnd
	}
	return s.visible[i]
}

func (s *collectionsState) node(i int) ui.TreeNode {
	n := s.treeRow(i)
	if i == len(s.visible) {
		return ui.TreeNode{Height: 2 * s.tree.RowHeight}
	}
	depth := max(n.depth-1, 0)
	// The row handles folder activation. Branch would add Viva's disclosure button.
	return ui.TreeNode{Depth: depth, Selected: n.branch == s.activeSettings && n.collectionID == s.activeCollection && n.id == s.activeRequest}
}

func (s *collectionsState) nodeKey(n collectionNode) string { return n.collectionID + "/" + n.id }
func (s *collectionsState) rowKey(i int) int                { return s.treeRow(i).key }
func (s *collectionsState) rowLabel(i int) string           { return s.treeRow(i).name }

// sameItems compares the service's hierarchy with the cached descriptions without
// allocating another flattened tree. Request contents are read fresh on opening.
func (s *collectionsState) sameItems(colID, parentID string, items outline.Tree, at *int, depth int) bool {
	for i := range items.Len() {
		item := items.At(i)
		if *at >= len(s.all) {
			return false
		}
		n := s.all[*at]
		if n.collectionID != colID || n.id != item.ID || n.parentID != parentID || n.name != item.Name || n.method != item.Method || n.depth != depth || n.module != (item.ModuleID != "") || n.branch != (item.Type == model.ItemFolder) {
			return false
		}
		*at++
		if !s.sameItems(colID, item.ID, item.Items, at, depth+1) {
			return false
		}
	}
	return true
}

func (s *collectionsState) matches(cols []outline.Collection) bool {
	at := 0
	for _, col := range cols {
		if at >= len(s.all) {
			return false
		}
		n := s.all[at]
		if n.collectionID != col.ID || n.id != "" || n.name != col.Name {
			return false
		}
		at++
		if !s.sameItems(col.ID, "", col.Items, &at, 1) {
			return false
		}
	}
	return at == len(s.all)
}

// Build the tree in display order and accumulate counts on the way back
// up. Each item is visited once, even in deeply nested folders.
func (s *collectionsState) appendBranch(n collectionNode, items outline.Tree, previous map[string]int) int {
	k := s.nodeKey(n)
	n.key = previous[k]
	if n.key == 0 {
		s.nextKey++
		n.key = s.nextKey
	}
	s.keys[k] = n.key
	index := len(s.all)
	s.all = append(s.all, n)
	total := 0
	for i := range items.Len() {
		item := items.At(i)
		child := collectionNode{collectionID: n.collectionID, id: item.ID, parentID: n.id, name: item.Name, depth: n.depth + 1, module: item.ModuleID != "", branch: item.Type == model.ItemFolder}
		if item.HasRequest {
			child.method = item.Method
			if item.Type == model.ItemRequest {
				total++
			}
		}
		total += s.appendBranch(child, item.Items, previous)
	}
	if n.branch {
		s.all[index].requests = total
		s.all[index].countLabel = fmt.Sprintf(s.countFormat, total)
	}
	return total
}

func (s *collectionsState) workspaceFolderState() (hasFolders, hasCollapsed, hasExpanded bool) {
	for _, n := range s.all {
		if n.collectionID != s.workspaceID || n.id == "" || !n.branch {
			continue
		}
		hasFolders = true
		if s.expanded[s.nodeKey(n)] {
			hasExpanded = true
		} else {
			hasCollapsed = true
		}
	}
	return hasFolders, hasCollapsed, hasExpanded
}

func (s *collectionsState) setFolderExpanded(n collectionNode, expanded bool) bool {
	key := s.nodeKey(n)
	if n.id == "" || s.expanded[key] == expanded {
		return false
	}
	if expanded {
		s.expanded[key] = true
	} else {
		delete(s.expanded, key)
	}
	return true
}

func (a *App) setWorkspaceFoldersExpanded(expanded bool) {
	s := &a.collections
	changed := false
	for _, n := range s.all {
		if n.collectionID == s.workspaceID && n.branch && s.setFolderExpanded(n, expanded) {
			changed = true
		}
	}
	if changed {
		s.flattenVisible()
		a.saveCollectionExpansion()
	}
}

func (s *collectionsState) flattenVisible() {
	clear(s.filtered)
	s.filtered = s.filtered[:0]
	query := strings.ToLower(strings.TrimSpace(s.filter))
	s.appliedFilter = s.filter
	// Flat workspaces need no second copy. Keep the filtered buffer separate
	// so clearing a search never overwrites the canonical nodes.
	if query == "" {
		start := slices.IndexFunc(s.all, func(n collectionNode) bool { return n.collectionID == s.workspaceID && n.id == "" })
		if start >= 0 {
			start++
			end := start
			for end < len(s.all) && s.all[end].depth == 1 && !s.all[end].branch && s.all[end].id != "" {
				end++
			}
			if end == len(s.all) || s.all[end].depth == 0 {
				s.visible = s.all[start:end:end]
				return
			}
		}
	}
	hiddenBelow := -1
	for i, n := range s.all {
		if n.collectionID != s.workspaceID || n.id == "" {
			continue
		}
		if query != "" {
			match := strings.Contains(strings.ToLower(n.name), query)
			for j := i + 1; !match && j < len(s.all) && s.all[j].depth > n.depth; j++ {
				match = strings.Contains(strings.ToLower(s.all[j].name), query)
			}
			if match {
				s.filtered = append(s.filtered, n)
			}
			continue
		}
		if hiddenBelow >= 0 && n.depth > hiddenBelow {
			continue
		}
		hiddenBelow = -1
		s.filtered = append(s.filtered, n)
		if n.branch && !s.expanded[s.nodeKey(n)] {
			hiddenBelow = n.depth
		}
	}
	s.visible = s.filtered
}

func (a *App) collectionOutline() []outline.Collection {
	if source, ok := a.Svc.Collections.(interface{ Outline() []outline.Collection }); ok {
		return source.Outline()
	}
	cols := a.Svc.Collections.List()
	out := make([]outline.Collection, len(cols))
	for i, col := range cols {
		out[i] = outline.From(col)
	}
	return out
}

func (a *App) refreshCollections() {
	s := &a.collections
	expansionLoaded := a.loadCollectionExpansion()
	if !s.ready {
		s.tree.Node, s.tree.Key, s.label = s.node, s.rowKey, s.rowLabel
		s.tree.RowHeight = collectionTreeRowHeight(&a.theme)
		s.tree.CanDrop = s.canDrop
		s.collectionLabel = func(id string) string { return s.collectionNames[id] }
		s.folderLabel = func(id string) string {
			if id == "" {
				return a.S.Collections.Root
			}
			return s.folderNames[id]
		}
	}
	text := a.S.Collections
	revision := snapshotRevision(a.Svc.Collections)
	if revision != 0 && s.ready && revision == s.revision && s.settingsFormat == text.SettingsFor && s.countFormat == text.SidebarCount {
		if expansionLoaded {
			s.flattenVisible()
		}
		return
	}
	// Sample before List so a concurrent write can only cause an extra refresh.
	s.revision = revision
	cols := a.collectionOutline()
	if s.ready && s.settingsFormat == text.SettingsFor && s.countFormat == text.SidebarCount && s.matches(cols) {
		if expansionLoaded {
			s.flattenVisible()
		}
		return
	}
	s.ready = true
	s.settingsFormat, s.countFormat = text.SettingsFor, text.SidebarCount
	// Reuse identities for surviving nodes without retaining deleted IDs.
	previousKeys := s.keys
	capacity := len(cols)
	for i := range cols {
		capacity += cols[i].Items.Len()
	}
	s.keys = make(map[string]int, capacity)
	clear(s.all)
	clear(s.collectionIDs)
	s.all, s.collectionIDs = s.all[:0], s.collectionIDs[:0]
	if cap(s.all) < capacity || cap(s.all) > 4*capacity && cap(s.all) > 1024 {
		s.all = make([]collectionNode, 0, capacity)
	}
	s.collectionNames = make(map[string]string, len(cols))
	for _, col := range cols {
		s.collectionIDs = append(s.collectionIDs, col.ID)
		s.collectionNames[col.ID] = col.Name
		s.appendBranch(collectionNode{collectionID: col.ID, name: col.Name, branch: true}, col.Items, previousKeys)
	}
	// Distinguish header settings controls for collections with the same name.
	rootNames := make(map[string]int)
	for _, col := range cols {
		rootNames[col.Name]++
	}
	for i := range s.all {
		n := &s.all[i]
		if n.id == "" {
			n.settings = fmt.Sprintf(text.SettingsFor, n.name)
			if rootNames[n.name] > 1 {
				n.settings = fmt.Sprintf(text.SettingsForTarget, n.name, s.nodeKey(*n))
			}
		}
	}
	s.folderCollection = "" // invalidate the save dialog's folder choices too
	// Deletion and external imports can invalidate the creation menu's target.
	selected := collectionNode{}
	for _, n := range s.all {
		if n.collectionID == s.selected.collectionID && n.id == s.selected.id {
			selected = n
			break
		}
	}
	s.selected = selected
	s.flattenVisible()
}

// collectionsPane shows the collection tree; choosing a request opens it.
func (a *App) collectionsPane() {
	a.refreshCollections()
	s, text, theme := &a.collections, a.S.Collections, ui.PageTheme()
	settings := a.Svc.Settings.Get()
	doubleClickFolders := !settings.SingleClickFolders
	s.tree.RowHeight = collectionTreeRowHeight(theme)
	if id := a.workspaceCollectionID(); id != s.workspaceID {
		s.workspaceID = id
		s.filter = ""
		s.selected = collectionNode{}
		s.tree.ScrollTo(0, ui.ListStart)
		s.flattenVisible()
	}
	active := a.Active()
	s.activeCollection, s.activeRequest, s.activeSettings = "", "", false
	if active != nil {
		s.activeCollection, s.activeRequest = active.CollectionID, active.Request.ID
		s.activeSettings = active.Kind == collectionSettingsTabKind
		if s.activeSettings {
			s.activeRequest = active.TargetID
		}
	}
	ui.Column().Fill().Children(func() {
		ui.Column().FillWidth().PadX(Space3).PadY(Space2).Gap(Space2).Children(func() {
			headerTitle := a.S.Shell.APIs
			totalCount := ""
			var rootNode collectionNode
			hasRoot := false
			for _, n := range s.all {
				if n.collectionID == s.workspaceID && n.id == "" {
					rootNode = n
					hasRoot = true
					headerTitle = n.name
					totalCount = fmt.Sprintf("%d", n.requests)
					break
				}
			}
			ui.Row().FillWidth().Items(ui.Center).Gap(Space1).Children(func() {
				if hasRoot {
					rootSelected := s.activeSettings && s.activeCollection == rootNode.collectionID && s.activeRequest == ""
					ui.Key("sidebar-col-header")
					headerHit := ui.Row().Grow(1).MinWidth(0).Items(ui.Center).Gap(Space1).
						PadY(Space1).Radius(theme.Metrics.RadiusControl).
						HitWith(ui.ID(), rootNode.name, gfx.HitOptions{Role: gfx.RoleButton, Selected: rootSelected}).
						Hover(ui.Look{}.Background(theme.Hover))
					headerHit.Children(func() {
						title := ui.Text(headerTitle).FontSize(theme.Metrics.FontSizeM).Bold().Grow(1).MinWidth(0).Ellipsis()
						if rootSelected {
							title.Color(theme.Primary)
						}
						if totalCount != "" {
							ui.Text(totalCount).FontSize(theme.Metrics.FontSizeS).Mono().Color(theme.Primary).
								Background(a.palette.RailActive).
								Radius(theme.Metrics.RadiusItem()).PadX(6).Shrink(0)
						}
					})
					if headerHit.Clicked() {
						n := rootNode
						ui.After(func() { s.selected = n })
					}
					ui.ContextMenu(headerHit, func(menu *ui.MenuItems) { a.collectionMenu(menu, rootNode) })
					if hasFolders, hasCollapsed, _ := s.workspaceFolderState(); hasFolders {
						expandLabel, expandIcon, expandNext := text.CollapseAll, icons.ChevronsDownUp, false
						if hasCollapsed {
							expandLabel, expandIcon, expandNext = text.ExpandAll, icons.ChevronsUpDown, true
						}
						ui.Key("sidebar-col-expand")
						if ui.Button(expandLabel).Icon(expandIcon).IconOnly().Ghost().Size(28, 28).Tooltip(expandLabel).Disabled(strings.TrimSpace(s.filter) != "").Clicked() {
							next := expandNext
							ui.After(func() { a.setWorkspaceFoldersExpanded(next) })
						}
					}
					gearName := rootNode.settings
					ui.Key("sidebar-col-settings")
					if ui.Button(gearName).Icon(icons.Settings).IconOnly().Ghost().Size(28, 28).Tooltip(gearName).Clicked() {
						n := rootNode
						ui.After(func() { s.selected = n; a.openCollectionSettings(n, collectionSettingsGeneral) })
					}
				} else {
					ui.Text(headerTitle).FontSize(theme.Metrics.FontSizeM).Bold().Grow(1).MinWidth(0).Ellipsis()
				}
				add := ui.Button(text.Add).Icon(icons.Plus).IconOnly().Ghost().Background(a.palette.RailActive).Color(theme.Primary).Size(28, 28).Tooltip(text.Add)
				if add.Clicked() {
					s.addOpen = !s.addOpen
				}
				ui.Menu(add, &s.addOpen, func(menu *ui.MenuItems) {
					if menu.Item(text.NewCollection).Icon(icons.Plus).Clicked() {
						ui.After(func() { a.collectionNameDialog(collectionCreate, collectionNode{}) })
					}
					folderTarget := s.selected
					if folderTarget.collectionID == "" && hasRoot {
						folderTarget = rootNode
					}
					if !settings.DisableModuleURLs && menu.Item(text.NewModule).Icon(icons.Package).Disabled(!hasRoot).Clicked() {
						ui.After(func() { a.collectionNameDialog(collectionModule, rootNode) })
					}
					if menu.Item(text.NewFolder).Icon(icons.Folder).Disabled(folderTarget.collectionID == "").Clicked() {
						n := folderTarget
						if !n.branch {
							n.id = n.parentID
						}
						ui.After(func() { a.collectionNameDialog(collectionFolder, n) })
					}
					if menu.Item(text.NewRequest).Icon(icons.Send).Clicked() {
						ui.After(func() {
							if s.selected.collectionID == "" {
								a.newCollectionTab()
							} else {
								n := s.selected
								if !n.branch {
									n.id = n.parentID
								}
								a.newCollectionRequest(n)
							}
						})
					}
					if menu.Item(text.NewWebSocket).Icon(icons.Activity).Clicked() {
						ui.After(func() {
							n := s.selected
							if !n.branch {
								n.id = n.parentID
							}
							a.newWebSocket(n)
						})
					}
					if menu.Item(text.NewGraphQL).Icon(icons.Braces).Clicked() {
						ui.After(func() {
							if s.selected.collectionID == "" {
								a.newGraphQLTab()
							} else {
								n := s.selected
								if !n.branch {
									n.id = n.parentID
								}
								a.newCollectionGraphQLRequest(n)
							}
						})
					}
					if menu.Item(text.NewSSE).Icon(icons.Radio).Clicked() {
						n := s.selected
						if !n.branch {
							n.id = n.parentID
						}
						ui.After(func() { a.newSSERequest(n) })
					}
					if menu.Item(a.S.GRPC.NewRequest).Icon(icons.Binary).Clicked() {
						n := s.selected
						if !n.branch {
							n.id = n.parentID
						}
						ui.After(func() { a.newGRPCRequest(n) })
					}
					a.soapMenuItems(menu, s.selected)
					menu.Separator()
					if menu.Item(a.S.Import.Title).Icon(icons.Download).Clicked() {
						ui.After(a.openImportDialog)
					}
					if menu.Item(a.S.Import.ClipboardCurl).Icon(icons.SquareTerminal).Clicked() {
						ui.After(a.importCurlFromClipboard)
					}
				})
			})
		})
		if s.workspaceID != "" {
			// Declare the bottom filter before the tree so edits affect this frame.
			ui.Key("sidebar-filter")
			ui.Row().Absolute().Left(Space2).Right(Space2).Bottom(Space2).Children(func() {
				filter := ui.TextField(&s.filter, text.WorkspaceFilter, text.WorkspaceFilter).Icon(icons.Search).
					Height(theme.Metrics.ControlHeight).FillWidth().Background(theme.Card).Border(1, theme.Border)
				if s.filter != "" && filter.Action(icons.X, text.ClearFilter).ActionClicked() {
					s.filter = ""
				}
			})
		}
		ui.Row().FillWidth().Height(1).Background(a.palette.BorderSubtle)
		if s.workspaceID == "" {
			ui.Column().FillWidth().Pad(Space3).Gap(Space2).Children(func() {
				ui.Paragraph(text.WorkspaceEmpty, 0).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
				if !s.addOpen && !s.dialogOpen && !a.titlebar.collectionsOpen {
					if ui.Button(text.NewCollection).Icon(icons.Plus).Outline().FillWidth().Clicked() {
						ui.After(func() { a.collectionNameDialog(collectionCreate, collectionNode{}) })
					}
				}
				if ui.Button(a.S.Import.Title).Icon(icons.Download).Ghost().FillWidth().Clicked() {
					ui.After(a.openImportDialog)
				}
			})
			return
		}
		// Read the bound string after declaring the editor, before the Tree reads
		// its rows. Text input arrives in a regular repaint rather than a click.
		if s.appliedFilter != s.filter {
			s.flattenVisible()
		}
		ui.Column().FillWidth().Grow(1).MinHeight(0).Pad(collectionTreePadding).Children(func() {
			if len(s.visible) == 0 {
				filtering := strings.TrimSpace(s.filter) != ""
				message, icon := text.WorkspaceStart, icons.FolderOpen
				if filtering {
					message, icon = text.WorkspaceNoMatches, icons.Search
				}
				ui.Column().FillWidth().PadX(Space2).PadY(Space6).Gap(Space3).Items(ui.Center).Children(func() {
					ui.Icon(icon).Size(Space6, Space6).Color(theme.MutedForeground)
					ui.Paragraph(message, 0).FillWidth().TextCenter().FontSize(theme.Metrics.FontSizeS).Muted()
					if !filtering && ui.Button(text.WorkspaceImport).Icon(icons.Download).Small().Outline().Clicked() {
						ui.After(a.openImportDialog)
					}
				})
			}
			indent := s.tree.IndentValue(theme)
			s.dropIndent = indent
			filtering := strings.TrimSpace(s.filter) != ""
			rows := len(s.visible)
			if s.tree.Dragging() && rows > 0 {
				s.rootEnd = collectionNode{collectionID: s.workspaceID, name: text.MoveToRootEnd}
				rows++
			}
			ui.Tree(&s.tree, rows, s.label, func(i int) {
				n := s.treeRow(i)
				ui.KeyInt(n.key)
				if i == len(s.visible) {
					ui.Row().Grow(1).FillHeight().Items(ui.Center).Children(func() {
						ui.Text(n.name).Muted().FontSize(theme.Metrics.FontSizeS).Ellipsis()
					})
					return
				}
				node := s.node(i)
				selected := node.Selected
				id := s.tree.RowID(i)
				expanded := n.branch && (filtering || s.expanded[s.nodeKey(n)])
				row := ui.Row().Grow(1).FillHeight().Gap(6).Items(ui.Center).Radius(theme.Metrics.RadiusControl).
					HitWith(id, n.name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected, Expandable: n.branch, Expanded: expanded})
				if n.branch {
					row.Gap(Space1)
					// In single-click mode, the first click of a double-click already toggled the folder.
					if !filtering && row.Clicked() && (row.DoubleClicked() == doubleClickFolders || ui.Canvas().ClickedByKey(id)) {
						ui.After(func() {
							s.setFolderExpanded(n, !expanded)
							s.flattenVisible()
							a.saveCollectionExpansion()
						})
					}
				}
				if dragSrc, _, dragging := s.tree.DragSource(); dragging && dragSrc == i {
					row.Opacity(0.45)
				}
				row.Children(func() {
					if node.Depth > 0 {
						ui.Key("guides")
						collectionTreeGuides(indent, node.Depth)
					}
					if n.branch {
						icon := icons.Folder
						if expanded {
							icon = icons.FolderOpen
						}
						if n.module && !settings.DisableModuleURLs {
							icon = icons.Package
						}
						ui.Icon(icon).Size(collectionFolderIconSize, collectionFolderIconSize).Color(theme.Primary)
					} else {
						a.collectionMethodBadge(n.method)
					}
					label := ui.Text(n.name).FontSize(theme.Metrics.FontSizeS).Grow(1).Ellipsis()
					if n.branch {
						label.Bold()
					}
					if selected {
						label.Color(theme.Foreground).Bold()
					}
					if n.branch {
						ui.Text(n.countLabel).Muted().FontSize(10).Mono().PadX(Space1).Shrink(0)
					}
				})
				ui.ContextMenu(row, func(menu *ui.MenuItems) { a.collectionMenu(menu, n) })
			}).FillWidth().Grow(1)
			if dragSrc, dragAt, dragging := s.tree.DragSource(); dragging && dragSrc >= 0 && dragSrc < len(s.visible) {
				dragged := s.visible[dragSrc]
				if s.dropOnGuide && s.dropSibling < len(s.visible) {
					format := text.DropBefore
					if s.dropWhere == ui.TreeDropAfter {
						format = text.DropAfter
					}
					dragged.name = fmt.Sprintf(format, s.visible[s.dropSibling].name)
				}
				bounds := ui.PageBounds()
				ghostW := min(max(a.sideSplit.Pos-Space4, 160), 240)
				ghostH := s.tree.RowHeight
				gx := min(max(dragAt.X+Space3, bounds.X+Space1), max(bounds.X+bounds.Width-ghostW-Space1, bounds.X))
				gy := min(max(dragAt.Y-ghostH/2, bounds.Y+Space1), max(bounds.Y+bounds.Height-ghostH-Space1, bounds.Y))
				ui.Overlay(ui.OverlaySpec{Band: ui.LayerDrag, Bounds: gfx.Rect{X: gx, Y: gy, Width: ghostW, Height: ghostH}}).Children(func() {
					ui.Key("tree-drag-ghost")
					ui.Row().Fill().PadX(Space2).Gap(Space1).Items(ui.Center).
						Background(a.palette.Elevated).Border(1, theme.Primary).Radius(theme.Metrics.RadiusControl).
						Opacity(0.92).Children(func() {
						if dragged.branch {
							icon := icons.Folder
							if dragged.module && !settings.DisableModuleURLs {
								icon = icons.Package
							}
							ui.Icon(icon).Size(14, 14).Color(theme.Primary)
						} else {
							a.collectionMethodBadge(dragged.method)
						}
						ui.Text(dragged.name).FontSize(theme.Metrics.FontSizeS).Bold().Grow(1).MinWidth(0).Ellipsis()
					})
				})
			}
			if i, ok := s.tree.Chosen(); ok && i < len(s.visible) {
				n := s.visible[i]
				ui.After(func() {
					s.selected = n
					if !n.branch {
						a.openCollectionRequest(n)
					}
				})
			}
			if move, ok := s.tree.Dropped(); ok {
				from, to := s.visible[move.From], s.treeRow(move.To)
				intoFirstChild := move.Where == ui.TreeDropAfter && s.hasVisibleChildren(move.To)
				if s.dropOnGuide && s.dropSibling < len(s.visible) {
					to, intoFirstChild = s.visible[s.dropSibling], false
				}
				ui.After(func() { a.moveCollectionItemAt(from, to, move.Where, intoFirstChild) })
			}
			// Viva evaluates CanDrop during painting for the next frame.
			s.dropOnGuide = false
		})
		ui.Divider()
		folderOverview := s.activeSettings && active.TargetID != ""
		ui.Key("sidebar-footer")
		ui.Row().MarginBottom(theme.Metrics.ControlHeight + Space2).FillWidth().PadX(Space2).PadY(Space2).Gap(Space1).Items(ui.Center).Shrink(0).Children(func() {
			if !folderOverview {
				if ui.Button(text.RunCollection).Icon(icons.Play).Small().Outline().PadX(Space1).Grow(1).Clicked() {
					colID := s.workspaceID
					ui.After(func() { a.openCollectionRunner(colID) })
				}
			}
			cookiesBtn := ui.Button(a.S.Response.Cookies).Icon(icons.Cookie).Small().Outline().PadX(Space1).Tooltip(a.S.Response.Cookies)
			if folderOverview {
				cookiesBtn.Grow(1)
			} else {
				cookiesBtn.Shrink(0)
				if a.sideSplit.Pos < Space6*10 || theme.Metrics.FontSizeS > Space3 {
					cookiesBtn.IconOnly()
				}
			}
			if cookiesBtn.Clicked() {
				ui.After(func() { a.ensureP1().cookiesUI.open = true })
			}
		})
	})
}

func (a *App) newCollectionTab() {
	a.NewTab()
	a.Main, a.Section = PageWorkbench, SectionAPIs
}

func (a *App) newGraphQLTab() {
	a.newCollectionTab()
	a.initGraphQLRequest(a.Active())
}

func (a *App) focusWorkspaceCollection(id string) {
	a.selectWorkspaceCollection(id)
	a.SelectSection(SectionAPIs)
	if a.workspaceCollectionID() == id {
		return
	}
	standalone := -1
	for index := len(a.tabs) - 1; index >= 0; index-- {
		tab := a.tabs[index]
		if tab.CollectionID == id {
			a.active = index
			return
		}
		if standalone < 0 && tab.CollectionID == "" {
			standalone = index
		}
	}
	if standalone >= 0 {
		a.active = standalone
	} else {
		a.NewTab()
	}
}

func (s *collectionsState) hasVisibleChildren(i int) bool {
	return i >= 0 && i+1 < len(s.visible) && s.visible[i].branch && s.visible[i+1].depth > s.visible[i].depth
}

func (s *collectionsState) isDescendant(colID, ancestorID, nodeID string) bool {
	if ancestorID == "" || nodeID == "" {
		return false
	}
	for parent := nodeID; parent != ""; {
		if parent == ancestorID {
			return true
		}
		found := false
		for _, n := range s.all {
			if n.collectionID == colID && n.id == parent {
				parent, found = n.parentID, true
				break
			}
		}
		if !found {
			return false
		}
	}
	return false
}

func (s *collectionsState) isImmediatelyBeforeSibling(a, b int) bool {
	if a >= b {
		return false
	}
	na, nb := s.visible[a], s.visible[b]
	if na.collectionID != nb.collectionID || na.parentID != nb.parentID {
		return false
	}
	for i := a + 1; i < b; i++ {
		if s.visible[i].collectionID == na.collectionID && s.visible[i].parentID == na.parentID {
			return false
		}
	}
	return true
}

// Reorder siblings before/after any visible item, or drop inside a folder.
// Collection roots cannot themselves be moved, and a folder cannot drop into
// or around its own descendants.
func (s *collectionsState) canDrop(from, to int, where ui.TreeDrop) bool {
	if to == len(s.visible) && s.tree.Dragging() {
		return where == ui.TreeDropAfter && from >= 0 && from < len(s.visible) && s.visible[from].collectionID == s.workspaceID
	}
	if from < 0 || to < 0 || from >= len(s.visible) || to >= len(s.visible) || from == to {
		return false
	}
	// Pointing at a guide selects that ancestor as a sibling anchor.
	// Over an expanded folder's own icon, its lower edge means after
	// the whole subtree. Over its name it still means first child.
	sibling := false
	if _, at, dragging := s.tree.DragSource(); dragging && s.dropIndent > 0 {
		level := max(0, int((at.X-RailWidth-collectionTreePadding)/s.dropIndent))
		depth := s.visible[to].depth - 1
		if level < depth {
			if where == ui.TreeDropInside {
				return false
			}
			for to > 0 && s.visible[to].depth > level+1 {
				to--
			}
			sibling = true
		} else if level == depth && where == ui.TreeDropAfter && s.hasVisibleChildren(to) {
			sibling = true
		}
	}
	if !s.canPlace(from, to, where, sibling) {
		return false
	}
	s.dropOnGuide, s.dropSibling, s.dropWhere = sibling, to, where
	return true
}

func (s *collectionsState) canPlace(from, to int, where ui.TreeDrop, sibling bool) bool {
	source, target := s.visible[from], s.visible[to]
	if source.module && (target.collectionID != source.collectionID || target.parentID != "" || where == ui.TreeDropInside || where == ui.TreeDropAfter && !sibling && s.hasVisibleChildren(to)) {
		return false
	}
	if source.id == "" {
		return false
	}
	if source.collectionID == target.collectionID && (source.id == target.id || s.isDescendant(target.collectionID, source.id, target.id)) {
		return false
	}
	switch where {
	case ui.TreeDropInside:
		if !target.branch {
			return false
		}
		if source.collectionID == target.collectionID && source.parentID == target.id {
			return false
		}
		return true
	case ui.TreeDropBefore:
		if target.id == "" {
			return false
		}
		// Accept an unchanged guide position so Viva won't fall back to
		// the opposite side of the folder.
		return sibling || !s.isImmediatelyBeforeSibling(from, to)
	case ui.TreeDropAfter:
		if target.id == "" {
			return false
		}
		if !sibling && s.hasVisibleChildren(to) {
			if source.collectionID == target.collectionID && source.parentID == target.id && to+1 == from {
				return false
			}
			return true
		}
		return sibling || !s.isImmediatelyBeforeSibling(to, from)
	default:
		return false
	}
}

// Copy the hierarchy before mutation: in-memory services may return shared slices.
func cloneCollectionItems(items []model.Item) []model.Item {
	out := append([]model.Item(nil), items...)
	for i := range out {
		out[i].Items = cloneCollectionItems(out[i].Items)
	}
	return out
}

func insertCollectionItemRelative(items []model.Item, targetID string, before bool, item model.Item) ([]model.Item, bool) {
	for i := range items {
		if items[i].ID == targetID {
			at := i + 1
			if before {
				at = i
			}
			out := make([]model.Item, 0, len(items)+1)
			out = append(out, items[:at]...)
			out = append(out, item)
			out = append(out, items[at:]...)
			return out, true
		}
		if items[i].Type == model.ItemFolder {
			if sub, ok := insertCollectionItemRelative(items[i].Items, targetID, before, item); ok {
				items[i].Items = sub
				return items, true
			}
		}
	}
	return items, false
}

func prependCollectionItem(items []model.Item, parentID string, item model.Item) ([]model.Item, bool) {
	if parentID == "" {
		out := make([]model.Item, 0, len(items)+1)
		out = append(out, item)
		out = append(out, items...)
		return out, true
	}
	parent := model.FindItem(items, parentID)
	if parent == nil || parent.Type != model.ItemFolder {
		return items, false
	}
	out := make([]model.Item, 0, len(parent.Items)+1)
	out = append(out, item)
	out = append(out, parent.Items...)
	parent.Items = out
	return items, true
}

func placeCollectionItem(items []model.Item, to collectionNode, where ui.TreeDrop, intoFirstChild bool, moved model.Item) ([]model.Item, bool) {
	switch {
	case where == ui.TreeDropInside || (where == ui.TreeDropAfter && to.id == ""):
		return model.InsertItem(items, to.id, moved)
	case intoFirstChild:
		return prependCollectionItem(items, to.id, moved)
	default:
		return insertCollectionItemRelative(items, to.id, where == ui.TreeDropBefore, moved)
	}
}

func (a *App) moveCollectionItem(from, to collectionNode) {
	a.moveCollectionItemAt(from, to, ui.TreeDropInside, false)
}

func (a *App) moveCollectionItemAt(from, to collectionNode, where ui.TreeDrop, intoFirstChild bool) {
	source, ok := a.Svc.Collections.Get(from.collectionID)
	if !ok {
		return
	}
	source.Items = cloneCollectionItems(source.Items)
	item := model.FindItem(source.Items, from.id)
	if item == nil || from.collectionID == to.collectionID && (to.id == from.id || model.FindItem(item.Items, to.id) != nil) {
		return
	}
	if item.ModuleID != "" && (from.collectionID != to.collectionID || to.parentID != "" || where == ui.TreeDropInside || intoFirstChild) {
		return
	}
	moved := *item
	var removed bool
	source.Items, removed = model.RemoveItem(source.Items, from.id)
	if !removed {
		return
	}
	if from.collectionID == to.collectionID {
		var inserted bool
		source.Items, inserted = placeCollectionItem(source.Items, to, where, intoFirstChild, moved)
		if !inserted || a.collectionError(a.Svc.Collections.Save(source)) {
			return
		}
	} else {
		target, exists := a.Svc.Collections.Get(to.collectionID)
		if !exists {
			return
		}
		previous := target
		target.Items = cloneCollectionItems(target.Items)
		var inserted bool
		target.Items, inserted = placeCollectionItem(target.Items, to, where, intoFirstChild, moved)
		if !inserted || a.collectionError(a.Svc.Collections.Save(target)) {
			return
		}
		if a.collectionError(a.Svc.Collections.Save(source)) {
			a.collectionError(a.Svc.Collections.Save(previous))
			return
		}
		for _, tab := range a.tabs {
			if tab.CollectionID == from.collectionID && (tab.Request.ID == moved.ID || model.FindItem(moved.Items, tab.Request.ID) != nil) {
				tab.CollectionID = to.collectionID
			}
		}
	}
	if where == ui.TreeDropInside || intoFirstChild {
		a.expandCollectionFolder(to)
	}
	a.refreshCollections()
}

// Keep the sidebar preferences alongside the collections so data directory
// migration carries them along. The collection loader only reads .json files.
const collectionExpansionFile = ".expanded"

func (a *App) loadCollectionExpansion() bool {
	s := &a.collections
	dir := a.settings.dir
	if s.expanded != nil && (dir == "" || dir == s.expansionDir) {
		return false
	}
	if dir == "" {
		dir, _ = storage.ResolveDir()
	}
	var expanded map[string]bool
	if dir != "" {
		if err := storage.ReadJSON(filepath.Join(dir, "collections", collectionExpansionFile), &expanded); err != nil {
			expanded = nil
		}
	}
	if expanded == nil {
		expanded = make(map[string]bool)
	}
	s.expanded, s.expansionDir = expanded, dir
	return true
}

func (a *App) saveCollectionExpansion() {
	s := &a.collections
	if s.expansionDir != "" {
		a.collectionError(storage.WriteJSON(filepath.Join(s.expansionDir, "collections", collectionExpansionFile), s.expanded))
	}
}

func (a *App) expandCollectionFolder(n collectionNode) {
	a.loadCollectionExpansion()
	if a.collections.setFolderExpanded(n, true) {
		a.saveCollectionExpansion()
	}
}

func (a *App) expandCollectionPath(col model.Collection, itemID string) {
	if itemID == "" {
		return
	}
	a.loadCollectionExpansion()
	changed := false
	for _, item := range model.ItemPath(col.Items, itemID) {
		if item.Type == model.ItemFolder && a.collections.setFolderExpanded(collectionNode{collectionID: col.ID, id: item.ID}, true) {
			changed = true
		}
	}
	if changed {
		a.saveCollectionExpansion()
	}
}

func (a *App) collectionAddMenu(menu *ui.MenuItems, n collectionNode) {
	s := a.S.Collections
	if menu.Item(s.NewFolder).Icon(icons.Folder).Clicked() {
		ui.After(func() { a.collectionNameDialog(collectionFolder, n) })
	}
	if menu.Item(s.NewRequest).Icon(icons.Send).Clicked() {
		ui.After(func() { a.newCollectionRequest(n) })
	}
	if menu.Item(s.NewWebSocket).Icon(icons.Activity).Clicked() {
		ui.After(func() { a.newWebSocket(n) })
	}
	if menu.Item(s.NewGraphQL).Icon(icons.Braces).Clicked() {
		ui.After(func() { a.newCollectionGraphQLRequest(n) })
	}
	if menu.Item(s.NewSSE).Icon(icons.Radio).Clicked() {
		ui.After(func() { a.newSSERequest(n) })
	}
	if menu.Item(a.S.GRPC.NewRequest).Icon(icons.Binary).Clicked() {
		ui.After(func() { a.newGRPCRequest(n) })
	}
	a.soapMenuItems(menu, n)
}

func (a *App) collectionMenu(menu *ui.MenuItems, n collectionNode) {
	s := a.S.Collections
	if n.branch {
		settingsLabel := s.Settings
		if n.id != "" {
			if n.module && !a.Svc.Settings.Get().DisableModuleURLs {
				settingsLabel = s.ModuleSettings
			} else {
				settingsLabel = s.FolderSettings
			}
		}
		if menu.Item(settingsLabel).Icon(icons.Settings).Clicked() {
			ui.After(func() { a.openCollectionSettings(n, collectionSettingsGeneral) })
		}
		if menu.Item(s.Authentication).Clicked() {
			ui.After(func() { a.openCollectionAuth(n) })
		}
		if n.id != "" && menu.Item(s.DuplicateFolder).Icon(icons.Copy).Clicked() {
			ui.After(func() { a.duplicateCollectionFolder(n) })
		}
		if n.id != "" && n.parentID == "" && !n.module && !a.Svc.Settings.Get().DisableModuleURLs && menu.Item(s.ConvertModule).Icon(icons.Package).Clicked() {
			ui.After(func() { a.saveModule(n, "") })
		}
		a.collectionAddMenu(menu, n)
		if n.id == "" {
			if hasFolders, hasCollapsed, hasExpanded := a.collections.workspaceFolderState(); hasFolders && n.collectionID == a.collections.workspaceID {
				if hasCollapsed && menu.Item(s.ExpandAll).Icon(icons.ChevronsUpDown).Clicked() {
					ui.After(func() { a.setWorkspaceFoldersExpanded(true) })
				}
				if hasExpanded && menu.Item(s.CollapseAll).Icon(icons.ChevronsDownUp).Clicked() {
					ui.After(func() { a.setWorkspaceFoldersExpanded(false) })
				}
			}
			if menu.Item(s.Variables).Clicked() {
				ui.After(func() { a.openCollectionSettings(n, collectionSettingsVariables) })
			}
			if menu.Item(s.Export).Clicked() {
				ui.After(func() { a.exportCollection(n.collectionID) })
			}
		}
	} else {
		if menu.Item(s.Open).Clicked() {
			ui.After(func() { a.openCollectionRequest(n) })
		}
		if menu.Item(s.Duplicate).Clicked() {
			ui.After(func() { a.duplicateCollectionRequest(n) })
		}
		if n.method != webSocketMethod && n.method != model.MethodGRPC {
			if menu.Item(a.S.Request.CopyCURL).Clicked() {
				ui.After(func() { a.copyCollectionRequestCURL(n) })
			}
		}
	}
	if menu.Item(s.Rename).Clicked() {
		ui.After(func() { a.collectionNameDialog(collectionRename, n) })
	}
	if menu.Item(s.Delete).Destructive().Clicked() {
		ui.After(func() { a.collectionNameDialog(collectionDelete, n) })
	}
}

func (a *App) collectionError(err error) bool {
	if err == nil {
		return false
	}
	a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
	return true
}

func (a *App) openCollectionRequest(n collectionNode) {
	var req model.Request
	var found bool
	if reader, ok := a.Svc.Collections.(interface {
		Request(string, string) (model.Request, bool)
	}); ok {
		req, found = reader.Request(n.collectionID, n.id)
	} else if col, ok := a.Svc.Collections.Get(n.collectionID); ok {
		if item := model.FindItem(col.Items, n.id); item != nil && item.Request != nil {
			req, found = *item.Request, true
		}
	}
	if found {
		a.OpenRequest(req, n.collectionID)
		a.Main, a.Section = PageWorkbench, SectionAPIs
	}
}

func (a *App) newCollectionRequest(n collectionNode) {
	a.createCollectionRequest(n, false)
}

func (a *App) newCollectionGraphQLRequest(n collectionNode) {
	a.createCollectionRequest(n, true)
}

func (a *App) newSSERequest(n collectionNode) {
	name := a.S.Collections.NewSSE
	headers := []model.KV{{Key: "Accept", Value: "text/event-stream"}}
	if n.collectionID == "" {
		a.newCollectionTab()
		tab := a.Active()
		tab.Request.Name, tab.Request.Headers, tab.Dirty = name, headers, true
		return
	}
	request := model.NewRequest(storage.NewID())
	request.Name, request.Headers, request.Auth.Type = name, headers, model.AuthInherit
	a.saveNewCollectionRequest(n, request)
}

func (a *App) createCollectionRequest(n collectionNode, graphQL bool) {
	r := model.NewRequest(storage.NewID())
	r.Auth.Type = model.AuthInherit
	r.Name = a.S.Collections.NewRequest
	if graphQL {
		r.Name = a.S.Collections.NewGraphQL
		initGraphQLBody(&r)
	}
	if a.saveNewCollectionRequest(n, r) && graphQL {
		a.requestTab(a.Active()).section = requestBody
	}
}

func (a *App) saveNewCollectionRequest(n collectionNode, request model.Request) bool {
	stored, err := a.Svc.Collections.SaveRequest(n.collectionID, n.id, request)
	if a.collectionError(err) {
		return false
	}
	a.expandCollectionFolder(n)
	a.refreshCollections()
	a.OpenRequest(stored, n.collectionID)
	a.Main, a.Section = PageWorkbench, SectionAPIs
	return true
}

func (a *App) copyCollectionRequestCURL(n collectionNode) {
	if tab := a.findCollectionRequestTab(n.collectionID, n.id); tab != nil {
		a.copyRequestCURL(tab)
		return
	}
	col, ok := a.Svc.Collections.Get(n.collectionID)
	if !ok {
		return
	}
	item := model.FindItem(col.Items, n.id)
	if item == nil || item.Request == nil {
		return
	}
	a.copyRequestCURL(&Tab{
		Kind:         requestTabKind,
		CollectionID: n.collectionID,
		Request:      item.Request.Clone(),
	})
}

func (a *App) findCollectionRequestTab(colID, reqID string) *Tab {
	if active := a.Active(); active != nil && active.Kind == requestTabKind && active.CollectionID == colID && active.Request.ID == reqID {
		return active
	}
	for _, tab := range a.tabs {
		if tab.Kind == requestTabKind && tab.CollectionID == colID && tab.Request.ID == reqID {
			return tab
		}
	}
	return nil
}

func (a *App) duplicateCollectionRequest(n collectionNode) {
	col, ok := a.Svc.Collections.Get(n.collectionID)
	if !ok {
		return
	}
	item := model.FindItem(col.Items, n.id)
	if item == nil || item.Request == nil {
		return
	}
	r := item.Request.Clone()
	r.ID, r.Name = storage.NewID(), fmt.Sprintf(a.S.Collections.CopyName, item.Name)
	r, err := a.Svc.Collections.SaveRequest(n.collectionID, n.parentID, r)
	if a.collectionError(err) {
		return
	}
	a.refreshCollections()
	a.OpenRequest(r, n.collectionID)
}

func (a *App) duplicateCollectionFolder(n collectionNode) {
	col, ok := a.Svc.Collections.Get(n.collectionID)
	if !ok || n.id == "" {
		return
	}
	col.Items = cloneCollectionItems(col.Items)
	siblings := &col.Items
	if n.parentID != "" {
		parent := model.FindItem(col.Items, n.parentID)
		if parent == nil || parent.Type != model.ItemFolder {
			return
		}
		siblings = &parent.Items
	}
	index := slices.IndexFunc(*siblings, func(item model.Item) bool {
		return item.ID == n.id && item.Type == model.ItemFolder
	})
	if index < 0 {
		return
	}

	folder := cloneItemsWithFreshIDs((*siblings)[index : index+1])[0]
	labels := a.S.Collections
	baseName := fmt.Sprintf(labels.CopyName, folder.Name)
	folder.Name = baseName
	names := make(map[string]bool, len(*siblings))
	for _, item := range *siblings {
		names[item.Name] = true
	}
	for number := 2; names[folder.Name]; number++ {
		folder.Name = fmt.Sprintf(labels.NumberedCopyName, baseName, number)
	}
	if folder.ModuleID != "" {
		duplicateFolderModule(&col, &folder)
	}
	*siblings = slices.Insert(*siblings, index+1, folder)
	if !a.collectionError(a.Svc.Collections.Save(col)) {
		a.refreshCollections()
	}
}

func duplicateFolderModule(col *model.Collection, folder *model.Item) {
	sourceID := folder.ModuleID
	folder.ModuleID = storage.NewID()
	model.WalkRequests(folder.Items, func(req *model.Request) {
		if req.ModuleID == sourceID {
			req.ModuleID = folder.ModuleID
		}
	})
	if col.EnvironmentScope == nil {
		return
	}
	scope := col.EnvironmentScope.Clone()
	for _, row := range col.EnvironmentScope.ModuleURLs {
		if row.ModuleID == sourceID {
			row.ModuleID = folder.ModuleID
			scope.ModuleURLs = append(scope.ModuleURLs, row)
		}
	}
	col.EnvironmentScope = scope
}

func (a *App) defaultRequestName(req model.Request) string {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(req.URL)
		if u, err := url.Parse(name); err == nil && u.Host != "" {
			name = u.Host + u.EscapedPath()
		}
		if name == "" {
			name = a.S.Collections.NewRequest
		}
	}
	return name
}

// RequestSave asks where to save t, or saves in place when t already
// belongs to a collection. The request editor's Save button and
// Ctrl/Cmd+S call it.
func (a *App) RequestSave(t *Tab) {
	if t == nil {
		return
	}
	if t.Kind == collectionSettingsTabKind {
		a.saveCollectionSettings(t)
		return
	}
	if a.collections.saveOpen {
		return
	}
	if t.scenario.active {
		a.saveScenario(t)
		return
	}
	if col, ok := a.Svc.Collections.Get(t.CollectionID); t.CollectionID != "" && ok {
		found := false
		model.WalkRequests(col.Items, func(r *model.Request) {
			if r.ID == t.Request.ID {
				found = true
			}
		})
		if found {
			r, err := a.Svc.Collections.SaveRequest(t.CollectionID, "", t.Request.Clone())
			if a.collectionError(err) {
				return
			}
			t.Request, t.Dirty = r, false
			a.refreshCollections()
			a.Toast(a.S.Collections.Saved, "", ui.ToastSuccess)
			return
		}
	}
	a.refreshCollections()
	s := &a.collections
	s.saveTab, s.saveOpen, s.saveName = t, true, a.defaultRequestName(t.Request)
	s.saveCollection, s.saveFolder, s.folderCollection = a.workspaceCollectionID(), "", ""
	s.newCollectionName, s.saveError = "", ""
	s.inlineCollection = len(s.collectionIDs) == 0
}

// collectionsDialogs declares the save / new / rename dialogs.
func (a *App) collectionsDialogs() {
	s := &a.collections
	if s.dialogOpen {
		a.collectionEditDialog()
	}
	if !s.saveOpen {
		return
	}
	a.refreshCollections()
	ui.Modal(&s.saveOpen, a.S.Collections.SaveRequest, ui.ModalSpec{}, func() {
		ui.Column().FillWidth().Gap(Space3).Children(func() {
			labeledField(a.S.Collections.Name, func() {
				if ui.TextField(&s.saveName, a.S.Collections.Name, a.S.Collections.RequestNamePlaceholder).FillWidth().Changed() {
					s.saveError = ""
				}
			})
			if (len(s.collectionIDs) > 0 || !s.inlineCollection) && ui.Checkbox(&s.inlineCollection, a.S.Collections.InlineCollection).Changed() {
				s.saveError = ""
			}
			var destination model.Collection
			var path string
			if s.inlineCollection {
				labeledField(a.S.Collections.CollectionName, func() {
					if ui.TextField(&s.newCollectionName, a.S.Collections.CollectionName, a.S.Collections.CollectionNamePlaceholder).FillWidth().Changed() {
						s.saveError = ""
					}
				})
				path = a.saveDestinationLabel("", "", s.newCollectionName)
				destination.EnvironmentScope = &model.CollectionEnvironmentScope{}
			} else {
				ui.Text(a.S.Collections.Collection)
				if ui.Select(&s.saveCollection, s.collectionIDs, s.collectionLabel).Label(a.S.Collections.Collection).FillWidth().Changed() {
					s.saveFolder, s.saveError = "", ""
				}
				a.collectionFolders()
				ui.Text(a.S.Collections.Folder)
				if ui.Select(&s.saveFolder, s.folderIDs, s.folderLabel).Label(a.S.Collections.Folder).FillWidth().Changed() {
					s.saveError = ""
				}
				path = a.saveDestinationLabel(s.saveCollection, s.saveFolder, "")
				destination, _ = a.Svc.Collections.Get(s.saveCollection)
			}
			ui.Wrap(path + " · " + a.environmentLabel(destination)).FillWidth().Muted().MaxLines(2)
			if s.saveError != "" {
				ui.Wrap(s.saveError).FillWidth().Color(ui.PageTheme().Danger)
			}
		})
	}, func() {
		if ui.Button(a.S.Collections.Cancel).Outline().Clicked() {
			s.saveOpen = false
		}
		valid := strings.TrimSpace(s.saveName) != "" && ((s.inlineCollection && strings.TrimSpace(s.newCollectionName) != "") || (!s.inlineCollection && s.saveCollection != ""))
		if ui.Button(a.S.Collections.Save).Disabled(!valid).Clicked() {
			ui.After(a.saveCollectionRequest)
		}
	})
}

func (a *App) openCollectionAuth(n collectionNode) {
	a.openCollectionSettings(n, collectionSettingsAuthentication)
}

func (a *App) collectionFolders() {
	s := &a.collections
	if s.folderCollection == s.saveCollection && s.folderIDs != nil {
		return
	}
	s.folderCollection = s.saveCollection
	s.folderIDs, s.folderNames = []string{""}, make(map[string]string)
	paths := make(map[string]string)
	for _, n := range s.all {
		if n.collectionID != s.saveCollection || n.id == "" || !n.branch {
			continue
		}
		name := n.name
		if parent := paths[n.parentID]; parent != "" {
			name = parent + " / " + name
		}
		paths[n.id], s.folderNames[n.id] = name, name
		s.folderIDs = append(s.folderIDs, n.id)
	}
}

func (a *App) saveCollectionRequest() {
	s := &a.collections
	if !s.saveOpen || s.saveTab == nil || !slices.Contains(a.tabs, s.saveTab) || strings.TrimSpace(s.saveName) == "" {
		return
	}
	r := s.saveTab.Request.Clone()
	r.Name = strings.TrimSpace(s.saveName)
	var err error
	if s.inlineCollection {
		name := strings.TrimSpace(s.newCollectionName)
		if name == "" {
			return
		}
		if r.ID == "" {
			r.ID = storage.NewID()
		}
		col := model.Collection{
			ID: storage.NewID(), Name: name, Version: model.SchemaVersion,
			EnvironmentScope: &model.CollectionEnvironmentScope{},
			Items:            []model.Item{{ID: r.ID, Type: model.ItemRequest, Name: r.Name, Request: &r}},
		}
		err = a.Svc.Collections.Save(col)
		if err == nil {
			s.saveCollection = col.ID
			a.selectWorkspaceCollection(col.ID)
		}
	} else {
		col, _ := a.Svc.Collections.Get(s.saveCollection)
		if s.saveError = a.validateDraftDestination(col, s.saveFolder, r.Name); s.saveError != "" {
			return
		}
		// Saving an unattached draft must never replace an item in its target.
		if model.FindItem(col.Items, r.ID) != nil {
			r.ID = ""
		}
		r, err = a.Svc.Collections.SaveRequest(s.saveCollection, s.saveFolder, r)
		if err == nil {
			a.expandCollectionPath(col, s.saveFolder)
		}
	}
	if a.collectionError(err) {
		s.saveError = a.S.Breadcrumb.SaveFailed
		if !s.inlineCollection {
			col, _ := a.Svc.Collections.Get(s.saveCollection)
			if issue := a.validateDraftDestination(col, s.saveFolder, strings.TrimSpace(s.saveName)); issue != "" {
				s.saveError = issue
			}
		}
		return
	}
	savedTab := s.saveTab
	s.saveTab.Request, s.saveTab.CollectionID, s.saveTab.Dirty = r, s.saveCollection, false
	s.saveOpen = false
	a.refreshCollections()
	a.Toast(a.S.Collections.Saved, "", ui.ToastSuccess)
	if savedTab != nil && a.windowClose.savingTabID == savedTab.ID {
		a.windowClose.savingTabID = 0
		a.continueSaveAndExit()
		return
	}
	if savedTab != nil && a.tabBarState.savingTabID == savedTab.ID {
		a.tabBarState.savingTabID = 0
		if len(a.tabBarState.pending) > 0 && a.tabBarState.pending[0] == savedTab.ID {
			a.discardRequestTab(savedTab.ID)
			a.tabBarState.pending = a.tabBarState.pending[1:]
			a.continueClosingTabs()
		}
	}
}

func (a *App) collectionNameDialog(dialog collectionDialog, n collectionNode) {
	s := &a.collections
	s.dialogOpen, s.dialog, s.target, s.name = true, dialog, n, ""
	if dialog == collectionRename {
		s.name = n.name
	}
}

func (a *App) collectionEditDialog() {
	s, text := &a.collections, a.S.Collections
	title, action := text.NewCollection, text.Create
	switch s.dialog {
	case collectionFolder:
		title = text.NewFolder
	case collectionModule:
		title = text.NewModule
	case collectionRename:
		title, action = text.Rename, text.Rename
	case collectionDelete:
		title, action = text.DeleteTitle, text.Delete
	}
	ui.Modal(&s.dialogOpen, title, ui.ModalSpec{}, func() {
		if s.dialog == collectionDelete {
			ui.Text(fmt.Sprintf(text.DeletePrompt, s.target.name))
			return
		}
		placeholder := text.CollectionNamePlaceholder
		switch s.dialog {
		case collectionFolder, collectionModule:
			placeholder = text.FolderNamePlaceholder
		case collectionRename:
			placeholder = text.NamePlaceholder
		}
		labeledField(text.Name, func() {
			ui.TextField(&s.name, text.Name, placeholder).FillWidth()
		})
	}, func() {
		if ui.Button(text.Cancel).Outline().Clicked() {
			s.dialogOpen = false
		}
		if ui.Button(action).Disabled(s.dialog != collectionDelete && strings.TrimSpace(s.name) == "").Clicked() {
			ui.After(a.applyCollectionEdit)
		}
	})
}

func (a *App) applyCollectionEdit() {
	s := &a.collections
	n, name := s.target, strings.TrimSpace(s.name)
	var err error
	switch s.dialog {
	case collectionCreate:
		col, createErr := a.Svc.Collections.Create(name)
		if createErr == nil {
			if a.Main == PageCollections {
				a.selectWorkspaceCollection(col.ID)
			} else {
				a.focusWorkspaceCollection(col.ID)
			}
		}
		err = createErr
	case collectionModule:
		if !a.saveModule(n, name) {
			return
		}
	case collectionFolder:
		_, err = a.Svc.Collections.AddFolder(n.collectionID, n.id, name)
		if err == nil {
			a.expandCollectionFolder(n)
		}
	case collectionRename:
		if n.id == "" {
			if col, ok := a.Svc.Collections.Get(n.collectionID); ok {
				col.Name = name
				err = a.Svc.Collections.Save(col)
			}
		} else {
			err = a.Svc.Collections.RenameItem(n.collectionID, n.id, name)
		}
	case collectionDelete:
		if n.id == "" {
			err = a.Svc.Collections.Delete(n.collectionID)
		} else {
			err = a.Svc.Collections.DeleteItem(n.collectionID, n.id)
		}
	}
	if a.collectionError(err) {
		return
	}
	if s.dialog == collectionDelete && n.id == "" {
		a.closeTabsForCollection(n.collectionID)
	}
	if s.dialog == collectionRename && n.id != "" && !n.branch {
		// Keep an open editor from undoing the rename on its next save.
		for _, tab := range a.tabs {
			if tab.CollectionID == n.collectionID && tab.Request.ID == n.id {
				tab.Request.Name = name
			}
		}
	}
	s.dialogOpen = false
	a.refreshCollections()
}

// closeTabsForCollection closes every open tab belonging to a deleted
// collection (requests, collection settings, and folder settings), cancels any
// in-flight send, prunes stale close-confirmation/reopen entries, and dismisses
// an open runner targeting that collection.
func (a *App) closeTabsForCollection(collectionID string) {
	if collectionID == "" {
		return
	}
	removed := make(map[int]bool)
	for i := len(a.tabs) - 1; i >= 0; i-- {
		if a.tabs[i].CollectionID != collectionID {
			continue
		}
		removed[a.tabs[i].ID] = true
		a.Cancel(a.tabs[i])
		a.CloseTab(i)
	}
	if removed[a.windowClose.savingTabID] {
		a.windowClose.savingTabID = 0
	}
	s := &a.tabBarState
	if removed[s.savingTabID] {
		s.savingTabID = 0
	}
	if len(removed) > 0 && len(s.pending) > 0 {
		kept := s.pending[:0]
		for _, id := range s.pending {
			if !removed[id] {
				kept = append(kept, id)
			}
		}
		s.pending = kept
		if len(s.pending) == 0 {
			s.confirm = false
		}
	}
	if len(s.closed) > 0 {
		kept := s.closed[:0]
		for _, entry := range s.closed {
			if entry.collectionID != collectionID {
				kept = append(kept, entry)
			}
		}
		clear(s.closed[len(kept):])
		s.closed = kept
	}
	if r := &a.collections.runner; r.open && r.collectionID == collectionID {
		a.dismissCollectionRunner()
	}
}

func (a *App) exportCollection(id string) {
	col, ok := a.Svc.Collections.Get(id)
	if !ok {
		return
	}
	path, err := app.SaveFile(app.SaveFileOptions{Title: a.S.Collections.Export, SuggestedName: col.Name + ".json", DefaultExtension: "json", Filters: []app.FileFilter{{Name: "JSON", Pattern: "*.json"}}})
	if a.collectionError(err) || path == "" {
		return
	}
	data, err := json.MarshalIndent(col, "", "  ")
	if err == nil {
		err = os.WriteFile(path, append(data, '\n'), 0600)
	}
	if !a.collectionError(err) {
		a.Toast(a.S.Collections.Exported, "", ui.ToastSuccess)
	}
}

func (a *App) saveModule(n collectionNode, name string) bool {
	col, ok := a.Svc.Collections.Get(n.collectionID)
	if !ok {
		return false
	}
	col.Items = slices.Clone(col.Items)
	if name != "" {
		col.Items = append(col.Items, model.Item{ID: storage.NewID(), Name: name, Type: model.ItemFolder, ModuleID: storage.NewID()})
	} else {
		found := false
		for i := range col.Items {
			it := &col.Items[i]
			if it.ID == n.id && it.Type == model.ItemFolder && it.ModuleID == "" {
				it.ModuleID = storage.NewID()
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if a.collectionError(a.Svc.Collections.Save(col)) {
		return false
	}
	a.refreshCollections()
	return true
}
