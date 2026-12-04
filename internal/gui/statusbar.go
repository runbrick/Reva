package gui

import (
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type statusBarState struct{}

func (a *App) hasRunningMockServer() (bool, int) {
	if a.mockserver.mgr == nil {
		return false, 0
	}
	for _, srv := range a.mockserver.servers {
		if _, running := a.mockserver.mgr.Running(srv.ID); running {
			return true, srv.Port
		}
	}
	return false, 0
}

func (a *App) statusBarStrip(c ui.C) {
	theme, s := c.Theme(), &a.S.Shell
	settings := a.Svc.Settings.Get()
	width := c.Bounds().Width
	fontSize := min(theme.Metrics.FontSizeS, 11)

	ui.Row(c.Key("statusbar")).FillWidth().Height(StatusBarHeight).Shrink(0).Clip().
		Background(a.palette.Rail).PadX(Space2).Gap(Space3).Items(ui.Center).Children(func() {
		ui.Row(c).Absolute().Left(0).Right(0).Top(0).Height(1).Background(theme.Border)

		// Left interactive cluster stays within the non-scrolling rail/sidebar band
		// so clipped lines in main scroll areas never collide with status bar hits.
		ui.Row(c).Gap(Space2).Items(ui.Center).Shrink(0).Children(func() {
			proxyLabel := s.StatusProxyDirect
			if strings.TrimSpace(settings.ProxyURL) != "" {
				proxyLabel = s.StatusProxyActive
			}
			proxyBtn := ui.ButtonBase(c.Key("sb-proxy"), proxyLabel).Height(StatusBarHeight - 4).MaxWidth(96).PadX(Space1).Gap(Space1).
				Radius(theme.Metrics.RadiusControl).Hover(ui.Look{}.Background(theme.Hover)).
				Focus(ui.Look{}.Ring(2, theme.Ring)).Children(func() {
				ui.Text(c, proxyLabel).FontSize(fontSize).Muted().Ellipsis()
			})
			if proxyBtn.Clicked() {
				c.After(func() {
					a.settings.section = studioRequests
					a.openSettings()
				})
			}
		})

		ui.Spacer(c)

		// Right informational indicators (workspace, mock, cookies, local badge)
		ui.Row(c).Gap(Space3).Items(ui.Center).Shrink(0).Children(func() {
			wsLabel := s.StatusWorkspace
			for _, ws := range a.workspace.workspaces {
				if ws.ID == a.workspace.activeID && ws.Name != "" {
					wsLabel = ws.Name
					break
				}
			}
			ui.Row(c).Gap(Space1).Items(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, icons.HardDrive).Size(11, 11).Color(theme.MutedForeground)
				ui.Text(c, wsLabel).FontSize(fontSize).Muted()
			})

			mockRunning, _ := a.hasRunningMockServer()
			if mockRunning || a.hiddenRail.ShowMockServer {
				mockLabel := s.StatusMockStopped
				dotColor := theme.MutedForeground
				if mockRunning {
					mockLabel = s.StatusMockRunning
					dotColor = theme.Success
				}
				ui.Row(c).Gap(Space1).Items(ui.Center).Shrink(0).Children(func() {
					ui.Slot(c).Size(6, 6).Radius(gfx.RadiusFull).Background(dotColor).Shrink(0)
					ui.Text(c, mockLabel).FontSize(fontSize).Muted()
				})
			}

			if width >= 1060 {
				cookieLabel := s.StatusCookiesOff
				if settings.PersistentCookies {
					cookieLabel = s.StatusCookiesOn
				}
				ui.Text(c, cookieLabel).FontSize(fontSize).Muted()
			}

			if width >= 1180 {
				ui.Text(c, s.StatusLocalBadge).FontSize(fontSize).Muted()
			}
		})
	})
}
