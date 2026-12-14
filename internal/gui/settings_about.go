package gui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/update"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	aboutRepoURL     = "https://github.com/runbrick/Reva"
	aboutIssuesURL   = "https://github.com/runbrick/Reva/issues"
	aboutReleasesURL = "https://github.com/runbrick/Reva/releases"
	aboutVivaURL     = "https://vivaui.dev"
)

const (
	aboutTwoColumnMin = float32(460)
	aboutHeroStackMin = float32(340)
)

func aboutContentWidth(c ui.C, section studioSettingsSection) float32 {
	width := c.Bounds().Width - RailWidth - Space6*8 - 1 - Space4*2
	if section == studioAppearance && c.Bounds().Width >= Space6*55 {
		width = (width - Space3) / 2
	}
	return max(0, width)
}

func formatAboutVersion(version string) string {
	v := strings.TrimSpace(version)
	if v == "" || v == "unknown" || strings.HasPrefix(v, "v") {
		return v
	}
	return "v" + v
}

func formatAboutPlatform(platform string) string {
	goos, goarch, ok := strings.Cut(strings.TrimSpace(platform), "/")
	if !ok {
		return strings.TrimSpace(platform)
	}
	system := goos
	switch goos {
	case "darwin":
		system = "macOS"
	case "windows":
		system = "Windows"
	case "linux":
		system = "Linux"
	case "freebsd":
		system = "FreeBSD"
	}
	switch goarch {
	case "amd64":
		goarch = "x86-64"
	case "386":
		goarch = "x86"
	}
	return system + " · " + goarch
}

func formatAboutFramework(viva string) string {
	v := strings.TrimSpace(viva)
	if v == "" || v == "unknown" {
		return "Viva"
	}
	return "Viva " + v
}

func (a *App) ensureDiagnostics() {
	state := &a.settings
	if state.diagnostics == (update.Diagnostics{}) {
		state.diagnostics = update.ReadDiagnostics()
	}
	if state.diagnostics != state.diagnosticsCached {
		state.diagnosticsCached = state.diagnostics
		state.diagVersionText = formatAboutVersion(state.diagnostics.Version)
		state.diagPlatformText = formatAboutPlatform(state.diagnostics.Platform)
		state.diagFrameworkText = formatAboutFramework(state.diagnostics.Viva)
		state.diagGoText = state.diagnostics.Go
		state.diagReport = state.diagnostics.Report()
	}
}

func (a *App) aboutSection(c ui.C) {
	a.ensureDiagnostics()
	width := aboutContentWidth(c, a.settings.section)
	a.aboutHeroCard(c.Key("hero"), width)
	a.aboutInfoCard(c.Key("info"), width)
	a.aboutUpdatesCard(c.Key("updates"))
	a.aboutProjectCard(c.Key("project"), width)
}

func aboutGroup(c ui.C, title string, body func()) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		if title != "" {
			ui.Text(c, title).Bold().FontSize(theme.Metrics.FontSizeM).PadX(Space1)
		}
		ui.Column(c).FillWidth().Background(theme.Card).Border(1, theme.Border).
			Radius(theme.Metrics.RadiusSurface).Children(body)
	})
}

func aboutPair(c ui.C, width float32, first, second func()) {
	if width < aboutTwoColumnMin {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			first()
			second()
		})
		return
	}
	ui.Row(c).FillWidth().Gap(Space3).Children(func() {
		ui.Column(c.Key("left")).Grow(1).Basis(0).MinWidth(0).Children(first)
		ui.Column(c.Key("right")).Grow(1).Basis(0).MinWidth(0).Children(second)
	})
}

func (a *App) aboutHeroCard(c ui.C, width float32) {
	state, s, theme := &a.settings, &a.S.Settings, c.Theme()
	copyLabel := s.CopyDiagnostics
	if state.aboutCopied {
		copyLabel = s.AboutCopied
	}
	brand := func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				ui.Row(c).Size(Space6+Space2, Space6+Space2).Shrink(0).
					Radius(theme.Metrics.RadiusControl).
					Background(a.palette.Surface).Border(1, theme.Border).Center().Children(func() {
					ui.Icon(c, icons.Reva).Size(Space6-Space1, Space6-Space1).Color(theme.Primary)
				})
				ui.Text(c, a.S.Common.AppName).Bold().FontSize(theme.Metrics.FontSizeL).Ellipsis()
			})
			ui.Wrap(c, s.AboutTagline).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
		})
	}
	copyButton := func() {
		if ui.Button(c, copyLabel).Outline().Shrink(0).Clicked() {
			report := state.diagReport
			c.After(func() {
				if err := app.SetClipboardText(report); err != nil {
					state.aboutCopied = false
					a.Toast(a.S.Settings.CopyDiagnosticsError, err.Error(), ui.ToastError)
					return
				}
				state.aboutCopied = true
				a.Toast(a.S.Settings.DiagnosticsCopied, "", ui.ToastSuccess)
			})
		}
	}
	aboutGroup(c, "", func() {
		if width < aboutHeroStackMin {
			ui.Column(c).FillWidth().PadX(Space4).PadY(Space3).Gap(Space3).Children(func() {
				brand()
				copyButton()
			})
			return
		}
		ui.Row(c).FillWidth().MinHeight(Space6 * 4).PadX(Space4).PadY(Space3).Gap(Space4).Items(ui.Center).Children(func() {
			brand()
			copyButton()
		})
	})
}

func (a *App) aboutInfoCard(c ui.C, width float32) {
	state, s := &a.settings, &a.S.Settings
	aboutGroup(c, s.BuildInfo, func() {
		ui.Column(c).FillWidth().Pad(Space3).Gap(Space3).Children(func() {
			aboutPair(c.Key("row-0"), width, func() {
				a.aboutFactTile(c.Key("version"), icons.Info, s.Version, state.diagVersionText)
			}, func() {
				a.aboutFactTile(c.Key("platform"), icons.Monitor, s.AboutPlatform, state.diagPlatformText)
			})
			aboutPair(c.Key("row-1"), width, func() {
				a.aboutFactTile(c.Key("framework"), icons.Layers, s.AboutFramework, state.diagFrameworkText)
			}, func() {
				a.aboutFactTile(c.Key("runtime"), icons.SquareTerminal, s.Runtime, state.diagGoText)
			})
		})
	})
}

func (a *App) aboutFactTile(c ui.C, icon gfx.Icon, label, value string) {
	theme := c.Theme()
	ui.Column(c).FillWidth().MinHeight(Space6*2 + Space3).PadX(Space3).PadY(Space3).
		Justify(ui.Center).Gap(Space1).
		Background(a.palette.TableHeader).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(c, icon).Size(Space4, Space4).Color(theme.MutedForeground).Shrink(0)
			ui.Text(c, label).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).MinWidth(0).Ellipsis()
		})
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, value).Mono().FontSize(theme.Metrics.FontSizeM).Grow(1).MinWidth(0).Ellipsis()
		})
	})
}

func (a *App) aboutUpdatesCard(c ui.C) {
	state, s, theme := &a.settings, &a.S.Settings, c.Theme()
	autoUpdate := !state.current.DisableAutoUpdate
	aboutGroup(c, s.AboutUpdateTitle, func() {
		ui.Column(c).FillWidth().PadX(Space4).PadY(Space2).Children(func() {
			settingsRow(c, s.AutoUpdate, s.AutoUpdateDescription, func() {
				if ui.Switch(c, &autoUpdate, "").Label(s.AutoUpdate).Changed() {
					state.current.DisableAutoUpdate = !autoUpdate
					a.saveSettingsAfter(c, state.current)
				}
			})
			ui.Divider(c)
			statusText := s.AboutCheckUpdatesDescription
			statusColor := theme.MutedForeground
			hasUpdate := false
			if state.checking != nil {
				statusText = s.CheckingUpdates
			} else if state.checked {
				var rateLimitErr *update.RateLimitError
				switch {
				case errors.Is(state.checkError, update.ErrNoRelease):
					statusText = s.NoRelease
				case errors.As(state.checkError, &rateLimitErr):
					if !rateLimitErr.ResetAt.IsZero() {
						statusText = fmt.Sprintf(s.UpdateRateLimitedAt, rateLimitErr.ResetAt.Local().Format("15:04"))
					} else {
						statusText = s.UpdateRateLimited
					}
					statusColor = theme.Danger
				case errors.Is(state.checkError, update.ErrRateLimited):
					statusText = s.UpdateRateLimited
					statusColor = theme.Danger
				case state.checkError != nil:
					statusText = s.UpdateFailed + ": " + state.checkError.Error()
					statusColor = theme.Danger
				case update.Newer(settingsVersion, state.latest.release.Version):
					statusText = s.UpdateAvailable + " v" + state.latest.release.Version
					statusColor = theme.Success
					hasUpdate = true
				default:
					statusText = s.UpToDate
				}
			}
			ui.Row(c).FillWidth().Gap(Space4).PadY(Space2).Items(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
					ui.Text(c, s.AboutCheckUpdates)
					ui.Wrap(c, statusText).FillWidth().FontSize(theme.Metrics.FontSizeS).Color(statusColor)
				})
				ui.Row(c).Shrink(0).Items(ui.Center).Children(func() {
					if ui.Button(c, s.CheckUpdates).Outline().Disabled(state.checking != nil).Clicked() {
						c.After(func() { a.startUpdateCheck(false) })
					}
				})
			})
			if hasUpdate {
				canInstall := a.canInstallUpdate()
				ui.Column(c).FillWidth().Gap(Space2).PadBottom(Space2).Children(func() {
					if !canInstall {
						ui.Wrap(c, s.UpdateManualOnly).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
					}
					ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						if canInstall && ui.Button(c, s.DownloadUpdate).Icon(icons.Download).Clicked() {
							a.openUpdateDialog()
						}
						if !canInstall && strings.TrimSpace(state.latest.release.Notes) != "" &&
							ui.Button(c, s.ViewUpdateNotes).Icon(icons.Info).Outline().Clicked() {
							a.openUpdateDialog()
						}
						if ui.Button(c, s.OpenRelease).Icon(icons.ExternalLink).Outline().Clicked() {
							releaseURL := state.latest.release.URL
							c.After(func() { a.openAboutURL(releaseURL) })
						}
					})
				})
			}
		})
	})
}

func (a *App) aboutProjectCard(c ui.C, width float32) {
	s, theme := &a.S.Settings, c.Theme()
	aboutGroup(c, s.AboutProjectTitle, func() {
		ui.Column(c).FillWidth().Pad(Space3).Gap(Space3).Children(func() {
			aboutPair(c.Key("row-0"), width, func() {
				a.aboutLinkCard(c.Key("repo"), icons.CodeXml, theme.Foreground, theme.Card, s.AboutRepo, s.AboutRepoDescription, aboutRepoURL)
			}, func() {
				a.aboutLinkCard(c.Key("issues"), icons.Bug, theme.Danger, theme.DangerForeground, s.AboutIssues, s.AboutIssuesDescription, aboutIssuesURL)
			})
			aboutPair(c.Key("row-1"), width, func() {
				a.aboutLinkCard(c.Key("releases"), icons.Package, theme.Primary, theme.PrimaryForeground, s.AboutReleases, s.AboutReleasesDescription, aboutReleasesURL)
			}, func() {
				a.aboutLinkCard(c.Key("viva"), icons.Layers, a.palette.Head, theme.PrimaryForeground, s.AboutViva, s.AboutVivaDescription, aboutVivaURL)
			})
		})
	})
}

func (a *App) aboutLinkCard(c ui.C, icon gfx.Icon, chipBg, chipInk ui.Color, title, description, url string) {
	theme := c.Theme()
	card := ui.Column(c).FillWidth().MinHeight(Space6*3+Space2).Pad(Space3).Gap(Space2).Justify(ui.Center).
		Background(a.palette.TableHeader).Radius(theme.Metrics.RadiusControl).Border(1, theme.Border).
		HitWith(ui.ID(c), title, gfx.HitOptions{Role: gfx.RoleLink, Cursor: gfx.PointerCursorHand, Description: description}).
		Hover(ui.Look{}.Background(theme.Hover)).
		Pressed(ui.Look{}.Background(theme.Muted)).
		Focus(ui.Look{}.Ring(3, theme.Ring)).Transition()
	card.Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Row(c).Size(Space6+Space1, Space6+Space1).Shrink(0).Center().
				Radius(theme.Metrics.RadiusControl).Background(chipBg).Children(func() {
				ui.Icon(c, icon).Size(Space4, Space4).Color(chipInk).Shrink(0)
			})
			ui.Text(c, title).Bold().FontSize(theme.Metrics.FontSizeM).Grow(1).MinWidth(0).Ellipsis()
			ui.Icon(c, icons.Link).Size(Space3, Space3).Color(theme.MutedForeground).Shrink(0)
		})
		ui.Wrap(c, description).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
	})
	if card.Clicked() {
		c.After(func() { a.openAboutURL(url) })
	}
}

func (a *App) openAboutURL(url string) {
	if err := app.OpenURL(url); err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
	}
}
