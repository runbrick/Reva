package gui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

type scenarioState struct {
	active, open, deleting   bool
	original, name, expected string
	item                     *model.Item
	preview                  *model.ResponseExample
	viewing                  bool
}

func (a *App) scenarioItem(t *Tab) (model.Collection, *model.Item) {
	col, _ := a.Svc.Collections.Get(t.CollectionID)
	item := model.FindItem(col.Items, t.Request.ID)
	if item == nil || item.Request == nil {
		a.Toast(a.S.Scenarios().Missing, "", ui.ToastError)
		return col, nil
	}
	return col, item
}

func (a *App) switchScenario(t *Tab, name string, create, discard bool) {
	if t.Sending || t.Dirty && !discard {
		return
	}
	_, item := a.scenarioItem(t)
	if item == nil {
		return
	}
	state := scenarioState{active: create || name != "", original: name, name: name, open: create}
	req := item.Request.Clone()
	if name != "" {
		i := scenarioIndex(item, name)
		if i < 0 {
			a.Toast(a.S.Scenarios().Missing, "", ui.ToastError)
			return
		}
		c := item.Scenarios[i]
		req = c.Apply(req)
		if c.Params != nil {
			requestURLFromParams(&req)
		}
		if c.Expected != 0 {
			state.expected = strconv.Itoa(c.Expected)
		}
	}
	if create {
		state.item = item
	}
	t.scenario = state
	t.Request, t.Dirty = req, create
	t.Response, t.Err, t.Tests, t.sse = nil, "", nil, nil
	t.responseContext = tabResponseContext{}
	t.resetResponseDiagnostics()
	a.resetScripts(t)
	delete(a.response.views, t.ID)
	delete(a.request.tabs, t.ID)
}

func scenarioIndex(item *model.Item, name string) int {
	return slices.IndexFunc(item.Scenarios, func(s model.Scenario) bool { return s.Name == name })
}

func (a *App) saveScenario(t *Tab) {
	s, l := &t.scenario, a.S.Scenarios()
	col, item := a.scenarioItem(t)
	if item == nil {
		return
	}
	name := strings.TrimSpace(s.name)
	expected, err := strconv.Atoi(s.expected)
	if name == "" || name != s.original && scenarioIndex(item, name) >= 0 || s.expected != "" && (err != nil || len(s.expected) != 3 || expected < 100 || expected > 599) {
		a.Toast(l.Invalid, "", ui.ToastError)
		return
	}
	c := model.NewScenario(name, expected, *item.Request, t.Request)
	// Switching away from a credential in the auth editor leaves its fields
	// available for undo. Do not persist them in a no-auth override.
	if c.Auth != nil && (c.Auth.Type == model.AuthNone || c.Auth.Type == model.AuthInherit) {
		c.Auth = &model.Auth{Type: c.Auth.Type}
	}
	if s.original == "" {
		item.Scenarios = append(item.Scenarios, c)
	} else if i := scenarioIndex(item, s.original); i >= 0 {
		item.Scenarios[i] = c
	} else {
		a.Toast(l.Missing, "", ui.ToastError)
		return
	}
	if a.collectionError(a.Svc.Collections.Save(col)) {
		return
	}
	s.original, s.name, s.open, s.item, t.Dirty = name, name, false, nil, false
	a.refreshCollections()
	a.Toast(a.S.Collections.Saved, "", ui.ToastSuccess)
}

func (a *App) deleteScenario(t *Tab) {
	if t.Dirty || t.Sending {
		return
	}
	col, item := a.scenarioItem(t)
	if item == nil {
		return
	}
	i := scenarioIndex(item, t.scenario.original)
	if i < 0 {
		return
	}
	item.Scenarios = slices.Delete(item.Scenarios, i, i+1)
	if a.collectionError(a.Svc.Collections.Save(col)) {
		return
	}
	a.refreshCollections()
	a.switchScenario(t, "", false, false)
}

func (a *App) scenarioButton(t *Tab) {
	s, l := &t.scenario, a.S.Scenarios()
	label := l.Title + " · " + l.Base
	if s.active {
		label = l.Case + " · " + s.name
		if label == "" {
			label = l.New
		}
		if s.expected != "" {
			label += " · " + s.expected
			if t.Response != nil {
				actual := strconv.Itoa(t.Response.StatusCode)
				result := l.Fail
				if actual == s.expected {
					result = l.Pass
				}
				label += " / " + actual + " " + result
			}
		}
	}
	ui.Key("scenarios")
	if ui.ButtonBase(l.Title).Tooltip(label).Height(breadcrumbActionSize).MaxWidth(Space6 * 10).PadX(Space2).Items(ui.Center).Radius(ui.PageTheme().Metrics.RadiusControl).Background(ui.PageTheme().Accent).Disabled(t.Sending).Children(func() {
		ui.Text(label).Ellipsis().Color(ui.PageTheme().Primary)
	}).Clicked() {
		_, s.item = a.scenarioItem(t)
		s.open, s.deleting, s.preview = s.item != nil, false, nil
	}
	if !s.open {
		s.item, s.preview = nil, nil
		return
	}
	ui.Modal(&s.open, l.Title, ui.ModalSpec{Width: Space6 * 24, Height: min(Space6*20, ui.PageBounds().Height-Space6)}, func() {
		ui.Scroll().Fill().Children(func() {
			ui.Column().FillWidth().Gap(Space3).Children(func() {
				if s.preview != nil {
					a.examplePreview(t)
					return
				}
				ui.Wrap(l.Help).Muted().FillWidth()
				if s.active {
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						if ui.TextField(&s.name, l.Name, l.Name).Grow(1).Changed() {
							t.Dirty = true
						}
						if ui.TextField(&s.expected, l.Expected, l.Expected).Width(Space6 * 7).Changed() {
							t.Dirty = true
						}
					})
					if t.Response != nil {
						ui.Text(l.Actual + " · " + strconv.Itoa(t.Response.StatusCode))
					}
				}
				if t.Dirty {
					ui.Wrap(l.Dirty).Muted().FillWidth()
					if ui.Button(l.Discard).Outline().Clicked() {
						ui.After(func() { a.switchScenario(t, s.original, false, true) })
					}
				}
				ui.Row().FillWidth().Gap(Space2).Children(func() {
					if ui.Button(l.Base).Outline().Disabled(t.Dirty || !s.active).Clicked() {
						ui.After(func() { a.switchScenario(t, "", false, false) })
					}
					if ui.Button(l.New).Disabled(t.Dirty).Clicked() {
						ui.After(func() { a.switchScenario(t, "", true, false) })
					}
					if s.original != "" && !t.Dirty {
						title := l.Delete
						if s.deleting {
							title = l.ConfirmDelete
						}
						if ui.Button(title).Outline().Clicked() {
							if s.deleting {
								ui.After(func() { a.deleteScenario(t) })
							} else {
								s.deleting = true
							}
						}
					}
				})
				for i, c := range s.item.Scenarios {
					ui.KeyInt(i)
					if ui.Button(c.Name).FillWidth().Outline().Disabled(t.Dirty || c.Name == s.original).Clicked() {
						ui.After(func() { a.switchScenario(t, c.Name, false, false) })
					}
				}
				ui.Divider()
				ui.Row().FillWidth().Items(ui.Center).Children(func() {
					ui.Text(l.Examples).Bold().Grow(1)
					if ui.Button(l.Preview).Outline().Disabled(t.Response == nil).Clicked() {
						e := model.ExamplePreview(t.Response)
						s.preview, s.viewing = &e, false
					}
				})
				for i, e := range s.item.Examples {
					ui.KeyInt(i + len(s.item.Scenarios))
					if ui.Button(e.Name + " · " + strconv.Itoa(e.Status)).Outline().FillWidth().Clicked() {
						s.preview, s.viewing = &e, true
					}
				}
			})
		})
	}, func() {
		if ui.Button(l.Close).Outline().Clicked() {
			s.open = false
		}
		if s.active && s.preview == nil && ui.Button(l.Save).Disabled(!t.Dirty).Clicked() {
			ui.After(func() { a.RequestSave(t) })
		}
	})
}

func exampleIndex(item *model.Item, name string) int {
	return slices.IndexFunc(item.Examples, func(e model.ResponseExample) bool { return e.Name == name })
}

func (a *App) examplePreview(t *Tab) {
	s, l := &t.scenario, a.S.Scenarios()
	e := s.preview
	if ui.Button(l.Back).Outline().Clicked() {
		s.preview = nil
		return
	}
	if s.viewing {
		ui.Text(e.Name).Bold()
	} else {
		ui.Wrap(l.Privacy).FillWidth().Muted()
		ui.TextField(&e.Name, l.ExampleName, l.ExampleName).FillWidth()
	}
	ui.Text("HTTP " + strconv.Itoa(e.Status)).Bold()
	if e.Body != "" {
		ui.Wrap(e.Body).FillWidth()
	}
	if s.viewing {
		if s.active && ui.Button(l.Use).Clicked() {
			s.expected = strconv.Itoa(e.Status)
			s.preview = nil
			t.Dirty = true
		}
		return
	}
	name := strings.TrimSpace(e.Name)
	replace := exampleIndex(s.item, name) >= 0
	label := l.Confirm
	if replace {
		label = l.Replace
	}
	if ui.Button(label).Disabled(name == "").Clicked() {
		ui.After(func() {
			col, item := a.scenarioItem(t)
			if item == nil {
				return
			}
			i := exampleIndex(item, name)
			if (i >= 0) != replace {
				a.Toast(l.Invalid, "", ui.ToastError)
				return
			}
			e.Name = name
			if replace {
				item.Examples[i] = *e
			} else {
				item.Examples = append(item.Examples, *e)
			}
			if a.collectionError(a.Svc.Collections.Save(col)) {
				return
			}
			s.item, s.preview = item, nil
			a.refreshCollections()
			a.Toast(a.S.Collections.Saved, "", ui.ToastSuccess)
		})
	}
}
