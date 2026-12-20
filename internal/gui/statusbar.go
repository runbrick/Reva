package gui

import (
	"strings"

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

func (a *App) statusBarStrip() {
	theme, s := ui.PageTheme(), &a.S.Shell
	settings := a.Svc.Settings.Get()
	width := ui.PageBounds().Width
	fontSize := min(theme.Metrics.FontSizeS, 11)

	ui.Key("statusbar")
	ui.Row().FillWidth().Height(StatusBarHeight).Shrink(0).Clip().
		Background(a.palette.Rail).PadX(Space2).Gap(Space3).Items(ui.Center).Children(func() {
		ui.Row().Absolute().Left(0).Right(0).Top(0).Height(1).Background(theme.Border)

		// Left interactive cluster stays within the non-scrolling rail/sidebar band
		// so clipped lines in main scroll areas never collide with status bar hits.
		ui.Row().Gap(Space2).Items(ui.Center).Shrink(0).Children(func() {
			proxyLabel := s.StatusProxyDirect
			if strings.TrimSpace(settings.ProxyURL) != "" {
				proxyLabel = s.StatusProxyActive
			}
			ui.Key("sb-proxy")
			proxyBtn := ui.ButtonBase(proxyLabel).Height(StatusBarHeight - 4).MaxWidth(96).PadX(Space1).Gap(Space1).
				Radius(theme.Metrics.RadiusControl).Hover(ui.Look{}.Background(theme.Hover)).
				Focus(ui.Look{}.Ring(2, theme.Ring)).Children(func() {
				ui.Text(proxyLabel).FontSize(fontSize).Muted().Ellipsis()
			})
			if proxyBtn.Clicked() {
				ui.After(func() {
					a.settings.section = studioRequests
					a.openSettings()
				})
			}
			if a.settings.installing != nil {
				a.statusBarUpdateProgress()
			}
		})

		ui.Spacer()

		// Right informational indicators (mock, cookies, local badge)
		ui.Row().Gap(Space3).Items(ui.Center).Shrink(0).Children(func() {
			mockRunning, _ := a.hasRunningMockServer()
			if mockRunning || !a.hiddenRail.MockServer {
				mockLabel := s.StatusMockStopped
				dotColor := theme.MutedForeground
				if mockRunning {
					mockLabel = s.StatusMockRunning
					dotColor = theme.Success
				}
				ui.Row().Gap(Space1).Items(ui.Center).Shrink(0).Children(func() {
					ui.Slot().Size(6, 6).Radius(gfx.RadiusFull).Background(dotColor).Shrink(0)
					ui.Text(mockLabel).FontSize(fontSize).Muted()
				})
			}

			if width >= 1060 {
				cookieLabel := s.StatusCookiesOff
				if settings.PersistentCookies {
					cookieLabel = s.StatusCookiesOn
				}
				ui.Text(cookieLabel).FontSize(fontSize).Muted()
			}

			if width >= 1180 {
				ui.Text(s.StatusLocalBadge).FontSize(fontSize).Muted()
			}
		})
	})
}
