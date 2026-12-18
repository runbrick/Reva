package gui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/toolbox"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type toolboxState struct {
	totpStart  time.Time
	totpExpiry string
	selected   toolbox.Tool
	closed     [4]bool
	drafts     [toolbox.Count]toolboxDraft
	job        *toolboxWork
	effect     *ui.EffectState[toolboxResult, *toolboxWork]
	saveJob    *toolboxSaveWork
	saveEffect *ui.EffectState[struct{}, *toolboxSaveWork]
}

type toolboxDraft struct {
	input, aux string
	alternate  bool
	algorithm  toolbox.Algorithm
	qrLevel    toolbox.QRLevel
	result     toolboxResult
	ready      bool
	err        error
	view       responseCodeView
}

type toolboxWork struct {
	job  toolbox.Job
	path string
}

type toolboxSaveWork struct {
	path string
	data []byte
}

type toolboxResult struct {
	text      string
	image     gfx.Bitmap
	png       []byte
	qrVersion int
	qrModules int
	qrMeta    string
	color     [4]byte
	swatch    bool
}

var toolboxGroups = [...][]toolbox.Tool{
	{toolbox.Base64, toolbox.URL, toolbox.JWT, toolbox.JSONEscape, toolbox.Unicode, toolbox.Gzip},
	{toolbox.Hash, toolbox.HMAC, toolbox.AES, toolbox.TOTP},
	{toolbox.JSON, toolbox.XML, toolbox.Hex, toolbox.Image, toolbox.Color},
	{toolbox.Timestamp, toolbox.UUID, toolbox.Regex, toolbox.QRCode},
}

var toolboxGroupCounts = [...]string{"6", "4", "5", "4"}

const toolboxTotalCount = "19"

var toolboxIcons = [toolbox.Count]gfx.Icon{
	toolbox.TOTP:   icons.Fingerprint,
	toolbox.Base64: icons.HardDrive, toolbox.URL: icons.Link, toolbox.JWT: icons.User,
	toolbox.JSONEscape: icons.Braces, toolbox.Unicode: icons.Globe, toolbox.Gzip: icons.Package,
	toolbox.Hash: icons.Hash, toolbox.HMAC: icons.Hash, toolbox.AES: icons.LockKeyhole,
	toolbox.JSON: icons.Braces, toolbox.XML: icons.CodeXml, toolbox.Hex: icons.Binary,
	toolbox.Image: icons.Image, toolbox.Color: icons.Palette, toolbox.Timestamp: icons.Clock,
	toolbox.UUID: icons.Fingerprint, toolbox.Regex: icons.Regex, toolbox.QRCode: icons.QrCode,
}

var toolboxToggle = []bool{false, true}
var toolboxHashes = []toolbox.Algorithm{toolbox.SHA256, toolbox.SHA512, toolbox.SHA1, toolbox.MD5}
var toolboxQRLevels = []toolbox.QRLevel{toolbox.QRLow, toolbox.QRMedium, toolbox.QRQuartile, toolbox.QRHigh}

func (a *App) toolboxName(tool toolbox.Tool) string {
	labels := a.S.Toolbox
	return [toolbox.Count]string{
		toolbox.TOTP:   labels.TOTP,
		toolbox.Base64: "Base64", toolbox.URL: "URL", toolbox.JWT: "JWT",
		toolbox.JSONEscape: labels.JSONEscape, toolbox.Unicode: labels.Unicode, toolbox.Gzip: "Gzip",
		toolbox.Hash: labels.Hash, toolbox.HMAC: "HMAC", toolbox.AES: labels.AES,
		toolbox.JSON: "JSON", toolbox.XML: "XML", toolbox.Hex: "Hex",
		toolbox.Image: labels.Image, toolbox.Color: labels.Color, toolbox.Timestamp: labels.Timestamp,
		toolbox.UUID: "UUID", toolbox.Regex: labels.Regex, toolbox.QRCode: labels.QRCode,
	}[tool]
}

func (a *App) toolboxGroupName(tool toolbox.Tool) string {
	labels := a.S.Toolbox
	switch tool {
	case toolbox.Base64, toolbox.URL, toolbox.JWT, toolbox.JSONEscape, toolbox.Unicode, toolbox.Gzip:
		return labels.Encoding
	case toolbox.Hash, toolbox.HMAC, toolbox.AES, toolbox.TOTP:
		return labels.Crypto
	case toolbox.JSON, toolbox.XML, toolbox.Hex, toolbox.Image, toolbox.Color:
		return labels.Views
	default:
		return labels.Other
	}
}

func (a *App) toolboxPage(c ui.C) {
	c = c.Key("toolbox-page")
	ui.Column(c).Fill().Children(func() {
		a.toolboxPageHeader(c)
		ui.Row(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Clip().Children(func() {
			a.toolboxNavigation(c)
			ui.Divider(c).Vertical()
			a.toolboxEditor(c.KeyInt(int(a.toolbox.selected)))
		})
	})
}

func (a *App) toolboxPageHeader(c ui.C) {
	state, theme, labels := &a.toolbox, c.Theme(), a.S.Toolbox
	tool := state.selected
	draft := &state.drafts[tool]
	ui.Row(c).FillWidth().Height(46).PadX(Space4 + Space1).Gap(Space3).Items(ui.Center).
		Background(a.palette.Sidebar).Children(func() {
		ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
		ui.Row(c).Size(30, 30).Shrink(0).Center().Radius(Space2).
			Background(theme.Primary.WithAlpha(0.14)).Border(1, theme.Primary.WithAlpha(0.32)).Children(func() {
			ui.Icon(c, icons.Package).Size(15, 15).Color(theme.Primary)
		})
		ui.Text(c, labels.Title).FontSize(theme.Metrics.FontSizeM + 4).Bold().Shrink(0)
		ui.Text(c, toolboxTotalCount).FontSize(10).Mono().Muted().
			Background(a.palette.Subtle).Border(1, theme.Border).
			Radius(gfx.RadiusFull).PadX(6).Shrink(0)
		ui.Row(c).Width(1).Height(18).Background(theme.Border).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).Items(ui.Center).Gap(Space2).Children(func() {
			ui.Row(c).Size(26, 26).Shrink(0).Center().Radius(theme.Metrics.RadiusControl).
				Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.28)).Children(func() {
				ui.Icon(c, toolboxIcons[tool]).Size(14, 14).Color(theme.Primary)
			})
			ui.Text(c, a.toolboxName(tool)).FontSize(theme.Metrics.FontSizeM).Bold().Ellipsis()
			ui.Text(c, a.toolboxGroupName(tool)).FontSize(10).Muted().
				Background(a.palette.Subtle).Border(1, theme.Border).
				Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
		})
		busy := state.job != nil && state.job.job.Tool == tool
		if ui.Button(c, labels.Clear).Small().Icon(icons.Trash2).Outline().
			Disabled(draft.input == "" && draft.aux == "" && !draft.ready && draft.err == nil && !busy).Clicked() {
			draft.input, draft.aux = "", ""
			state.invalidate(tool)
		}
	})
}

func (a *App) toolboxNavigation(c ui.C) {
	state, theme, labels := &a.toolbox, c.Theme(), a.S.Toolbox
	groupNames := [...]string{labels.Encoding, labels.Crypto, labels.Views, labels.Other}
	ui.Column(c).Width(356).Shrink(0).FillHeight().Background(a.palette.Sidebar).Children(func() {
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Scrollbars().Children(func() {
			ui.Column(c).FillWidth().PadX(Space3).PadY(Space2 + 2).Gap(Space2 + 2).Children(func() {
				for index, tools := range toolboxGroups {
					group := c.KeyInt(index)
					ui.Column(group).FillWidth().Gap(Space1 + 2).Children(func() {
						open := !state.closed[index]
						chevron := icons.ChevronRight
						if open {
							chevron = icons.ChevronDown
						}
						header := ui.Row(group).FillWidth().Height(24).Items(ui.Center).PadX(Space2).Gap(Space1+2).
							Radius(theme.Metrics.RadiusControl).
							HitWith(ui.ID(group), groupNames[index], gfx.HitOptions{Role: gfx.RoleButton, Expandable: true, Expanded: open}).
							Hover(ui.Look{}.Background(theme.Hover)).Pressed(ui.Look{}.Background(theme.Muted)).
							Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
							ui.Text(group, groupNames[index]).FontSize(theme.Metrics.FontSizeS).Bold().Muted().Grow(1).Ellipsis()
							ui.Text(group, toolboxGroupCounts[index]).FontSize(10).Mono().Muted().
								Background(a.palette.Subtle).Border(1, theme.Border).
								Radius(gfx.RadiusFull).PadX(5).Shrink(0)
							ui.Icon(group, chevron).Size(14, 14).Color(theme.MutedForeground).Shrink(0)
						})
						if header.Clicked() {
							group.After(func() { state.closed[index] = open })
						}
						if open {
							const cols = 4
							for start := 0; start < len(tools); start += cols {
								row := group.KeyInt(start)
								ui.Row(row).FillWidth().Gap(Space1 + 2).Children(func() {
									for col := 0; col < cols; col++ {
										idx := start + col
										if idx >= len(tools) {
											ui.Row(row.KeyInt(100 + col)).Basis(0).Grow(1).MinWidth(0)
											continue
										}
										tool := tools[idx]
										a.toolboxTile(row.KeyInt(int(tool)), tool)
									}
								})
							}
						}
					})
				}
			})
		})
	})
}

func (a *App) toolboxTile(c ui.C, tool toolbox.Tool) {
	state, theme, name := &a.toolbox, c.Theme(), a.toolboxName(tool)
	selected := state.selected == tool
	iconColor := theme.MutedForeground
	textColor := theme.Foreground
	tile := ui.Column(c).Basis(0).Grow(1).MinWidth(0).Height(50).PadX(Space1).Gap(Space1).Center().
		Background(theme.Card).Border(1, a.palette.BorderSubtle).Radius(Space2).
		HitWith(ui.ID(c), name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).Tooltip(name).
		Hover(ui.Look{}.Background(theme.Hover).Border(a.palette.BorderStrong)).
		Pressed(ui.Look{}.Background(theme.Muted)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
	if selected {
		tile.Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.38))
		iconColor = theme.Primary
		textColor = theme.AccentForeground
	}
	tile.Children(func() {
		ui.Icon(c, toolboxIcons[tool]).Size(16, 16).Color(iconColor)
		lbl := ui.Text(c, name).FontSize(min(theme.Metrics.FontSizeS, 11)).Color(textColor).Ellipsis()
		if selected {
			lbl.Bold()
		}
	})
	if tile.Clicked() {
		c.After(func() {
			state.selected = tool
		})
	}
}

func (a *App) toolboxEditor(c ui.C) {
	state := &a.toolbox
	tool := state.selected
	draft := &state.drafts[tool]
	ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Scrollbars().Children(func() {
		ui.Column(c).FillWidth().MaxWidth(Space6 * 40).Pad(Space4).Gap(Space3).Children(func() {
			a.toolboxInputCard(c, tool, draft)
			a.toolboxOutputCard(c, tool, draft)
		})
	})
}

func (a *App) toolboxInputCard(c ui.C, tool toolbox.Tool, draft *toolboxDraft) {
	state, labels, theme := &a.toolbox, a.S.Toolbox, c.Theme()
	ui.Column(c).FillWidth().PadX(Space4).PadY(Space3).Gap(Space2+2).Background(theme.Card).
		Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		if tool == toolbox.TOTP {
			ui.Text(c, labels.TOTPKey).FontSize(theme.Metrics.FontSizeS).Bold().Muted()
			if ui.TextField(c, &draft.input, labels.TOTPKey, "").Secure().FillWidth().Background(a.palette.InputBg).Changed() {
				state.invalidate(tool)
			}
			a.toolboxCallout(c, labels.TOTPHint, false, false)
			if draft.input != "" {
				now := time.Now()
				state.updateTOTP(now)
				if draft.ready {
					c.Canvas().RequestFrameIn(state.totpStart.Add(toolbox.TOTPPeriod).Sub(now))
				}
			}
			return
		}
		a.toolboxOptions(c, tool, draft)
		if tool != toolbox.UUID {
			height := Space6 * 6
			switch tool {
			case toolbox.QRCode:
				height = Space6 * 4
			case toolbox.AES, toolbox.HMAC, toolbox.Regex:
				height = Space6 * 5
			}
			ui.Column(c).FillWidth().Gap(Space1 + 2).Children(func() {
				ui.Text(c, labels.Input).FontSize(theme.Metrics.FontSizeS).Bold().Muted()
				if ui.TextArea(c, &draft.input, labels.Input, a.toolboxPlaceholder(tool)).Mono().
					FillWidth().Height(height).Background(a.palette.InputBg).Changed() {
					state.invalidate(tool)
				}
			})
		}
		a.toolboxActions(c, tool, draft)
	})
}

func (state *toolboxState) updateTOTP(now time.Time) {
	draft := &state.drafts[toolbox.TOTP]
	start := now.Truncate(toolbox.TOTPPeriod)
	if draft.err != nil || (draft.ready && start.Equal(state.totpStart)) {
		return
	}
	state.totpStart = start
	state.totpExpiry = start.Add(toolbox.TOTPPeriod).Format(time.TimeOnly)
	draft.result.text, draft.err = toolbox.TOTPCode(draft.input, now)
	draft.ready = draft.err == nil
}

func (a *App) toolboxOptions(c ui.C, tool toolbox.Tool, draft *toolboxDraft) {
	labels, theme := a.S.Toolbox, c.Theme()
	toggle := func(falseLabel, trueLabel string, value *bool) {
		ui.Row(c).FillWidth().Items(ui.Center).Children(func() {
			if ui.Choice(c, value, toolboxToggle, func(selected bool) string {
				if selected {
					return trueLabel
				}
				return falseLabel
			}).Changed() {
				a.toolbox.invalidate(tool)
			}
		})
	}
	switch tool {
	case toolbox.Base64:
		toggle(labels.Standard, "Base64URL", &draft.alternate)
	case toolbox.Gzip:
		toggle("Base64", "Hex", &draft.alternate)
	case toolbox.URL:
		toggle(labels.Component, labels.Form, &draft.alternate)
	case toolbox.Hash, toolbox.HMAC:
		choices := toolboxHashes
		if tool == toolbox.HMAC {
			choices = choices[:2]
		}
		ui.Row(c).FillWidth().Items(ui.Center).Children(func() {
			if ui.Choice(c, &draft.algorithm, choices, toolbox.Algorithm.String).Changed() {
				a.toolbox.invalidate(tool)
			}
		})
	case toolbox.Timestamp:
		toggle(labels.Seconds, labels.Millis, &draft.alternate)
	case toolbox.QRCode:
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, labels.QRLevel).FontSize(theme.Metrics.FontSizeS).Bold().Muted().Shrink(0)
			if ui.Choice(c, &draft.qrLevel, toolboxQRLevels, toolbox.QRLevel.String).Changed() {
				a.toolbox.invalidate(tool)
			}
		})
	}
	if tool == toolbox.Hash || tool == toolbox.AES || tool == toolbox.JWT || tool == toolbox.Regex || tool == toolbox.QRCode || tool == toolbox.Gzip {
		hint := labels.HashHint
		warning := false
		switch tool {
		case toolbox.AES:
			hint = labels.AESHint
		case toolbox.JWT:
			hint = labels.JWTHint
			warning = true
		case toolbox.Regex:
			hint = labels.RegexHint
		case toolbox.QRCode:
			hint = labels.QRHint
		case toolbox.Gzip:
			hint = labels.GzipHint
		}
		a.toolboxCallout(c, hint, warning, false)
	}
	var auxLabel, auxPlaceholder string
	switch tool {
	case toolbox.HMAC:
		auxLabel, auxPlaceholder = labels.HMACKey, labels.HMACKeyPlaceholder
	case toolbox.AES:
		auxLabel, auxPlaceholder = labels.AESKey, labels.AESKeyPlaceholder
	case toolbox.Regex:
		auxLabel, auxPlaceholder = labels.Pattern, labels.PatternPlaceholder
	}
	if auxLabel != "" {
		ui.Column(c).FillWidth().Gap(Space1 + 2).Children(func() {
			ui.Text(c, auxLabel).FontSize(theme.Metrics.FontSizeS).Bold().Muted()
			field := ui.TextField(c, &draft.aux, auxLabel, auxPlaceholder).Mono().FillWidth().Background(a.palette.InputBg)
			if tool != toolbox.Regex {
				field.Secure()
			}
			if field.Changed() {
				a.toolbox.invalidate(tool)
			}
		})
	}
}

func (a *App) toolboxCallout(c ui.C, text string, warning, danger bool) {
	theme := c.Theme()
	icon := icons.Info
	fg := theme.MutedForeground
	bg := a.palette.Subtle
	border := a.palette.BorderSubtle
	switch {
	case danger:
		icon = icons.TriangleAlert
		fg = theme.Danger
		bg = theme.Danger.WithAlpha(0.10)
		border = theme.Danger.WithAlpha(0.32)
	case warning:
		icon = icons.TriangleAlert
		fg = a.palette.Warning
		bg = a.palette.Warning.WithAlpha(0.10)
		border = a.palette.Warning.WithAlpha(0.32)
	}
	ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).PadX(Space3).PadY(Space2).
		Background(bg).Border(1, border).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Icon(c, icon).Size(14, 14).Color(fg).Shrink(0)
		ui.Wrap(c, text).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(fg)
	})
}

func (a *App) toolboxPlaceholder(tool toolbox.Tool) string {
	labels := a.S.Toolbox
	switch tool {
	case toolbox.URL:
		return labels.URLHint
	case toolbox.JSONEscape:
		return labels.JSONEscapeHint
	case toolbox.Unicode:
		return labels.UnicodeHint
	case toolbox.XML:
		return labels.XMLHint
	case toolbox.Image:
		return labels.ImageHint
	case toolbox.Color:
		return labels.ColorHint
	case toolbox.Timestamp:
		return labels.TimeHint
	case toolbox.QRCode:
		return labels.QRPlaceholder
	default:
		return ""
	}
}

func (a *App) toolboxActions(c ui.C, tool toolbox.Tool, draft *toolboxDraft) {
	labels, state, theme := a.S.Toolbox, &a.toolbox, c.Theme()
	primary, secondary := labels.Run, ""
	switch tool {
	case toolbox.Base64, toolbox.URL, toolbox.JSONEscape, toolbox.Unicode, toolbox.Hex:
		primary, secondary = labels.Encode, labels.Decode
	case toolbox.Gzip:
		primary, secondary = labels.Compress, labels.Decompress
	case toolbox.AES:
		primary, secondary = labels.Encrypt, labels.Decrypt
	case toolbox.JSON:
		primary, secondary = labels.Format, labels.Compact
	case toolbox.Image, toolbox.XML, toolbox.JWT, toolbox.Color:
		primary = labels.Inspect
	case toolbox.UUID, toolbox.QRCode:
		primary = labels.Generate
	}
	ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		busy := state.job != nil && state.job.job.Tool == tool
		if ui.Button(c, primary).Disabled(busy).Clicked() {
			state.start(tool, draft, false, "")
		}
		if secondary != "" && ui.Button(c, secondary).Outline().Disabled(busy).Clicked() {
			state.start(tool, draft, true, "")
		}
		if tool == toolbox.Image && ui.Button(c, labels.ImageFile).Icon(icons.FolderOpen).Outline().Disabled(busy).Clicked() {
			c.After(func() {
				paths, err := app.OpenFiles(app.OpenFileOptions{Title: labels.ImageFile})
				if errors.Is(err, app.ErrCanceled) {
					return
				}
				if err != nil {
					state.invalidate(tool)
					draft.err = toolbox.ErrImage
				} else if len(paths) != 0 {
					draft.input = ""
					state.start(tool, draft, false, paths[0])
				}
			})
		}
		if busy {
			ui.Text(c, labels.Working).FontSize(theme.Metrics.FontSizeS).Muted()
		}
	})
}

func (a *App) toolboxOutputCard(c ui.C, tool toolbox.Tool, draft *toolboxDraft) {
	labels, theme := a.S.Toolbox, c.Theme()
	dotColor := theme.MutedForeground
	switch {
	case draft.err != nil && draft.err != toolbox.ErrNoMatch:
		dotColor = theme.Danger
	case draft.ready:
		dotColor = theme.Success
	}
	ui.Column(c).FillWidth().PadX(Space4).PadY(Space3).Gap(Space2+2).Background(theme.Card).
		Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			statusDot(c, dotColor)
			ui.Text(c, labels.Output).FontSize(theme.Metrics.FontSizeM).Bold().Grow(1)
			if tool == toolbox.QRCode {
				if ui.Button(c, labels.SavePNG).Small().Icon(icons.Download).Outline().Disabled(!draft.ready || len(draft.result.png) == 0 || a.toolbox.saveJob != nil).Clicked() {
					pngBytes := draft.result.png
					c.After(func() {
						a.saveToolboxPNG(pngBytes)
					})
				}
				if ui.Button(c, labels.CopyDataURL).Small().Icon(icons.Copy).Outline().Disabled(!draft.ready || draft.result.text == "").Clicked() {
					c.After(func() {
						if err := app.SetClipboardText(draft.result.text); err != nil {
							a.Toast(a.S.Common.Error, labels.CopyError, ui.ToastError)
						} else {
							a.Toast(labels.Copied, "", ui.ToastSuccess)
						}
					})
				}
			} else if tool != toolbox.Image && ui.Button(c, labels.Copy).Small().Icon(icons.Copy).Outline().Disabled(!draft.ready).Clicked() {
				c.After(func() {
					if err := app.SetClipboardText(draft.result.text); err != nil {
						a.Toast(a.S.Common.Error, labels.CopyError, ui.ToastError)
					} else {
						a.Toast(labels.Copied, "", ui.ToastSuccess)
					}
				})
			}
		})
		if draft.err != nil {
			if draft.err == toolbox.ErrNoMatch {
				a.toolboxCallout(c, labels.NoMatch, false, false)
				return
			}
			message := labels.Invalid
			switch draft.err {
			case toolbox.ErrLimit:
				message = labels.Limit
			case toolbox.ErrKey:
				message = labels.KeyError
			case toolbox.ErrDecrypt:
				message = labels.BadCipher
			case toolbox.ErrBinary:
				message = labels.Binary
			case toolbox.ErrImage:
				message = labels.BadImage
			}
			a.toolboxCallout(c, message, false, true)
			return
		}
		if tool == toolbox.TOTP {
			if draft.ready {
				ui.Text(c, draft.result.text).Mono().Bold().FontSize(theme.Metrics.FontSizeM * 2).Color(theme.Primary)
				ui.Text(c, fmt.Sprintf(labels.TOTPExpiry, a.toolbox.totpExpiry)).Muted()
			}
			return
		}
		if bitmap := draft.result.image; bitmap.Width > 0 {
			maxSide := Space6 * 12
			if tool == toolbox.QRCode {
				maxSide = Space6 * 9
			}
			scale := min(1, maxSide/float32(max(bitmap.Width, bitmap.Height)))
			w, h := float32(bitmap.Width)*scale, float32(bitmap.Height)*scale
			ui.Column(c).FillWidth().Pad(Space3).Gap(Space2).Center().
				Background(a.palette.InputBg).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Column(c).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Clip().Children(func() {
					ui.Image(c, bitmap).Size(w, h)
				})
				if tool == toolbox.QRCode && draft.result.qrMeta != "" {
					ui.Text(c, draft.result.qrMeta).FontSize(theme.Metrics.FontSizeS).Mono().Muted().
						Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(Space2)
				}
			})
			return
		}
		if draft.result.swatch {
			channels := draft.result.color
			ui.Slot(c).FillWidth().Height(Space6*2).Background(gfx.RGBA(channels[0], channels[1], channels[2], float32(channels[3])/255)).
				Radius(theme.Metrics.RadiusControl).Border(1, theme.Border)
		}
		height := Space6 * 7
		if tool == toolbox.UUID || tool == toolbox.Hash || tool == toolbox.HMAC || tool == toolbox.Color || tool == toolbox.Timestamp {
			height = Space6 * 4
		}
		ui.Column(c).FillWidth().Height(height).Background(a.palette.InputBg).
			Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Clip().Children(func() {
			if draft.ready {
				draft.view.declare(c, labels.Output, a.palette, true, nil)
			}
		})
	})
}

func (state *toolboxState) invalidate(tool toolbox.Tool) {
	draft := &state.drafts[tool]
	draft.result, draft.ready, draft.err = toolboxResult{}, false, nil
	draft.view = responseCodeView{}
	if state.job != nil && state.job.job.Tool == tool {
		state.job = nil
	}
}

func (state *toolboxState) start(tool toolbox.Tool, draft *toolboxDraft, secondary bool, path string) {
	state.invalidate(tool)
	job := toolbox.Job{
		Tool:      tool,
		Input:     draft.input,
		Aux:       draft.aux,
		Reverse:   secondary,
		Alternate: draft.alternate,
		Algorithm: draft.algorithm,
		QRLevel:   draft.qrLevel,
	}
	if tool == toolbox.JSON {
		job.Alternate = secondary
	}
	state.job = &toolboxWork{job: job, path: path}
}

func (a *App) saveToolboxPNG(data []byte) {
	labels := a.S.Toolbox
	path, err := app.SaveFile(app.SaveFileOptions{
		Title:            labels.SavePNG,
		SuggestedName:    "qrcode.png",
		DefaultExtension: "png",
		Filters:          []app.FileFilter{{Name: "PNG", Pattern: "*.png"}},
	})
	if errors.Is(err, app.ErrCanceled) || (err == nil && path == "") {
		return
	}
	if err != nil {
		a.Toast(a.S.Common.Error, labels.SaveError, ui.ToastError)
		return
	}
	a.toolbox.saveJob = &toolboxSaveWork{path: path, data: data}
}

func (a *App) declareToolbox(c ui.C) {
	state := &a.toolbox
	if state.job != nil {
		if state.effect == nil {
			state.effect = ui.NewEffectKeyed(runToolbox).Sequential()
		}
		ui.Effect(c, state.effect, state.job)
		if result, err, ok := state.effect.Take(); ok {
			draft := &state.drafts[state.job.job.Tool]
			state.job = nil
			draft.result, draft.ready, draft.err = result, err == nil, err
			if draft.ready && result.image.Width == 0 {
				draft.view.set(result.text, nil)
			}
		}
	}
	if state.saveJob != nil {
		if state.saveEffect == nil {
			state.saveEffect = ui.NewEffectKeyed(saveToolboxFile).Sequential()
		}
		ui.Effect(c, state.saveEffect, state.saveJob)
		if _, err, ok := state.saveEffect.Take(); ok {
			state.saveJob = nil
			if err != nil {
				a.Toast(a.S.Common.Error, a.S.Toolbox.SaveError, ui.ToastError)
			} else {
				a.Toast(a.S.Toolbox.Saved, "", ui.ToastSuccess)
			}
		}
	}
}

func saveToolboxFile(ctx context.Context, work *toolboxSaveWork) (struct{}, error) {
	if err := ctx.Err(); err != nil {
		return struct{}{}, err
	}
	return struct{}{}, storage.WriteFileAtomic(work.path, work.data)
}

func runToolbox(ctx context.Context, work *toolboxWork) (toolboxResult, error) {
	if err := ctx.Err(); err != nil {
		return toolboxResult{}, err
	}
	var result toolbox.Result
	var err error
	if work.path != "" {
		result.Image, err = readToolboxImage(work.path)
	} else {
		result, err = toolbox.Run(work.job)
	}
	if err != nil {
		return toolboxResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return toolboxResult{}, err
	}
	if work.job.Tool == toolbox.Image || work.job.Tool == toolbox.QRCode {
		bitmap := responseImage(result.Image)
		if bitmap.Width == 0 {
			return toolboxResult{}, toolbox.ErrImage
		}
		qrMeta := ""
		if work.job.Tool == toolbox.QRCode && result.QRVersion > 0 {
			qrMeta = fmt.Sprintf("QR v%d · %d×%d · %d×%d px", result.QRVersion, result.QRModules, result.QRModules, bitmap.Width, bitmap.Height)
		}
		return toolboxResult{
			text:      result.Text,
			image:     bitmap,
			png:       result.Image,
			qrVersion: result.QRVersion,
			qrModules: result.QRModules,
			qrMeta:    qrMeta,
		}, nil
	}
	return toolboxResult{text: result.Text, color: result.Color, swatch: result.Swatch}, nil
}

func readToolboxImage(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, toolbox.ErrImage
	}
	if info.Size() > toolbox.MaxImageSize {
		return nil, toolbox.ErrLimit
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, toolbox.ErrImage
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, toolbox.MaxImageSize+1))
	if err != nil {
		return nil, toolbox.ErrImage
	}
	if len(data) > toolbox.MaxImageSize {
		return nil, toolbox.ErrLimit
	}
	return data, nil
}
