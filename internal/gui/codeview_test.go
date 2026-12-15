package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestResponseCodeViewReadOnlySelectionAndCopy(t *testing.T) {
	h := responseHarness(t, model.Response{Body: []byte("immutable response")}, nil)
	h.click(h.App.S.Response.CodeBody)
	if _, err := h.D.ShortcutChord(ui.Primary, 'a'); err != nil {
		t.Fatal(err)
	}
	if _, err := h.D.ShortcutChord(ui.Primary, 'c'); err != nil {
		t.Fatal(err)
	}
	if got := h.D.Clipboard(); got != "immutable response" {
		t.Fatalf("selected copy = %q", got)
	}
	// The response control is not a native editable field.
	_ = h.D.Type("overwrite")
	v := h.App.response.views[h.App.Active().ID]
	if v.code.editor.String() != "immutable response" || !h.shows("immutable response") {
		t.Fatal("typing changed read-only response")
	}
}

func TestResponseCodeViewVirtualizesAndWraps(t *testing.T) {
	body := "first-line\n" + strings.Repeat("middle\n", 4998) + "bottom"
	h := responseHarness(t, model.Response{Body: []byte(body)}, nil)
	v := h.App.response.views[h.App.Active().ID]
	if v.code.view.LineCount() != 5000 || h.shows("bottom") {
		t.Fatalf("code view did not virtualize its lines: count=%d bottom=%v", v.code.view.LineCount(), h.shows("bottom"))
	}
	h.click(h.App.S.Response.CodeBody)
	var bounds gfx.Rect
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Response.CodeBody {
			bounds = hit.Bounds
		}
	}
	if err := h.D.Scroll(gfx.ScrollEvent{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2, DeltaY: 500, Precise: true}); err != nil {
		t.Fatal(err)
	}
	if v.code.view.ScrollY() <= 0 || h.shows("first-line") {
		t.Fatal("wheel did not scroll code view")
	}
	h.App.Active().Response = &model.Response{Body: []byte(strings.Repeat("word ", 200))}
	responsePaint(h)
	h.click(h.App.S.Response.Wrap)
	if !v.wrap || !v.code.snapshot.Wrap || v.code.view.MaxScrollX() != 0 {
		t.Fatal("wrap toggle did not wrap the long line")
	}
}

func TestResponseImagePreviewStandardFormats(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	source.Set(0, 0, color.RGBA{R: 255, A: 255})
	source.Set(1, 0, color.RGBA{B: 255, A: 255})
	for _, kind := range []string{"png", "jpeg", "gif"} {
		t.Run(kind, func(t *testing.T) {
			var encoded bytes.Buffer
			var err error
			switch kind {
			case "png":
				err = png.Encode(&encoded, source)
			case "jpeg":
				err = jpeg.Encode(&encoded, source, nil)
			case "gif":
				err = gif.Encode(&encoded, source, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			h := responseHarness(t, model.Response{Body: encoded.Bytes(), Headers: []model.KV{{Key: "Content-Type", Value: "image/" + kind}}}, nil)
			h.click(h.App.S.Response.Preview)
			bitmap := h.App.response.views[h.App.Active().ID].previewImage
			if bitmap.Width != 2 || bitmap.Height != 1 || len(bitmap.Pix) != 8 || h.shows(h.App.S.Response.PreviewUnavailable) {
				t.Fatalf("missing %s preview: %+v", kind, bitmap)
			}
			if kind == "png" && (bitmap.Pix[2] != 255 || bitmap.Pix[4] != 255) {
				t.Fatal("preview pixels are not BGRA")
			}
		})
	}
}

func TestResponseCodeColorsAndSearchHighlightInBothThemes(t *testing.T) {
	h := responseHarness(t, model.Response{Body: []byte(`{"key":"value","number":42,"literal":true}`)}, nil)
	for _, mode := range []string{"light", "dark"} {
		h.App.ApplySettings(model.Settings{Language: "en", Theme: mode})
		responsePaint(h)
		palette := h.App.palette
		for _, want := range []gfx.Color{palette.CodeKey, palette.CodeString, palette.CodeNumber, palette.CodeLiteral, palette.CodePunct} {
			found := false
			for _, label := range h.D.Snapshot().Labels {
				for _, run := range label.Runs {
					found = found || run.Color == want
				}
			}
			if !found {
				t.Errorf("%s code view missing syntax color %+v", mode, want)
			}
		}
		h.click(h.App.S.Response.Search)
		h.typeInto(h.App.S.Response.SearchHint, "value")
		found := false
		for _, primitive := range h.D.Snapshot().Primitives {
			found = found || primitive.Color == h.App.theme.Selection
		}
		if !found {
			t.Errorf("%s search did not highlight with theme.Selection", mode)
		}
		h.click(h.App.S.Response.CloseSearch)
		// Clear the query and selection before checking the next theme's syntax.
		v := h.App.response.views[h.App.Active().ID]
		v.query = ""
		v.code.editor.MoveTo(0, false)
	}
}

func TestResponseXMLPrettyRawBadgeAndColorsInBothThemes(t *testing.T) {
	body := "<?xml version=\"1.0\"?>\n<!-- greeting --><response id=\"1\"><message>你好 &amp; Reva</message></response>"
	h := responseHarness(t, model.Response{
		StatusCode: 200, Status: "200 OK", Body: []byte(body),
		Headers: []model.KV{{Key: "Content-Type", Value: "application/xml; charset=utf-8"}},
	}, nil)
	if !h.shows("XML") {
		t.Fatal("XML response is missing XML format badge")
	}
	if !h.shows("  <message>你好 &amp; Reva</message>") {
		t.Fatalf("Pretty did not show indented XML; labels=%v", h.D.Snapshot().Labels)
	}
	h.click("Copy body")
	if got := h.D.Clipboard(); got != body {
		t.Fatalf("Copy body = %q, want full original body %q", got, body)
	}
	for _, mode := range []string{"light", "dark"} {
		h.App.ApplySettings(model.Settings{Language: "en", Theme: mode})
		responsePaint(h)
		palette := h.App.palette
		for _, want := range []gfx.Color{palette.CodeKey, palette.CodeNumber, palette.CodeString, palette.CodeLiteral, palette.CodePunct, palette.CodeLineNo} {
			found := false
			for _, label := range h.D.Snapshot().Labels {
				for _, run := range label.Runs {
					found = found || run.Color == want
				}
			}
			if !found {
				t.Errorf("%s XML code view missing syntax color %+v", mode, want)
			}
		}
	}
	h.click("Raw")
	v := h.App.response.views[h.App.Active().ID]
	if v.mode != responseRaw || v.code.snapshot.Value != body || !h.shows(`<!-- greeting --><response id="1">`) {
		t.Fatal("Raw did not show original compact XML")
	}
}

func TestRequestRawXMLFormatAndHighlight(t *testing.T) {
	h := newHarness(t)
	h.App.ApplySettings(model.Settings{Language: "en", Theme: "light"})
	tab := h.App.Active()
	tab.Request.Body = model.Body{
		Mode:        model.BodyRaw,
		ContentType: "application/xml",
		Text:        `<?xml version="1.0"?><req id="1"><msg>hi</msg></req>`,
	}
	responsePaint(h)
	h.click(h.App.S.Request.Body)
	h.click(h.App.S.Request.Format)
	want := "<?xml version=\"1.0\"?>\n<req id=\"1\">\n  <msg>hi</msg>\n</req>"
	if tab.Request.Body.Text != want {
		t.Fatalf("formatted request XML = %q, want %q", tab.Request.Body.Text, want)
	}
	palette := h.App.palette
	for _, wantColor := range []gfx.Color{palette.CodeKey, palette.CodeNumber, palette.CodeString, palette.CodePunct} {
		found := false
		for _, label := range h.D.Snapshot().Labels {
			for _, run := range label.Runs {
				found = found || run.Color == wantColor
			}
		}
		if !found {
			t.Errorf("request XML editor missing syntax color %+v", wantColor)
		}
	}
}

func hasHitLabel(h *harness, label string) bool {
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label {
			return true
		}
	}
	return false
}

func TestResponseJSONFoldCollapseAndExpandNodes(t *testing.T) {
	body := `{"data":{"list":[{"id":1,"name":"reva"}],"ok":true}}`
	h := responseHarness(t, model.Response{
		StatusCode: 200, Status: "200 OK", Body: []byte(body),
		Headers: []model.KV{{Key: "Content-Type", Value: "application/json"}},
	}, nil)

	for _, label := range []string{"Collapse line 1", "Collapse line 2", "Collapse line 3", "Collapse line 4"} {
		if !hasHitLabel(h, label) {
			t.Fatalf("missing fold button %q; hits=%v", label, h.hitLabels())
		}
	}
	// Verify the inline fold button sits directly to the right of `"list": [` on the same row.
	// Use Snapshot.Texts rather than Labels because fixed-pitch grid Labels are widened by one
	// overhang cell on each side during frame building.
	var listLabel, listHit gfx.Rect
	for _, txt := range h.D.Snapshot().Texts {
		if strings.Contains(txt.Value, `"list": [`) {
			listLabel = txt.Bounds
			break
		}
	}
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == "Collapse line 3" {
			listHit = hit.Bounds
			break
		}
	}
	if listLabel.Width == 0 || listHit.Width == 0 {
		t.Fatalf("could not locate list label (%+v) or fold hit (%+v)", listLabel, listHit)
	}
	labelRight := listLabel.X + listLabel.Width
	if listHit.X < labelRight-1 || listHit.X > labelRight+20 {
		t.Fatalf("fold button X=%v not adjacent to right edge %v of %q", listHit.X, labelRight, `"list": [`)
	}
	hitMidY := listHit.Y + listHit.Height/2
	if hitMidY < listLabel.Y || hitMidY > listLabel.Y+listLabel.Height {
		t.Fatalf("fold button Y=%v..%v not aligned with row Y=%v..%v", listHit.Y, listHit.Y+listHit.Height, listLabel.Y, listLabel.Y+listLabel.Height)
	}
	if !h.shows(`"name": "reva"`) {
		t.Fatal("expanded JSON should show nested leaf")
	}

	// Collapse "list": [ on line 3.
	h.click("Collapse line 3")
	if h.shows(`"name": "reva"`) || h.shows(`"id": 1`) {
		t.Fatal("collapsing list did not hide its inner lines")
	}
	if !h.shows("...") || !h.shows("],") || !h.shows(`"ok": true`) {
		t.Fatalf("collapsed list missing ellipsis, closing delimiter, or sibling key; labels=%v", h.D.Snapshot().Labels)
	}
	if !hasHitLabel(h, "Expand line 3") {
		t.Fatalf("collapsed line 3 should expose Expand line 3; hits=%v", h.hitLabels())
	}

	// Copy body must still copy the full unmodified JSON response.
	h.click("Copy body")
	if got := h.D.Clipboard(); got != body {
		t.Fatalf("Copy body while collapsed = %q, want %q", got, body)
	}

	// Collapse outer "data": { on line 2; inner line 3 button must disappear.
	h.click("Collapse line 2")
	if h.shows(`"list": [`) || h.shows(`"ok": true`) {
		t.Fatal("collapsing data did not hide its children")
	}
	if hasHitLabel(h, "Expand line 3") {
		t.Fatal("hidden nested fold button should not be hit-testable")
	}

	// Verify clean layout in both light and dark themes while collapsed.
	for _, mode := range []string{"light", "dark"} {
		h.App.ApplySettings(model.Settings{Language: "en", Theme: mode})
		responsePaint(h)
		if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
			t.Fatalf("%s collapsed JSON layout problems: %+v", mode, problems)
		}
	}

	// Expand "data" on line 2; "list" on line 3 should retain its collapsed state.
	h.click("Expand line 2")
	if !h.shows(`"list": [`) || !h.shows(`"ok": true`) {
		t.Fatal("expanding data did not restore direct children")
	}
	if h.shows(`"name": "reva"`) || !hasHitLabel(h, "Expand line 3") {
		t.Fatal("nested fold did not preserve its collapsed state across parent toggle")
	}

	// Expand "list" on line 3.
	h.click("Expand line 3")
	if !h.shows(`"name": "reva"`) || !hasHitLabel(h, "Collapse line 3") {
		t.Fatal("expanding list did not restore inner lines")
	}
}

func TestResponseJSONFoldCollapseAllExpandAllAndSearchAutoUnfold(t *testing.T) {
	body := `{"meta":{"version":1},"data":{"list":[{"token":"secret-token"}]}}`
	h := responseHarness(t, model.Response{
		StatusCode: 200, Status: "200 OK", Body: []byte(body),
		Headers: []model.KV{{Key: "Content-Type", Value: "application/json"}},
	}, nil)

	h.click(h.App.S.Response.CollapseAll)
	if h.shows(`"meta": {`) || h.shows(`"secret-token"`) {
		t.Fatal("Collapse all did not fold JSON root and descendants")
	}
	if !hasHitLabel(h, "Expand line 1") {
		t.Fatalf("Collapse all missing root expand control; hits=%v", h.hitLabels())
	}

	// Searching for text inside collapsed JSON must automatically unfold its ancestors.
	h.click(h.App.S.Response.Search)
	h.typeInto(h.App.S.Response.SearchHint, "secret-token")
	responsePaint(h)
	if !h.shows(`"secret-token"`) {
		t.Fatal("search did not automatically unfold collapsed JSON containing match")
	}
	// Unrelated sibling ("meta") should stay collapsed!
	if h.shows(`"version": 1`) {
		t.Fatal("search unfolded unrelated sibling block")
	}

	h.click(h.App.S.Response.ExpandAll)
	if !h.shows(`"version": 1`) || !h.shows(`"secret-token"`) {
		t.Fatal("Expand all did not restore every JSON node")
	}
}

func TestResponseJSONFoldHiddenInRawAndNonJSON(t *testing.T) {
	body := "{\n  \"a\": {\n    \"b\": 1\n  }\n}"
	h := responseHarness(t, model.Response{
		StatusCode: 200, Status: "200 OK", Body: []byte(body),
		Headers: []model.KV{{Key: "Content-Type", Value: "application/json"}},
	}, nil)
	if !hasHitLabel(h, "Collapse line 1") || !hasHitLabel(h, h.App.S.Response.CollapseAll) {
		t.Fatal("Pretty JSON should show fold controls")
	}
	h.click(h.App.S.Response.Raw)
	if hasHitLabel(h, "Collapse line 1") || hasHitLabel(h, h.App.S.Response.CollapseAll) {
		t.Fatal("Raw mode should not show JSON fold controls")
	}

	// XML and plain text responses should never show JSON fold controls.
	h.App.Active().Response = &model.Response{
		StatusCode: 200, Status: "200 OK",
		Body:    []byte(`<root><item>1</item></root>`),
		Headers: []model.KV{{Key: "Content-Type", Value: "application/xml"}},
	}
	responsePaint(h)
	h.click(h.App.S.Response.Pretty)
	if hasHitLabel(h, h.App.S.Response.CollapseAll) || hasHitLabel(h, "Collapse line 1") {
		t.Fatal("XML response should not show JSON fold controls")
	}
}

func TestResponseJSONFoldWordWrapCJKAndChineseLabels(t *testing.T) {
	body := `{"数据":{"列表":[{"名称":"测试项目"}]}}`
	h := responseHarness(t, model.Response{
		StatusCode: 200, Status: "200 OK", Body: []byte(body),
		Headers: []model.KV{{Key: "Content-Type", Value: "application/json"}},
	}, nil)
	h.App.ApplySettings(model.Settings{Language: "zh", Theme: "light"})
	responsePaint(h)
	h.click(h.App.S.Response.Wrap)

	if !hasHitLabel(h, "全部折叠") || !hasHitLabel(h, "折叠第 3 行") {
		t.Fatalf("Chinese fold controls missing; hits=%v", h.hitLabels())
	}
	h.click("折叠第 3 行")
	if h.shows("测试项目") || !hasHitLabel(h, "展开第 3 行") {
		t.Fatal("wrapped CJK JSON fold did not collapse line 3")
	}
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatalf("wrapped CJK folded JSON layout problems: %+v", problems)
	}
}
