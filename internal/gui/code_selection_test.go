package gui

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
)

func TestCodeWordSpanBoundaries(t *testing.T) {
	line := "var accessKey = pm.environment.get(\"secret_key\"); // $timestamp\nvar next = 2;"
	cases := []struct {
		name   string
		substr string
		want   string
	}{
		{"camelCase variable", "cessKey", "accessKey"},
		{"snake_case inside quotes", "ret_key", "secret_key"},
		{"dollar identifier", "timestamp", "$timestamp"},
		{"object member", "viron", "environment"},
		{"spaces stay on same line", "  ", " "},
		{"second line identifier", "next", "next"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idx := strings.Index(line, tc.substr)
			if idx < 0 {
				// Use single space after var for the whitespace check.
				idx = strings.Index(line, " ")
			}
			start, end := codeWordSpan(line, idx)
			got := line[start:end]
			if got != tc.want {
				t.Fatalf("codeWordSpan(%q at %d) = %q, want %q", line, idx, got, tc.want)
			}
		})
	}
	// Blank line must stay empty and never cross newlines.
	blank := "a\n\nb"
	if s, e := codeWordSpan(blank, 2); s != 2 || e != 2 {
		t.Fatalf("blank line span = (%d, %d), want (2, 2)", s, e)
	}
	// Trailing whitespace before newline must not include '\n'.
	trailing := "var a   \n  var b"
	if s, e := codeWordSpan(trailing, 6); trailing[s:e] != "   " {
		t.Fatalf("trailing spaces span = %q, want %q", trailing[s:e], "   ")
	}
}

func TestScriptEditorDoubleAndTripleClickSelectsWordAndLine(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.PreScript = "var accessKey = pm.environment.get(\"accessKey\");\nvar secondLine = 42;"
	h.click(h.App.S.Request.Scripts)

	var editorHit gfx.Hit
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Scripts.PreRequest && hit.Bounds.Height > 80 {
			editorHit = hit
			break
		}
	}
	if editorHit.Bounds.Width == 0 {
		t.Fatal("script editor hit not found")
	}

	v := &h.App.scriptTab(tab).preEditor
	// Find a point inside "accessKey" on line 1 using the painted label bounds.
	var lineBounds gfx.Rect
	var lineValue string
	for _, l := range h.D.Snapshot().Labels {
		if strings.Contains(l.Value, "accessKey") && l.Bounds.Y >= editorHit.Bounds.Y {
			lineBounds, lineValue = l.Bounds, l.Value
			break
		}
	}
	if lineBounds.Width == 0 {
		t.Fatal("painted script line not found")
	}
	cellW := lineBounds.Width / float32(len(lineValue))
	wordX := lineBounds.X + cellW*7 // middle of "accessKey" (indices 4..12)
	wordY := lineBounds.Y + lineBounds.Height/2

	if err := h.D.DoubleClick(wordX, wordY); err != nil {
		t.Fatal(err)
	}
	sel := v.editor.Selection()
	got := v.editor.String()[v.editor.ByteOffset(sel.Start):v.editor.ByteOffset(sel.End)]
	if got != "accessKey" {
		t.Fatalf("double-click selected %q, want %q", got, "accessKey")
	}

	// Triple-click selects the entire first line including trailing newline.
	if err := h.D.ClickCount(wordX, wordY, 3); err != nil {
		t.Fatal(err)
	}
	sel = v.editor.Selection()
	got = v.editor.String()[v.editor.ByteOffset(sel.Start):v.editor.ByteOffset(sel.End)]
	wantLine := "var accessKey = pm.environment.get(\"accessKey\");\n"
	if got != wantLine {
		t.Fatalf("triple-click selected %q, want %q", got, wantLine)
	}

	// Double-click + drag extends selection by whole words.
	if err := h.D.PressCount(wordX, wordY, gfx.PointerButtonPrimary, 2); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Move(lineBounds.X+cellW*24, wordY); err != nil { // inside "environment"
		t.Fatal(err)
	}
	if err := h.D.ReleaseCount(lineBounds.X+cellW*24, wordY, gfx.PointerButtonPrimary, 2); err != nil {
		t.Fatal(err)
	}
	sel = v.editor.Selection()
	got = v.editor.String()[v.editor.ByteOffset(sel.Start):v.editor.ByteOffset(sel.End)]
	if got != "accessKey = pm.environment" {
		t.Fatalf("double-click drag selected %q, want %q", got, "accessKey = pm.environment")
	}
}

func TestRequestJSONAndResponseEditorsDoubleClickSelectsToken(t *testing.T) {
	t.Run("request json editor", func(t *testing.T) {
		h := newHarness(t)
		tab := h.App.Active()
		tab.Request.Body = model.Body{
			Mode: model.BodyJSON,
			Text: "{\n  \"accessKey\": \"{{baseUrl}}\"\n}",
		}
		h.click(h.App.S.Request.Body)
		var lineBounds gfx.Rect
		var lineValue string
		for _, l := range h.D.Snapshot().Labels {
			if strings.Contains(l.Value, "accessKey") {
				lineBounds, lineValue = l.Bounds, l.Value
				break
			}
		}
		if lineBounds.Width == 0 {
			t.Fatal("JSON line label not found")
		}
		cellW := lineBounds.Width / float32(len(lineValue))
		x := lineBounds.X + cellW*6 // inside "accessKey"
		y := lineBounds.Y + lineBounds.Height/2
		if err := h.D.DoubleClick(x, y); err != nil {
			t.Fatal(err)
		}
		doc := h.App.requestTab(tab).jsonBody.native.Editor
		sel := doc.Selection()
		got := doc.String()[doc.ByteOffset(sel.Start):doc.ByteOffset(sel.End)]
		if got != "accessKey" {
			t.Fatalf("JSON editor double-click selected %q, want %q", got, "accessKey")
		}
	})

	t.Run("response code viewer", func(t *testing.T) {
		h := newHarness(t)
		tab := h.App.Active()
		tab.Response = &model.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Headers:    []model.KV{{Key: "Content-Type", Value: "application/json"}},
			Body:       []byte(`{"sessionToken":"abc_123"}`),
		}
		repaintTabs(t, h)
		var lineBounds gfx.Rect
		var lineValue string
		for _, l := range h.D.Snapshot().Labels {
			if strings.Contains(l.Value, "sessionToken") {
				lineBounds, lineValue = l.Bounds, l.Value
				break
			}
		}
		if lineBounds.Width == 0 {
			t.Fatal("response JSON line label not found")
		}
		cellW := lineBounds.Width / float32(len(lineValue))
		idx := strings.Index(lineValue, "sessionToken")
		x := lineBounds.X + cellW*float32(idx+4)
		y := lineBounds.Y + lineBounds.Height/2
		if err := h.D.DoubleClick(x, y); err != nil {
			t.Fatal(err)
		}
		view := h.App.response.views[tab.ID]
		if got := view.code.selectedText(); got != "sessionToken" {
			t.Fatalf("response viewer double-click selected %q, want %q", got, "sessionToken")
		}
	})
}
