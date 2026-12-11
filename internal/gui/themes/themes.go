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
	ThemeLight     = "light"     // Linear Light (porcelain)
	ThemeDark      = "dark"      // Obsidian Dark
	ThemeNord      = "nord"      // Nord Frost
	ThemeTokyo     = "tokyo"     // Tokyo Night
	ThemeLatte     = "latte"     // Catppuccin Latte
	ThemeEmerald   = "emerald"   // Emerald Terminal
	ThemeSolarized = "solarized" // Solarized Light
	ThemeGitHub    = "github"    // GitHub Light
	ThemeRosePine  = "rosepine"  // Rosé Pine Dawn
	ThemeDracula   = "dracula"   // Dracula
	ThemeOneDark   = "onedark"   // One Dark
	ThemeGruvbox   = "gruvbox"   // Gruvbox Dark
	ThemeMonokai   = "monokai"   // Monokai
	ThemeSystem    = "system"    // Follow OS appearance
)

// Preset describes one of Reva's curated visual themes.
type Preset struct {
	ID     string
	Dark   bool
	Swatch ui.Color
}

// Presets lists every curated theme in display order: light presets first,
// then dark ones.
var Presets = []Preset{
	{ID: ThemeLight, Dark: false, Swatch: ui.RGB(37, 99, 235)},
	{ID: ThemeLatte, Dark: false, Swatch: ui.RGB(114, 69, 232)},
	{ID: ThemeSolarized, Dark: false, Swatch: ui.RGB(38, 139, 210)},
	{ID: ThemeGitHub, Dark: false, Swatch: ui.RGB(9, 105, 218)},
	{ID: ThemeRosePine, Dark: false, Swatch: ui.RGB(215, 130, 126)},
	{ID: ThemeDark, Dark: true, Swatch: ui.RGB(94, 158, 255)},
	{ID: ThemeNord, Dark: true, Swatch: ui.RGB(136, 192, 208)},
	{ID: ThemeTokyo, Dark: true, Swatch: ui.RGB(122, 162, 247)},
	{ID: ThemeEmerald, Dark: true, Swatch: ui.RGB(16, 185, 129)},
	{ID: ThemeDracula, Dark: true, Swatch: ui.RGB(189, 147, 249)},
	{ID: ThemeOneDark, Dark: true, Swatch: ui.RGB(97, 175, 239)},
	{ID: ThemeGruvbox, Dark: true, Swatch: ui.RGB(250, 189, 47)},
	{ID: ThemeMonokai, Dark: true, Swatch: ui.RGB(166, 226, 46)},
}

// LightPresets lists the curated light themes in display order.
var LightPresets = presetsOf(false)

// DarkPresets lists the curated dark themes in display order.
var DarkPresets = presetsOf(true)

// presetIDs indexes Presets by ID for the normalizers below.
var presetIDs = func() map[string]Preset {
	byID := make(map[string]Preset, len(Presets))
	for _, preset := range Presets {
		byID[preset.ID] = preset
	}
	return byID
}()

func presetsOf(dark bool) []Preset {
	var out []Preset
	for _, preset := range Presets {
		if preset.Dark == dark {
			out = append(out, preset)
		}
	}
	return out
}

// Appearance normalizes a stored theme setting to its appearance mode:
// "light", "dark", or "system".
func Appearance(value string) string {
	mode := Mode(value)
	if mode == ThemeSystem {
		return ThemeSystem
	}
	if preset, ok := presetIDs[mode]; ok && preset.Dark {
		return ThemeDark
	}
	return ThemeLight
}

// IsLightPreset reports whether id names a valid light theme preset.
func IsLightPreset(id string) bool {
	preset, ok := presetIDs[Mode(id)]
	return ok && !preset.Dark
}

// IsDarkPreset reports whether id names a valid dark theme preset.
func IsDarkPreset(id string) bool {
	preset, ok := presetIDs[Mode(id)]
	return ok && preset.Dark
}

// LightPreset returns the effective light theme preset, falling back to a
// legacy light preset stored in themeField, or ThemeLight by default.
func LightPreset(lightField, themeField string) string {
	if lightField != "" && IsLightPreset(lightField) {
		return Mode(lightField)
	}
	if legacy := Mode(themeField); IsLightPreset(legacy) {
		return legacy
	}
	return ThemeLight
}

// DarkPreset returns the effective dark theme preset, falling back to a
// legacy dark preset stored in themeField, or ThemeDark by default.
func DarkPreset(darkField, themeField string) string {
	if darkField != "" && IsDarkPreset(darkField) {
		return Mode(darkField)
	}
	if legacy := Mode(themeField); IsDarkPreset(legacy) {
		return legacy
	}
	return ThemeDark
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
	case "obsidian":
		return ThemeDark
	case "porcelain":
		return ThemeLight
	case ThemeSystem:
		return ThemeSystem
	}
	if _, ok := presetIDs[value]; ok {
		return value
	}
	return ThemeLight
}

// IsDark reports whether mode resolves to a dark appearance given systemDark.
func IsDark(mode string, systemDark bool) bool {
	resolved := Mode(mode)
	if resolved == ThemeSystem {
		return systemDark
	}
	preset, ok := presetIDs[resolved]
	return ok && preset.Dark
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
