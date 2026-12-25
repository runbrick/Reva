package gui

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func TestEditorFindNavigationAndReplace(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: "[\"one\",\"ONE\",\"ones\"]"}
	h.click(h.App.S.Request.Body)
	l := h.App.S.P3
	h.click(l.EditorFind)
	h.pump()
	authMust(t, h.D.Type("one"))
	state := h.App.requestTab(tab)
	check := func(start int, count string) {
		t.Helper()
		h.pump()
		got := state.jsonBody.native.Editor.Selection()
		if got != (text.Range{Start: start, End: start + 3}) || !h.shows(count) {
			t.Fatalf("selection %v, count %s, want %d %s", got, state.editorEnhance.count, start, count)
		}
	}
	check(2, "1/3")
	authMust(t, h.D.Key(gfx.KeyEnter, gfx.ModifierShift))
	check(14, "3/3")
	authMust(t, h.D.Key(gfx.KeyEnter, 0))
	check(2, "1/3")
	h.click(l.EditorWholeWord)
	check(2, "1/2")
	h.click(l.EditorCase)
	check(2, "1/1")
	h.click(l.EditorCase)
	h.click(l.EditorNext)
	check(8, "2/2")
	h.click(l.EditorPrevious)
	check(2, "1/2")
	h.click(l.EditorPrevious)
	check(8, "2/2")
	if tab.Dirty {
		t.Fatal("navigation marked body dirty")
	}
	h.typeInto(l.EditorReplace, "two")
	h.click(l.EditorReplaceOne)
	check(2, "1/1")
	if !tab.Dirty || tab.Request.Body.Text != "[\"one\",\"two\",\"ones\"]" {
		t.Fatal(tab.Request.Body.Text)
	}
}

func TestScriptFindRegexAndIsolation(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.TestScript = "id1 + id2"
	tab.Request.PreScript = "id3"
	h.click(h.App.S.Request.Scripts)
	h.click(h.App.S.Scripts.Tests)
	l := h.App.S.P3
	h.click(l.EditorFind)
	h.typeInto(l.EditorQuery, "id[")
	h.click(l.EditorRegex)
	h.pump()
	if !h.shows(l.EditorInvalidRegex) {
		t.Fatal("missing regex error")
	}
	h.typeInto(l.EditorQuery, "0-9]")
	h.click(l.EditorNext)
	st := h.App.scriptTab(tab)
	if got := st.testEditor.editor.Selection(); got != (text.Range{Start: 6, End: 9}) {
		t.Fatal(got, st.testFind.FindQuery)
	}
	h.typeInto(l.EditorReplace, "value")
	h.click(l.EditorReplaceAll)
	h.pump()
	if tab.Request.TestScript != "value + value" || tab.Request.PreScript != "id3" || !tab.Dirty {
		t.Fatal(tab.Request.TestScript)
	}
	h.click(h.App.S.Scripts.PreRequest)
	if st.preFind.FindOpen || st.preFind.FindQuery != "" {
		t.Fatal("shared search state")
	}
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	authMust(t, h.D.Chord(ui.Primary, "f"))
	h.pump()
	authMust(t, h.D.Type("id"))
	if !st.preFind.FindOpen || st.preFind.FindQuery != "id" {
		t.Fatal("find shortcut did not focus pre-request search")
	}
	authMust(t, h.D.Key(gfx.KeyEscape, 0))
	if st.preFind.FindOpen {
		t.Fatal("Escape did not close search")
	}
}

func TestEditorFindRawUnicode(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.Body = model.Body{Mode: model.BodyRaw, Text: "用户名 用户 用户_1 用户"}
	h.click(h.App.S.Request.Body)
	l := h.App.S.P3
	h.click(l.EditorFind)
	h.typeInto(l.EditorQuery, "用户")
	h.click(l.EditorWholeWord)
	h.click(l.EditorPrevious)
	h.pump()
	s := &h.App.requestTab(tab).editorEnhance
	if s.pending || !h.shows("2/2") {
		t.Fatalf("raw match not revealed, pending=%v count=%s", s.pending, s.count)
	}
	h.typeInto(l.EditorReplace, "$1")
	h.click(l.EditorReplaceOne)
	if tab.Request.Body.Text != "用户名 用户 用户_1 $1" {
		t.Fatal(tab.Request.Body.Text)
	}
}

func BenchmarkEditorFindPaint(b *testing.B) {
	a, _ := authBenchmarkApp(b)
	tab := a.Active()
	tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: "[1,2,1]"}
	st := a.requestTab(tab)
	st.editorEnhance.FindOpen = true
	st.editorEnhance.FindQuery = "1"
	authBenchmarkPaint(b, a, func() { a.requestBodySection(tab, st) }, 800, 400)
}
