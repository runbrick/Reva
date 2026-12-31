package gui

import (
	"fmt"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func completionHarness(t *testing.T) *harness {
	t.Helper()
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	env, err := h.Svc.Environments.Create("local")
	if err != nil {
		t.Fatal(err)
	}
	env.Variables = []model.KV{{Key: "baseUrl"}, {Key: "token", Value: "secret-123"}, {Key: "token", Value: "secret-456"}, {Key: "test", Disabled: true}}
	if err = h.Svc.Environments.Save(env); err != nil {
		t.Fatal(err)
	}
	h.App.selectEnvironment("", env.ID)
	requestRepaint(h)
	return h
}

func TestVariableCompletionURL(t *testing.T) {
	h := completionHarness(t)
	h.typeInto(h.App.S.Request.URL, "{{")
	if !h.shows("{{token}}") || h.shows("{{test}}") || !h.shows("secret-456") || h.shows("secret-123") || len(h.App.request.completion.names) != 2 {
		t.Fatalf("suggestions %v", h.App.request.completion.names)
	}
	for _, key := range []gfx.Key{gfx.KeyDown, gfx.KeyEnter} {
		if err := h.D.Key(key, 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := h.App.Active().Request.URL; got != "{{token}}" || h.App.Active().Sending {
		t.Fatalf("url %q", got)
	}
}

func TestVariableCompletionClick(t *testing.T) {
	h := completionHarness(t)
	h.typeInto(h.App.S.Request.URL, "中文/{{BA")
	h.click("{{baseUrl}}")
	h.pump()
	if err := h.D.Type("/users"); err != nil {
		t.Fatal(err)
	}
	if got := h.App.Active().Request.URL; got != "中文/{{baseUrl}}/users" {
		t.Fatalf("url %q", got)
	}
}

func TestVariableCompletionJSON(t *testing.T) {
	for _, key := range []gfx.Key{gfx.KeyTab, gfx.KeyEnter} {
		t.Run(fmt.Sprint(key), func(t *testing.T) {
			h := completionHarness(t)
			tab := h.App.Active()
			tab.Request.Body = model.Body{Mode: model.BodyJSON}
			requestRepaint(h)
			h.click(h.App.S.Request.Body)
			h.typeInto(h.App.S.Request.BodyText, "{{to")
			if !h.shows("{{token}}") {
				t.Fatal("missing suggestion")
			}
			if err := h.D.Key(key, 0); err != nil {
				t.Fatal(err)
			}
			if got := tab.Request.Body.Text; got != "{{token}}" {
				t.Fatalf("body %q", got)
			}
		})
	}
}

func TestVariableCompletionAuth(t *testing.T) {
	h, _, _, tab := authFixture(t)
	tab.Request.Auth = model.Auth{Type: model.AuthBearer}
	requestRepaint(h)
	h.typeInto(h.App.S.Request.Token, "{{sh")
	if !h.shows("{{shared}}") {
		t.Fatal("missing suggestion")
	}
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if got := tab.Request.Auth.Token; got != "{{shared}}" {
		t.Fatalf("token %q", got)
	}
	authAssertMasked(h, h.App.S.Request.Token, "{{shared}}")
}

func TestVariableCompletionScript(t *testing.T) {
	h := completionHarness(t)
	h.click(h.App.S.Request.Scripts)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("{{to"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if got := h.App.Active().Request.PreScript; got != "{{token}}" {
		t.Fatalf("script %q", got)
	}
}

func TestVariableCompletionRaw(t *testing.T) {
	h := completionHarness(t)
	tab := h.App.Active()
	tab.Request.Body = model.Body{Mode: model.BodyRaw}
	requestRepaint(h)
	h.click(h.App.S.Request.Body)
	h.typeInto(h.App.S.Request.BodyText, "{{to")
	if handled, err := h.D.ShortcutChord(ui.Primary, 'j'); err != nil || !handled {
		t.Fatalf("shortcut handled=%v err=%v", handled, err)
	}
	h.pump()
	if got := tab.Request.Body.Text; got != "{{token}}" {
		t.Fatalf("raw %q", got)
	}
}

func TestVariableCompletionEditAndDismiss(t *testing.T) {
	h := completionHarness(t)
	h.typeInto(h.App.S.Request.URL, "前缀/{{to}}/users")
	for range len("}}/users") {
		if err := h.D.Key(gfx.KeyLeft, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if h.shows("{{token}}") {
		t.Fatal("Escape left suggestions visible")
	}
	if err := h.D.Type("k"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if got := h.App.Active().Request.URL; got != "前缀/{{token}}/users" {
		t.Fatalf("url %q", got)
	}
}

func TestVariableCompletionParamSync(t *testing.T) {
	h := completionHarness(t)
	tab := h.App.Active()
	tab.Request.URL = "https://example.test/?q="
	tab.Request.Params = []model.KV{{Key: "q"}}
	requestRepaint(h)
	bounds := h.App.requestTab(tab).params.rows[0].varValue.fieldRect
	if err := h.D.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Type("{{to"); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if tab.Request.Params[0].Value != "{{token}}" || tab.Request.URL == "https://example.test/?q=" || !tab.Dirty {
		t.Fatalf("param %q url %q", tab.Request.Params[0].Value, tab.Request.URL)
	}
}
