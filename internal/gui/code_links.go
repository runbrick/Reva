package gui

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	maxCodeLinks        = 5000
	codeLinkIDBase      = 1 << 20
	codeLinkMaxWrapRows = 32
)

type codeLink struct {
	line      int
	lineStart int
	start     int
	end       int
	startCol  int
	endCol    int
	url       string
}

type visibleLinkHit struct {
	id    gfx.ID
	index int
}

type codeContentMetrics struct {
	size       float32
	cellWidth  float32
	cellHeight float32
	lineHeight float32
	content    gfx.Rect
	ok         bool
}

func (v *responseCodeView) contentMetrics(d *ui.DrawContext, painted gfx.Rect) codeContentMetrics {
	if d.Canvas == nil || painted.Width <= 0 {
		return codeContentMetrics{}
	}
	theme := *d.Theme
	size := v.snapshot.FontSize
	if size <= 0 {
		size = theme.Metrics.FontSizeM
	}
	cellWidth, cellHeight := d.Canvas.MonoCellSize(size, v.snapshot.MonoFace)
	if cellWidth <= 0 || cellHeight <= 0 {
		return codeContentMetrics{}
	}
	lineHeight := max(cellHeight, float32(int(size*1.5+0.5)))
	inset := theme.Metrics.TextInsetX()
	numberLane := float32(0)
	if v.snapshot.LineNumbers {
		numberLane = float32(max(codeDecimalDigits(v.view.LineCount()), 2)+2) * cellWidth
	}
	barWidth, barHeight := float32(0), float32(0)
	if !v.snapshot.ScrollbarID.IsZero() {
		barWidth = codeViewBarSize
	}
	if !v.snapshot.Wrap && !v.snapshot.HorizontalScrollbarID.IsZero() {
		barHeight = codeViewBarSize
	}
	content := gfx.Rect{
		X:      painted.X + inset + numberLane,
		Y:      painted.Y + codeViewPadY,
		Width:  max(0, painted.Width-2*inset-numberLane-barWidth),
		Height: max(0, painted.Height-2*codeViewPadY-barHeight),
	}
	if content.Width <= 0 || content.Height <= 0 {
		return codeContentMetrics{}
	}
	return codeContentMetrics{
		size:       size,
		cellWidth:  cellWidth,
		cellHeight: cellHeight,
		lineHeight: lineHeight,
		content:    content,
		ok:         true,
	}
}

func (v *responseCodeView) setLinkLabels(labelFmt, hint string) {
	if v.linkFmt == labelFmt && v.linkHint == hint {
		return
	}
	v.linkFmt, v.linkHint = labelFmt, hint
	clear(v.linkLabels)
}

func (v *responseCodeView) linkLabel(index int) string {
	if index < 0 || index >= len(v.links) {
		return ""
	}
	if v.linkLabels[index] == "" {
		pattern := v.linkFmt
		if pattern == "" {
			pattern = "Open in new request: %s"
		}
		v.linkLabels[index] = fmt.Sprintf(pattern, v.links[index].url)
	}
	return v.linkLabels[index]
}

func (v *responseCodeView) installLinks(value string, isJSON, isXML bool) {
	v.visibleLinks = v.visibleLinks[:0]
	v.hasPendingLink = false
	if v.onOpenLink == nil {
		v.links = nil
		v.linkLabels = nil
		return
	}
	v.links = extractCodeLinks(value, isJSON, isXML)
	if len(v.links) == 0 {
		v.linkLabels = nil
		return
	}
	v.linkLabels = make([]string, len(v.links))
}

func (v *responseCodeView) visibleLinkIndex(target gfx.ID) (int, bool) {
	if target.IsZero() {
		return -1, false
	}
	for _, hit := range v.visibleLinks {
		if hit.id == target {
			return hit.index, true
		}
	}
	return -1, false
}

func (v *responseCodeView) paintLinks(d *ui.DrawContext, painted gfx.Rect) {
	v.visibleLinks = v.visibleLinks[:0]
	if len(v.links) == 0 || v.onOpenLink == nil {
		return
	}
	m := v.contentMetrics(d, painted)
	if !m.ok {
		return
	}
	theme := *d.Theme
	firstLine, lastLine := v.view.VisibleLines()
	startIdx := sort.Search(len(v.links), func(i int) bool { return v.links[i].line >= firstLine })
	folded := v.snapshot.FoldedLines
	foldedIdx := 0
	if startIdx < len(v.links) && len(folded) > 0 {
		line := v.links[startIdx].line
		foldedIdx = sort.Search(len(folded), func(i int) bool { return folded[i].LastLine >= line })
	}

	parts := v.input.Parts()
	hoveredID := d.Canvas.Hovered()
	underlineColor := theme.Primary.WithAlpha(0.5)
	hoverBg := theme.Primary.WithAlpha(0.11)
	hoverUnderline := theme.Primary

	d.Canvas.Clip(m.content)
	var segBuf [codeLinkMaxWrapRows]gfx.Rect
	for i := startIdx; i < len(v.links); i++ {
		link := v.links[i]
		if link.line > lastLine {
			break
		}
		for foldedIdx < len(folded) && folded[foldedIdx].LastLine < link.line {
			foldedIdx++
		}
		if foldedIdx < len(folded) && folded[foldedIdx].Header < link.line && link.line <= folded[foldedIdx].LastLine {
			continue
		}

		segCount := 0
		if !v.snapshot.Wrap {
			yRel, ok := v.view.YAtOffset(link.lineStart)
			if !ok {
				continue
			}
			screenY := m.content.Y + yRel - v.view.ScrollY()
			if screenY+m.lineHeight <= m.content.Y || screenY >= m.content.Y+m.content.Height {
				continue
			}
			x0 := m.content.X - v.view.ScrollX() + float32(link.startCol)*m.cellWidth
			x1 := m.content.X - v.view.ScrollX() + float32(link.endCol)*m.cellWidth
			rect := rectIntersect(gfx.Rect{X: x0, Y: screenY, Width: x1 - x0, Height: m.lineHeight}, m.content)
			if rect.Width >= 4 && rect.Height >= 4 {
				segBuf[0] = rect
				segCount = 1
			}
		} else {
			startY, ok1 := v.view.YAtOffset(link.start)
			endY, ok2 := v.view.YAtOffset(max(link.start, link.end-1))
			if !ok1 || !ok2 {
				continue
			}
			firstRow := int(startY / m.lineHeight)
			lastRow := int(endY / m.lineHeight)
			for rowIdx := firstRow; rowIdx <= lastRow && segCount < codeLinkMaxWrapRows; rowIdx++ {
				rowTop := float32(rowIdx) * m.lineHeight
				screenY := m.content.Y + rowTop - v.view.ScrollY()
				if screenY+m.lineHeight <= m.content.Y || screenY >= m.content.Y+m.content.Height {
					continue
				}
				rowStart, ok := v.view.OffsetAtY(rowTop)
				if !ok || rowStart > link.end {
					continue
				}
				segStart := max(link.start, rowStart)
				segEnd := link.end
				if rowIdx < lastRow {
					if nextStart, ok := v.view.OffsetAtY(rowTop + m.lineHeight); ok && nextStart > segStart && nextStart < segEnd {
						segEnd = nextStart
					}
				}
				if segEnd <= segStart {
					continue
				}
				col0 := codeLineCells(v.snapshot.Value[rowStart:segStart])
				col1 := codeLineCells(v.snapshot.Value[rowStart:segEnd])
				rect := rectIntersect(gfx.Rect{
					X:      m.content.X + float32(col0)*m.cellWidth,
					Y:      screenY,
					Width:  float32(col1-col0) * m.cellWidth,
					Height: m.lineHeight,
				}, m.content)
				if rect.Width >= 4 && rect.Height >= 4 {
					segBuf[segCount] = rect
					segCount++
				}
			}
		}
		if segCount == 0 {
			continue
		}

		hovered := false
		if !hoveredID.IsZero() {
			for s := range segCount {
				if parts.At(codeLinkIDBase+i*codeLinkMaxWrapRows+s) == hoveredID {
					hovered = true
					break
				}
			}
		}

		label := v.linkLabel(i)
		for s := range segCount {
			rect := segBuf[s]
			underlineY := min(rect.Y+rect.Height-1, rect.Y+(m.lineHeight+m.cellHeight)/2-1)
			if hovered {
				d.Canvas.Rounded(rect, 2, hoverBg)
				d.Canvas.Fill(gfx.Rect{X: rect.X, Y: underlineY, Width: rect.Width, Height: 1.5}, hoverUnderline)
			} else {
				d.Canvas.Fill(gfx.Rect{X: rect.X, Y: underlineY, Width: rect.Width, Height: 1}, underlineColor)
			}
			hitID := parts.At(codeLinkIDBase + i*codeLinkMaxWrapRows + s)
			if !hitID.IsZero() {
				v.visibleLinks = append(v.visibleLinks, visibleLinkHit{id: hitID, index: i})
				d.Canvas.HitWithOptions(hitID, rect, label, gfx.HitOptions{
					Role:   gfx.RoleLink,
					Cursor: gfx.PointerCursorHand,
					Hint:   v.linkHint,
				})
			}
		}
	}
	d.Canvas.Unclip()
}

// extractCodeLinks finds clickable http:// and https:// URLs in value without
// modifying the displayed text. JSON escaped slashes ("\/") and XML "&amp;"
// entities are decoded into each link's target URL.
func extractCodeLinks(value string, isJSON, isXML bool) []codeLink {
	if value == "" {
		return nil
	}
	var links []codeLink
	line := 0
	for lineStart := 0; lineStart < len(value) && len(links) < maxCodeLinks; {
		lineEnd := lineStart
		for lineEnd < len(value) && value[lineEnd] != '\n' {
			lineEnd++
		}
		textEnd := lineEnd
		if textEnd > lineStart && value[textEnd-1] == '\r' {
			textEnd--
		}
		lineText := value[lineStart:textEnd]
		if strings.Contains(lineText, "://") || (isJSON && strings.Contains(lineText, `:\/\/`)) {
			links = scanLineCodeLinks(links, line, lineStart, lineText, isJSON, isXML)
		}
		line++
		if lineEnd < len(value) {
			lineStart = lineEnd + 1
		} else {
			break
		}
	}
	return links
}

func scanLineCodeLinks(dst []codeLink, line, lineStart int, lineText string, isJSON, isXML bool) []codeLink {
	for i := 0; i < len(lineText) && len(dst) < maxCodeLinks; {
		schemeLen := matchURLScheme(lineText[i:], isJSON)
		if schemeLen == 0 {
			i++
			continue
		}
		if i > 0 && isSchemeWordChar(lineText[i-1]) {
			i++
			continue
		}
		end := scanURLSpanEnd(lineText, i, schemeLen, isJSON, isXML)
		wholeQuoted := i > 0 && lineText[i-1] == '"' && end < len(lineText) && lineText[end] == '"'
		if !wholeQuoted {
			end = trimTrailingURLPunct(lineText, i, end)
		}
		if end <= i+schemeLen {
			i += schemeLen
			continue
		}
		raw := lineText[i:end]
		target := decodeLinkTarget(raw, isJSON, isXML)
		if isClickableHTTPURL(target) {
			dst = append(dst, codeLink{
				line:      line,
				lineStart: lineStart,
				start:     lineStart + i,
				end:       lineStart + end,
				startCol:  codeLineCells(lineText[:i]),
				endCol:    codeLineCells(lineText[:end]),
				url:       target,
			})
		}
		i = end
	}
	return dst
}

func matchURLScheme(s string, isJSON bool) int {
	if len(s) < 7 {
		return 0
	}
	if !((s[0] == 'h' || s[0] == 'H') &&
		(s[1] == 't' || s[1] == 'T') &&
		(s[2] == 't' || s[2] == 'T') &&
		(s[3] == 'p' || s[3] == 'P')) {
		return 0
	}
	pos := 4
	if pos < len(s) && (s[pos] == 's' || s[pos] == 'S') {
		pos++
	}
	if strings.HasPrefix(s[pos:], "://") {
		return pos + 3
	}
	if isJSON && strings.HasPrefix(s[pos:], `:\/\/`) {
		return pos + 5
	}
	return 0
}

func isSchemeWordChar(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_'
}

func scanURLSpanEnd(line string, start, schemeLen int, isJSON, isXML bool) int {
	i := start + schemeLen
	for i < len(line) {
		c := line[i]
		if c <= 0x20 || c == 0x7f {
			break
		}
		switch c {
		case '"', '\'', '<', '>', '`', '{', '}', '|', '^':
			return i
		case '\\':
			if !isJSON {
				return i
			}
			if i+1 < len(line) && line[i+1] == '/' {
				i += 2
				continue
			}
			if i+5 < len(line) && line[i+1] == 'u' {
				if r, ok := parseHexRune4(line[i+2 : i+6]); ok && isAllowedDecodedURLRune(r) {
					i += 6
					continue
				}
			}
			return i
		case '&':
			if isXML {
				rest := line[i:]
				if strings.HasPrefix(rest, "&quot;") || strings.HasPrefix(rest, "&apos;") ||
					strings.HasPrefix(rest, "&lt;") || strings.HasPrefix(rest, "&gt;") {
					return i
				}
			}
		}
		i++
	}
	return i
}

func trimTrailingURLPunct(line string, start, end int) int {
	for end > start {
		c := line[end-1]
		switch c {
		case '.', ',', ';':
			end--
		case ')':
			if strings.Count(line[start:end], ")") > strings.Count(line[start:end], "(") {
				end--
				continue
			}
			return end
		case ']':
			if strings.Count(line[start:end], "]") > strings.Count(line[start:end], "[") {
				end--
				continue
			}
			return end
		default:
			return end
		}
	}
	return end
}

func decodeLinkTarget(raw string, isJSON, isXML bool) string {
	out := raw
	if isJSON && strings.ContainsRune(out, '\\') {
		var b strings.Builder
		b.Grow(len(out))
		for i := 0; i < len(out); {
			if out[i] == '\\' && i+1 < len(out) {
				if out[i+1] == '/' {
					b.WriteByte('/')
					i += 2
					continue
				}
				if out[i+1] == 'u' && i+5 < len(out) {
					if r, ok := parseHexRune4(out[i+2 : i+6]); ok {
						b.WriteRune(r)
						i += 6
						continue
					}
				}
			}
			b.WriteByte(out[i])
			i++
		}
		out = b.String()
	}
	if isXML && strings.Contains(out, "&amp;") {
		out = strings.ReplaceAll(out, "&amp;", "&")
	}
	return out
}

func parseHexRune4(s string) (rune, bool) {
	if len(s) != 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, false
	}
	r := rune(v)
	if !utf8.ValidRune(r) {
		return 0, false
	}
	return r, true
}

func isAllowedDecodedURLRune(r rune) bool {
	if r <= 0x20 || r == 0x7f {
		return false
	}
	switch r {
	case '"', '\'', '<', '>', '`', '{', '}', '|', '^', '\\':
		return false
	}
	return true
}

func isClickableHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		return false
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	return u.Hostname() != ""
}
