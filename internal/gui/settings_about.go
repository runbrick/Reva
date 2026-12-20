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

func aboutContentWidth() float32 {
	width := ui.PageBounds().Width - RailWidth - Space6*8 - 1 - Space4*2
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

func (a *App) aboutSection() {
	a.ensureDiagnostics()
	width := aboutContentWidth()
	ui.Key("hero")
	a.aboutHeroCard(width)
	ui.Key("info")
	a.aboutInfoCard(width)
	ui.Key("updates")
	a.aboutUpdatesCard()
	ui.Key("project")
	a.aboutProjectCard(width)
}

func aboutGroup(title string, body func()) {
	theme := ui.PageTheme()
	ui.Column().FillWidth().Gap(Space2).Children(func() {
		if title != "" {
			ui.Text(title).Bold().FontSize(theme.Metrics.FontSizeM).PadX(Space1)
		}
		ui.Column().FillWidth().Background(theme.Card).Border(1, theme.Border).
			Radius(theme.Metrics.RadiusSurface).Children(body)
	})
}

func aboutPair(width float32, first, second func()) {
	if width < aboutTwoColumnMin {
		ui.Column().FillWidth().Gap(Space3).Children(func() {
			first()
			second()
		})
		return
	}
	ui.Row().FillWidth().Gap(Space3).Children(func() {
		ui.Key("left")
		ui.Column().Grow(1).Basis(0).MinWidth(0).Children(first)
		ui.Key("right")
		ui.Column().Grow(1).Basis(0).MinWidth(0).Children(second)
	})
}

func (a *App) aboutHeroCard(width float32) {
	state, s, theme := &a.settings, &a.S.Settings, ui.PageTheme()
	copyLabel := s.CopyDiagnostics
	if state.aboutCopied {
		copyLabel = s.AboutCopied
	}
	brand := func() {
		ui.Column().Grow(1).MinWidth(0).Gap(Space2).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				ui.Row().Size(Space6+Space2, Space6+Space2).Shrink(0).
					Radius(theme.Metrics.RadiusControl).
					Background(a.palette.Surface).Border(1, theme.Border).Center().Children(func() {
					ui.Icon(icons.Reva).Size(Space6-Space1, Space6-Space1).Color(theme.Primary)
				})
				ui.Text(a.S.Common.AppName).Bold().FontSize(theme.Metrics.FontSizeL).Ellipsis()
			})
			ui.Wrap(s.AboutTagline).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
		})
	}
	copyButton := func() {
		if ui.Button(copyLabel).Outline().Shrink(0).Clicked() {
			report := state.diagReport
			ui.After(func() {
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
	aboutGroup("", func() {
		if width < aboutHeroStackMin {
			ui.Column().FillWidth().PadX(Space4).PadY(Space3).Gap(Space3).Children(func() {
				brand()
				copyButton()
			})
			return
		}
		ui.Row().FillWidth().MinHeight(Space6 * 4).PadX(Space4).PadY(Space3).Gap(Space4).Items(ui.Center).Children(func() {
			brand()
			copyButton()
		})
	})
}

func (a *App) aboutInfoCard(width float32) {
	state, s := &a.settings, &a.S.Settings
	aboutGroup(s.BuildInfo, func() {
		ui.Column().FillWidth().Pad(Space3).Gap(Space3).Children(func() {
			ui.Key("row-0")
			aboutPair(width, func() {
				ui.Key("version")
				a.aboutFactTile(icons.Info, s.Version, state.diagVersionText)
			}, func() {
				ui.Key("platform")
				a.aboutFactTile(icons.Monitor, s.AboutPlatform, state.diagPlatformText)
			})
			ui.Key("row-1")
			aboutPair(width, func() {
				ui.Key("framework")
				a.aboutFactTile(icons.Layers, s.AboutFramework, state.diagFrameworkText)
			}, func() {
				ui.Key("runtime")
				a.aboutFactTile(icons.SquareTerminal, s.Runtime, state.diagGoText)
			})
		})
	})
}

func (a *App) aboutFactTile(icon gfx.Icon, label, value string) {
	theme := ui.PageTheme()
	ui.Column().FillWidth().MinHeight(Space6*2 + Space3).PadX(Space3).PadY(Space3).
		Justify(ui.Center).Gap(Space1).
		Background(a.palette.TableHeader).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(icon).Size(Space4, Space4).Color(theme.MutedForeground).Shrink(0)
			ui.Text(label).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).MinWidth(0).Ellipsis()
		})
		ui.Row().FillWidth().Children(func() {
			ui.Text(value).Mono().FontSize(theme.Metrics.FontSizeM).Grow(1).MinWidth(0).Ellipsis()
		})
	})
}

func (a *App) aboutUpdatesCard() {
	state, s, theme := &a.settings, &a.S.Settings, ui.PageTheme()
	autoUpdate := !state.current.DisableAutoUpdate
	aboutGroup(s.AboutUpdateTitle, func() {
		ui.Column().FillWidth().PadX(Space4).PadY(Space2).Children(func() {
			settingsRow(s.AutoUpdate, s.AutoUpdateDescription, func() {
				if ui.Switch(&autoUpdate, "").Label(s.AutoUpdate).Changed() {
					state.current.DisableAutoUpdate = !autoUpdate
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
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
			ui.Row().FillWidth().Gap(Space4).PadY(Space2).Items(ui.Center).Children(func() {
				ui.Column().Grow(1).MinWidth(0).Gap(Space1).Children(func() {
					ui.Text(s.AboutCheckUpdates)
					ui.Wrap(statusText).FillWidth().FontSize(theme.Metrics.FontSizeS).Color(statusColor)
				})
				ui.Row().Shrink(0).Items(ui.Center).Children(func() {
					if ui.Button(s.CheckUpdates).Outline().Disabled(state.checking != nil).Clicked() {
						ui.After(func() { a.startUpdateCheck(false) })
					}
				})
			})
			if hasUpdate {
				canInstall := a.canInstallUpdate()
				ui.Column().FillWidth().Gap(Space2).PadBottom(Space2).Children(func() {
					if !canInstall {
						ui.Wrap(s.UpdateManualOnly).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
					}
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						if canInstall && ui.Button(s.DownloadUpdate).Icon(icons.Download).Clicked() {
							a.openUpdateDialog()
						}
						if !canInstall && strings.TrimSpace(state.latest.release.Notes) != "" &&
							ui.Button(s.ViewUpdateNotes).Icon(icons.Info).Outline().Clicked() {
							a.openUpdateDialog()
						}
						if ui.Button(s.OpenRelease).Icon(icons.ExternalLink).Outline().Clicked() {
							releaseURL := state.latest.release.URL
							ui.After(func() { a.openAboutURL(releaseURL) })
						}
					})
				})
			}
		})
	})
}

func (a *App) aboutProjectCard(width float32) {
	s, theme := &a.S.Settings, ui.PageTheme()
	aboutGroup(s.AboutProjectTitle, func() {
		ui.Column().FillWidth().Pad(Space3).Gap(Space3).Children(func() {
			ui.Key("row-0")
			aboutPair(width, func() {
				ui.Key("repo")
				a.aboutLinkCard(icons.CodeXml, theme.Foreground, theme.Card, s.AboutRepo, s.AboutRepoDescription, aboutRepoURL)
			}, func() {
				ui.Key("issues")
				a.aboutLinkCard(icons.Bug, theme.Danger, theme.DangerForeground, s.AboutIssues, s.AboutIssuesDescription, aboutIssuesURL)
			})
			ui.Key("row-1")
			aboutPair(width, func() {
				ui.Key("releases")
				a.aboutLinkCard(icons.Package, theme.Primary, theme.PrimaryForeground, s.AboutReleases, s.AboutReleasesDescription, aboutReleasesURL)
			}, func() {
				ui.Key("viva")
				a.aboutLinkCard(icons.Layers, a.palette.Head, theme.PrimaryForeground, s.AboutViva, s.AboutVivaDescription, aboutVivaURL)
			})
		})
	})
}

func (a *App) aboutLinkCard(icon gfx.Icon, chipBg, chipInk ui.Color, title, description, url string) {
	theme := ui.PageTheme()
	card := ui.Column().FillWidth().MinHeight(Space6*3+Space2).Pad(Space3).Gap(Space2).Justify(ui.Center).
		Background(a.palette.TableHeader).Radius(theme.Metrics.RadiusControl).Border(1, theme.Border).
		HitWith(ui.ID(), title, gfx.HitOptions{Role: gfx.RoleLink, Cursor: gfx.PointerCursorHand, Description: description}).
		Hover(ui.Look{}.Background(theme.Hover)).
		Pressed(ui.Look{}.Background(theme.Muted)).
		Focus(ui.Look{}.Ring(3, theme.Ring)).Transition()
	card.Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Row().Size(Space6+Space1, Space6+Space1).Shrink(0).Center().
				Radius(theme.Metrics.RadiusControl).Background(chipBg).Children(func() {
				ui.Icon(icon).Size(Space4, Space4).Color(chipInk).Shrink(0)
			})
			ui.Text(title).Bold().FontSize(theme.Metrics.FontSizeM).Grow(1).MinWidth(0).Ellipsis()
			ui.Icon(icons.Link).Size(Space3, Space3).Color(theme.MutedForeground).Shrink(0)
		})
		ui.Wrap(description).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
	})
	if card.Clicked() {
		ui.After(func() { a.openAboutURL(url) })
	}
}

func (a *App) openAboutURL(url string) {
	if err := app.OpenURL(url); err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
	}
}
