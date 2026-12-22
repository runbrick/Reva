package gui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
)

func TestParseVarTokens(t *testing.T) {
	got := parseVarTokens("{{scheme}}://{{ host }}/api/{{}}/{}/{{id}}/{{unclosed", nil)
	if len(got) != 3 {
		t.Fatalf("got %d tokens (%+v), want 3", len(got), got)
	}
	if got[0].Name != "scheme" || got[0].Start != 0 || got[0].End != 10 {
		t.Fatalf("token[0] = %+v", got[0])
	}
	if got[1].Name != "host" || got[1].Start != 13 || got[1].End != 23 {
		t.Fatalf("token[1] = %+v", got[1])
	}
	if got[2].Name != "id" {
		t.Fatalf("token[2] = %+v", got[2])
	}
}

func TestResolveVarInfoPrecedenceAndScopes(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.App.S = i18n.For(i18n.En)

	// Add global variable.
	if err := h.App.ensureP1().globals.Save([]model.KV{
		{Key: "host", Value: "global.example.test", Description: "Global host"},
		{Key: "shared", Value: "from-global"},
	}); err != nil {
		t.Fatal(err)
	}

	// Add collection with variable overriding "shared" and nested "baseUrl".
	col, err := h.Svc.Collections.Create("API Suite")
	if err != nil {
		t.Fatal(err)
	}
	col.Variables = []model.KV{
		{Key: "shared", Value: "from-collection", Description: "Collection override"},
		{Key: "baseUrl", Value: "https://{{host}}"},
	}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}

	// Add environment overriding "host" and having a disabled "shared".
	env, err := h.Svc.Environments.Create("Dev")
	if err != nil {
		t.Fatal(err)
	}
	env.Variables = []model.KV{
		{Key: "host", Value: "dev.example.test", Description: "Dev host"},
		{Key: "shared", Value: "disabled-env", Disabled: true},
	}
	if err := h.Svc.Environments.Save(env); err != nil {
		t.Fatal(err)
	}
	h.App.selectEnvironment(col.ID, env.ID)

	tab := h.App.Active()
	tab.CollectionID = col.ID

	// Env wins over global.
	hostInfo := h.App.resolveVarInfo(tab, "host")
	if hostInfo.Status != varStatusResolved || hostInfo.Value != "dev.example.test" || hostInfo.Description != "Dev host" || !strings.Contains(hostInfo.Scope, "Dev") {
		t.Fatalf("hostInfo = %+v", hostInfo)
	}

	// Disabled env var does not shadow collection var.
	sharedInfo := h.App.resolveVarInfo(tab, "shared")
	if sharedInfo.Status != varStatusResolved || sharedInfo.Value != "from-collection" || !strings.Contains(sharedInfo.Scope, "API Suite") {
		t.Fatalf("sharedInfo = %+v", sharedInfo)
	}

	// Nested variable expands using effective scope.
	baseInfo := h.App.resolveVarInfo(tab, "baseUrl")
	if baseInfo.Status != varStatusResolved || baseInfo.RawValue != "https://{{host}}" || baseInfo.Value != "https://dev.example.test" {
		t.Fatalf("baseInfo = %+v", baseInfo)
	}

	// Dynamic variable resolves as dynamic.
	dynInfo := h.App.resolveVarInfo(tab, "$uuid")
	if dynInfo.Status != varStatusDynamic || dynInfo.Value == "" {
		t.Fatalf("dynInfo = %+v", dynInfo)
	}

	// Missing variable resolves as unresolved.
	missingInfo := h.App.resolveVarInfo(tab, "doesNotExist")
	if missingInfo.Status != varStatusUnresolved || !missingInfo.HasEnv {
		t.Fatalf("missingInfo = %+v", missingInfo)
	}
}

func TestVarURLBarHighlightsAndHoverCardShowsInfo(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.App.S = i18n.For(i18n.Zh)

	env, err := h.Svc.Environments.Create("本地开发")
	if err != nil {
		t.Fatal(err)
	}
	env.Variables = []model.KV{
		{Key: "baseUrl", Value: "http://127.0.0.1:8080", Description: "本地测试服务地址"},
	}
	if err := h.Svc.Environments.Save(env); err != nil {
		t.Fatal(err)
	}
	h.App.selectEnvironment("", env.ID)

	tab := h.App.Active()
	tab.Request.URL = "{{baseUrl}}/users/{{missingVar}}"
	requestRepaint(h)

	st := h.App.requestTab(tab)
	if len(st.urlField.tokens) != 2 {
		t.Fatalf("urlField.tokens = %d, want 2", len(st.urlField.tokens))
	}
	tokBase := st.urlField.tokens[0]
	tokMissing := st.urlField.tokens[1]
	if tokBase.token.Name != "baseUrl" || tokBase.status != varStatusResolved || tokBase.rect.Width <= 0 {
		t.Fatalf("tokBase = %+v", tokBase)
	}
	if tokMissing.token.Name != "missingVar" || tokMissing.status != varStatusUnresolved || tokMissing.rect.Width <= 0 {
		t.Fatalf("tokMissing = %+v", tokMissing)
	}

	// Hover over {{baseUrl}} and wait past open delay.
	if err := h.D.Move(tokBase.rect.X+tokBase.rect.Width/2, tokBase.rect.Y+tokBase.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Advance(varHoverOpenDelay + 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !h.shows("http://127.0.0.1:8080") {
		t.Fatalf("hover card did not show resolved value for baseUrl")
	}
	if !h.shows("本地测试服务地址") {
		t.Fatalf("hover card did not show variable description")
	}
	if !h.shows("本地开发") {
		t.Fatalf("hover card did not show environment scope")
	}

	// Slide pointer within the URL bar directly onto {{missingVar}}.
	if err := h.D.Move(tokMissing.rect.X+tokMissing.rect.Width/2, tokMissing.rect.Y+tokMissing.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if !h.shows("{{missingVar}}") || !h.shows(h.App.S.Request.VarUnresolvedHint) {
		t.Fatalf("hover card did not switch to unresolved variable info")
	}

	// Move pointer away and wait past close delay.
	if err := h.D.Move(2, 2); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Advance(varHoverCloseDelay + 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if h.shows(h.App.S.Request.VarUnresolvedHint) {
		t.Fatalf("hover card did not close after pointer left")
	}
}

func TestVarHoverCardNoEnvironmentHint(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.App.S = i18n.For(i18n.Zh)

	tab := h.App.Active()
	tab.Request.URL = "{{baseUrl}}/health"
	requestRepaint(h)

	st := h.App.requestTab(tab)
	if len(st.urlField.tokens) != 1 {
		t.Fatalf("tokens = %d, want 1", len(st.urlField.tokens))
	}
	tok := st.urlField.tokens[0]
	if tok.status != varStatusUnresolved {
		t.Fatalf("status = %v, want unresolved", tok.status)
	}
	if err := h.D.Move(tok.rect.X+tok.rect.Width/2, tok.rect.Y+tok.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Advance(varHoverOpenDelay + 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !h.shows("当前未选择环境") {
		t.Fatalf("hover card did not show no-environment hint")
	}
}

func TestVarHighlightInParamsAndJSONBody(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.App.S = i18n.For(i18n.En)

	env, err := h.Svc.Environments.Create("Prod")
	if err != nil {
		t.Fatal(err)
	}
	env.Variables = []model.KV{{Key: "token", Value: "secret-123"}}
	if err := h.Svc.Environments.Save(env); err != nil {
		t.Fatal(err)
	}
	h.App.selectEnvironment("", env.ID)

	tab := h.App.Active()
	tab.Request.Params = []model.KV{{Key: "auth", Value: "{{token}}"}}
	tab.Request.Body = model.Body{
		Mode: model.BodyJSON,
		Text: `{"token": "{{token}}", "missing": "{{nope}}"}`,
	}
	requestRepaint(h)

	st := h.App.requestTab(tab)
	if len(st.params.rows) != 1 || len(st.params.rows[0].varValue.tokens) != 1 {
		t.Fatalf("expected 1 variable token in param value, got rows=%d", len(st.params.rows))
	}
	tok := st.params.rows[0].varValue.tokens[0]
	if err := h.D.Move(tok.rect.X+tok.rect.Width/2, tok.rect.Y+tok.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Advance(varHoverOpenDelay + 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !h.shows("secret-123") {
		t.Fatalf("hover card did not show param variable value")
	}

	// Switch to Body tab and verify JSON highlight runs include resolved & unresolved colors.
	h.click("Body")
	h.pump()
	runs := st.jsonBody.highlight("", 0, tab.Request.Body.Text, nil)
	var sawResolved, sawUnresolved bool
	for _, r := range runs {
		if r.Color == h.App.theme.Primary {
			sawResolved = true
		}
		if r.Color == h.App.theme.Danger {
			sawUnresolved = true
		}
	}
	if !sawResolved || !sawUnresolved {
		t.Fatalf("JSON body highlight missing variable colors: sawResolved=%v sawUnresolved=%v", sawResolved, sawUnresolved)
	}
}

func TestVarFieldMidStringEditPreservesCaret(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.App.S = i18n.For(i18n.En)

	tab := h.App.Active()
	tab.Request.URL = "http://{{baseUrl}}?biz_date=2026_12_15"
	tab.Request.Params = []model.KV{{Key: "biz_date", Value: "2026_12_15"}}
	tab.Request.Headers = []model.KV{{Key: "X-Date", Value: "2026_12_15"}}
	requestRepaint(h)

	st := h.App.requestTab(tab)

	// 1. Edit in the middle of a Query Param value: 2026_12_15 -> 2026_11_15.
	paramVal := &st.params.rows[0].varValue
	valBounds := paramVal.fieldRect
	if err := h.D.Click(valBounds.X+valBounds.Width-4, valBounds.Y+valBounds.Height/2); err != nil {
		t.Fatal(err)
	}
	// Move caret before "_15" (after "2026_12").
	for range 3 {
		if err := h.D.Key(gfx.KeyLeft, 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := paramVal.native.Editor.Caret(); got != 7 {
		t.Fatalf("param caret before backspace = %d, want 7", got)
	}
	if err := h.D.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if got := paramVal.native.Editor.Caret(); got != 6 {
		t.Fatalf("param caret jumped after backspace: got %d, want 6 (text=%q)", got, paramVal.Text())
	}
	if err := h.D.Type("1"); err != nil {
		t.Fatal(err)
	}
	if got := tab.Request.Params[0].Value; got != "2026_11_15" {
		t.Fatalf("param value = %q, want 2026_11_15", got)
	}
	if got := paramVal.native.Editor.Caret(); got != 7 {
		t.Fatalf("param caret after typing = %d, want 7", got)
	}
	if got := tab.Request.URL; got != "http://{{baseUrl}}?biz_date=2026_11_15" {
		t.Fatalf("synced URL = %q, want http://{{baseUrl}}?biz_date=2026_11_15", got)
	}

	// 2. Edit in the middle of a Header value: 2026_12_15 -> 2026_11_15.
	h.click("Headers")
	h.pump()
	headerVal := &st.headers.rows[0].varValue
	hdrBounds := headerVal.fieldRect
	if err := h.D.Click(hdrBounds.X+hdrBounds.Width-4, hdrBounds.Y+hdrBounds.Height/2); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := h.D.Key(gfx.KeyLeft, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.D.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if got := headerVal.native.Editor.Caret(); got != 6 {
		t.Fatalf("header caret jumped after backspace: got %d, want 6 (text=%q)", got, headerVal.Text())
	}
	if err := h.D.Type("1"); err != nil {
		t.Fatal(err)
	}
	if got := tab.Request.Headers[0].Value; got != "2026_11_15" {
		t.Fatalf("header value = %q, want 2026_11_15", got)
	}

	// 3. Edit in the middle of the URL bar: 2026_11_15 -> 2026_10_15.
	urlBounds := st.urlField.fieldRect
	if err := h.D.Click(urlBounds.X+urlBounds.Width-4, urlBounds.Y+urlBounds.Height/2); err != nil {
		t.Fatal(err)
	}
	wantCaret := st.urlField.native.Editor.RuneCount() - 3
	for range 3 {
		if err := h.D.Key(gfx.KeyLeft, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.D.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if got := st.urlField.native.Editor.Caret(); got != wantCaret-1 {
		t.Fatalf("URL caret jumped after backspace: got %d, want %d", got, wantCaret-1)
	}
	if err := h.D.Type("0"); err != nil {
		t.Fatal(err)
	}
	if got := tab.Request.URL; got != "http://{{baseUrl}}?biz_date=2026_10_15" {
		t.Fatalf("URL = %q, want http://{{baseUrl}}?biz_date=2026_10_15", got)
	}
	if got := tab.Request.Params[0].Value; got != "2026_10_15" {
		t.Fatalf("param synced from URL = %q, want 2026_10_15", got)
	}
}

func TestDefineMissingURLVariableFromHoverCard(t *testing.T) {
	for _, target := range []string{"global", "collection", "shared environment", "collection environment"} {
		t.Run(target, func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			h := newHarness(t)
			h.App.S = i18n.For(i18n.En)
			tab := h.App.Active()
			col, err := h.Svc.Collections.Create("API Suite")
			if err != nil {
				t.Fatal(err)
			}
			tab.CollectionID = col.ID
			labels := h.App.S.Request
			button, wantScope := labels.VarScopeGlobal, labels.VarScopeGlobal
			switch target {
			case "collection":
				button = fmt.Sprintf(labels.VarScopeCollection, col.Name)
				wantScope = button
			case "shared environment":
				env, err := h.Svc.Environments.Create("Dev")
				if err != nil {
					t.Fatal(err)
				}
				h.App.selectEnvironment(col.ID, env.ID)
				button = fmt.Sprintf(labels.VarScopeEnv, env.Name)
				wantScope = fmt.Sprintf(labels.VarScopeGlobalEnv, env.Name)
			case "collection environment":
				col.EnvironmentScope = &model.CollectionEnvironmentScope{
					ActiveID: "local",
					Local: []model.Environment{{ID: "local", Name: "Local", Variables: []model.KV{
						{Key: "service", Disabled: true, Description: "Host address"},
					}}},
				}
				if err := h.Svc.Collections.Save(col); err != nil {
					t.Fatal(err)
				}
				button = fmt.Sprintf(labels.VarScopeEnv, "Local")
				wantScope = fmt.Sprintf(labels.VarScopeCollectionEnv, "Local")
			}

			tab.Request.URL = "https://{{service}}/{{version}}"
			requestRepaint(h)
			field := &h.App.requestTab(tab).urlField
			token := field.tokens[0].rect
			if err := h.D.Move(token.X+token.Width/2, token.Y+token.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := h.D.Advance(varHoverOpenDelay + 20*time.Millisecond); err != nil {
				t.Fatal(err)
			}
			h.click(labels.VarURLVariables)
			if !h.shows("{{version}}") {
				t.Fatal("URL variable list did not show the second variable")
			}
			h.typeInto(labels.VarDefineValue, "api.example.test")
			if err := h.D.Move(2, 2); err != nil {
				t.Fatal(err)
			}
			if err := h.D.Advance(varHoverCloseDelay + 20*time.Millisecond); err != nil {
				t.Fatal(err)
			}
			h.click(button)
			info := h.App.resolveVarInfo(tab, "service")
			if info.Status != varStatusResolved || info.Value != "api.example.test" || info.Scope != wantScope {
				t.Fatalf("variable after saving = %+v", info)
			}
			if target == "collection environment" && info.Description != "Host address" {
				t.Fatalf("existing variable lost its description: %+v", info)
			}
			if tab.Request.URL != "https://{{service}}/{{version}}" || tab.Dirty {
				t.Fatalf("URL = %q, dirty = %t", tab.Request.URL, tab.Dirty)
			}
		})
	}
}

func TestSelectEnvironmentFromMissingURLVariable(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.App.S = i18n.For(i18n.En)
	env, err := h.Svc.Environments.Create("Development Environment")
	if err != nil {
		t.Fatal(err)
	}

	tab := h.App.Active()
	tab.Request.URL = "https://{{service}}"
	requestRepaint(h)
	field := &h.App.requestTab(tab).urlField
	token := field.tokens[0].rect
	if err := h.D.Move(token.X+token.Width/2, token.Y+token.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Advance(varHoverOpenDelay + 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Request.VarChooseEnv)
	h.click(env.Name)
	if active, ok := h.App.activeEnvironment(model.Collection{}); !ok || active.ID != env.ID {
		t.Fatalf("active environment = %+v, found = %t", active, ok)
	}
}
