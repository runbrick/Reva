package gui

import (
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

type cookieManagerState struct {
	open            bool
	filter          string
	editing         bool
	editingExisting bool
	origDomain      string
	origPath        string
	origName        string
	domain          string
	path            string
	name            string
	value           string
	secure          bool
	httpOnly        bool
	err             string
}

func (a *App) cookieManagerButton() {
	if ui.Button(a.S.P1.CookiesManager).Icon(icons.Cookie).Small().Outline().Clicked() {
		a.ensureP1().cookiesUI.open = true
	}
}

func (a *App) cookieManagerDialog() {
	p := a.ensureP1()
	cm := &p.cookiesUI
	if !cm.open {
		return
	}
	s := &a.S.P1
	theme := ui.PageTheme()

	ui.Modal(&cm.open, s.CookiesManagerTitle, ui.ModalSpec{Width: 680}, func() {
		ui.Column().FillWidth().Height(Space6 * 18).Gap(Space3).Children(func() {
			ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
				ui.TextField(&cm.filter, s.CookiesFilter, s.CookiesFilter).Icon(icons.Search).Grow(1)
				if ui.Button(s.CookiesAdd).Icon(icons.Plus).Small().Clicked() {
					cm.editing = true
					cm.editingExisting = false
					cm.origDomain, cm.origPath, cm.origName = "", "", ""
					cm.domain, cm.path, cm.name, cm.value = "", "/", "", ""
					cm.secure, cm.httpOnly, cm.err = false, false, ""
				}
				if ui.Button(s.CookiesClearAll).Icon(icons.Trash2).Small().Danger().Disabled(len(p.cookies.List()) == 0).Clicked() {
					ui.After(func() { _ = p.cookies.ClearAll() })
				}
			})

			if cm.editing {
				ui.Column().FillWidth().Pad(Space3).Gap(Space2).Background(theme.Muted).Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Row().FillWidth().Gap(Space2).Children(func() {
						labeledFieldGrow(s.CookiesDomain, 2, func() {
							ui.TextField(&cm.domain, s.CookiesDomain, "example.com").FillWidth()
						})
						labeledFieldGrow(s.CookiesPath, 1, func() {
							ui.TextField(&cm.path, s.CookiesPath, "/").FillWidth()
						})
					})
					ui.Row().FillWidth().Gap(Space2).Children(func() {
						labeledFieldGrow(s.CookiesName, 1, func() {
							ui.TextField(&cm.name, s.CookiesName, "session").FillWidth()
						})
						labeledFieldGrow(s.CookiesValue, 2, func() {
							ui.TextField(&cm.value, s.CookiesValue, "value").FillWidth()
						})
					})
					ui.Row().FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
						ui.Checkbox(&cm.secure, s.CookiesSecure)
						ui.Checkbox(&cm.httpOnly, s.CookiesHTTPOnly)
						ui.Spacer()
						if ui.Button(s.CookiesCancel).Small().Outline().Clicked() {
							cm.editing = false
							cm.err = ""
						}
						if ui.Button(s.CookiesSave).Icon(icons.Check).Small().Clicked() {
							ui.After(func() {
								newDomain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(cm.domain)), ".")
								newPath := cm.path
								if newPath == "" {
									newPath = "/"
								}
								newName := strings.TrimSpace(cm.name)
								if err := p.cookies.Upsert(model.Cookie{
									Domain:   cm.domain,
									Path:     cm.path,
									Name:     cm.name,
									Value:    cm.value,
									Secure:   cm.secure,
									HTTPOnly: cm.httpOnly,
								}); err != nil {
									cm.err = s.CookiesInvalid
									return
								}
								if cm.editingExisting {
									oldDomain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(cm.origDomain)), ".")
									oldPath := cm.origPath
									if oldPath == "" {
										oldPath = "/"
									}
									if oldDomain != newDomain || oldPath != newPath || cm.origName != newName {
										_ = p.cookies.Delete(cm.origDomain, cm.origPath, cm.origName)
									}
								}
								cm.editing = false
								cm.editingExisting = false
								cm.err = ""
							})
						}
					})
					if cm.err != "" {
						ui.Text(cm.err).Color(theme.Danger).FontSize(theme.Metrics.FontSizeS)
					}
				})
			}

			query := strings.ToLower(strings.TrimSpace(cm.filter))
			list := p.cookies.List()
			ui.Scroll().FillWidth().Grow(1).Scrollbars().Children(func() {
				ui.Column().FillWidth().Gap(Space1).Children(func() {
					shown := 0
					for _, ck := range list {
						item := ck
						if query != "" && !strings.Contains(strings.ToLower(item.Domain), query) && !strings.Contains(strings.ToLower(item.Name), query) {
							continue
						}
						shown++
						rowKey := "ck-" + item.Domain + "|" + item.Path + "|" + item.Name
						ui.Key(rowKey)
						ui.Row().FillWidth().Pad(Space2).Gap(Space2).Items(ui.Center).
							Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
							ui.Column().Grow(1).MinWidth(0).Gap(Space1).Children(func() {
								ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
									ui.Text(item.Name).Bold().Ellipsis()
									ui.Text(item.Domain + item.Path).Muted().FontSize(theme.Metrics.FontSizeS).Ellipsis()
									if item.Secure {
										ui.Text(s.CookiesSecure).FontSize(theme.Metrics.FontSizeS).Color(theme.Primary)
									}
									if item.HTTPOnly {
										ui.Text(s.CookiesHTTPOnly).FontSize(theme.Metrics.FontSizeS).Muted()
									}
								})
								ui.Text(item.Value).Mono().FontSize(theme.Metrics.FontSizeS).Ellipsis()
							})
							if ui.Button(s.CookiesEdit).Icon(icons.Pencil).Small().IconOnly().Ghost().Clicked() {
								cm.editing = true
								cm.editingExisting = true
								cm.origDomain, cm.origPath, cm.origName = item.Domain, item.Path, item.Name
								cm.domain, cm.path, cm.name, cm.value = item.Domain, item.Path, item.Name, item.Value
								cm.secure, cm.httpOnly, cm.err = item.Secure, item.HTTPOnly, ""
							}
							if ui.Button(s.CookiesDelete).Icon(icons.Trash2).Small().IconOnly().Ghost().Color(theme.Danger).Clicked() {
								ui.After(func() {
									_ = p.cookies.Delete(item.Domain, item.Path, item.Name)
								})
							}
						})
					}
					if shown == 0 {
						ui.Text(s.CookiesEmpty).Muted().Pad(Space4)
					}
				})
			})
		})
	}, func() {
		if ui.Button(a.S.Settings.Close).Outline().Clicked() {
			cm.open = false
		}
	})
}
