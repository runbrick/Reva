package gui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type collectionManageSort uint8

const (
	collectionSortNameAsc collectionManageSort = iota
	collectionSortNameDesc
	collectionSortRequestsDesc
	collectionSortRequestsAsc
)

var collectionManageSorts = []collectionManageSort{
	collectionSortNameAsc,
	collectionSortNameDesc,
	collectionSortRequestsDesc,
	collectionSortRequestsAsc,
}

type collectionMergeTarget uint8

const (
	collectionMergeToNew collectionMergeTarget = iota
	collectionMergeToExisting
)

var collectionMergeTargets = []collectionMergeTarget{
	collectionMergeToNew,
	collectionMergeToExisting,
}

type collectionManageRow struct {
	id, name                                           string
	key                                                int
	requests, httpCount, wsCount, grpcCount            int
	folders, variables                                 int
	authType                                           model.AuthType
	active                                             bool
	requestsText, foldersText, variablesText, authText string
	breakdownTip                                       string
	selectLabel                                        string
	openLabel, settingsLabel, renameLabel              string
	duplicateLabel, deleteLabel                        string
}

type collectionManageState struct {
	filter   string
	sort     collectionManageSort
	selected map[string]bool
	list     ui.ListState
	rows     []collectionManageRow
	keys     map[string]int
	nextKey  int

	selectAll bool
	allCount  int

	confirmDelete bool

	mergeOpen          bool
	mergeTargetMode    collectionMergeTarget
	mergeNewName       string
	mergeTargetID      string
	mergeWrapFolders   bool
	mergeDeleteSources bool
	mergeTargetIDs     []string
	mergeTargetNames   map[string]string
	mergeTargetLabel   func(string) string

	authOpen   bool
	authDraft  model.Auth
	authEditor authEditorState

	// chooseExportDir overrides the native folder picker in tests.
	chooseExportDir func(title string) (string, error)
}

func (a *App) openCollectionsManager() {
	a.Main = PageCollections
	if a.collectionManage.selected == nil {
		a.collectionManage.selected = make(map[string]bool)
	}
}

func (s *collectionManageState) rowKey(i int) int      { return s.rows[i].key }
func (s *collectionManageState) rowLabel(i int) string { return s.rows[i].name }

func (s *collectionManageState) ensureReady() {
	if s.selected == nil {
		s.selected = make(map[string]bool)
	}
	if s.keys == nil {
		s.keys = make(map[string]int)
	}
	if s.list.Key == nil {
		s.list.Key = s.rowKey
		s.list.Label = s.rowLabel
	}
	if s.mergeTargetLabel == nil {
		s.mergeTargetLabel = func(id string) string { return s.mergeTargetNames[id] }
	}
}

func countCollectionFolders(items []model.Item) int {
	total := 0
	for _, item := range items {
		if item.Type == model.ItemFolder {
			total++
			total += countCollectionFolders(item.Items)
		}
	}
	return total
}

func (a *App) collectionManageSortLabel(sort collectionManageSort) string {
	t := &a.S.Collections
	switch sort {
	case collectionSortNameDesc:
		return t.ManageSortNameDesc
	case collectionSortRequestsDesc:
		return t.ManageSortReqDesc
	case collectionSortRequestsAsc:
		return t.ManageSortReqAsc
	default:
		return t.ManageSortNameAsc
	}
}

func (a *App) collectionMergeTargetLabel(mode collectionMergeTarget) string {
	t := &a.S.Collections
	if mode == collectionMergeToExisting {
		return t.ManageMergeExisting
	}
	return t.ManageMergeNew
}

func (a *App) rebuildCollectionManageRows(cols []model.Collection) {
	s, text := &a.collectionManage, &a.S.Collections
	s.ensureReady()
	s.allCount = len(cols)

	activeID := a.workspaceCollectionID()
	query := strings.ToLower(strings.TrimSpace(s.filter))
	s.rows = s.rows[:0]
	for _, col := range cols {
		if query != "" && !strings.Contains(strings.ToLower(col.Name), query) {
			continue
		}
		key, ok := s.keys[col.ID]
		if !ok {
			s.nextKey++
			key = s.nextKey
			s.keys[col.ID] = key
		}
		httpCount, wsCount, grpcCount := collectionRequestCounts(col.Items)
		totalReqs := httpCount + wsCount + grpcCount
		folders := countCollectionFolders(col.Items)
		authType := col.Auth.Type
		if authType == "" {
			authType = model.AuthNone
		}
		s.rows = append(s.rows, collectionManageRow{
			id:             col.ID,
			name:           col.Name,
			key:            key,
			requests:       totalReqs,
			httpCount:      httpCount,
			wsCount:        wsCount,
			grpcCount:      grpcCount,
			folders:        folders,
			variables:      len(col.Variables),
			authType:       authType,
			active:         col.ID == activeID,
			requestsText:   strconv.Itoa(totalReqs),
			foldersText:    strconv.Itoa(folders),
			variablesText:  strconv.Itoa(len(col.Variables)),
			authText:       a.requestAuthTypeLabel(authType),
			breakdownTip:   fmt.Sprintf(text.ManageRequestBreakdown, httpCount, wsCount, grpcCount),
			selectLabel:    fmt.Sprintf(text.ManageSelectItem, col.Name),
			openLabel:      fmt.Sprintf(text.ManageRowOpen, col.Name),
			settingsLabel:  fmt.Sprintf(text.ManageRowSettings, col.Name),
			renameLabel:    fmt.Sprintf(text.ManageRowRename, col.Name),
			duplicateLabel: fmt.Sprintf(text.ManageRowDuplicate, col.Name),
			deleteLabel:    fmt.Sprintf(text.ManageRowDelete, col.Name),
		})
	}

	slices.SortStableFunc(s.rows, func(x, y collectionManageRow) int {
		switch s.sort {
		case collectionSortNameDesc:
			if n := strings.Compare(strings.ToLower(y.name), strings.ToLower(x.name)); n != 0 {
				return n
			}
			return strings.Compare(y.id, x.id)
		case collectionSortRequestsDesc:
			if x.requests != y.requests {
				return y.requests - x.requests
			}
			return strings.Compare(strings.ToLower(x.name), strings.ToLower(y.name))
		case collectionSortRequestsAsc:
			if x.requests != y.requests {
				return x.requests - y.requests
			}
			return strings.Compare(strings.ToLower(x.name), strings.ToLower(y.name))
		default:
			if n := strings.Compare(strings.ToLower(x.name), strings.ToLower(y.name)); n != 0 {
				return n
			}
			return strings.Compare(x.id, y.id)
		}
	})

	allVisibleSelected := len(s.rows) > 0
	for _, r := range s.rows {
		if !s.selected[r.id] {
			allVisibleSelected = false
			break
		}
	}
	s.selectAll = allVisibleSelected
}

func (a *App) selectedCollectionsInOrder(cols []model.Collection) []model.Collection {
	s := &a.collectionManage
	if len(s.selected) == 0 {
		return nil
	}
	out := make([]model.Collection, 0, len(s.selected))
	for _, col := range cols {
		if s.selected[col.ID] {
			out = append(out, col)
		}
	}
	return out
}

func (a *App) collectionsManagePage(c ui.C) {
	s, text, theme := &a.collectionManage, &a.S.Collections, c.Theme()
	s.ensureReady()
	cols := a.Svc.Collections.List()
	s.allCount = len(cols)
	validIDs := make(map[string]bool, len(cols))
	for _, col := range cols {
		validIDs[col.ID] = true
	}
	for id := range s.selected {
		if !validIDs[id] {
			delete(s.selected, id)
		}
	}
	selectedCols := a.selectedCollectionsInOrder(cols)
	selectedCount := len(selectedCols)

	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
		// Page header strip matching historyPage / studioSettingsPage.
		ui.Row(c).FillWidth().PadX(Space4 + Space1).PadY(Space3).Items(ui.Center).Gap(Space3).
			Background(a.palette.Sidebar).Children(func() {
			ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
			ui.Row(c).Size(34, 34).Center().Radius(Space2).
				Background(theme.Primary.WithAlpha(0.14)).Border(1, theme.Primary.WithAlpha(0.32)).Children(func() {
				ui.Icon(c, icons.FolderOpen).Size(17, 17).Color(theme.Primary)
			})
			ui.Text(c, text.ManageTitle).Bold().FontSize(theme.Metrics.FontSizeL - 2).Shrink(0)
			ui.Text(c, fmt.Sprintf(text.ManageCount, s.allCount)).FontSize(theme.Metrics.FontSizeS).Muted().
				Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
			ui.Spacer(c)
			if ui.Button(c, a.S.Import.Title).Icon(icons.Download).Small().Outline().Shrink(0).Clicked() {
				c.After(a.openImportDialog)
			}
			if ui.Button(c, text.NewCollection).Icon(icons.Plus).Small().Outline().Shrink(0).Clicked() {
				c.After(func() { a.collectionNameDialog(collectionCreate, collectionNode{}) })
			}
			if ui.Button(c, text.ManageBack).Icon(icons.Send).Small().Ghost().Shrink(0).Clicked() {
				c.After(func() { a.SelectSection(SectionAPIs) })
			}
		})

		// Main body.
		ui.Column(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Pad(Space4).Gap(Space3).Children(func() {
			// Filter & Sort row declared before rebuilding rows so text edits apply on the same frame.
			ui.Row(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
				field := ui.TextField(c, &s.filter, text.Filter, text.ManageSearchPlaceholder).
					Icon(icons.Search).Grow(1).MinWidth(0).Background(a.palette.InputBg)
				if s.filter != "" && field.Action(icons.X, text.ClearFilter).ActionClicked() {
					s.filter = ""
				}
				ui.Select(c, &s.sort, collectionManageSorts, a.collectionManageSortLabel).
					Label(text.ManageSort).Width(Space6 * 7).Shrink(0)
			})
			a.rebuildCollectionManageRows(cols)

			// Batch action toolbar.
			barBg := theme.Card
			barBorder := theme.Border
			if selectedCount > 0 {
				barBg = a.palette.RailActive
				barBorder = theme.Primary.WithAlpha(0.32)
			}
			ui.Flow(c).FillWidth().PadX(Space3).PadY(Space2).Gap(Space2).Items(ui.Center).
				Background(barBg).Border(1, barBorder).Radius(theme.Metrics.RadiusSurface).Children(func() {
				if ui.Checkbox(c, &s.selectAll, text.ManageSelectAll).Disabled(len(s.rows) == 0).Changed() {
					want := s.selectAll
					c.After(func() {
						for _, r := range s.rows {
							if want {
								s.selected[r.id] = true
							} else {
								delete(s.selected, r.id)
							}
						}
					})
				}
				summary := ui.Text(c, fmt.Sprintf(text.ManageSelectedCount, selectedCount, s.allCount)).
					FontSize(theme.Metrics.FontSizeS).Shrink(0)
				if selectedCount > 0 {
					summary.Color(theme.Primary).Bold()
				} else {
					summary.Muted()
				}
				if ui.Button(c, text.ManageInvert).Small().Ghost().Disabled(len(s.rows) == 0).Clicked() {
					c.After(func() {
						for _, r := range s.rows {
							if s.selected[r.id] {
								delete(s.selected, r.id)
							} else {
								s.selected[r.id] = true
							}
						}
					})
				}
				if ui.Button(c, text.ManageClear).Small().Ghost().Disabled(selectedCount == 0).Clicked() {
					c.After(func() { clear(s.selected) })
				}
				ui.Divider(c).Vertical().Height(18)
				if ui.Button(c, text.ManageBatchExport).Icon(icons.Download).Small().Outline().Disabled(selectedCount == 0).Clicked() {
					c.After(a.batchExportCollections)
				}
				if ui.Button(c, text.ManageBatchDuplicate).Icon(icons.Copy).Small().Outline().Disabled(selectedCount == 0).Clicked() {
					c.After(a.batchDuplicateCollections)
				}
				if ui.Button(c, text.ManageBatchMerge).Icon(icons.Layers).Small().Outline().Disabled(selectedCount == 0).Clicked() {
					c.After(func() { a.openBatchMergeDialog(cols) })
				}
				if ui.Button(c, text.ManageBatchAuth).Icon(icons.LockKeyhole).Small().Outline().Disabled(selectedCount == 0).Clicked() {
					c.After(a.openBatchAuthDialog)
				}
				if ui.Button(c, text.ManageBatchDelete).Icon(icons.Trash2).Small().Destructive().Disabled(selectedCount == 0).Clicked() {
					s.confirmDelete = true
				}
			})

			// Collections table card.
			s.list.RowWidth = max(48*Space4, c.Bounds().Width-RailWidth-2*Space4-2)
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).
				Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Clip().
				Children(func() { a.collectionsManageTable(c) })
		})
	})

	a.collectionManageDialogs(c, cols, selectedCols)
}

func (a *App) collectionsManageTable(c ui.C) {
	s, text, theme := &a.collectionManage, &a.S.Collections, c.Theme()
	if len(s.rows) == 0 {
		filtering := strings.TrimSpace(s.filter) != ""
		message, icon := text.ManageEmpty, icons.FolderOpen
		if filtering {
			message, icon = text.ManageNoMatches, icons.Search
		}
		ui.Column(c).Fill().Center().Pad(Space6).Gap(Space3).Children(func() {
			ui.Icon(c, icon).Size(2*Space6, 2*Space6).Color(theme.MutedForeground)
			ui.Paragraph(c, message, 0).FillWidth().TextCenter().Muted().FontSize(theme.Metrics.FontSizeS)
			if filtering {
				if ui.Button(c, text.ClearFilter).Small().Outline().Clicked() {
					s.filter = ""
				}
			} else {
				ui.Row(c).Gap(Space2).Items(ui.Center).Children(func() {
					if ui.Button(c, text.NewCollection).Icon(icons.Plus).Small().Outline().Clicked() {
						c.After(func() { a.collectionNameDialog(collectionCreate, collectionNode{}) })
					}
					if ui.Button(c, a.S.Import.Title).Icon(icons.Download).Small().Ghost().Clicked() {
						c.After(a.openImportDialog)
					}
				})
			}
		})
		return
	}

	ui.Row(c).FillWidth().Height(theme.Metrics.ControlHeight).Clip().Children(func() {
		ui.Row(c).Width(s.list.RowWidth).Height(theme.Metrics.ControlHeight).PadX(Space3).Gap(Space2).Items(ui.Center).
			Background(a.palette.TableHeader).ScrollWith(&s.list).Children(func() {
			ui.Row(c).Width(Space6 + Space4).Shrink(0)
			ui.Text(c, text.ManageColName).Grow(1).MinWidth(180).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
			ui.Text(c, text.ManageColRequests).Width(Space6 * 3).Shrink(0).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
			ui.Text(c, text.ManageColFolders).Width(Space6*2 + Space4 + Space1).Shrink(0).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
			ui.Text(c, text.ManageColVariables).Width(Space6*2 + Space4 + Space1).Shrink(0).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
			ui.Text(c, text.ManageColAuth).Width(Space6 * 4).Shrink(0).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
			ui.Text(c, text.ManageColActions).Width(Space6 * 7).Shrink(0).FontSize(theme.Metrics.FontSizeS).Muted().Bold().Ellipsis()
		})
	})
	ui.Row(c).FillWidth().Height(1).Background(theme.Border)
	ui.List(c, &s.list, len(s.rows), a.collectionsManageRow).Label(text.ManageTitle).FillWidth().Grow(1)
	if i, ok := s.list.Submitted(); ok && i >= 0 && i < len(s.rows) {
		id := s.rows[i].id
		c.After(func() { a.focusWorkspaceCollection(id) })
	}
}

func (a *App) collectionsManageRow(row ui.ListRow) {
	s, text, theme := &a.collectionManage, &a.S.Collections, row.C.Theme()
	item := s.rows[row.Index]
	checked := s.selected[item.id]

	box := row.Element.Height(theme.Metrics.ControlHeight + Space2).PadX(Space3).Gap(Space2).Items(ui.Center).
		Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(1, theme.Ring))
	if checked {
		box.Background(a.palette.RailActive)
	} else if row.Selected() {
		box.Background(theme.Accent)
	}
	box.Children(func() {
		ui.Row(row.C).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(a.palette.BorderSubtle)
		ui.Row(row.C).Width(Space6 + Space4).Shrink(0).Center().Children(func() {
			if ui.Checkbox(row.C, &checked, "").Label(item.selectLabel).Changed() {
				id, want := item.id, checked
				row.C.After(func() {
					if want {
						s.selected[id] = true
					} else {
						delete(s.selected, id)
					}
				})
			}
		})
		ui.Row(row.C).Grow(1).MinWidth(180).Gap(Space2).Items(ui.Center).Children(func() {
			ui.Icon(row.C, icons.Folder).Size(15, 15).Color(theme.Primary).Shrink(0)
			ui.Text(row.C, item.name).Bold().Grow(1).MinWidth(0).Ellipsis()
			if item.active {
				ui.Text(row.C, text.ManageActiveBadge).FontSize(10).Bold().Color(theme.Primary).
					Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).
					Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
			}
		})
		reqCtx := row.C.Part("reqs")
		ui.Row(reqCtx).Width(Space6*3).Shrink(0).Items(ui.Center).
			Hit(ui.ID(reqCtx), item.breakdownTip).Tooltip(item.breakdownTip).Children(func() {
			ui.Text(reqCtx, item.requestsText).FontSize(theme.Metrics.FontSizeS).Mono()
		})
		ui.Text(row.C, item.foldersText).Width(Space6*2 + Space4 + Space1).Shrink(0).FontSize(theme.Metrics.FontSizeS).Mono().Muted()
		ui.Text(row.C, item.variablesText).Width(Space6*2 + Space4 + Space1).Shrink(0).FontSize(theme.Metrics.FontSizeS).Mono().Muted()
		ui.Row(row.C).Width(Space6 * 4).Shrink(0).Items(ui.Center).Children(func() {
			authBadge := ui.Text(row.C, item.authText).FontSize(min(theme.Metrics.FontSizeS, 11)).
				Radius(gfx.RadiusFull).PadX(Space2).Ellipsis()
			if item.authType != model.AuthNone {
				authBadge.Color(theme.Primary).Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.28)).Bold()
			} else {
				authBadge.Muted().Background(a.palette.Subtle).Border(1, theme.Border)
			}
		})
		ui.Row(row.C).Width(Space6 * 7).Shrink(0).Gap(Space1).Items(ui.Center).Children(func() {
			const btnSize float32 = 28
			if ui.Button(row.C, item.openLabel).Icon(icons.ExternalLink).IconOnly().Ghost().Size(btnSize, btnSize).Tooltip(item.openLabel).Clicked() {
				id := item.id
				row.C.After(func() { a.focusWorkspaceCollection(id) })
			}
			if ui.Button(row.C, item.settingsLabel).Icon(icons.Settings).IconOnly().Ghost().Size(btnSize, btnSize).Tooltip(item.settingsLabel).Clicked() {
				n := collectionNode{collectionID: item.id, name: item.name, branch: true}
				row.C.After(func() { a.openCollectionSettings(n, collectionSettingsGeneral) })
			}
			if ui.Button(row.C, item.renameLabel).Icon(icons.Pencil).IconOnly().Ghost().Size(btnSize, btnSize).Tooltip(item.renameLabel).Clicked() {
				n := collectionNode{collectionID: item.id, name: item.name, branch: true}
				row.C.After(func() { a.collectionNameDialog(collectionRename, n) })
			}
			if ui.Button(row.C, item.duplicateLabel).Icon(icons.Copy).IconOnly().Ghost().Size(btnSize, btnSize).Tooltip(item.duplicateLabel).Clicked() {
				id := item.id
				row.C.After(func() { a.duplicateSingleCollection(id) })
			}
			if ui.Button(row.C, item.deleteLabel).Icon(icons.Trash2).IconOnly().Ghost().Size(btnSize, btnSize).Tooltip(item.deleteLabel).Clicked() {
				n := collectionNode{collectionID: item.id, name: item.name, branch: true}
				row.C.After(func() { a.collectionNameDialog(collectionDelete, n) })
			}
		})
	})
}

func (a *App) collectionManageDialogs(c ui.C, cols []model.Collection, selectedCols []model.Collection) {
	s, text, theme := &a.collectionManage, &a.S.Collections, c.Theme()

	// 1. Batch Delete confirmation dialog.
	if s.confirmDelete {
		if len(selectedCols) == 0 {
			s.confirmDelete = false
		} else {
			totalReqs := 0
			for _, col := range selectedCols {
				h, w, g := collectionRequestCounts(col.Items)
				totalReqs += h + w + g
			}
			ui.Modal(c, &s.confirmDelete, text.ManageDeleteTitle, ui.ModalSpec{Width: Space6 * 20}, func() {
				ui.Column(c).FillWidth().Gap(Space3).Children(func() {
					ui.Wrap(c, fmt.Sprintf(text.ManageDeletePrompt, len(selectedCols), totalReqs)).FillWidth()
					ui.Column(c).FillWidth().Pad(Space2).Gap(Space1).
						Background(a.palette.Subtle).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
						const maxPreview = 8
						shown := min(len(selectedCols), maxPreview)
						for i := range shown {
							ui.Row(c.KeyInt(i)).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
								ui.Icon(c, icons.Folder).Size(13, 13).Color(theme.MutedForeground).Shrink(0)
								ui.Text(c, selectedCols[i].Name).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
							})
						}
						if extra := len(selectedCols) - shown; extra > 0 {
							ui.Text(c, fmt.Sprintf(text.ManageDeleteMore, extra)).FontSize(theme.Metrics.FontSizeS).Muted()
						}
					})
				})
			}, func() {
				if ui.Button(c, text.Cancel).Outline().Clicked() {
					s.confirmDelete = false
				}
				if ui.Button(c, text.ManageBatchDelete).Destructive().Icon(icons.Trash2).Clicked() {
					c.After(a.applyBatchDeleteCollections)
				}
			})
		}
	}

	// 2. Batch Merge dialog.
	if s.mergeOpen {
		if len(selectedCols) == 0 {
			s.mergeOpen = false
		} else {
			a.syncBatchMergeTargets(cols)
			sources := a.batchMergeSources(selectedCols)
			sourceReqs := 0
			for _, col := range sources {
				h, w, g := collectionRequestCounts(col.Items)
				sourceReqs += h + w + g
			}
			ui.Modal(c, &s.mergeOpen, text.ManageMergeTitle, ui.ModalSpec{Width: Space6 * 22}, func() {
				ui.Column(c).FillWidth().Gap(Space3).Children(func() {
					ui.Wrap(c, fmt.Sprintf(text.ManageMergeSummary, len(sources), sourceReqs)).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
					labeledField(c, text.ManageMergeTarget, func() {
						ui.Choice(c, &s.mergeTargetMode, collectionMergeTargets, a.collectionMergeTargetLabel).Label(text.ManageMergeTarget)
					})
					if s.mergeTargetMode == collectionMergeToNew {
						labeledField(c, text.ManageMergeName, func() {
							ui.TextField(c, &s.mergeNewName, text.ManageMergeName, text.CollectionNamePlaceholder).FillWidth()
						})
					} else {
						labeledField(c, text.ManageMergeTargetCollection, func() {
							ui.Select(c, &s.mergeTargetID, s.mergeTargetIDs, s.mergeTargetLabel).
								Label(text.ManageMergeTargetCollection).FillWidth()
						})
					}
					ui.Checkbox(c, &s.mergeWrapFolders, text.ManageMergeWrapFolders)
					ui.Checkbox(c, &s.mergeDeleteSources, text.ManageMergeDeleteSources)
					if len(sources) == 0 {
						ui.Wrap(c, text.ManageMergeNeedTarget).FillWidth().Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
					}
				})
			}, func() {
				if ui.Button(c, text.Cancel).Outline().Clicked() {
					s.mergeOpen = false
				}
				valid := len(sources) > 0 && ((s.mergeTargetMode == collectionMergeToNew && strings.TrimSpace(s.mergeNewName) != "") ||
					(s.mergeTargetMode == collectionMergeToExisting && s.mergeTargetID != ""))
				if ui.Button(c, text.ManageMergeConfirm).Disabled(!valid).Clicked() {
					c.After(a.applyBatchMergeCollections)
				}
			})
		}
	}

	// 3. Batch Set Authentication dialog.
	if s.authOpen {
		if len(selectedCols) == 0 {
			s.authOpen = false
		} else {
			ui.Modal(c, &s.authOpen, text.ManageAuthTitle, ui.ModalSpec{Width: Space6 * 22}, func() {
				ui.Column(c).FillWidth().Gap(Space3).Children(func() {
					ui.Wrap(c, fmt.Sprintf(text.ManageAuthHelp, len(selectedCols))).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
					a.authEditor(c, &s.authDraft, &s.authEditor, false, false)
				})
			}, func() {
				if ui.Button(c, text.Cancel).Outline().Clicked() {
					s.authOpen = false
				}
				if ui.Button(c, text.ManageAuthApply).Clicked() {
					c.After(a.applyBatchAuthCollections)
				}
			})
		}
	}
}

func (a *App) openBatchMergeDialog(cols []model.Collection) {
	s := &a.collectionManage
	s.ensureReady()
	s.mergeOpen = true
	s.mergeTargetMode = collectionMergeToNew
	s.mergeNewName = ""
	s.mergeWrapFolders = true
	s.mergeDeleteSources = false
	s.mergeTargetID = ""
	a.syncBatchMergeTargets(cols)
	// Prefer the first unselected collection as the default existing target.
	for _, col := range cols {
		if !s.selected[col.ID] {
			s.mergeTargetID = col.ID
			break
		}
	}
	if s.mergeTargetID == "" && len(cols) > 0 {
		s.mergeTargetID = cols[0].ID
	}
}

func (a *App) syncBatchMergeTargets(cols []model.Collection) {
	s := &a.collectionManage
	s.mergeTargetIDs = s.mergeTargetIDs[:0]
	s.mergeTargetNames = make(map[string]string, len(cols))
	found := false
	for _, col := range cols {
		s.mergeTargetIDs = append(s.mergeTargetIDs, col.ID)
		s.mergeTargetNames[col.ID] = col.Name
		if col.ID == s.mergeTargetID {
			found = true
		}
	}
	if !found {
		s.mergeTargetID = ""
		if len(s.mergeTargetIDs) > 0 {
			s.mergeTargetID = s.mergeTargetIDs[0]
		}
	}
}

func (a *App) batchMergeSources(selectedCols []model.Collection) []model.Collection {
	s := &a.collectionManage
	if s.mergeTargetMode != collectionMergeToExisting {
		return selectedCols
	}
	out := make([]model.Collection, 0, len(selectedCols))
	for _, col := range selectedCols {
		if col.ID != s.mergeTargetID {
			out = append(out, col)
		}
	}
	return out
}

func (a *App) openBatchAuthDialog() {
	s := &a.collectionManage
	s.authOpen = true
	s.authDraft = model.Auth{Type: model.AuthNone}
	s.authEditor = authEditorState{}
}

func cloneItemsWithFreshIDs(items []model.Item) []model.Item {
	if len(items) == 0 {
		return nil
	}
	out := make([]model.Item, len(items))
	for i, item := range items {
		item.ID = storage.NewID()
		if item.Request != nil {
			req := item.Request.Clone()
			req.ID = item.ID
			item.Request = &req
		}
		item.Items = cloneItemsWithFreshIDs(item.Items)
		out[i] = item
	}
	return out
}

func cloneCollectionForDuplicate(col model.Collection, newName string) model.Collection {
	dup := model.Collection{
		Version:          model.SchemaVersion,
		Name:             newName,
		Auth:             col.Auth,
		Items:            cloneItemsWithFreshIDs(col.Items),
		Variables:        slices.Clone(col.Variables),
		EnvironmentScope: col.EnvironmentScope.Clone(),
		PreScript:        col.PreScript,
		TestScript:       col.TestScript,
	}
	if dup.Items == nil {
		dup.Items = []model.Item{}
	}
	if dup.EnvironmentScope == nil {
		dup.EnvironmentScope = &model.CollectionEnvironmentScope{}
	} else {
		oldToNew := make(map[string]string, len(dup.EnvironmentScope.Local))
		for i := range dup.EnvironmentScope.Local {
			oldID := dup.EnvironmentScope.Local[i].ID
			newID := storage.NewID()
			oldToNew[oldID] = newID
			dup.EnvironmentScope.Local[i].ID = newID
			dup.EnvironmentScope.Local[i].Version = model.SchemaVersion
		}
		for i, id := range dup.EnvironmentScope.VisibleIDs {
			if mapped, ok := oldToNew[id]; ok {
				dup.EnvironmentScope.VisibleIDs[i] = mapped
			}
		}
		for i := range dup.EnvironmentScope.ModuleURLs {
			row := &dup.EnvironmentScope.ModuleURLs[i]
			if mapped, ok := oldToNew[row.EnvironmentID]; ok {
				row.EnvironmentID = mapped
			}
		}
		if mapped, ok := oldToNew[dup.EnvironmentScope.ActiveID]; ok {
			dup.EnvironmentScope.ActiveID = mapped
		}
	}
	return dup
}

func (a *App) duplicateSingleCollection(id string) {
	col, ok := a.Svc.Collections.Get(id)
	if !ok {
		return
	}
	dup := cloneCollectionForDuplicate(col, fmt.Sprintf(a.S.Collections.CopyName, col.Name))
	if _, err := a.Svc.Collections.Import(dup); a.collectionError(err) {
		return
	}
	a.refreshCollections()
	a.Toast(fmt.Sprintf(a.S.Collections.ManageDuplicated, 1), "", ui.ToastSuccess)
}

func (a *App) batchDuplicateCollections() {
	s, text := &a.collectionManage, &a.S.Collections
	selectedCols := a.selectedCollectionsInOrder(a.Svc.Collections.List())
	if len(selectedCols) == 0 {
		return
	}
	succeeded, failed := 0, 0
	for _, col := range selectedCols {
		dup := cloneCollectionForDuplicate(col, fmt.Sprintf(text.CopyName, col.Name))
		if _, err := a.Svc.Collections.Import(dup); err != nil {
			failed++
			continue
		}
		succeeded++
	}
	clear(s.selected)
	a.refreshCollections()
	if failed > 0 {
		a.Toast(a.S.Common.Error, fmt.Sprintf(text.ManageDuplicateFailed, succeeded, failed), ui.ToastError)
		return
	}
	a.Toast(fmt.Sprintf(text.ManageDuplicated, succeeded), "", ui.ToastSuccess)
}

func (a *App) applyBatchDeleteCollections() {
	s, text := &a.collectionManage, &a.S.Collections
	selectedCols := a.selectedCollectionsInOrder(a.Svc.Collections.List())
	s.confirmDelete = false
	if len(selectedCols) == 0 {
		return
	}
	succeeded, failed := 0, 0
	for _, col := range selectedCols {
		if err := a.Svc.Collections.Delete(col.ID); err != nil {
			failed++
			continue
		}
		delete(s.selected, col.ID)
		a.closeTabsForCollection(col.ID)
		succeeded++
	}
	a.refreshCollections()
	if failed > 0 {
		a.Toast(a.S.Common.Error, fmt.Sprintf(text.ManageDeleteFailed, succeeded, failed), ui.ToastError)
		return
	}
	a.Toast(fmt.Sprintf(text.ManageDeleted, succeeded), "", ui.ToastSuccess)
}

func mergeCollectionVariables(dst []model.KV, sources []model.Collection) []model.KV {
	out := slices.Clone(dst)
	seen := make(map[string]bool, len(out))
	for _, kv := range out {
		if key := strings.TrimSpace(kv.Key); key != "" {
			seen[key] = true
		}
	}
	for _, src := range sources {
		for _, kv := range src.Variables {
			key := strings.TrimSpace(kv.Key)
			if key != "" && seen[key] {
				continue
			}
			if key != "" {
				seen[key] = true
			}
			out = append(out, kv)
		}
	}
	return out
}

func (a *App) applyBatchMergeCollections() {
	s, text := &a.collectionManage, &a.S.Collections
	selectedCols := a.selectedCollectionsInOrder(a.Svc.Collections.List())
	sources := a.batchMergeSources(selectedCols)
	if len(sources) == 0 {
		return
	}

	var appended []model.Item
	for _, src := range sources {
		cloned := cloneItemsWithFreshIDs(src.Items)
		if s.mergeWrapFolders {
			appended = append(appended, model.Item{
				Type:  model.ItemFolder,
				ID:    storage.NewID(),
				Name:  src.Name,
				Auth:  src.Auth,
				Items: cloned,
			})
		} else {
			appended = append(appended, cloned...)
		}
	}

	var targetID string
	if s.mergeTargetMode == collectionMergeToNew {
		name := strings.TrimSpace(s.mergeNewName)
		if name == "" {
			return
		}
		if appended == nil {
			appended = []model.Item{}
		}
		merged := model.Collection{
			Version:          model.SchemaVersion,
			Name:             name,
			Items:            appended,
			Variables:        mergeCollectionVariables(nil, sources),
			EnvironmentScope: &model.CollectionEnvironmentScope{},
		}
		created, err := a.Svc.Collections.Import(merged)
		if err != nil {
			a.Toast(a.S.Common.Error, text.ManageMergeFailed, ui.ToastError)
			return
		}
		targetID = created.ID
	} else {
		target, ok := a.Svc.Collections.Get(s.mergeTargetID)
		if !ok {
			a.Toast(a.S.Common.Error, text.ManageMergeFailed, ui.ToastError)
			return
		}
		target.Items = append(cloneCollectionItems(target.Items), appended...)
		target.Variables = mergeCollectionVariables(target.Variables, sources)
		if err := a.Svc.Collections.Save(target); err != nil {
			a.Toast(a.S.Common.Error, text.ManageMergeFailed, ui.ToastError)
			return
		}
		targetID = target.ID
	}

	deleteFailed := 0
	if s.mergeDeleteSources {
		for _, src := range sources {
			if err := a.Svc.Collections.Delete(src.ID); err != nil {
				deleteFailed++
				continue
			}
			a.closeTabsForCollection(src.ID)
		}
	}
	if targetID != "" {
		a.selectWorkspaceCollection(targetID)
	}
	clear(s.selected)
	s.mergeOpen = false
	a.refreshCollections()
	if deleteFailed > 0 {
		a.Toast(a.S.Common.Error, fmt.Sprintf(text.ManageDeleteFailed, len(sources)-deleteFailed, deleteFailed), ui.ToastError)
		return
	}
	a.Toast(fmt.Sprintf(text.ManageMerged, len(sources)), "", ui.ToastSuccess)
}

func (a *App) applyBatchAuthCollections() {
	s, text := &a.collectionManage, &a.S.Collections
	selectedCols := a.selectedCollectionsInOrder(a.Svc.Collections.List())
	s.authOpen = false
	if len(selectedCols) == 0 {
		return
	}
	authCfg := s.authDraft
	if authCfg.Type == "" {
		authCfg.Type = model.AuthNone
	}
	succeeded, failed := 0, 0
	updatedIDs := make(map[string]bool, len(selectedCols))
	for _, col := range selectedCols {
		latest, ok := a.Svc.Collections.Get(col.ID)
		if !ok {
			failed++
			continue
		}
		latest.Auth = authCfg
		if err := a.Svc.Collections.Save(latest); err != nil {
			failed++
			continue
		}
		updatedIDs[col.ID] = true
		succeeded++
	}
	for _, tab := range a.tabs {
		if tab.Kind == collectionSettingsTabKind && tab.TargetID == "" && updatedIDs[tab.CollectionID] && !tab.Dirty {
			a.reloadCollectionSettings(tab)
		}
	}
	clear(s.selected)
	a.refreshCollections()
	if failed > 0 {
		a.Toast(a.S.Common.Error, fmt.Sprintf(text.ManageAuthFailed, succeeded, failed), ui.ToastError)
		return
	}
	a.Toast(fmt.Sprintf(text.ManageAuthApplied, succeeded), "", ui.ToastSuccess)
}

func sanitizeCollectionFileName(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch {
		case r < 0x20 || r == 0x7f:
			b.WriteByte('_')
		case strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	clean := strings.Trim(strings.TrimSpace(b.String()), ".")
	if clean == "" {
		return "collection"
	}
	return clean
}

func (a *App) batchExportCollections() {
	s, text := &a.collectionManage, &a.S.Collections
	selectedCols := a.selectedCollectionsInOrder(a.Svc.Collections.List())
	if len(selectedCols) == 0 {
		return
	}
	choose := s.chooseExportDir
	if choose == nil {
		choose = func(title string) (string, error) {
			return app.OpenDirectory(app.OpenDirectoryOptions{Title: title})
		}
	}
	dir, err := choose(text.ManageExportDirTitle)
	if a.collectionError(err) || dir == "" {
		return
	}
	used := make(map[string]bool, len(selectedCols))
	succeeded, failed := 0, 0
	for _, col := range selectedCols {
		base := sanitizeCollectionFileName(col.Name)
		filename := base + ".json"
		for n := 2; used[strings.ToLower(filename)]; n++ {
			filename = fmt.Sprintf("%s-%d.json", base, n)
		}
		used[strings.ToLower(filename)] = true
		data, marshalErr := json.MarshalIndent(col, "", "  ")
		if marshalErr != nil {
			failed++
			continue
		}
		if writeErr := os.WriteFile(filepath.Join(dir, filename), append(data, '\n'), 0600); writeErr != nil {
			failed++
			continue
		}
		succeeded++
	}
	if failed > 0 {
		a.Toast(a.S.Common.Error, fmt.Sprintf(text.ManageExportFailed, succeeded, failed), ui.ToastError)
		return
	}
	a.Toast(fmt.Sprintf(text.ManageExported, succeeded), "", ui.ToastSuccess)
}
