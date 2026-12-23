package gui

import (
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) requestSendControls(t *Tab, s *requestTabState, height float32) {
	theme, labels := ui.PageTheme(), &a.S.Request
	caption, name, icon := labels.SendCaption, labels.SendAccessible, icons.Send
	sending := t.Sending
	if sending {
		caption, name, icon = labels.Cancel, labels.Cancel, icons.X
	}
	disabled := !sending && s.graphQLError
	foreground := theme.PrimaryForeground
	if disabled {
		foreground = foreground.WithAlpha(0.5)
	}
	hover := ui.Look{}.Background(theme.PrimaryForeground.WithAlpha(0.14))
	pressed := ui.Look{}.Background(theme.PrimaryForeground.WithAlpha(0.22))
	focus := ui.Look{}.Ring(2, theme.Ring)
	ui.Row().Height(height).Items(ui.Center).Shrink(0).
		Radius(theme.Metrics.RadiusControl).Background(theme.Primary).Children(func() {
		// Keep the hit identity and dimensions when Send becomes Cancel.
		ui.Key("send")
		action := ui.ButtonBase(name).Size(Space6*3+Space4, height).
			Radius(theme.Metrics.RadiusControl).Gap(Space1).Hover(hover).Pressed(pressed).Focus(focus).
			Disabled(disabled).Children(func() {
			ui.Icon(icon).Size(Space4, Space4).Color(foreground)
			ui.Text(caption).FontSize(theme.Metrics.FontSizeM).Color(foreground).Bold()
		})
		if action.Clicked() {
			if sending {
				a.Cancel(t)
			} else {
				a.Send(t)
			}
		}
		ui.Divider().Vertical().Height(Space6).Background(theme.PrimaryForeground.WithAlpha(0.25))
		ui.Key("send-menu")
		more := ui.ButtonBase(labels.SendMenu).Size(Space6+Space1, height).
			Radius(theme.Metrics.RadiusControl).Hover(hover).Pressed(pressed).Focus(focus).Children(func() {
			ui.Icon(icons.ChevronDown).Size(Space3, Space3).Color(theme.PrimaryForeground)
		})
		if more.Clicked() {
			s.menu = !s.menu
		}
		ui.Menu(more, &s.menu, func(menu *ui.MenuItems) {
			if menu.Item(labels.SendDownload).Icon(icons.Download).Disabled(t.Sending || s.graphQLError).Clicked() {
				ui.After(func() {
					a.Send(t)
					if t.Sending {
						s.downloadJob, s.downloadPath = t.job, ""
					}
				})
			}
			if menu.Item(a.S.Import.ClipboardCurl).Icon(icons.SquareTerminal).Clicked() {
				ui.After(a.importCurlFromClipboard)
			}
			menu.Separator()
			if menu.Item(labels.Save).Icon(icons.Save).Clicked() {
				ui.After(func() { a.RequestSave(t) })
			}
		})
	})
}
