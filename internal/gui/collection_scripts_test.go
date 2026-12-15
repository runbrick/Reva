package gui

import (
	"context"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
)

func TestCollectionSettingsScriptsSaveDiscardAndPersist(t *testing.T) {
	svc, dir := importRegressionServices(t)
	col, err := svc.Collections.Create("Scripted")
	authMust(t, err)
	folder, err := svc.Collections.AddFolder(col.ID, "", "Folder")
	authMust(t, err)
	h := newHarness(t, svc)
	tab := h.App.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsGeneral)
	requestRepaint(h)
	collectionsOption(h, h.App.S.Scripts.Title)
	if tab.Dirty || h.App.collections.settings[tab.ID].section != collectionSettingsScripts {
		t.Fatal("scripts section did not open clean")
	}
	if !collectionHelpShown(h, h.App.S.Scripts.CollectionHelp) {
		t.Fatal("collection script help missing")
	}
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type(`pm.variables.set("colKey", "draft");`); err != nil {
		t.Fatal(err)
	}
	d := h.App.collections.settings[tab.ID]
	if !tab.Dirty || !strings.Contains(d.preScript, "draft") {
		t.Fatalf("pre-script edit did not mark dirty: %q", d.preScript)
	}
	h.click(h.App.S.Scripts.Tests)
	focusScriptEditor(t, h, h.App.S.Scripts.Tests)
	if err := h.D.Type(`pm.test("collection ok", function(){ pm.response.to.have.status(200); });`); err != nil {
		t.Fatal(err)
	}
	d = h.App.collections.settings[tab.ID]
	if !strings.Contains(d.testScript, "collection ok") {
		t.Fatalf("test-script edit missing: %q", d.testScript)
	}
	stored, _ := h.Svc.Collections.Get(col.ID)
	if stored.PreScript != "" || stored.TestScript != "" {
		t.Fatal("unsaved draft modified the stored collection")
	}
	h.click(h.App.S.Collections.Save)
	h.pump()
	stored, _ = h.Svc.Collections.Get(col.ID)
	if stored.PreScript != d.savedPreScript || stored.TestScript != d.savedTestScript || !strings.Contains(stored.PreScript, "draft") || !strings.Contains(stored.TestScript, "collection ok") || tab.Dirty {
		t.Fatalf("saved collection scripts = %q / %q", stored.PreScript, stored.TestScript)
	}
	reopened, err := store.Open(dir)
	authMust(t, err)
	onDisk, _ := reopened.Collections().Get(col.ID)
	if onDisk.PreScript != stored.PreScript || onDisk.TestScript != stored.TestScript {
		t.Fatal("collection scripts did not persist to the real store")
	}
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if err := h.D.Type("changed"); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Collections.DiscardReload)
	d = h.App.collections.settings[tab.ID]
	if tab.Dirty || d.preScript != stored.PreScript || d.testScript != stored.TestScript {
		t.Fatalf("discard did not restore saved scripts: %q", d.preScript)
	}
	folderTab := h.App.openCollectionSettings(collectionNode{collectionID: col.ID, id: folder.ID}, collectionSettingsGeneral)
	requestRepaint(h)
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Scripts.Title {
			t.Fatalf("folder settings offered collection scripts section: %+v", hit)
		}
	}
	_ = folderTab
}

func TestCollectionScriptsRunOnSendAndKeepRequestScripts(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("Scripted")
	authMust(t, err)
	col.PreScript = `pm.request.headers.upsert({key:"X-Collection", value:"from-collection"}); pm.variables.set("colVar", "collected");`
	col.TestScript = `pm.test("collection test", function(){ pm.expect(pm.variables.get("colVar")).to.equal("collected"); pm.response.to.have.status(200); });`
	authMust(t, h.Svc.Collections.Save(col))
	req := model.NewRequest("scripted-request")
	req.Name, req.URL = "Scripted request", "https://example.test/{{colVar}}"
	req.PreScript = `pm.request.headers.upsert({key:"X-Request", value:"from-request"});`
	req.TestScript = `pm.test("request test", function(){ pm.expect(pm.variables.get("colVar")).to.equal("collected"); });`
	saved, err := h.Svc.Collections.SaveRequest(col.ID, "", req)
	authMust(t, err)
	h.App.OpenRequest(saved, col.ID)
	tab := h.App.Active()
	received := make(chan model.Request, 1)
	h.Svc.Requests.(*fake.Requests).Fn = func(_ context.Context, got model.Request) (model.Response, error) {
		received <- got
		return model.Response{StatusCode: 200, Status: "200 OK"}, nil
	}
	h.pump()
	h.click(h.App.S.Request.Send)
	h.waitFor("collection scripted send", func() bool { return tab.Response != nil })
	got := <-received
	if got.URL != "https://example.test/collected" || headerValue(got.Headers, "X-Collection") != "from-collection" || headerValue(got.Headers, "X-Request") != "from-request" {
		t.Fatalf("sent request = %+v", got)
	}
	if len(tab.Tests) != 2 || tab.Tests[0].Name != "request test" || tab.Tests[1].Name != "collection test" || !tab.Tests[0].Passed || !tab.Tests[1].Passed {
		t.Fatalf("test results = %+v", tab.Tests)
	}
	if saved.Headers != nil || strings.Contains(saved.URL, "collected") {
		t.Fatal("collection scripts mutated the saved request")
	}
}

func TestCollectionPreScriptRepairsInheritedAuthBeforeValidation(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("Auth scripts")
	authMust(t, err)
	col.Auth = model.Auth{Type: model.AuthBearer, Token: "{{token}}"}
	col.Variables = []model.KV{{Key: "token", Value: "bad\r\nvalue"}}
	col.PreScript = `pm.variables.set("token", "fixed");`
	authMust(t, h.Svc.Collections.Save(col))
	req := model.NewRequest("auth-scripted")
	req.Name, req.URL, req.Auth = "Inherited", "https://example.test/", model.Auth{Type: model.AuthInherit}
	saved, err := h.Svc.Collections.SaveRequest(col.ID, "", req)
	authMust(t, err)
	h.App.OpenRequest(saved, col.ID)
	tab := h.App.Active()
	sent := make(chan model.Request, 1)
	h.Svc.Requests.(*fake.Requests).Fn = func(_ context.Context, got model.Request) (model.Response, error) {
		sent <- got
		return model.Response{StatusCode: 200, Status: "200 OK"}, nil
	}
	h.pump()
	h.click(h.App.S.Request.Send)
	h.waitFor("auth fixed by collection pre-script", func() bool { return tab.Response != nil || tab.Err != "" })
	if tab.Response == nil || tab.Err != "" {
		t.Fatalf("send failed before collection pre-script: err=%q", tab.Err)
	}
	if got := <-sent; got.Auth.Type != model.AuthBearer || got.Auth.Token != "fixed" {
		t.Fatalf("sent auth = %+v", got.Auth)
	}
}

func TestCollectionSettingsScriptsShowInBothLanguages(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		svc, _ := importRegressionServices(t)
		settings := svc.Settings.Get()
		settings.Language = lang
		authMust(t, svc.Settings.Save(settings))
		col, err := svc.Collections.Create("Scripted")
		authMust(t, err)
		h := newHarness(t, svc)
		h.App.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsScripts)
		requestRepaint(h)
		s := h.App.S.Scripts
		if strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.CollectionHelp) == "" || !collectionHelpShown(h, s.CollectionHelp) || !h.shows(s.PreRequest) || !h.shows(s.Tests) || !h.shows(s.Snippets) {
			t.Fatalf("%s: collection script UI missing strings", lang)
		}
	}
}

func collectionHelpShown(h *harness, help string) bool {
	runes := []rune(help)
	if len(runes) > 10 {
		runes = runes[:10]
	}
	return h.shows(string(runes))
}

func headerValue(headers []model.KV, name string) string {
	for _, header := range headers {
		if strings.EqualFold(header.Key, name) {
			return header.Value
		}
	}
	return ""
}
