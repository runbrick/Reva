package gui

import (
	"context"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/plugin"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type pluginsState struct {
	registry   *plugin.Registry
	selectedID string

	// Registration form
	newID      string
	newName    string
	newVersion string
	newCommand string
	newArgs    string

	// Test invocation
	action   string
	input    string
	output   string
	lastErr  string
	runJob   *pluginRunWork
	runState *ui.EffectState[string, *pluginRunWork]
}

type pluginRunWork struct {
	registry *plugin.Registry
	id       string
	action   string
	input    string
}

func (a *App) ensurePluginRegistry() *plugin.Registry {
	s := &a.plugins
	if s.registry != nil {
		return s.registry
	}
	reg := plugin.NewRegistry()
	// Register a built-in example toolbox plugin so users can test the extension point immediately.
	_ = reg.RegisterToolbox(plugin.ToolboxExtension{
		Manifest: plugin.Manifest{
			ID:           "builtin.echo-upper",
			Name:         "Text Transformer (Built-in)",
			Version:      "1.0.0",
			Description:  "Built-in example plugin demonstrating Reva's toolbox extension hook.",
			Author:       "Reva",
			Capabilities: []plugin.Capability{plugin.CapToolbox, plugin.CapScriptHelper},
			Enabled:      true,
			Builtin:      true,
		},
		Run: func(_ context.Context, action string, input string) (string, error) {
			switch strings.ToLower(strings.TrimSpace(action)) {
			case "lower":
				return strings.ToLower(input), nil
			default:
				return strings.ToUpper(input), nil
			}
		},
	})
	if saved, err := plugin.LoadManifests(""); err == nil {
		for _, m := range saved {
			_ = reg.RegisterManifest(m)
		}
	}
	s.registry = reg
	if s.action == "" {
		s.action = "upper"
	}
	return reg
}

func (a *App) declarePlugins(c ui.C) {
	s := &a.plugins
	if s.runJob != nil {
		if s.runState == nil {
			s.runState = ui.NewEffectKeyed(runPluginWork).Sequential()
		}
		ui.Effect(c.Key("plugins-run"), s.runState, s.runJob)
		if out, err, ok := s.runState.Take(); ok {
			s.runJob = nil
			if err != nil {
				s.lastErr = err.Error()
				s.output = ""
			} else {
				s.lastErr = ""
				s.output = out
			}
		}
	}
}

func runPluginWork(ctx context.Context, work *pluginRunWork) (string, error) {
	return work.registry.Invoke(ctx, work.id, work.action, work.input)
}

func (a *App) pluginsPage(c ui.C) {
	c = c.Key("plugins-page")
	reg := a.ensurePluginRegistry()
	s, theme, l := &a.plugins, c.Theme(), a.S.P3
	list := reg.List()

	if s.selectedID == "" && len(list) > 0 {
		s.selectedID = list[0].ID
	}

	ui.Row(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
		// Left installed plugins list
		ui.Column(c).Width(Space6 * 12).Shrink(0).FillHeight().Background(a.palette.Sidebar).Pad(Space3).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				ui.Icon(c, icons.Rocket).Size(Space4, Space4).Color(theme.Primary)
				ui.Text(c, l.PluginsTitle).FontSize(theme.Metrics.FontSizeL).Bold().Grow(1)
			})
			ui.Divider(c)
			ui.Scroll(c).Grow(1).FillWidth().Scrollbars().Children(func() {
				ui.Column(c).FillWidth().Gap(Space1).Children(func() {
					if len(list) == 0 {
						ui.Text(c, l.PluginsEmpty).Muted()
					}
					for _, m := range list {
						rc := c.Key(m.ID)
						selected := m.ID == s.selectedID
						bg := a.palette.Sidebar
						if selected {
							bg = a.palette.RailActive
						}
						item := ui.Row(rc).FillWidth().Pad(Space2).Gap(Space2).Items(ui.Center).
							Radius(theme.Metrics.RadiusControl).Background(bg).
							HitWith(ui.ID(rc), m.Name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).
							Hover(ui.Look{}.Background(theme.Hover)).Children(func() {
							ui.Text(rc, m.Name).Grow(1).Ellipsis()
							status := l.PluginsDisabled
							col := theme.MutedForeground
							if m.Enabled {
								status = l.PluginsEnabled
								col = theme.Primary
							}
							ui.Text(rc, status).FontSize(theme.Metrics.FontSizeS).Color(col)
						})
						if item.Clicked() {
							id := m.ID
							rc.After(func() {
								if s.selectedID != id {
									s.selectedID = id
									s.output = ""
									s.lastErr = ""
								}
							})
						}
					}
				})
			})
		})
		ui.Divider(c).Vertical()

		// Right details + invocation + register external plugin form
		ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
			ui.Column(c).FillWidth().Pad(Space4).Gap(Space3).Children(func() {
				var current *plugin.Manifest
				for i := range list {
					if list[i].ID == s.selectedID {
						current = &list[i]
						break
					}
				}
				if current != nil {
					m := *current
					studioCard(c, m.Name+" ("+m.Version+")", icons.Package, func() {
						if m.Description != "" {
							ui.Wrap(c, m.Description).Muted()
						}
						var caps []string
						for _, cap := range m.Capabilities {
							caps = append(caps, string(cap))
						}
						studioDetail(c, l.PluginsCapabilities, strings.Join(caps, ", "))
						if m.Command != "" {
							studioDetail(c, l.PluginsCommand, m.Command+" "+strings.Join(m.Args, " "))
						}
						ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
							enabled := m.Enabled
							if ui.Checkbox(c, &enabled, l.PluginsEnabled).Changed() {
								c.After(func() {
									_ = reg.SetEnabled(m.ID, enabled)
									_ = plugin.SaveManifests("", reg.List())
								})
							}
							if !m.Builtin && ui.Button(c, l.PluginsRemove).Icon(icons.Trash2).Small().Destructive().Clicked() {
								c.After(func() {
									_ = reg.Remove(m.ID)
									_ = plugin.SaveManifests("", reg.List())
									s.selectedID = ""
								})
							}
						})
						ui.Divider(c)
						ui.Row(c).FillWidth().Gap(Space2).Items(ui.End).Children(func() {
							labeledFieldWidth(c, l.PluginsAction, Space6*6, func() {
								ui.TextField(c, &s.action, l.PluginsAction, "upper").FillWidth()
							})
							labeledFieldGrow(c, l.PluginsInput, 1, func() {
								ui.TextField(c, &s.input, l.PluginsInput, "hello reva").FillWidth()
							})
							busy := s.runJob != nil
							if ui.Button(c, l.PluginsRun).Icon(icons.Play).Disabled(busy || !m.Enabled).Clicked() {
								c.After(func() {
									s.lastErr = ""
									s.runJob = &pluginRunWork{
										registry: reg,
										id:       m.ID,
										action:   s.action,
										input:    s.input,
									}
								})
							}
						})
						if s.lastErr != "" {
							ui.Wrap(c, s.lastErr).Color(theme.Danger)
						}
						if s.output != "" {
							ui.Text(c, l.PluginsResult).Bold()
							ui.Paragraph(c, s.output, 10).Mono().FillWidth().Pad(Space2).
								Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
						}
					})
				}

				// Register new external JSON-RPC plugin card
				studioCard(c, l.PluginsAdd, icons.Plus, func() {
					ui.Row(c).FillWidth().Gap(Space2).Children(func() {
						labeledFieldGrow(c, l.PluginsID, 1, func() {
							ui.TextField(c, &s.newID, l.PluginsID, "custom.my-plugin").FillWidth()
						})
						labeledFieldGrow(c, l.PluginsName, 1, func() {
							ui.TextField(c, &s.newName, l.PluginsName, "My Plugin").FillWidth()
						})
						labeledFieldWidth(c, l.PluginsVersion, Space6*4, func() {
							ui.TextField(c, &s.newVersion, l.PluginsVersion, "1.0.0").FillWidth()
						})
					})
					ui.Row(c).FillWidth().Gap(Space2).Children(func() {
						labeledFieldGrow(c, l.PluginsCommand, 1, func() {
							ui.TextField(c, &s.newCommand, l.PluginsCommand, "/usr/local/bin/reva-plugin").FillWidth()
						})
						labeledFieldGrow(c, l.PluginsArgs, 1, func() {
							ui.TextField(c, &s.newArgs, l.PluginsArgs, "--mode rpc").FillWidth()
						})
					})
					if ui.Button(c, l.PluginsAdd).Icon(icons.Plus).Clicked() {
						c.After(func() {
							ver := strings.TrimSpace(s.newVersion)
							if ver == "" {
								ver = "1.0.0"
							}
							m := plugin.Manifest{
								ID:           strings.TrimSpace(s.newID),
								Name:         strings.TrimSpace(s.newName),
								Version:      ver,
								Capabilities: []plugin.Capability{plugin.CapToolbox},
								Command:      strings.TrimSpace(s.newCommand),
								Args:         strings.Fields(s.newArgs),
								Enabled:      true,
							}
							if err := reg.RegisterManifest(m); err != nil {
								a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
								return
							}
							_ = plugin.SaveManifests("", reg.List())
							s.selectedID = m.ID
							s.newID, s.newName, s.newVersion, s.newCommand, s.newArgs = "", "", "", "", ""
							a.Toast(l.PluginsRegistered, m.Name, ui.ToastSuccess)
						})
					}
				})
			})
		})
	})
}
