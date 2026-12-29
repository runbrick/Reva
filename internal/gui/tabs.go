package gui

import (
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) emptyWorkbench() {
	if a.shortcut(shortcutNewTab) {
		ui.After(a.newCollectionTab)
	}
	if a.shortcut(shortcutReopenTab) {
		ui.After(a.reopenRequestTab)
	}
	theme := ui.PageTheme()
	ui.Column().Fill().Center().Gap(Space4).Children(func() {
		ui.Row().Size(Space6*4, Space6*4).Center().Children(func() {
			ui.Icon(icons.Reva).Size(Space4*4, Space4*4).Color(theme.Primary)
		})
		ui.Column().Width(Space6 * 12).Children(func() {
			a.workbenchAction(a.S.Search.NewRequest, shortcutNewTab, a.newCollectionTab)
			a.workbenchAction(a.S.Search.Import, noShortcut, a.openImportDialog)
			a.workbenchAction(a.S.Shortcuts.Search, shortcutSearch, a.openSearch)
			if len(a.tabBarState.closed) > 0 {
				a.workbenchAction(a.S.Shortcuts.ReopenTab, shortcutReopenTab, a.reopenRequestTab)
			}
		})
		ui.Row().Gap(Space2).Children(func() {
			protocolAction(a.S.Collections.NewRequest, icons.Send, a.newCollectionTab)
			protocolAction(a.S.Collections.NewWebSocket, icons.Activity, func() { a.newWebSocket(collectionNode{}) })
			protocolAction(a.S.Collections.NewGraphQL, icons.Braces, a.newGraphQLTab)
			protocolAction(a.S.Collections.NewSSE, icons.Radio, func() { a.newSSERequest(collectionNode{}) })
			protocolAction(a.S.GRPC.NewRequest, icons.Binary, func() { a.newGRPCRequest(collectionNode{}) })
			protocolAction(a.S.SOAP.NewRequest, icons.Package, func() { a.newSOAPRequest(collectionNode{}, soap11) })
		})
	})
}

func (a *App) workbenchAction(label string, action shortcutAction, run func()) {
	theme := ui.PageTheme()
	ui.Key(label)
	button := ui.ButtonBase(label).FillWidth().Height(theme.Metrics.ControlHeight).Radius(theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
	button.Children(func() {
		ui.Row().Fill().Items(ui.Center).PadX(Space3).Gap(Space2).Children(func() {
			ui.Text(label).Grow(1).Ellipsis().Color(theme.Foreground).StateFrom(button).Hover(ui.Look{}.Color(theme.Primary))
			if action != noShortcut {
				ui.Text(a.shortcutFor(action).label).FontSize(theme.Metrics.FontSizeS).Muted().Background(a.palette.Subtle).PadX(Space2).Radius(theme.Metrics.RadiusItem())
			}
		})
	})
	if button.Clicked() {
		ui.After(run)
	}
}

func protocolAction(label string, icon gfx.Icon, run func()) {
	ui.Key(label)
	if ui.Button("").Icon(icon).Label(label).Tooltip(label).Ghost().IconOnly().Size(Space4*2, Space4*2).Color(ui.PageTheme().MutedForeground).Clicked() {
		ui.After(run)
	}
}

// tabsState is the tab bar's UI state. Owned by the tabs PR.
type tabsState struct {
	confirm    bool
	revealedID int
	// Tab IDs keep pending closes stable as earlier tabs disappear.
	pending     []int
	savingTabID int
	menu        bool
	newMenu     bool
	closed      []closedRequestTab
	drag        ui.DragState
	bindings    []requestTabBinding
	stripHit    gfx.ID
	dragAt      gfx.Point
	accept      func(source, target gfx.ID) bool
	drop        func(source, target gfx.ID)
}

type closedRequestTab struct {
	scenario     scenarioState
	kind         tabKind
	targetID     string
	section      collectionSettingsSection
	request      model.Request
	collectionID string
	dirty        bool
}

type requestTabBinding struct {
	hit  gfx.ID
	id   int
	rect gfx.Rect
}

func (a *App) restoreTabCursor() {
	if a.Platform == "windows" {
		_ = app.SetCursor(app.CursorArrow)
	}
}

const (
	requestTabWidth float32 = 172
	tabActionSize   float32 = 28
)

func tabDropIndex(from, to int, atX float32, rect gfx.Rect) (dest int, after bool) {
	if rect.Width <= 0 {
		return to, from < to
	}
	center := rect.X + rect.Width/2
	after = atX > center || (atX == center && from < to)
	dest = to
	if from < to {
		if !after {
			dest = to - 1
		}
		if dest == from {
			after = true
			dest = to
		}
	} else {
		if after {
			dest = to + 1
		}
		if dest == from {
			after = false
			dest = to
		}
	}
	return dest, after
}

// tabBar declares the strip of open request tabs above the editor.
func (a *App) tabBar() {
	s := &a.tabBarState
	if s.drop == nil {
		s.drag.OnMove = func(event gfx.PointerEvent) {
			s.dragAt = gfx.Point{X: event.X, Y: event.Y}
		}
		s.accept = func(source, target gfx.ID) bool {
			if source == target {
				return false
			}
			if target == s.stripHit && !s.stripHit.IsZero() {
				at := s.drag.At()
				for _, b := range s.bindings {
					if b.hit == source && b.rect.Width > 0 && at.X >= b.rect.X && at.X < b.rect.X+b.rect.Width {
						return false
					}
				}
				if len(s.bindings) > 0 {
					firstRect := s.bindings[0].rect
					if firstRect.Width > 0 && at.X < firstRect.X+firstRect.Width/2 {
						return s.bindings[0].hit != source
					}
					return s.bindings[len(s.bindings)-1].hit != source
				}
			}
			return true
		}
		s.drop = func(source, target gfx.ID) {
			var fromID, toID int
			var targetRect gfx.Rect
			isStrip := target == s.stripHit && !s.stripHit.IsZero()
			for _, binding := range s.bindings {
				if binding.hit == source {
					fromID = binding.id
				}
				if binding.hit == target {
					toID = binding.id
					targetRect = binding.rect
				}
			}
			fromIdx := a.requestTabIndex(fromID)
			if fromIdx < 0 {
				return
			}
			// Viva 0.6 calls drop outside declaration and outside an event
			// paint, where c.After is ignored. Moving here is already safe.
			if isStrip {
				if len(s.bindings) == 0 {
					return
				}
				firstRect := s.bindings[0].rect
				if firstRect.Width > 0 && s.dragAt.X < firstRect.X+firstRect.Width/2 {
					a.moveRequestTabToIndex(fromIdx, 0)
				} else {
					a.moveRequestTabToIndex(fromIdx, len(a.tabs)-1)
				}
				return
			}
			toIdx := a.requestTabIndex(toID)
			if toIdx < 0 || fromIdx == toIdx {
				return
			}
			dest, _ := tabDropIndex(fromIdx, toIdx, s.dragAt.X, targetRect)
			a.moveRequestTabToIndex(fromIdx, dest)
		}
	}
	dragging := s.drag.Dragging()
	dragSourceIdx := -1
	var draggedTab *Tab
	if dragging {
		srcHit := s.drag.Source()
		for _, binding := range s.bindings {
			if binding.hit == srcHit {
				if idx := a.requestTabIndex(binding.id); idx >= 0 {
					dragSourceIdx = idx
					draggedTab = a.Tabs()[idx]
				}
				break
			}
		}
	}
	s.bindings = s.bindings[:0]
	if a.shortcut(shortcutNewTab) {
		ui.After(func() { a.NewTab() })
	}
	if a.shortcut(shortcutReopenTab) {
		ui.After(a.reopenRequestTab)
	}
	if a.shortcut(shortcutCloseTab) {
		id := a.Active().ID
		ui.After(func() { a.closeRequestTabs(id, false) })
	}
	if a.shortcut(shortcutNextTab) {
		a.active = (a.active + 1) % len(a.Tabs())
		a.restoreTabCursor()
	}
	if a.shortcut(shortcutPreviousTab) {
		a.active = (a.active + len(a.Tabs()) - 1) % len(a.Tabs())
		a.restoreTabCursor()
	}

	theme := ui.PageTheme()
	height := TabBarHeight
	tabs := a.Tabs()
	ui.Row().FillWidth().Height(height).Shrink(0).Background(a.palette.Subtle).Children(func() {
		ui.Row().Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
		stripRow := ui.Row().Grow(1).MinWidth(0).FillHeight().Items(ui.Start)
		s.stripHit = partID("tab-strip")
		if dragging {
			stripRow.Hit(s.stripHit, a.S.Tabs.Title).DropTarget(&s.drag, s.accept, s.drop)
		}
		stripRow.Children(func() {
			area := ui.Scroll().Grow(1).FillHeight().Sideways()
			// Keep the selected tab visible after shortcuts, opens, and duplication.
			scroll := area.ScrollState()
			overflow := scroll.MaxX() > 0
			if a.tabBarState.revealedID != a.Active().ID && scroll.ViewportWidth > 0 {
				left := float32(a.active) * requestTabWidth
				right := left + requestTabWidth
				if !overflow && a.active == len(tabs)-1 {
					right += Space1 + tabActionSize + Space2
				}
				if left < scroll.OffsetX {
					scroll.ScrollToX(max(left, 0))
				} else if right > scroll.OffsetX+scroll.ViewportWidth {
					scroll.ScrollToX(right - scroll.ViewportWidth)
				}
				a.tabBarState.revealedID = a.Active().ID
			}
			var addBtn ui.Box
			area.Children(func() {
				ui.Row().Height(height).Items(ui.Center).Children(func() {
					for i, t := range tabs {
						ui.KeyInt(t.ID)
						title := a.requestTabTitle(t)
						active := i == a.active
						foreground := theme.MutedForeground
						if active {
							foreground = theme.Foreground
						}
						tabBox := ui.Stack().Width(requestTabWidth).Height(height).Clip()
						var row ui.Box
						var id gfx.ID
						tabBox.Children(func() {
							id = partID("tab")
							bindIdx := len(s.bindings)
							s.bindings = append(s.bindings, requestTabBinding{hit: id, id: t.ID})
							isDragSource := dragging && s.drag.Source() == id
							isDragTarget := dragging && s.drag.Target() == id && !isDragSource
							if active || isDragTarget {
								background := theme.Card
								if isDragTarget {
									background = theme.Accent
								}
								plate := ui.Slot().Fill().Background(background)
								if isDragSource {
									plate.Opacity(0.45)
								}
							}
							ui.Slot().Absolute().Right(0).Top(0).Bottom(0).Width(1).Background(theme.Border)
							if active {
								accent := theme.Primary
								if isDragSource {
									accent = accent.WithAlpha(0.45)
								}
								ui.Slot().Absolute().Left(0).Right(0).Top(0).Height(2).Background(accent)
							}
							row = ui.Row().Fill().PadX(Space3).Gap(Space2).Items(ui.Center).
								Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
							if !active && !isDragTarget {
								row.Hover(ui.Look{}.Background(theme.Hover))
							}
							if isDragSource {
								row.Opacity(0.45)
							}
							row.HitWith(id, title, gfx.HitOptions{Role: gfx.RoleTab, Selected: active}).
								DragSource(&s.drag).DropTarget(&s.drag, s.accept, s.drop)
							row.Children(func() {
								if t.Kind == collectionSettingsTabKind {
									kind := a.S.Collections.Settings
									icon := icons.Layers
									if t.TargetID != "" {
										if a.collectionSettingsIsModule(t) {
											kind = a.S.Collections.ModuleSettings
											icon = icons.Package
										} else {
											kind = a.S.Collections.FolderSettings
											icon = icons.Folder
										}
									}
									row.Tooltip(kind)
									tabIcon := ui.Icon(icon).Size(14, 14).Color(foreground).Shrink(0)
									if !active {
										tabIcon.StateFrom(row).Hover(ui.Look{}.Color(theme.Foreground))
									}
								} else {
									a.compactMethodBadge(t.Request.Method)
								}
								caption := title
								if t.Kind == collectionSettingsTabKind {
									caption = a.collectionSettingsName(t)
								}
								label := ui.Text(caption).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis().Color(foreground)
								if active {
									label.Weight(gfx.WeightMedium)
								} else {
									label.StateFrom(row).Hover(ui.Look{}.Color(theme.Foreground))
								}
								ui.Stack().Size(18, 18).Shrink(0).Children(func() {
									close := ui.ButtonBase(a.S.Tabs.Close).Tooltip(a.S.Tabs.Close).Size(18, 18).
										Radius(theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(theme.Hover)).
										Pressed(ui.Look{}.Background(theme.Muted)).Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
									close.Children(func() {
										ui.Stack().Fill().Center().Children(func() {
											if t.Dirty {
												ui.Row().Fill().Center().StateFrom(row).Hover(ui.Look{}.Opacity(0)).Focus(ui.Look{}.Opacity(0)).Children(func() {
													ui.Text(a.S.Tabs.DirtySymbol).FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning).
														StateFrom(close).Hover(ui.Look{}.Opacity(0)).Focus(ui.Look{}.Opacity(0))
												})
											}
											// Viva tracks hover on the innermost hit: follow both
											// the tab and the close control as the pointer enters it.
											ui.Icon(icons.X).Size(12, 12).Color(theme.MutedForeground).Opacity(0).
												StateFrom(row).Hover(ui.Look{}.Opacity(1)).Focus(ui.Look{}.Opacity(1))
											ui.Icon(icons.X).Size(12, 12).Color(theme.MutedForeground).Opacity(0).
												StateFrom(close).Hover(ui.Look{}.Opacity(1)).Focus(ui.Look{}.Opacity(1))
										})
									})
									if close.Clicked() {
										ui.After(func() { a.closeRequestTabs(t.ID, false) })
									}
								})
							})
							if dragging {
								tabIdx := i
								tabCount := len(tabs)
								srcIdx := dragSourceIdx
								atX := s.drag.At().X
								isStripTarget := s.drag.Target() == s.stripHit && !s.stripHit.IsZero()
								primary := theme.Primary
								ui.Part("drop-line")
								ui.Slot().Fill().Draw(func(d *ui.DrawContext) {
									if bindIdx < len(s.bindings) {
										s.bindings[bindIdx].rect = d.Rect
									}
									r := d.Rect
									drawEdge := func(rightEdge bool) {
										x := r.X
										if rightEdge {
											x = r.X + r.Width - 2
										}
										d.Canvas.Rounded(gfx.Rect{X: x, Y: r.Y + 3, Width: 2, Height: max(r.Height-6, 0)}, 1, primary)
									}
									if isDragTarget && srcIdx >= 0 {
										_, after := tabDropIndex(srcIdx, tabIdx, atX, r)
										drawEdge(after)
									} else if isStripTarget && srcIdx >= 0 && len(s.bindings) > 0 {
										firstRect := s.bindings[0].rect
										if tabIdx == 0 && firstRect.Width > 0 && atX < firstRect.X+firstRect.Width/2 && srcIdx != 0 {
											drawEdge(false)
										} else if tabIdx == tabCount-1 && (firstRect.Width == 0 || atX >= firstRect.X+firstRect.Width/2) && srcIdx != tabCount-1 {
											drawEdge(true)
										}
									}
								})
							}
						})
						if canvas := ui.Canvas(); canvas != nil {
							if event, ok := canvas.PointerOn(id); ok && event.Kind == gfx.PointerUp && event.Button == gfx.PointerButtonMiddle {
								canvas.Consume()
								ui.After(func() { a.closeRequestTabs(t.ID, false) })
							}
						}
						if row.Clicked() {
							ui.After(func() {
								a.active = i
								// Windows can briefly retain the light text/drag cursor while a
								// tab rebuilds its editor. Restore the platform arrow immediately.
								a.restoreTabCursor()
							})
						}
						ui.ContextMenu(row, func(menu *ui.MenuItems) {
							if menu.Item(a.S.Tabs.Close).Clicked() {
								ui.After(func() { a.closeRequestTabs(t.ID, false) })
							}
							if menu.Item(a.S.Tabs.CloseOthers).Clicked() {
								ui.After(func() { a.closeRequestTabs(t.ID, true) })
							}
							if menu.Item(a.S.Tabs.CloseAll).Clicked() {
								ui.After(func() { a.closeRequestTabsMatching(func(int, *Tab) bool { return true }) })
							}
							if menu.Item(a.S.Tabs.CloseRight).Clicked() {
								ui.After(func() {
									rightOf := a.requestTabIndex(t.ID)
									a.closeRequestTabsMatching(func(index int, _ *Tab) bool { return index > rightOf })
								})
							}
							if menu.Item(a.S.Tabs.CloseSaved).Clicked() {
								ui.After(func() { a.closeRequestTabsMatching(func(_ int, tab *Tab) bool { return tab.CollectionID != "" }) })
							}
							menu.Separator()
							if menu.Item(a.S.Tabs.Duplicate).Clicked() {
								ui.After(func() {
									if t.Kind == collectionSettingsTabKind {
										var sec collectionSettingsSection
										if st := a.collections.settings[t.ID]; st != nil {
											sec = st.section
										}
										a.openCollectionSettings(collectionNode{collectionID: t.CollectionID, id: t.TargetID}, sec)
										return
									}
									copy := a.NewTab()
									copy.Request = t.Request.Clone()
									copy.Request.ID = storage.NewID()
									copy.CollectionID, copy.Dirty = t.CollectionID, true
								})
							}
							if menu.Item(a.S.Tabs.CopyURL).Disabled(t.Kind != requestTabKind || t.Request.URL == "").Clicked() {
								ui.After(func() { a.copyRequestURL(t) })
							}
						})
					}
					if !overflow {
						ui.Key("tab-new-wrap")
						ui.Row().Height(height).PadLeft(Space1).PadRight(Space2).Items(ui.Center).Children(func() {
							ui.Key("tab-new")
							addBtn = ui.Button("").Icon(icons.Plus).Label(a.S.Tabs.New).Tooltip(a.S.Tabs.New).
								Ghost().IconOnly().Size(tabActionSize, tabActionSize)
							if addBtn.Clicked() {
								s.newMenu = !s.newMenu
							}
						})
					}
				})
			})
			if overflow {
				ui.Key("tab-bar-actions")
				ui.Row().Height(height - 1).PadRight(Space2).Gap(Space1).Items(ui.Center).Background(a.palette.Subtle).Shrink(0).Children(func() {
					ui.Slot().Size(1, height-1).Background(theme.Border).Shrink(0)
					ui.Row().PadLeft(Space1).Gap(Space1).Items(ui.Center).Children(func() {
						ui.Key("tab-new")
						addBtn = ui.Button("").Icon(icons.Plus).Label(a.S.Tabs.New).Tooltip(a.S.Tabs.New).
							Ghost().IconOnly().Size(tabActionSize, tabActionSize)
						if addBtn.Clicked() {
							s.newMenu = !s.newMenu
						}
						ui.Key("tab-all")
						more := ui.Button("").Icon(icons.ChevronDown).Label(a.S.Tabs.AllTabs).Tooltip(a.S.Tabs.AllTabs).
							Ghost().IconOnly().Size(tabActionSize, tabActionSize)
						if more.Clicked() {
							s.menu = !s.menu
						}
						ui.Menu(more, &s.menu, func(menu *ui.MenuItems) {
							for i, tab := range a.Tabs() {
								if menu.Item(a.requestTabTitle(tab)).Description(string(tab.Request.Method)).Chosen(i == a.active).Clicked() {
									ui.After(func() {
										a.active = a.requestTabIndex(tab.ID)
										a.restoreTabCursor()
									})
								}
							}
						})
					})
				})
			}
			ui.Menu(addBtn, &s.newMenu, func(menu *ui.MenuItems) {
				if menu.Item(a.S.Collections.NewRequest).Icon(icons.Send).Clicked() {
					ui.After(a.newCollectionTab)
				}
				if menu.Item(a.S.Collections.NewWebSocket).Icon(icons.Activity).Clicked() {
					ui.After(func() { a.newWebSocket(collectionNode{}) })
				}
				if menu.Item(a.S.Collections.NewGraphQL).Icon(icons.Braces).Clicked() {
					ui.After(a.newGraphQLTab)
				}
				if menu.Item(a.S.Collections.NewSSE).Icon(icons.Radio).Clicked() {
					ui.After(func() { a.newSSERequest(collectionNode{}) })
				}
				if menu.Item(a.S.GRPC.NewRequest).Icon(icons.Binary).Clicked() {
					ui.After(func() { a.newGRPCRequest(collectionNode{}) })
				}
				a.soapMenuItems(menu, collectionNode{})
			})
		})
		ui.Key("tab-bar-environment")
		// Reserve space for the longest selector and the unresolved-variable indicator.
		ui.Row().Width(environmentPickerMaxWidth + 2*Space4 + 2*Space2).Height(height - 1).Shrink(0).
			PadX(Space4).Gap(Space2).Items(ui.Center).Justify(ui.End).Children(a.envSelector)
	})

	if dragging && draggedTab != nil {
		bounds := ui.PageBounds()
		at := s.drag.At()
		ghostW := requestTabWidth
		ghostH := height
		gx := min(max(at.X-ghostW/2, bounds.X+Space1), max(bounds.X+bounds.Width-ghostW-Space1, bounds.X))
		gy := min(max(at.Y-ghostH/2, bounds.Y+Space1), max(bounds.Y+bounds.Height-ghostH-Space1, bounds.Y))
		ui.Overlay(ui.OverlaySpec{Band: ui.LayerDrag, Bounds: gfx.Rect{X: gx, Y: gy, Width: ghostW, Height: ghostH}}).Children(func() {
			ui.Key("tab-drag-ghost")
			ui.Row().Fill().PadX(Space3).Gap(Space2).Items(ui.Center).
				Background(a.palette.Elevated).Border(1, theme.Primary).
				Opacity(0.94).Children(func() {
				if draggedTab.Kind == collectionSettingsTabKind {
					icon := icons.Layers
					if draggedTab.TargetID != "" {
						icon = icons.Folder
					}
					ui.Icon(icon).Size(14, 14).Color(theme.Foreground).Shrink(0)
				} else {
					a.compactMethodBadge(draggedTab.Request.Method)
				}
				caption := a.requestTabTitle(draggedTab)
				if draggedTab.Kind == collectionSettingsTabKind {
					caption = a.collectionSettingsName(draggedTab)
				}
				ui.Text(caption).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightMedium).Grow(1).MinWidth(0).Ellipsis().Color(theme.Foreground)
			})
		})
	}

	ui.Modal(&s.confirm, a.S.Tabs.ConfirmTitle, ui.ModalSpec{}, func() {
		ui.Wrap(a.S.Tabs.ConfirmDiscard)
		if len(s.pending) > 0 {
			if i := a.requestTabIndex(s.pending[0]); i >= 0 {
				ui.Text(a.requestTabTitle(a.Tabs()[i])).Ellipsis()
			}
		}
	}, func() {
		canSave := true
		if len(s.pending) > 0 {
			if i := a.requestTabIndex(s.pending[0]); i >= 0 {
				tab := a.Tabs()[i]
				if tab.Kind == collectionSettingsTabKind {
					_, _, ok := a.collectionSettingsTarget(tab)
					d := a.collections.settings[tab.ID]
					canSave = ok && d != nil && d.valid(tab.TargetID == "")
				}
			}
		}
		if ui.Button(a.S.Tabs.Cancel).Outline().Clicked() {
			s.confirm = false
		}
		if ui.Button(a.S.Tabs.Discard).Danger().Clicked() {
			ui.After(func() {
				s.confirm = false
				if len(s.pending) > 0 {
					a.discardRequestTab(s.pending[0])
					s.pending = s.pending[1:]
				}
				a.continueClosingTabs()
			})
		}
		if ui.Button(a.S.Tabs.Save).Disabled(!canSave).Clicked() {
			ui.After(a.saveAndClosePendingTab)
		}
	})
	if !s.confirm {
		if s.savingTabID != 0 {
			if !a.collections.saveOpen || a.collections.saveTab == nil || a.collections.saveTab.ID != s.savingTabID {
				s.savingTabID = 0
				s.pending = s.pending[:0]
			}
		} else {
			s.pending = s.pending[:0]
		}
	}
}

func (a *App) copyRequestURL(t *Tab) {
	url := vars.Expand(t.Request.URL, a.VarsFor(t))
	if err := app.SetClipboardText(url); err != nil {
		a.Toast(a.S.Tabs.CopyError, err.Error(), ui.ToastError)
	}
}

func (a *App) saveAndClosePendingTab() {
	s := &a.tabBarState
	s.confirm = false
	if len(s.pending) == 0 {
		return
	}
	id := s.pending[0]
	i := a.requestTabIndex(id)
	if i < 0 {
		s.pending = s.pending[1:]
		a.continueClosingTabs()
		return
	}
	tab := a.Tabs()[i]
	a.RequestSave(tab)
	// An unsaved request opens the Save Request modal; finish closing once saved.
	if a.collections.saveOpen && a.collections.saveTab == tab {
		s.savingTabID = id
		return
	}
	a.syncCollectionSettingsDirty(tab)
	if tab.Dirty {
		s.pending = s.pending[:0]
		return
	}
	a.discardRequestTab(id)
	s.pending = s.pending[1:]
	a.continueClosingTabs()
}

func (a *App) requestTabTitle(t *Tab) string {
	if t.Kind == collectionSettingsTabKind {
		return a.collectionSettingsTitle(t)
	}
	if t.Request.Name != "" {
		return t.Request.Name
	}
	if t.Request.URL != "" {
		return t.Request.URL
	}
	return a.S.Tabs.Title
}

func (a *App) requestTabIndex(id int) int {
	for i, t := range a.Tabs() {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (a *App) closeRequestTabs(id int, others bool) {
	a.closeRequestTabsMatching(func(_ int, tab *Tab) bool {
		if others {
			return tab.ID != id
		}
		return tab.ID == id
	})
}

func (a *App) closeRequestTabsMatching(match func(int, *Tab) bool) {
	s := &a.tabBarState
	s.pending = s.pending[:0]
	for i, tab := range a.Tabs() {
		if match(i, tab) {
			s.pending = append(s.pending, tab.ID)
		}
	}
	a.continueClosingTabs()
}

func (a *App) continueClosingTabs() {
	s := &a.tabBarState
	for len(s.pending) > 0 {
		id := s.pending[0]
		if i := a.requestTabIndex(id); i >= 0 {
			a.syncCollectionSettingsDirty(a.Tabs()[i])
			if a.Tabs()[i].Dirty {
				s.confirm = true
				return
			}
		}
		a.discardRequestTab(id)
		s.pending = s.pending[1:]
	}
	s.confirm = false
}

func (a *App) discardRequestTab(id int) {
	if i := a.requestTabIndex(id); i >= 0 {
		tab := a.Tabs()[i]
		s := &a.tabBarState
		if len(s.closed) == 10 {
			s.closed = append(s.closed[:0], s.closed[1:]...)
		}
		closed := closedRequestTab{kind: tab.Kind, targetID: tab.TargetID, request: tab.Request.Clone(), collectionID: tab.CollectionID, dirty: tab.Dirty}
		if tab.scenario.active {
			closed.scenario = tab.scenario
			closed.scenario.item, closed.scenario.preview, closed.scenario.open = nil, nil, false
		}
		if tab.Kind == collectionSettingsTabKind {
			if st := a.collections.settings[tab.ID]; st != nil {
				closed.section = st.section
			}
		}
		s.closed = append(s.closed, closed)
		a.Cancel(a.Tabs()[i])
		tab.responseContext.compare = responseCompareState{}
		a.CloseTab(i)
	}
}

func (a *App) reopenRequestTab() {
	s := &a.tabBarState
	if len(s.closed) == 0 {
		return
	}
	last := s.closed[len(s.closed)-1]
	s.closed[len(s.closed)-1] = closedRequestTab{}
	s.closed = s.closed[:len(s.closed)-1]
	if last.kind == collectionSettingsTabKind {
		a.openCollectionSettings(collectionNode{collectionID: last.collectionID, id: last.targetID}, last.section)
		return
	}
	tab := a.NewTab()
	tab.Request, tab.CollectionID, tab.Dirty = last.request, last.collectionID, last.dirty
	tab.scenario = last.scenario
	if !tab.scenario.active {
		a.restoreLatestResult(tab)
	} else if !last.dirty {
		a.switchScenario(tab, last.scenario.original, false, false)
	}
	a.Main = PageWorkbench
	if a.Section == SectionEnvironments {
		a.Section = SectionAPIs
	}
}

func (a *App) reorderRequestTab(fromID, toID int) {
	a.moveRequestTabToIndex(a.requestTabIndex(fromID), a.requestTabIndex(toID))
}

func (a *App) moveRequestTabToIndex(from, to int) {
	if from < 0 || to < 0 || from >= len(a.tabs) || to >= len(a.tabs) || from == to {
		return
	}
	active, moved := a.Active(), a.tabs[from]
	if from < to {
		copy(a.tabs[from:to], a.tabs[from+1:to+1])
	} else {
		copy(a.tabs[to+1:from+1], a.tabs[to:from])
	}
	a.tabs[to] = moved
	a.active = a.requestTabIndex(active.ID)
	a.tabBarState.revealedID = 0
}

// OpenRequest shows req for editing and restores its latest saved result.
// collectionID is where it is stored, or "" when it is not saved.
func (a *App) OpenRequest(req model.Request, collectionID string) {
	a.Main = PageWorkbench
	if a.Section == SectionEnvironments {
		a.Section = SectionAPIs
	}
	if req.ID != "" {
		for i, t := range a.Tabs() {
			if t.Kind == requestTabKind && t.CollectionID == collectionID && t.Request.ID == req.ID {
				a.active = i
				return
			}
		}
	}
	t := a.Active()
	if t == nil || t.Kind != requestTabKind || t.Request.URL != "" || t.scenario.active || t.Dirty || t.Response != nil || t.Sending {
		t = a.NewTab()
	}
	t.Request = req.Clone()
	t.CollectionID = collectionID
	t.Response, t.Err, t.Tests, t.Dirty = nil, "", nil, false
	a.restoreLatestResult(t)
}

// openRequestSnapshot opens a historical or detached request snapshot in an
// unused or new tab without jumping to an already-open edited tab.
func (a *App) openRequestSnapshot(req model.Request) {
	a.Main = PageWorkbench
	if a.Section == SectionEnvironments {
		a.Section = SectionAPIs
	}
	t := a.Active()
	if t == nil || t.Kind != requestTabKind || t.Request.URL != "" || t.scenario.active || t.Dirty || t.Response != nil || t.Sending {
		t = a.NewTab()
	}
	t.Request = req.Clone()
	t.CollectionID = ""
	t.Response, t.Err, t.Tests, t.Dirty = nil, "", nil, false
}
