package gui

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestGenerateCodePage(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.URL = "https://example.test/items?n=2"
	tab.Request.Method = model.MethodPost
	tab.Request.Headers = []model.KV{{Key: "X-Test", Value: "enabled"}, {Key: "X-Hidden", Value: "disabled", Disabled: true}}
	tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: "{\"name\":\"O'Brien\"}"}
	tab.Dirty = true
	collectionsPaint(h)
	before := h.D.Clipboard()
	labels := h.App.S.Breadcrumb
	clickHit(t, h, breadcrumbHitInBar(t, h, labels.More))
	collectionsOption(h, labels.GenerateCode)
	p := h.App.breadcrumb.code
	if p == nil || !strings.HasPrefix(p.view.snapshot.Value, "curl -X 'POST'") || !p.view.snapshot.ReadOnly || !p.view.snapshot.LineNumbers || h.D.Clipboard() != before {
		t.Fatal("expected a read-only cURL preview without clipboard changes")
	}
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatal(problems)
	}
	h.click("Go (net/http)")
	h.click(labels.CopyCode)
	code := h.D.Clipboard()
	if code != p.view.snapshot.Value || !strings.Contains(code, "https://example.test/items?n=2") || !strings.Contains(code, "O'Brien") || !strings.Contains(code, "enabled") || strings.Contains(code, "disabled") {
		t.Fatalf("unexpected generated code %q", code)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "client.go", code, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if h.App.breadcrumb.code != nil || h.App.Active() != tab || !tab.Dirty || tab.Request.URL != "https://example.test/items?n=2" {
		t.Fatal("closing code page should restore unchanged draft")
	}
}

func TestGeneratedCodeTargets(t *testing.T) {
	req := model.NewRequest("test")
	req.URL = "https://example.test/path"
	req.Method = model.MethodPost
	req.Headers = []model.KV{{Key: "X-Test", Value: "header-marker"}}
	req.Body = model.Body{Mode: model.BodyRaw, Text: "body-marker"}
	r, err := prepareCodeRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range r.targets() {
		code := r.render(name)
		for _, marker := range []string{"POST", "example.test", "/path", "body-marker", "header-marker"} {
			if !strings.Contains(code, marker) {
				t.Errorf("%s missing %q in %s", name, marker, code)
			}
		}
	}
	req.Body = model.Body{Mode: model.BodyBinary, FilePath: "data.bin"}
	r, err = prepareCodeRequest(req)
	if err != nil || len(r.targets()) != 1 || !strings.Contains(r.render(r.targets()[0]), "--data-binary '@data.bin'") {
		t.Fatal("expected binary upload via curl")
	}
}
