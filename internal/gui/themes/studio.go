package themes

import "github.com/vivaui/viva/ui"

// Resolve returns the default light (Linear Light) or dark (Obsidian Dark) theme.
func Resolve(dark bool) (ui.Theme, Palette) {
	if dark {
		theme, palette, _ := ResolvePreset(ThemeDark, true)
		return theme, palette
	}
	theme, palette, _ := ResolvePreset(ThemeLight, false)
	return theme, palette
}

// ResolveForSettings resolves the active preset ID, Viva theme, extended
// palette, and dark flag from the stored appearance mode and light/dark presets.
func ResolveForSettings(themeMode, lightTheme, darkTheme string, systemDark bool) (string, ui.Theme, Palette, bool) {
	dark := IsDark(themeMode, systemDark)
	presetID := LightPreset(lightTheme, themeMode)
	if dark {
		presetID = DarkPreset(darkTheme, themeMode)
	}
	theme, palette, resolvedDark := ResolvePreset(presetID, systemDark)
	return presetID, theme, palette, resolvedDark
}

// ResolvePreset returns the Viva theme, extended Reva palette, and whether the
// resolved preset is dark.
func ResolvePreset(mode string, systemDark bool) (ui.Theme, Palette, bool) {
	resolved := Mode(mode)
	if resolved == ThemeSystem {
		if systemDark {
			resolved = ThemeDark
		} else {
			resolved = ThemeLight
		}
	}
	dark := IsDark(resolved, systemDark)
	theme := ui.LightTheme()
	if dark {
		theme = ui.DarkTheme()
	}
	theme.Metrics.ControlHeight = 34
	theme.Metrics.RadiusSurface = 12
	theme.Metrics.RadiusControl = 6

	var palette Palette
	switch resolved {
	case ThemeDark:
		applyObsidian(&theme, &palette)
	case ThemeNord:
		applyNord(&theme, &palette)
	case ThemeTokyo:
		applyTokyo(&theme, &palette)
	case ThemeLatte:
		applyLatte(&theme, &palette)
	case ThemeEmerald:
		applyEmerald(&theme, &palette)
	default:
		applyPorcelain(&theme, &palette)
	}

	theme.Ring = theme.Primary
	theme.CardForeground = theme.Foreground
	theme.CardElevated = palette.Elevated
	theme.Popover = palette.Elevated
	theme.PopoverForeground = theme.Foreground
	theme.SecondaryForeground = theme.Foreground
	theme.SelectionForeground = theme.Foreground
	palette.Get = theme.Success
	palette.Options = theme.MutedForeground
	palette.Surface = theme.Background
	return theme, palette, dark
}

// Obsidian Dark — Linear / Raycast inspired Carbon Dark
func applyObsidian(theme *ui.Theme, p *Palette) {
	theme.Background = ui.RGB(13, 16, 23)
	theme.Card = ui.RGB(23, 28, 40)
	theme.Foreground = ui.RGB(238, 242, 250)
	theme.Primary = ui.RGB(106, 166, 255)
	theme.PrimaryForeground = ui.RGB(9, 11, 16)
	theme.MutedForeground = ui.RGB(154, 167, 194)
	theme.Accent = ui.RGB(26, 43, 74)
	theme.AccentForeground = theme.Foreground
	theme.Border = ui.RGB(37, 44, 63)
	theme.Input = ui.RGB(53, 63, 89)
	theme.Muted = ui.RGB(27, 33, 48)
	theme.Hover = ui.RGB(34, 41, 59)
	theme.Secondary = ui.RGB(37, 45, 64)
	theme.Selection = theme.Primary.WithAlpha(0.28)
	theme.Success = ui.RGB(61, 214, 140)
	theme.Danger = ui.RGB(255, 120, 127)
	theme.DangerForeground = ui.RGB(9, 11, 16)

	p.Rail = ui.RGB(8, 10, 15)
	p.Sidebar = ui.RGB(18, 22, 32)
	p.RailActive = ui.RGB(22, 38, 66)
	p.TableHeader = ui.RGB(29, 35, 51)
	p.Elevated = ui.RGB(30, 36, 54)
	p.InputBg = ui.RGB(14, 17, 24)
	p.Subtle = ui.RGB(19, 23, 34)
	p.BorderSubtle = ui.RGB(29, 35, 49)
	p.BorderStrong = ui.RGB(56, 67, 94)

	p.Post = ui.RGB(245, 185, 66)
	p.Put = ui.RGB(106, 166, 255)
	p.Patch = ui.RGB(60, 212, 196)
	p.Delete = ui.RGB(255, 120, 127)
	p.Head = ui.RGB(181, 140, 255)
	p.GRPC = ui.RGB(52, 211, 153)
	p.Warning = ui.RGB(245, 185, 66)
	p.Info = ui.RGB(92, 200, 255)

	p.CodeKey = ui.RGB(125, 211, 252)
	p.CodeString = ui.RGB(134, 239, 172)
	p.CodeNumber = ui.RGB(251, 191, 36)
	p.CodeLiteral = ui.RGB(196, 181, 253)
	p.CodePunct = ui.RGB(148, 163, 184)
	p.CodeLineNo = ui.RGB(118, 132, 163)
}

// Linear Light — Crisp Porcelain Studio Light
func applyPorcelain(theme *ui.Theme, p *Palette) {
	theme.Background = ui.RGB(243, 245, 250)
	theme.Card = ui.RGB(255, 255, 255)
	theme.Foreground = ui.RGB(15, 23, 42)
	theme.Primary = ui.RGB(29, 86, 216)
	theme.PrimaryForeground = ui.RGB(255, 255, 255)
	theme.MutedForeground = ui.RGB(71, 85, 105)
	theme.Accent = ui.RGB(226, 236, 255)
	theme.AccentForeground = ui.RGB(18, 50, 122)
	theme.Border = ui.RGB(218, 226, 237)
	theme.Input = ui.RGB(196, 207, 222)
	theme.Muted = ui.RGB(238, 242, 247)
	theme.Hover = ui.RGB(228, 234, 244)
	theme.Secondary = ui.RGB(226, 232, 242)
	theme.Selection = theme.Primary.WithAlpha(0.18)
	theme.Success = ui.RGB(10, 108, 60)
	theme.Danger = ui.RGB(182, 24, 24)
	theme.DangerForeground = ui.RGB(255, 255, 255)

	p.Rail = ui.RGB(230, 234, 242)
	p.Sidebar = ui.RGB(248, 249, 252)
	p.RailActive = ui.RGB(218, 230, 255)
	p.TableHeader = ui.RGB(235, 240, 247)
	p.Elevated = ui.RGB(255, 255, 255)
	p.InputBg = ui.RGB(246, 248, 251)
	p.Subtle = ui.RGB(249, 250, 252)
	p.BorderSubtle = ui.RGB(232, 237, 245)
	p.BorderStrong = ui.RGB(196, 207, 222)

	p.Post = ui.RGB(144, 72, 4)
	p.Put = ui.RGB(29, 86, 216)
	p.Patch = ui.RGB(9, 104, 98)
	p.Delete = ui.RGB(182, 24, 24)
	p.Head = ui.RGB(102, 40, 206)
	p.GRPC = ui.RGB(8, 106, 74)
	p.Warning = ui.RGB(144, 72, 4)
	p.Info = ui.RGB(3, 100, 154)

	p.CodeKey = ui.RGB(3, 94, 145)
	p.CodeString = ui.RGB(20, 108, 52)
	p.CodeNumber = ui.RGB(156, 70, 7)
	p.CodeLiteral = ui.RGB(109, 40, 217)
	p.CodePunct = ui.RGB(71, 85, 105)
	p.CodeLineNo = ui.RGB(100, 116, 139)
}

// Nord Frost — Calm Arctic Slate
func applyNord(theme *ui.Theme, p *Palette) {
	theme.Background = ui.RGB(36, 41, 51)
	theme.Card = ui.RGB(46, 52, 64)
	theme.Foreground = ui.RGB(236, 239, 244)
	theme.Primary = ui.RGB(136, 192, 208)
	theme.PrimaryForeground = ui.RGB(24, 28, 36)
	theme.MutedForeground = ui.RGB(184, 194, 212)
	theme.Accent = ui.RGB(43, 65, 77)
	theme.AccentForeground = theme.Foreground
	theme.Border = ui.RGB(63, 72, 90)
	theme.Input = ui.RGB(76, 86, 106)
	theme.Muted = ui.RGB(51, 58, 71)
	theme.Hover = ui.RGB(58, 66, 82)
	theme.Secondary = ui.RGB(62, 71, 88)
	theme.Selection = theme.Primary.WithAlpha(0.28)
	theme.Success = ui.RGB(163, 190, 140)
	theme.Danger = ui.RGB(242, 148, 156)
	theme.DangerForeground = ui.RGB(24, 28, 36)

	p.Rail = ui.RGB(29, 33, 42)
	p.Sidebar = ui.RGB(41, 47, 59)
	p.RailActive = ui.RGB(37, 57, 68)
	p.TableHeader = ui.RGB(54, 62, 77)
	p.Elevated = ui.RGB(56, 64, 80)
	p.InputBg = ui.RGB(38, 43, 54)
	p.Subtle = ui.RGB(42, 48, 60)
	p.BorderSubtle = ui.RGB(55, 63, 79)
	p.BorderStrong = ui.RGB(84, 95, 117)

	p.Post = ui.RGB(235, 203, 139)
	p.Put = ui.RGB(136, 192, 208)
	p.Patch = ui.RGB(143, 188, 187)
	p.Delete = ui.RGB(242, 148, 156)
	p.Head = ui.RGB(204, 164, 197)
	p.GRPC = ui.RGB(143, 188, 187)
	p.Warning = ui.RGB(235, 203, 139)
	p.Info = ui.RGB(136, 192, 208)

	p.CodeKey = ui.RGB(136, 192, 208)
	p.CodeString = ui.RGB(163, 190, 140)
	p.CodeNumber = ui.RGB(235, 203, 139)
	p.CodeLiteral = ui.RGB(204, 164, 197)
	p.CodePunct = ui.RGB(163, 176, 196)
	p.CodeLineNo = ui.RGB(138, 152, 176)
}

// Tokyo Night — Twilight Indigo & Neon Accents
func applyTokyo(theme *ui.Theme, p *Palette) {
	theme.Background = ui.RGB(19, 21, 34)
	theme.Card = ui.RGB(26, 30, 48)
	theme.Foreground = ui.RGB(213, 221, 250)
	theme.Primary = ui.RGB(122, 162, 247)
	theme.PrimaryForeground = ui.RGB(15, 17, 28)
	theme.MutedForeground = ui.RGB(154, 165, 206)
	theme.Accent = ui.RGB(32, 44, 77)
	theme.AccentForeground = theme.Foreground
	theme.Border = ui.RGB(41, 47, 74)
	theme.Input = ui.RGB(61, 70, 107)
	theme.Muted = ui.RGB(31, 36, 56)
	theme.Hover = ui.RGB(37, 43, 68)
	theme.Secondary = ui.RGB(42, 49, 77)
	theme.Selection = theme.Primary.WithAlpha(0.28)
	theme.Success = ui.RGB(158, 206, 106)
	theme.Danger = ui.RGB(247, 118, 142)
	theme.DangerForeground = ui.RGB(15, 17, 28)

	p.Rail = ui.RGB(14, 16, 26)
	p.Sidebar = ui.RGB(22, 25, 40)
	p.RailActive = ui.RGB(28, 38, 68)
	p.TableHeader = ui.RGB(32, 37, 59)
	p.Elevated = ui.RGB(34, 39, 62)
	p.InputBg = ui.RGB(20, 23, 38)
	p.Subtle = ui.RGB(24, 28, 44)
	p.BorderSubtle = ui.RGB(33, 38, 60)
	p.BorderStrong = ui.RGB(66, 76, 115)

	p.Post = ui.RGB(224, 175, 104)
	p.Put = ui.RGB(122, 162, 247)
	p.Patch = ui.RGB(115, 218, 202)
	p.Delete = ui.RGB(247, 118, 142)
	p.Head = ui.RGB(187, 154, 247)
	p.GRPC = ui.RGB(42, 195, 222)
	p.Warning = ui.RGB(224, 175, 104)
	p.Info = ui.RGB(125, 207, 255)

	p.CodeKey = ui.RGB(125, 207, 255)
	p.CodeString = ui.RGB(158, 206, 106)
	p.CodeNumber = ui.RGB(255, 158, 100)
	p.CodeLiteral = ui.RGB(187, 154, 247)
	p.CodePunct = ui.RGB(139, 152, 196)
	p.CodeLineNo = ui.RGB(113, 126, 171)
}

// Catppuccin Latte — Warm Editorial Paper
func applyLatte(theme *ui.Theme, p *Palette) {
	theme.Background = ui.RGB(239, 241, 245)
	theme.Card = ui.RGB(252, 252, 254)
	theme.Foreground = ui.RGB(59, 62, 84)
	theme.Primary = ui.RGB(109, 62, 230)
	theme.PrimaryForeground = ui.RGB(255, 255, 255)
	theme.MutedForeground = ui.RGB(84, 88, 112)
	theme.Accent = ui.RGB(236, 229, 252)
	theme.AccentForeground = ui.RGB(67, 32, 158)
	theme.Border = ui.RGB(220, 224, 234)
	theme.Input = ui.RGB(196, 202, 216)
	theme.Muted = ui.RGB(236, 239, 246)
	theme.Hover = ui.RGB(228, 232, 242)
	theme.Secondary = ui.RGB(226, 230, 240)
	theme.Selection = theme.Primary.WithAlpha(0.18)
	theme.Success = ui.RGB(32, 112, 34)
	theme.Danger = ui.RGB(196, 16, 52)
	theme.DangerForeground = ui.RGB(255, 255, 255)

	p.Rail = ui.RGB(226, 229, 238)
	p.Sidebar = ui.RGB(245, 246, 250)
	p.RailActive = ui.RGB(229, 220, 251)
	p.TableHeader = ui.RGB(233, 236, 244)
	p.Elevated = ui.RGB(255, 255, 255)
	p.InputBg = ui.RGB(242, 244, 249)
	p.Subtle = ui.RGB(247, 248, 252)
	p.BorderSubtle = ui.RGB(230, 233, 241)
	p.BorderStrong = ui.RGB(196, 202, 216)

	p.Post = ui.RGB(150, 78, 6)
	p.Put = ui.RGB(30, 95, 224)
	p.Patch = ui.RGB(16, 110, 116)
	p.Delete = ui.RGB(196, 16, 52)
	p.Head = ui.RGB(109, 62, 230)
	p.GRPC = ui.RGB(16, 110, 116)
	p.Warning = ui.RGB(150, 78, 6)
	p.Info = ui.RGB(30, 95, 224)

	p.CodeKey = ui.RGB(30, 95, 224)
	p.CodeString = ui.RGB(40, 122, 41)
	p.CodeNumber = ui.RGB(184, 72, 6)
	p.CodeLiteral = ui.RGB(109, 62, 230)
	p.CodePunct = ui.RGB(84, 88, 112)
	p.CodeLineNo = ui.RGB(114, 118, 140)
}

// Emerald Terminal — Precision Forest Charcoal & Mint
func applyEmerald(theme *ui.Theme, p *Palette) {
	theme.Background = ui.RGB(9, 17, 14)
	theme.Card = ui.RGB(16, 29, 24)
	theme.Foreground = ui.RGB(230, 247, 239)
	theme.Primary = ui.RGB(34, 201, 144)
	theme.PrimaryForeground = ui.RGB(4, 19, 13)
	theme.MutedForeground = ui.RGB(143, 184, 167)
	theme.Accent = ui.RGB(16, 50, 39)
	theme.AccentForeground = theme.Foreground
	theme.Border = ui.RGB(29, 53, 44)
	theme.Input = ui.RGB(42, 76, 63)
	theme.Muted = ui.RGB(19, 34, 29)
	theme.Hover = ui.RGB(25, 46, 38)
	theme.Secondary = ui.RGB(28, 51, 42)
	theme.Selection = theme.Primary.WithAlpha(0.28)
	theme.Success = ui.RGB(52, 211, 153)
	theme.Danger = ui.RGB(248, 122, 122)
	theme.DangerForeground = ui.RGB(4, 19, 13)

	p.Rail = ui.RGB(5, 11, 9)
	p.Sidebar = ui.RGB(12, 22, 19)
	p.RailActive = ui.RGB(13, 43, 33)
	p.TableHeader = ui.RGB(22, 39, 33)
	p.Elevated = ui.RGB(21, 38, 32)
	p.InputBg = ui.RGB(10, 20, 16)
	p.Subtle = ui.RGB(13, 25, 21)
	p.BorderSubtle = ui.RGB(23, 43, 36)
	p.BorderStrong = ui.RGB(45, 82, 68)

	p.Post = ui.RGB(251, 191, 36)
	p.Put = ui.RGB(56, 189, 248)
	p.Patch = ui.RGB(45, 212, 191)
	p.Delete = ui.RGB(248, 122, 122)
	p.Head = ui.RGB(192, 132, 252)
	p.GRPC = ui.RGB(110, 231, 183)
	p.Warning = ui.RGB(251, 191, 36)
	p.Info = ui.RGB(56, 189, 248)

	p.CodeKey = ui.RGB(94, 234, 212)
	p.CodeString = ui.RGB(134, 239, 172)
	p.CodeNumber = ui.RGB(252, 211, 77)
	p.CodeLiteral = ui.RGB(216, 180, 254)
	p.CodePunct = ui.RGB(130, 169, 152)
	p.CodeLineNo = ui.RGB(107, 145, 129)
}
