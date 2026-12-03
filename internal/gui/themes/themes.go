// Package themes defines Reva's curated multi-theme design system and typography metrics.
package themes

import (
	"strings"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

const (
	FontSizeSmall  = "small"
	FontSizeMedium = "medium"
	FontSizeLarge  = "large"
)

const (
	ThemeLight   = "light"   // Linear Light (porcelain)
	ThemeDark    = "dark"    // Obsidian Dark
	ThemeNord    = "nord"    // Nord Frost
	ThemeTokyo   = "tokyo"   // Tokyo Night
	ThemeLatte   = "latte"   // Catppuccin Latte
	ThemeEmerald = "emerald" // Emerald Terminal
	ThemeSystem  = "system"  // Follow OS appearance
)

// Preset describes one of Reva's curated visual themes.
type Preset struct {
	ID     string
	Dark   bool
	Swatch ui.Color
}

// Presets lists the 6 curated themes in display order.
var Presets = []Preset{
	{ID: ThemeDark, Dark: true, Swatch: ui.RGB(94, 158, 255)},
	{ID: ThemeLight, Dark: false, Swatch: ui.RGB(37, 99, 235)},
	{ID: ThemeNord, Dark: true, Swatch: ui.RGB(136, 192, 208)},
	{ID: ThemeTokyo, Dark: true, Swatch: ui.RGB(122, 162, 247)},
	{ID: ThemeLatte, Dark: false, Swatch: ui.RGB(114, 69, 232)},
	{ID: ThemeEmerald, Dark: true, Swatch: ui.RGB(16, 185, 129)},
}

// LightPresets lists the curated light themes in display order.
var LightPresets = []Preset{
	Presets[1], // Linear Light
	Presets[4], // Catppuccin Latte
}

// DarkPresets lists the curated dark themes in display order.
var DarkPresets = []Preset{
	Presets[0], // Obsidian Dark
	Presets[2], // Nord Frost
	Presets[3], // Tokyo Night
	Presets[5], // Emerald Terminal
}

// Appearance normalizes a stored theme setting to its appearance mode:
// "light", "dark", or "system".
func Appearance(value string) string {
	switch Mode(value) {
	case ThemeSystem:
		return ThemeSystem
	case ThemeDark, ThemeNord, ThemeTokyo, ThemeEmerald:
		return ThemeDark
	default:
		return ThemeLight
	}
}

// IsLightPreset reports whether id names a valid light theme preset.
func IsLightPreset(id string) bool {
	switch Mode(id) {
	case ThemeLight, ThemeLatte:
		return true
	default:
		return false
	}
}

// IsDarkPreset reports whether id names a valid dark theme preset.
func IsDarkPreset(id string) bool {
	switch Mode(id) {
	case ThemeDark, ThemeNord, ThemeTokyo, ThemeEmerald:
		return true
	default:
		return false
	}
}

// LightPreset returns the effective light theme preset, falling back to a
// legacy light preset stored in themeField, or ThemeLight by default.
func LightPreset(lightField, themeField string) string {
	if lightField != "" && IsLightPreset(lightField) {
		return Mode(lightField)
	}
	if themeField != "" && Mode(themeField) == ThemeLatte {
		return ThemeLatte
	}
	return ThemeLight
}

// DarkPreset returns the effective dark theme preset, falling back to a
// legacy dark preset stored in themeField, or ThemeDark by default.
func DarkPreset(darkField, themeField string) string {
	if darkField != "" && IsDarkPreset(darkField) {
		return Mode(darkField)
	}
	switch Mode(themeField) {
	case ThemeNord, ThemeTokyo, ThemeEmerald:
		return Mode(themeField)
	default:
		return ThemeDark
	}
}

// PresetIndex returns the index of presetID in Presets, or -1 if not found.
func PresetIndex(id string) int {
	norm := Mode(id)
	for i, p := range Presets {
		if p.ID == norm {
			return i
		}
	}
	return -1
}

// Mode preserves the appearance in settings saved with a layout prefix and
// normalizes prototype aliases ("obsidian" -> "dark", "porcelain" -> "light").
func Mode(value string) string {
	if _, mode, qualified := strings.Cut(value, ":"); qualified {
		value = mode
	}
	switch value {
	case ThemeDark, "obsidian":
		return ThemeDark
	case ThemeSystem:
		return ThemeSystem
	case ThemeNord:
		return ThemeNord
	case ThemeTokyo:
		return ThemeTokyo
	case ThemeLatte:
		return ThemeLatte
	case ThemeEmerald:
		return ThemeEmerald
	case ThemeLight, "porcelain":
		return ThemeLight
	default:
		return ThemeLight
	}
}

// IsDark reports whether mode resolves to a dark appearance given systemDark.
func IsDark(mode string, systemDark bool) bool {
	switch Mode(mode) {
	case ThemeDark, ThemeNord, ThemeTokyo, ThemeEmerald:
		return true
	case ThemeSystem:
		return systemDark
	default:
		return false
	}
}

// FontSize normalizes a stored font-size preference to small, medium, or large.
func FontSize(value string) string {
	switch value {
	case FontSizeSmall, FontSizeLarge:
		return value
	default:
		return FontSizeMedium
	}
}

// ApplyFontSize returns theme with its typography metrics set for size.
func ApplyFontSize(theme ui.Theme, size string) ui.Theme {
	switch FontSize(size) {
	case FontSizeSmall:
		theme.Metrics.FontSizeS = 11
		theme.Metrics.FontSizeM = 12
		theme.Metrics.FontSizeL = 20
	case FontSizeLarge:
		theme.Metrics.FontSizeS = 14
		theme.Metrics.FontSizeM = 16
		theme.Metrics.FontSizeL = 28
	default:
		theme.Metrics.FontSizeS = 12
		theme.Metrics.FontSizeM = 14
		theme.Metrics.FontSizeL = 24
	}
	return theme
}

type Palette struct {
	Rail, Sidebar, Surface, RailActive, TableHeader                     ui.Color
	Elevated, InputBg, Subtle, BorderSubtle, BorderStrong               ui.Color
	Get, Post, Put, Patch, Delete, Head, Options, GRPC, Warning, Info   ui.Color
	CodeKey, CodeString, CodeNumber, CodeLiteral, CodePunct, CodeLineNo ui.Color
}

func (p *Palette) MethodColor(method model.Method) ui.Color {
	switch method {
	case model.MethodGet:
		return p.Get
	case model.MethodPost:
		return p.Post
	case model.MethodPut:
		return p.Put
	case model.MethodPatch:
		return p.Patch
	case model.MethodDelete:
		return p.Delete
	case model.MethodHead:
		return p.Head
	case model.MethodGRPC:
		return p.GRPC
	default:
		return p.Options
	}
}

func (p *Palette) StatusColor(theme *ui.Theme, code int) ui.Color {
	switch {
	case code >= 200 && code < 300:
		return theme.Success
	case code >= 300 && code < 400:
		return p.Options
	case code >= 400 && code < 500:
		return p.Warning
	default:
		return theme.Danger
	}
}
