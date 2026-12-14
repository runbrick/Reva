package gui

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"sync"

	"github.com/runbrick/reva/assets"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const trayIconSize = 64

var (
	statusIconOnce sync.Once
	statusIconVal  app.StatusIcon
)

type trayState struct {
	item        *app.StatusItem
	window      *app.Window
	application *app.Application
	invalidator *app.Invalidator
}

// appStatusIcon decodes Reva's embedded PNG icon and downsamples it into a
// crisp 64x64 straight-RGBA square suitable for system tray bars at any DPI.
func appStatusIcon() app.StatusIcon {
	statusIconOnce.Do(func() {
		statusIconVal = buildStatusIcon(assets.IconPNG, trayIconSize)
	})
	return statusIconVal
}

func buildStatusIcon(pngData []byte, target int) app.StatusIcon {
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return app.StatusIcon{}
	}
	b := img.Bounds()
	srcSize := b.Dx()
	if srcSize <= 0 || srcSize != b.Dy() {
		return app.StatusIcon{}
	}
	src := image.NewNRGBA(image.Rect(0, 0, srcSize, srcSize))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	if target <= 0 || srcSize <= target {
		return app.StatusIcon{Size: srcSize, RGBA: src.Pix}
	}
	return app.StatusIcon{
		Size: target,
		RGBA: downsampleNRGBA(src.Pix, srcSize, target),
	}
}

// downsampleNRGBA shrinks a square straight-RGBA buffer using an alpha-weighted
// box filter so transparent corners stay free of color fringing.
func downsampleNRGBA(src []byte, srcSize, dstSize int) []byte {
	dst := make([]byte, dstSize*dstSize*4)
	for dy := range dstSize {
		y0 := dy * srcSize / dstSize
		y1 := (dy + 1) * srcSize / dstSize
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for dx := range dstSize {
			x0 := dx * srcSize / dstSize
			x1 := (dx + 1) * srcSize / dstSize
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sumR, sumG, sumB, sumA, count uint64
			for sy := y0; sy < y1; sy++ {
				row := sy * srcSize * 4
				for sx := x0; sx < x1; sx++ {
					i := row + sx*4
					a := uint64(src[i+3])
					sumR += uint64(src[i]) * a
					sumG += uint64(src[i+1]) * a
					sumB += uint64(src[i+2]) * a
					sumA += a
					count++
				}
			}
			out := (dy*dstSize + dx) * 4
			if sumA == 0 || count == 0 {
				continue
			}
			dst[out] = uint8((sumR + sumA/2) / sumA)
			dst[out+1] = uint8((sumG + sumA/2) / sumA)
			dst[out+2] = uint8((sumB + sumA/2) / sumA)
			dst[out+3] = uint8((sumA + count/2) / count)
		}
	}
	return dst
}

// configureTrayWindow wires close-to-tray, show refresh, and cleanup callbacks
// onto the window configuration. When no tray item is attached (for example, in
// headless tests or Linux desktops without a StatusNotifier host), close
// requests pass straight through to allow.
func (a *App) configureTrayWindow(cfg app.Config) app.Config {
	if cfg.Invalidator == nil {
		cfg.Invalidator = new(app.Invalidator)
	}
	a.tray.invalidator = cfg.Invalidator

	prevCloseRequest := cfg.OnCloseRequest
	cfg.OnCloseRequest = func(allow func()) {
		if a.shouldHideOnClose() {
			a.hideToTray()
			return
		}
		if prevCloseRequest != nil {
			prevCloseRequest(allow)
			return
		}
		allow()
	}

	prevShow := cfg.OnShow
	cfg.OnShow = func() {
		if prevShow != nil {
			prevShow()
		}
		a.refreshTrayMenu()
	}

	prevClosed := cfg.OnClosed
	cfg.OnClosed = func() {
		a.removeTray()
		if prevClosed != nil {
			prevClosed()
		}
	}
	return cfg
}

// AttachTray installs Reva's icon and context menu in the system status area
// (Windows notification area, macOS menu bar, or Linux StatusNotifier tray).
// Must be called on the native event-loop thread, such as from RunApplication.
func (a *App) AttachTray(application *app.Application, win *app.Window) error {
	if application == nil || win == nil {
		return errors.New("tray: application and window are required")
	}
	a.removeTray()
	a.tray.application = application
	a.tray.window = win

	cfg := app.StatusItemConfig{
		Tooltip: a.S.Tray.Tooltip,
		Icon:    appStatusIcon(),
		Menu:    a.trayMenuItems,
	}
	// On Windows and Linux, a primary click restores/focuses the window while a
	// secondary click opens the context menu. On macOS, leaving OnClick nil
	// opens the native menu bar menu directly on primary click.
	if a.Platform != "darwin" {
		cfg.OnClick = func(click app.StatusClick) {
			if click.PanelDismissed || click.Button != gfx.PointerButtonPrimary {
				return
			}
			a.showFromTray()
		}
	}
	item, err := application.AddStatusItem(cfg)
	if err != nil {
		a.tray.item = nil
		return err
	}
	a.tray.item = item
	return nil
}

func (a *App) trayMenuItems() []app.MenuItem {
	s := a.S.Tray
	hidden := a.tray.window != nil && a.tray.window.Hidden()
	closeToTray := !a.Svc.Settings.Get().DisableCloseToTray
	return []app.MenuItem{
		{ID: "show", Title: s.ShowWindow, OnSelect: a.showFromTray},
		{ID: "hide", Title: s.HideWindow, Disabled: hidden, OnSelect: a.hideToTray},
		{Separator: true},
		{ID: "new-request", Title: s.NewRequest, OnSelect: a.trayNewRequest},
		{ID: "settings", Title: s.Settings, OnSelect: a.trayOpenSettings},
		{Separator: true},
		{ID: "close-to-tray", Title: s.CloseToTray, Checked: closeToTray, OnSelect: a.trayToggleCloseToTray},
		{Separator: true},
		{ID: "quit", Title: s.Quit, OnSelect: a.trayQuit},
	}
}

func (a *App) shouldHideOnClose() bool {
	return a.tray.item != nil &&
		a.tray.window != nil &&
		!a.tray.window.Closed() &&
		!a.Svc.Settings.Get().DisableCloseToTray
}

func (a *App) showFromTray() {
	if a.tray.window == nil || a.tray.window.Closed() {
		return
	}
	a.tray.window.Show()
	a.refreshTrayMenu()
}

func (a *App) hideToTray() {
	if a.tray.window == nil || a.tray.window.Closed() {
		return
	}
	a.tray.window.Hide()
	a.refreshTrayMenu()
}

func (a *App) trayNewRequest() {
	a.collections.runner.open = false
	a.SelectSection(SectionAPIs)
	a.NewTab()
	a.invalidateTray()
	a.showFromTray()
}

func (a *App) trayOpenSettings() {
	a.collections.runner.open = false
	a.SelectSection(SectionSettings)
	a.invalidateTray()
	a.showFromTray()
}

func (a *App) trayToggleCloseToTray() {
	current := a.Svc.Settings.Get()
	current.DisableCloseToTray = !current.DisableCloseToTray
	if err := a.Svc.Settings.Save(current); err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		a.invalidateTray()
		return
	}
	a.ApplySettings(current)
	a.invalidateTray()
}

func (a *App) trayQuit() {
	if a.tray.application == nil {
		return
	}
	quit := a.tray.application.Quit
	if a.hasUnsavedChanges() {
		a.showFromTray()
		a.handleWindowCloseRequest(quit)
		return
	}
	quit()
}

func (a *App) syncTray() {
	if a.tray.item == nil {
		return
	}
	a.tray.item.SetTooltip(a.S.Tray.Tooltip)
	a.tray.item.RefreshMenu()
}

func (a *App) refreshTrayMenu() {
	if a.tray.item != nil {
		a.tray.item.RefreshMenu()
	}
}

func (a *App) removeTray() {
	if a.tray.item != nil {
		a.tray.item.Remove()
		a.tray.item = nil
	}
}

func (a *App) invalidateTray() {
	if a.tray.invalidator != nil {
		a.tray.invalidator.Invalidate()
	}
}
