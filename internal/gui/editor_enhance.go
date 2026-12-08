package gui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// FoldRegion describes a foldable multi-line code block (0-indexed lines, inclusive).
type FoldRegion struct {
	StartLine int
	EndLine   int
	Kind      string // "{...}", "[...]", "<tag>"
}

// EditorEnhanceState holds in-editor find/replace and code folding UI state.
type EditorEnhanceState struct {
	FindOpen      bool
	FindQuery     string
	ReplaceText   string
	CaseSensitive bool
	Folded        bool
	UnfoldedCopy  string
}

// ComputeFoldRegions detects multi-line JSON/JS brace/bracket blocks and XML tag blocks.
func ComputeFoldRegions(src string) []FoldRegion {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	type opener struct {
		line int
		ch   byte
	}
	var stack []opener
	var regions []FoldRegion

	for lineIdx, line := range lines {
		inStr := byte(0)
		escaped := false
		for i := 0; i < len(line); i++ {
			ch := line[i]
			if inStr != 0 {
				if escaped {
					escaped = false
					continue
				}
				if ch == '\\' {
					escaped = true
					continue
				}
				if ch == inStr {
					inStr = 0
				}
				continue
			}
			if ch == '"' || ch == '\'' {
				inStr = ch
				continue
			}
			if ch == '{' || ch == '[' {
				stack = append(stack, opener{line: lineIdx, ch: ch})
			} else if ch == '}' || ch == ']' {
				want := byte('{')
				kind := "{...}"
				if ch == ']' {
					want = '['
					kind = "[...]"
				}
				for j := len(stack) - 1; j >= 0; j-- {
					if stack[j].ch == want {
						start := stack[j].line
						stack = stack[:j]
						if lineIdx > start {
							regions = append(regions, FoldRegion{StartLine: start, EndLine: lineIdx, Kind: kind})
						}
						break
					}
				}
			}
		}
	}

	// Also detect simple multi-line XML tags <tag>...</tag>.
	type xmlOpen struct {
		line int
		tag  string
	}
	var xmlStack []xmlOpen
	for lineIdx, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "</") && strings.HasSuffix(trimmed, ">") {
			tag := strings.TrimSpace(trimmed[2 : len(trimmed)-1])
			for j := len(xmlStack) - 1; j >= 0; j-- {
				if xmlStack[j].tag == tag {
					start := xmlStack[j].line
					xmlStack = xmlStack[:j]
					if lineIdx > start {
						regions = append(regions, FoldRegion{StartLine: start, EndLine: lineIdx, Kind: "<" + tag + ">"})
					}
					break
				}
			}
		} else if strings.HasPrefix(trimmed, "<") && !strings.HasPrefix(trimmed, "<?") && !strings.HasPrefix(trimmed, "<!") && !strings.HasSuffix(trimmed, "/>") {
			if end := strings.IndexAny(trimmed[1:], " >"); end > 0 {
				tag := trimmed[1 : 1+end]
				if !strings.Contains(trimmed, "</"+tag+">") {
					xmlStack = append(xmlStack, xmlOpen{line: lineIdx, tag: tag})
				}
			}
		}
	}
	return regions
}

// ComputeTopLevelFoldRanges returns sorted, non-overlapping fold ranges for
// CodeEditorSnapshot.FoldedLines so folding never mutates the underlying text.
func ComputeTopLevelFoldRanges(src string) []components.CodeEditorFoldRange {
	regions := ComputeFoldRegions(src)
	if len(regions) == 0 {
		return nil
	}
	var inner []FoldRegion
	for _, r := range regions {
		if r.StartLine > 0 {
			inner = append(inner, r)
		}
	}
	target := inner
	if len(target) == 0 {
		target = regions
	}
	sort.Slice(target, func(i, j int) bool {
		if target[i].StartLine != target[j].StartLine {
			return target[i].StartLine < target[j].StartLine
		}
		return target[i].EndLine > target[j].EndLine
	})
	var ranges []components.CodeEditorFoldRange
	lastEnd := -1
	for _, r := range target {
		if r.StartLine <= lastEnd || r.EndLine <= r.StartLine {
			continue
		}
		ranges = append(ranges, components.CodeEditorFoldRange{Header: r.StartLine, LastLine: r.EndLine})
		lastEnd = r.EndLine
	}
	return ranges
}

// FoldTopLevelBlocks collapses top-level multi-line blocks in src for compact viewing.
func FoldTopLevelBlocks(src string) string {
	regions := ComputeFoldRegions(src)
	if len(regions) == 0 {
		return src
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	// Choose outermost non-overlapping regions (skip line 0 root container if there are inner regions).
	var inner []FoldRegion
	for _, r := range regions {
		if r.StartLine > 0 {
			inner = append(inner, r)
		}
	}
	target := inner
	if len(target) == 0 {
		target = regions
	}

	skip := make(map[int]bool)
	replaceLine := make(map[int]string)
	for _, r := range target {
		if skip[r.StartLine] {
			continue
		}
		covered := false
		for _, other := range target {
			if other.StartLine < r.StartLine && other.EndLine > r.EndLine {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		replaceLine[r.StartLine] = fmt.Sprintf("%s %s (%d lines)", strings.TrimRight(lines[r.StartLine], " \t"), r.Kind, r.EndLine-r.StartLine+1)
		for ln := r.StartLine + 1; ln <= r.EndLine; ln++ {
			skip[ln] = true
		}
	}

	var out []string
	for i, line := range lines {
		if skip[i] {
			continue
		}
		if rep, ok := replaceLine[i]; ok {
			out = append(out, rep)
		} else {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// CountEditorMatches counts occurrences of query in src.
func CountEditorMatches(src, query string, caseSensitive bool) int {
	if query == "" {
		return 0
	}
	if !caseSensitive {
		return strings.Count(strings.ToLower(src), strings.ToLower(query))
	}
	return strings.Count(src, query)
}

// ReplaceEditorMatches replaces either the first match (all=false) or all matches (all=true).
func ReplaceEditorMatches(src, query, replacement string, caseSensitive, all bool) (string, int) {
	if query == "" {
		return src, 0
	}
	if caseSensitive {
		if all {
			n := strings.Count(src, query)
			return strings.ReplaceAll(src, query, replacement), n
		}
		if strings.Contains(src, query) {
			return strings.Replace(src, query, replacement, 1), 1
		}
		return src, 0
	}
	srcRunes := []rune(src)
	qRunes := []rune(query)
	qLen := len(qRunes)
	var out strings.Builder
	count := 0
	for i := 0; i < len(srcRunes); {
		if i+qLen <= len(srcRunes) && runesEqualFold(srcRunes[i:i+qLen], qRunes) {
			out.WriteString(replacement)
			i += qLen
			count++
			if !all {
				out.WriteString(string(srcRunes[i:]))
				break
			}
			continue
		}
		out.WriteRune(srcRunes[i])
		i++
	}
	return out.String(), count
}

func runesEqualFold(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] && unicode.ToLower(a[i]) != unicode.ToLower(b[i]) {
			return false
		}
	}
	return true
}

func (a *App) editorActionChip(c ui.C, label string, icon gfx.Icon, active bool) ui.Box {
	theme := c.Theme()
	fg := theme.MutedForeground
	btn := ui.ButtonBase(c, label).Height(24).PadX(Space2).Gap(Space1).Shrink(0).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(theme.Hover)).
		Pressed(ui.Look{}.Background(theme.Muted)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
	if active {
		fg = theme.Primary
		btn.Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.28))
	}
	btn.Children(func() {
		ic := ui.Icon(c, icon).Size(13, 13).Color(fg).Shrink(0)
		txt := ui.Text(c, label).FontSize(theme.Metrics.FontSizeS).Color(fg)
		if active {
			txt.Weight(gfx.WeightMedium)
		} else {
			ic.StateFrom(btn).Hover(ui.Look{}.Color(theme.Foreground))
			txt.StateFrom(btn).Hover(ui.Look{}.Color(theme.Foreground))
		}
	})
	return btn
}

// editorEnhanceToolbar renders a unified compact toolbar for Format, non-destructive
// Fold/Unfold, and collapsible Find/Replace controls above a text/code body editor.
func (a *App) editorEnhanceToolbar(c ui.C, state *EditorEnhanceState, source *string, badge string, canFold bool, onFormat, onChange func()) {
	theme, l := c.Theme(), a.S.P3
	ui.Row(c).FillWidth().Height(32).PadX(Space2).Gap(Space1).Items(ui.Center).
		Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
		if badge != "" {
			ui.Text(c, badge).FontSize(10).Mono().Bold().Muted().PadX(6).
				Background(theme.Card).Border(1, theme.Border).Radius(gfx.RadiusFull).Shrink(0)
		}
		ui.Spacer(c)
		if onFormat != nil {
			if a.editorActionChip(c.Key("format"), a.S.Request.Format, icons.Braces, false).Clicked() {
				onFormat()
			}
			ui.Slot(c).Size(1, 14).Background(theme.Border).Shrink(0)
		}
		if canFold {
			foldLabel, foldIcon := l.EditorFoldAll, icons.ChevronsDownUp
			if state.Folded {
				foldLabel, foldIcon = l.EditorUnfoldAll, icons.ChevronsUpDown
			}
			if a.editorActionChip(c.Key("fold"), foldLabel, foldIcon, state.Folded).Clicked() {
				next := !state.Folded
				c.After(func() { state.Folded = next })
			}
		}
		if a.editorActionChip(c.Key("find"), l.EditorFind, icons.Search, state.FindOpen).Clicked() {
			state.FindOpen = !state.FindOpen
		}
	})
	if !state.FindOpen {
		return
	}
	matches := CountEditorMatches(*source, state.FindQuery, state.CaseSensitive)
	ui.Column(c).FillWidth().Gap(Space1+2).Pad(Space2).
		Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.TextField(c, &state.FindQuery, l.EditorFind, l.EditorFind).Height(28).Grow(1).MinWidth(0)
			ui.TextField(c, &state.ReplaceText, l.EditorReplace, l.EditorReplace).Height(28).Grow(1).MinWidth(0)
		})
		ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Checkbox(c, &state.CaseSensitive, l.EditorCase)
			ui.Text(c, fmt.Sprintf("%s: %d", l.EditorMatches, matches)).FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
			ui.Spacer(c)
			if ui.Button(c, l.EditorReplaceOne).Small().Outline().Shrink(0).Disabled(matches == 0).Clicked() {
				c.After(func() {
					next, n := ReplaceEditorMatches(*source, state.FindQuery, state.ReplaceText, state.CaseSensitive, false)
					if n > 0 {
						*source = next
						onChange()
					}
				})
			}
			if ui.Button(c, l.EditorReplaceAll).Small().Outline().Shrink(0).Disabled(matches == 0).Clicked() {
				c.After(func() {
					next, n := ReplaceEditorMatches(*source, state.FindQuery, state.ReplaceText, state.CaseSensitive, true)
					if n > 0 {
						*source = next
						onChange()
					}
				})
			}
		})
	})
}

// AttachDroppedFiles is a clean file-drop handler hook for Binary and Form-Data
// request bodies. It attaches local file paths and marks the tab dirty.
func (a *App) AttachDroppedFiles(t *Tab, paths []string) int {
	if t == nil || len(paths) == 0 {
		return 0
	}
	attached := 0
	switch t.Request.Body.Mode {
	case model.BodyBinary:
		if p := strings.TrimSpace(paths[0]); p != "" {
			t.Request.Body.FilePath = p
			t.Dirty = true
			attached = 1
		}
	case model.BodyFormData:
		for _, p := range paths {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			t.Request.Body.Form = append(t.Request.Body.Form, model.FormField{
				Key:   filepath.Base(p),
				Value: p,
				File:  true,
			})
			attached++
		}
		if attached > 0 {
			t.Dirty = true
		}
	}
	return attached
}

// requestFileDropBar renders a drop-zone / file-picker bar for file uploads.
func (a *App) requestFileDropBar(c ui.C, t *Tab) {
	theme, l := c.Theme(), a.S.P3
	dropID := ui.ID(c.Part("file-drop"))
	a.request.fileDropTarget = dropID
	borderColor := theme.Border
	bgColor := theme.Muted
	if a.request.fileDropOver {
		borderColor = theme.Primary
		bgColor = theme.Accent
	}
	ui.Row(c).FillWidth().Pad(Space2).Gap(Space2).Items(ui.Center).
		Hit(dropID, l.EditorDropHint).
		Background(bgColor).Border(1, borderColor).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Icon(c, icons.Upload).Size(Space4, Space4).Color(theme.Primary)
		ui.Text(c, l.EditorDropHint).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1)
		if ui.Button(c, l.EditorDropFiles).Icon(icons.FolderOpen).Small().Outline().Clicked() {
			c.After(func() {
				paths, err := app.OpenFiles(app.OpenFileOptions{Title: l.EditorDropFiles})
				if err == nil && len(paths) > 0 {
					if n := a.AttachDroppedFiles(t, paths); n > 0 {
						a.Toast(l.EditorFileAttached, filepath.Base(paths[0]), ui.ToastSuccess)
					}
				}
			})
		}
	})
}
