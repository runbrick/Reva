package gui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
	"github.com/runbrick/reva/internal/script"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestScriptPassesAfterSend(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.URL = "https://example.test"
	tab.Request.TestScript = `pm.test("ok", function(){ pm.response.to.have.status(200); }); console.log("response log");`
	h.pump()
	h.click("Send")
	h.waitFor("script result", func() bool { return tab.Response != nil })
	if len(tab.Tests) != 1 || !tab.Tests[0].Passed || tab.Tests[0].Name != "ok" {
		t.Fatalf("results = %+v", tab.Tests)
	}
	h.click(fmt.Sprintf(h.App.S.Response.TestsCount, len(tab.Tests)))
	if !h.shows("ok") || !h.shows("1/1") || !h.shows("response log") {
		t.Fatal("missing passing result, summary or console log")
	}
}

func TestPreScriptHeaderReachesRequestService(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.URL = "https://example.test/{{path}}"
	tab.Request.Headers = []model.KV{{Key: "X-Token", Value: "old"}}
	tab.Request.PreScript = `
		const header = {key: "x-token", value: "fresh"};
		let path = "sen";
		const finish = value => value + "t";
		path = finish(path);
		pm.request.headers.upsert(header);
		pm.variables.set("path", ` + "`${path}`" + `);
		`
	tab.Request.TestScript = `pm.test("sent context", () => {
		pm.expect(pm.variables.get("path")).to.equal("sent");
		pm.expect(pm.request.url).to.equal("https://example.test/sent");
	});`
	received := make(chan model.Request, 1)
	h.Svc.Requests.(*fake.Requests).Fn = func(_ context.Context, req model.Request) (model.Response, error) {
		received <- req
		return model.Response{StatusCode: 200, Status: "200 OK"}, nil
	}
	h.pump()
	h.click("Send")
	h.waitFor("scripted send", func() bool { return tab.Response != nil })
	got := <-received
	if len(got.Headers) != 1 || got.Headers[0].Value != "fresh" || got.URL != "https://example.test/sent" {
		t.Fatalf("sent = %+v", got)
	}
	if tab.Request.Headers[0].Value != "old" || tab.Request.URL != "https://example.test/{{path}}" {
		t.Fatal("pre-script changed saved request")
	}
	if len(tab.Tests) != 1 || !tab.Tests[0].Passed {
		t.Fatalf("sent context results = %+v", tab.Tests)
	}
}

func TestPreScriptErrorAndConsoleSurviveSendReset(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.PreScript = `console.log("pre log"); throw new Error("pre failed");`
	tab.Request.TestScript = `pm.test("response ok", function() { pm.expect(pm.response.code).to.equal(200); }); console.log("test log");`
	h.pump()
	h.click("Send")
	h.waitFor("pre error", func() bool { return !tab.Sending })
	if tab.Response != nil || len(h.Svc.History.List()) != 0 || len(tab.Tests) != 1 || tab.Tests[0].Name != h.App.S.Scripts.PreScriptError || tab.Tests[0].Passed || !strings.Contains(tab.Tests[0].Error, "pre failed") {
		t.Fatalf("results = %+v", tab.Tests)
	}
	if !h.shows("pre log") || h.shows("test log") || !h.shows("pre failed") || !h.shows("0/1") {
		t.Fatal("missing pre-script diagnostics or response tests ran after abort")
	}
	// Multiple syntax errors must all render cleanly without collapsing or clipping.
	tab.Request.PreScript = "return 1;\nreturn 2;\n"
	h.click("Send")
	h.waitFor("multi syntax error", func() bool {
		return !tab.Sending && len(tab.Tests) > 0 && strings.Contains(tab.Tests[0].Error, "Line 2:")
	})
	if !h.shows("return 1;") || !h.shows("return 2;") || !h.shows("Line 1:") || !h.shows("Line 2:") {
		t.Fatalf("multi-line syntax errors were not rendered in UI: %+v", tab.Tests)
	}
	// A later send with no scripts must clear diagnostics from the previous run.
	tab.Request.PreScript, tab.Request.TestScript = "", ""
	h.click("Send")
	h.waitFor("second send", func() bool { return tab.Response != nil })
	if len(tab.Tests) != 0 || len(h.App.scriptTab(tab).logs) != 0 {
		t.Fatal("stale results or logs after second send")
	}
}

func TestScriptStateIsPerTabAndExceptionsBecomeFailures(t *testing.T) {
	h := newHarness(t)
	first := h.App.Active()
	first.Request.PreScript = `console.log("first log"); throw new Error("first failure");`
	h.App.Send(first)
	if err := h.D.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	h.waitFor("first tab result", func() bool { return !first.Sending })
	second := h.App.NewTab()
	second.Request.TestScript = `throw new Error("second failure");`
	h.App.Send(second)
	if err := h.D.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	h.waitFor("both tab results", func() bool { return !first.Sending && second.Response != nil })
	if len(first.Tests) != 1 || !strings.Contains(first.Tests[0].Error, "first failure") {
		t.Fatalf("first = %+v", first.Tests)
	}
	if len(second.Tests) != 1 || second.Tests[0].Name != h.App.S.Scripts.TestScriptError || !strings.Contains(second.Tests[0].Error, "second failure") {
		t.Fatalf("second = %+v", second.Tests)
	}
	if len(h.App.scriptTab(second).logs) != 0 {
		t.Fatal("logs leaked between tabs")
	}
}

func TestScriptEditorsAndSnippetsMarkDirty(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	// The stage button and editor share a label. Select the taller editor.
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Scripts.PreRequest && hit.Bounds.Height > 80 {
			if err := h.D.Click(hit.Bounds.X+16, hit.Bounds.Y+16); err != nil {
				t.Fatal(err)
			}
			if err := h.D.Type(`console.log("edited");`); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if !tab.Dirty || !strings.Contains(tab.Request.PreScript, "edited") {
		t.Fatal("pre-request editor did not mark dirty")
	}
	tab.Dirty = false
	h.click(h.App.S.Scripts.Snippets)
	h.click(h.App.S.Scripts.StatusSnippetLabel)
	if !tab.Dirty || !strings.Contains(tab.Request.TestScript, "pm.response.to.have.status(200)") || !h.App.scriptTab(tab).testsEditor {
		t.Fatalf("snippet not inserted in tests: %+v", tab.Request)
	}
	h.click(h.App.S.Scripts.Snippets)
	h.click(h.App.S.Scripts.TimeSnippetLabel)
	h.click(h.App.S.Scripts.Snippets)
	h.click(h.App.S.Scripts.VariableSnippetLabel)
	if !strings.Contains(tab.Request.TestScript, ".to.be.below(500)") || !strings.Contains(tab.Request.TestScript, "pm.response.json().token") {
		t.Fatalf("missing snippets: %s", tab.Request.TestScript)
	}
}

func focusScriptEditor(t *testing.T, h *harness, label string) {
	t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label && hit.Bounds.Height > 80 {
			if err := h.D.Click(hit.Bounds.X+60, hit.Bounds.Y+20); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("missing script editor %q", label)
}

func TestScriptCodeEditorEditingAndIndependentState(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("var count = 42;"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Type("pm.variables.set('count', count);"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tab.Request.PreScript, "\n    pm.variables") || !tab.Dirty {
		t.Fatalf("script editing or dirty flag failed: %q", tab.Request.PreScript)
	}
	if err := h.D.Type("\nconsole.log(count);"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tab.Request.PreScript, "\nconsole.log(count);") {
		t.Fatalf("multiline input was flattened: %q", tab.Request.PreScript)
	}
	if _, err := h.D.ShortcutChord(ui.Primary, 'z'); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tab.Request.PreScript, "console.log") {
		t.Fatal("undo did not update the saved script")
	}
	h.click(h.App.S.Scripts.Tests)
	focusScriptEditor(t, h, h.App.S.Scripts.Tests)
	if err := h.D.Type("pm.test('ok', function() {});"); err != nil {
		t.Fatal(err)
	}
	if tab.Request.TestScript == "" || strings.Contains(tab.Request.PreScript, "pm.test") {
		t.Fatal("pre-request and test editors share content")
	}
	h.click(h.App.S.Scripts.PreRequest)
	if !strings.HasPrefix(tab.Request.PreScript, "var count = 42;") {
		t.Fatal("switching scripts lost edits")
	}
}

func TestScriptCodeEditorLineNumbersAndSyntaxInThemes(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.PreScript = "var count = 42; // note\n/* across\nlines */ pm.variables.set('x', true);"
	h.click(h.App.S.Request.Scripts)
	for _, mode := range []string{"light", "dark"} {
		h.App.ApplySettings(model.Settings{Language: "en", Theme: mode})
		if err := h.D.Resize(1280, 800); err != nil {
			t.Fatal(err)
		}
		v := &h.App.scriptTab(tab).preEditor
		if !v.snapshot.LineNumbers || v.view.LineCount() != 3 {
			t.Fatalf("%s: line numbers missing: %d", mode, v.view.LineCount())
		}
		if !h.shows("1") || !h.shows("2") || !h.shows("3") {
			t.Fatalf("%s: line number labels missing", mode)
		}
		for _, want := range []gfx.Color{h.App.palette.CodeLiteral, h.App.palette.CodeNumber, h.App.palette.CodeString, h.App.palette.CodeLineNo, h.App.palette.CodeKey} {
			found := false
			for _, label := range h.D.Snapshot().Labels {
				for _, run := range label.Runs {
					found = found || run.Color == want
				}
			}
			if !found {
				t.Errorf("%s: syntax color %+v not painted", mode, want)
			}
		}
	}
}

func TestScriptCodeEditorClipboardPreservesNewlines(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	h.D.SetClipboard("var first = 1;\nvar second = 2;")
	if _, err := h.D.ShortcutChord(ui.Primary, 'v'); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != h.D.Clipboard() {
		t.Fatalf("paste changed line breaks: %q", tab.Request.PreScript)
	}
	if _, err := h.D.ShortcutChord(ui.Primary, 'a'); err != nil {
		t.Fatal(err)
	}
	h.D.SetClipboard("")
	if _, err := h.D.ShortcutChord(ui.Primary, 'c'); err != nil {
		t.Fatal(err)
	}
	if h.D.Clipboard() != tab.Request.PreScript {
		t.Fatalf("copied %q, want %q", h.D.Clipboard(), tab.Request.PreScript)
	}
}

func TestScriptCodeEditorScrollsLongScripts(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.PreScript = strings.Repeat("console.log('line');\n", 200)
	h.click(h.App.S.Request.Scripts)
	v := &h.App.scriptTab(tab).preEditor
	if v.view.LineCount() != 201 {
		t.Fatalf("line count = %d", v.view.LineCount())
	}
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Scripts.PreRequest && hit.Bounds.Height > 80 {
			if err := h.D.Scroll(gfx.ScrollEvent{X: hit.Bounds.X + 100, Y: hit.Bounds.Y + 30, DeltaY: 320, Precise: true}); err != nil {
				t.Fatal(err)
			}
			if v.view.ScrollY() <= 0 {
				t.Fatal("editor did not scroll")
			}
			return
		}
	}
	t.Fatal("script editor hit not found")
}

func TestScriptCompletionKeyboardAndContext(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("pm.re"); err != nil {
		t.Fatal(err)
	}
	v := &h.App.scriptTab(tab).preEditor
	if len(v.completions) != 1 || v.completions[0].name != "request" || !h.shows("request") {
		t.Fatalf("expected request suggestion, got %+v", v.completions)
	}
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != "pm.request" {
		t.Fatalf("Enter did not accept completion: %q", tab.Request.PreScript)
	}
	if err := h.D.Type(".hea"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != "pm.request.headers" {
		t.Fatalf("Tab did not accept member completion: %q", tab.Request.PreScript)
	}
	if err := h.D.Type(".up"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != "pm.request.headers.upsert()" || v.editor.Caret() != len([]rune(tab.Request.PreScript))-1 {
		t.Fatalf("call completion or caret failed: %q at %d", tab.Request.PreScript, v.editor.Caret())
	}
	h.click(h.App.S.Scripts.Tests)
	focusScriptEditor(t, h, h.App.S.Scripts.Tests)
	if err := h.D.Type("pm.res"); err != nil {
		t.Fatal(err)
	}
	if got := h.App.scriptTab(tab).testEditor.completions; len(got) != 1 || got[0].name != "response" {
		t.Fatalf("test script response suggestion = %+v", got)
	}
}

func TestScriptCompletionClickAndIgnoreStrings(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("pm."); err != nil {
		t.Fatal(err)
	}
	h.click("variables")
	if tab.Request.PreScript != "pm.variables" {
		t.Fatalf("click did not insert completion: %q", tab.Request.PreScript)
	}
	if err := h.D.Type(".get"); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != "pm.variables.get" {
		t.Fatalf("click did not restore editor focus: %q", tab.Request.PreScript)
	}
	if err := h.D.Type("('pm.re"); err != nil {
		t.Fatal(err)
	}
	if got := h.App.scriptTab(tab).preEditor.completions; len(got) != 0 {
		t.Fatalf("suggestions inside string: %+v", got)
	}
}

func TestScriptCompletionDateAndSubrequest(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("await pm.sendR"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != "await pm.sendRequest()" {
		t.Fatalf("subrequest completion = %q", tab.Request.PreScript)
	}
	h.click(h.App.S.Scripts.Tests)
	focusScriptEditor(t, h, h.App.S.Scripts.Tests)
	if err := h.D.Type("moment.ut"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.TestScript != "moment.utc()" {
		t.Fatalf("date completion = %q", tab.Request.TestScript)
	}
}

func TestScriptCompletionNavigationAndDismiss(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("pm."); err != nil {
		t.Fatal(err)
	}
	v := &h.App.scriptTab(tab).preEditor
	if err := h.D.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != "pm.variables" {
		t.Fatalf("arrow selection inserted %q", tab.Request.PreScript)
	}
	if err := h.D.Type(".s"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if !v.dismissed {
		t.Fatal("Escape did not dismiss suggestions")
	}
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(tab.Request.PreScript, ".s\n") {
		t.Fatalf("Enter accepted a dismissed suggestion: %q", tab.Request.PreScript)
	}
	if err := h.D.Type("Math.fl"); err != nil {
		t.Fatal(err)
	}
	if got := v.completions; len(got) != 1 || got[0].name != "floor" {
		t.Fatalf("ES5 builtin suggestions did not reopen: %+v", got)
	}
}

func TestScriptCompletionPaintsOpaqueAboveCode(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.PreScript = "pm.\nvar underlying = 7;\nvar another = 9;"
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.SelectText(3, 3); err != nil {
		t.Fatal(err)
	}
	v := &h.App.scriptTab(tab).preEditor
	if len(v.completions) == 0 || v.popup.Width == 0 {
		t.Fatalf("completion popup missing: %+v", v.popup)
	}
	snapshot := h.D.Snapshot()
	backgroundLayer := uint16(0)
	for _, primitive := range snapshot.Primitives {
		if primitive.Color == h.App.theme.Popover && primitive.Bounds.X > v.popup.X && primitive.Bounds.Y > v.popup.Y &&
			primitive.Bounds.X+primitive.Bounds.Width < v.popup.X+v.popup.Width && primitive.Bounds.Y+primitive.Bounds.Height < v.popup.Y+v.popup.Height {
			if primitive.Color.Alpha != 1 {
				t.Fatalf("popup background alpha = %v", primitive.Color.Alpha)
			}
			backgroundLayer = primitive.Layer
		}
	}
	if backgroundLayer == 0 {
		t.Fatal("completion has no opaque elevated background")
	}
	codeOverlaps := false
	completionLabel := false
	for _, label := range snapshot.Labels {
		if label.Value == "var underlying = 7;" && label.Bounds.Y < v.popup.Y+v.popup.Height && label.Bounds.Y+label.Bounds.Height > v.popup.Y {
			codeOverlaps = true
			if label.Layer >= backgroundLayer {
				t.Fatalf("code layer %d overlays completion background %d", label.Layer, backgroundLayer)
			}
		}
		if label.Value == "request" && label.Layer != backgroundLayer {
			t.Fatalf("completion label layer %d, background layer %d", label.Layer, backgroundLayer)
		} else if label.Value == "request" {
			completionLabel = true
		}
	}
	if !codeOverlaps || !completionLabel {
		t.Fatalf("expected overlapping code and completion label: code=%v label=%v", codeOverlaps, completionLabel)
	}
}

func TestScriptEditorDragResizesAndKeepsPerScriptHeight(t *testing.T) {
	h := newHarness(t)
	h.App.mainSplit.Ratio = 0
	h.App.mainSplit.Pos = 500
	studioResize(t, h, 1280, 800)
	h.click(h.App.S.Request.Scripts)
	v := &h.App.scriptTab(h.App.Active()).preEditor
	before := v.height
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Scripts.ResizeEditor {
			x, y := hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2
			if err := h.D.Press(x, y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if err := h.D.Move(x, y+72); err != nil {
				t.Fatal(err)
			}
			if err := h.D.Release(x, y+72, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if v.height <= before || v.height > Space6*34 {
		t.Fatalf("resize height = %v, initial = %v", v.height, before)
	}
	grown := v.height
	h.App.mainSplit.Ratio = 0
	h.App.mainSplit.Pos = 500
	if err := h.D.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	foundGrip := false
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label != h.App.S.Scripts.ResizeEditor {
			continue
		}
		foundGrip = true
		x, y := hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2
		if err := h.D.Press(x, y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := h.D.Move(x, y-48); err != nil {
			t.Fatal(err)
		}
		if err := h.D.Release(x, y-48, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		break
	}
	if !foundGrip || v.height >= grown {
		t.Fatalf("editor did not shrink: %v -> %v", grown, v.height)
	}
	h.click(h.App.S.Scripts.Tests)
	if h.App.scriptTab(h.App.Active()).testEditor.height != before {
		t.Fatal("test editor inherited pre-request editor height")
	}
	h.click(h.App.S.Scripts.PreRequest)
	if v.height <= before {
		t.Fatal("resized height was not kept after switching scripts")
	}
}

func TestScriptLexerDoesNotHighlightTokensInsideStringsAndComments(t *testing.T) {
	runs := lexScript("var x = 'http://example/true'; // false 12\n/* var\ntrue */ pm.test(42);")
	if len(runs) != 3 {
		t.Fatalf("lines = %d", len(runs))
	}
	for line, tokens := range runs {
		last := 0
		for _, token := range tokens {
			if token.start < last || token.end <= token.start {
				t.Fatalf("line %d: unordered or empty token: %+v", line, token)
			}
			last = token.end
		}
	}
	if runs[0][2].kind != scriptString || runs[1][0].kind != scriptComment || runs[2][0].kind != scriptComment {
		t.Fatalf("string and block comment tokens = %+v", runs)
	}
}

func TestScriptSnippetsRunAsES5InBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
		t.Run(string(lang), func(t *testing.T) {
			text := i18n.For(lang).Scripts
			if !strings.Contains(text.Help, "const") {
				t.Fatal("missing modern JavaScript help")
			}
			for _, source := range []string{text.StatusSnippet, text.TimeSnippet, text.VariableSnippet} {
				results, _, err := script.RunTests(source, model.Request{}, model.Response{StatusCode: 200, Body: []byte(`{"token":"example"}`)}, nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				for _, result := range results {
					if !result.Passed {
						t.Fatalf("snippet failed: %+v", result)
					}
				}
			}
		})
	}
}

func BenchmarkScriptSectionsPaint(b *testing.B) {
	svc := fake.New()
	a := New(svc)
	a.Active().Tests = []TestResult{{Name: "status", Passed: true}, {Name: "body", Error: "missing field"}}
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, View: func() {
		ui.Column().Fill().Children(func() {
			ui.Column().FillWidth().Height(300).Children(func() { a.scriptsSection(a.Active()) })
			ui.Column().FillWidth().Grow(1).Children(func() { a.testsSection(a.Active()) })
		})
	}})
	d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1280, Height: 800}), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer d.Close()
	for range 5 {
		if err := d.Resize(1280, 800); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := d.Resize(1280, 800); err != nil {
			b.Fatal(err)
		}
	}
}

func TestScriptScopedCompletionAndVisualizer(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("pm.collectionVariables.rep"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.PreScript != "pm.collectionVariables.replaceIn()" {
		t.Fatal(tab.Request.PreScript)
	}
	h.click(h.App.S.Request.Params)
	tab.Request.URL = "https://example.test"
	tab.Request.TestScript = `pm.visualizer.set("<h2>{{title}}</h2><script>blocked()</script>", {title:"Order #42"});`
	h.pump()
	h.click("Send")
	h.waitFor("visualization", func() bool { return tab.Response != nil })
	h.click(h.App.S.Response.Tests)
	if !h.shows("Order #42") || h.shows("blocked()") || !h.shows(h.App.S.Scripts.Visualizer) {
		t.Fatalf("visualization = %q, tests = %+v", h.App.scriptTab(tab).visualization, tab.Tests)
	}
	h.App.applyCollectionRunResult(tab, runner.RequestResult{Outcome: runner.Skipped})
	if h.App.scriptTab(tab).visualization != "" {
		t.Fatal("skipped request retained a previous visualization")
	}
}

func BenchmarkScriptEditorsPaint(b *testing.B) {
	a, _ := authBenchmarkApp(b)
	tab := a.Active()
	authBenchmarkPaint(b, a, func() { a.scriptsSection(tab) }, 800, 400)
}

func TestScriptToolbarAboveEditor(t *testing.T) {
	h := newHarness(t)
	h.click(h.App.S.Request.Scripts)
	l := h.App.S.Scripts
	bounds := make(map[string]gfx.Rect)
	for _, hit := range h.D.Snapshot().Hits {
		bounds[hit.Label] = hit.Bounds
	}
	editor := bounds[l.PreRequest]
	for _, label := range []string{l.HelpLabel, h.App.S.P3.EditorFind, l.Snippets} {
		button := bounds[label]
		if button.Height == 0 || button.Y+button.Height > editor.Y {
			t.Errorf("%q should be above the script editor, got %v and %v", label, button, editor)
		}
	}
}

func TestScriptCardCollapseAndAddActionStyle(t *testing.T) {
	h := newHarness(t)
	h.click(h.App.S.Request.Scripts)
	l := h.App.S.Scripts
	if !h.shows(l.ScriptBadge) || !h.shows(l.AddOperation) || !h.shows(l.CollapseScript) {
		t.Fatal("script card toolbar is missing its styled controls")
	}
	h.click(l.CollapseScript)
	hasHit := func(label string) bool {
		for _, hit := range h.D.Snapshot().Hits {
			if hit.Label == label {
				return true
			}
		}
		return false
	}
	if hasHit(l.ResizeEditor) || !hasHit(l.ExpandScript) {
		t.Fatal("collapsing the script card did not hide the editor")
	}
	h.click(l.ExpandScript)
	if !hasHit(l.ResizeEditor) || !hasHit(l.CollapseScript) {
		t.Fatal("expanding the script card did not restore the editor")
	}
}

func TestScriptSidebarGivesListNamesRoom(t *testing.T) {
	h := newHarness(t)
	h.click(h.App.S.Request.Scripts)
	l := h.App.S.Scripts
	var stage, name, add gfx.Rect
	for _, hit := range h.D.Snapshot().Hits {
		switch {
		case hit.Label == l.PreRequest && hit.Bounds.Height <= 80:
			stage = hit.Bounds
		case hit.Label == l.UntitledScript && hit.Bounds.X < stage.X+stage.Width:
			name = hit.Bounds
		case hit.Label == l.AddScript:
			add = hit.Bounds
		}
	}
	if stage.Width < Space6*5+Space2 {
		t.Fatalf("script stage is too narrow for the script list: %.1f", stage.Width)
	}
	if name.Width < Space6*2 {
		t.Fatalf("script name control has too little room: %.1f", name.Width)
	}
	if add.Width != stage.Width {
		t.Fatalf("script list controls should share a width: stage=%.1f add=%.1f", stage.Width, add.Width)
	}
}

func TestScriptStageNavigationAndHints(t *testing.T) {
	h := newHarness(t)
	l := h.App.S.Scripts
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	var before, after, editor gfx.Rect
	for _, hit := range h.D.Snapshot().Hits {
		switch hit.Label {
		case l.PreRequest:
			if hit.Bounds.Height > 80 {
				editor = hit.Bounds
			} else {
				before = hit.Bounds
			}
		case l.Tests:
			after = hit.Bounds
		}
	}

	if before.Width == 0 || after.X != before.X || after.Y < before.Y+before.Height || editor.X < before.X+before.Width || editor.Width < before.Width || !h.shows(l.BeforeHint) {
		t.Fatal("missing stage navigation or editor hint")
	}
	h.click(l.Tests)
	if !h.shows(l.AfterHint) || tab.Dirty {
		t.Fatal("switching should show the response hint without editing")
	}
	h.click(l.Snippets)
	h.click(l.StatusSnippetLabel)
	saved := tab.Request.TestScript
	tab.Dirty = false
	h.click(l.Snippets)
	h.click(l.TimestampSnippetLabel)
	if !tab.Dirty || h.App.scriptTab(tab).testsEditor || !strings.Contains(tab.Request.PreScript, "Date.now()") || saved == "" || tab.Request.TestScript != saved || h.shows(l.BeforeHint) {
		t.Fatal("timestamp should only change the before-request script")
	}
}
