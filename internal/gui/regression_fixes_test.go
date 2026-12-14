package gui

import (
	"testing"
	"time"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/script"
)

func TestFoldAllIsNonDestructiveAndUnicodeReplaceSafe(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	tab := h.App.Active()
	orig := "{\n  \"user\": {\n    \"id\": 1\n  }\n}"
	tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: orig}
	h.click(h.App.S.Request.Body)
	h.pump()

	h.click(h.App.S.P3.EditorFoldAll)
	h.pump()
	if tab.Request.Body.Text != orig {
		t.Fatalf("Fold All mutated request body: got %q, want %q", tab.Request.Body.Text, orig)
	}
	if !h.App.requestTab(tab).editorEnhance.Folded {
		t.Fatal("expected Folded state to be true")
	}

	// Unicode case-folding (Turkish dotted I expands byte length under ToLower).
	got, n := ReplaceEditorMatches("İstanbul foo", "foo", "bar", false, true)
	if n != 1 || got != "İstanbul bar" {
		t.Fatalf("ReplaceEditorMatches Unicode = %q (%d), want %q (1)", got, n, "İstanbul bar")
	}
}

func TestNavigationFromEnvironmentsAndHistorySnapshot(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	h.App.Main = PageWorkbench
	h.App.Section = SectionEnvironments

	req := model.NewRequest("req-1")
	req.URL = "https://example.test/v1"
	h.App.OpenRequest(req, "")
	if h.App.Section != SectionAPIs || h.App.Main != PageWorkbench {
		t.Fatalf("OpenRequest left section=%v main=%v", h.App.Section, h.App.Main)
	}

	// Modify open tab, then open historical snapshot with same Request.ID.
	h.App.Active().Request.URL = "https://example.test/v2-edited"
	h.App.Active().Dirty = true
	histReq := req.Clone()
	histReq.URL = "https://example.test/v1-historical"
	h.App.openHistory(model.HistoryEntry{ID: "h1", Request: histReq, At: time.Now()}, false)
	if h.App.Active().Request.URL != "https://example.test/v1-historical" {
		t.Fatalf("openHistory jumped to edited tab: got %q", h.App.Active().Request.URL)
	}
}

func TestScriptVarWriteBackRespectsCollectionLocalEnvironment(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	settings := h.Svc.Settings.Get()
	settings.PersistScriptVars = true
	if err := h.Svc.Settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	col, err := h.Svc.Collections.Create("Scoped")
	if err != nil {
		t.Fatal(err)
	}
	localEnv := model.Environment{
		Version:   model.SchemaVersion,
		ID:        "local-env-1",
		Name:      "Local Dev",
		Variables: []model.KV{{Key: "tok", Value: "old"}},
	}
	col.EnvironmentScope = &model.CollectionEnvironmentScope{
		ActiveID: localEnv.ID,
		Local:    []model.Environment{localEnv},
	}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	tab := h.App.Active()
	tab.CollectionID = col.ID
	h.App.applyScriptVarWriteBack(tab, execution.Result{
		EnvMutations: []script.VarMutation{{Key: "tok", Value: "fresh"}},
	})
	if _, leaked := h.Svc.Environments.Get(localEnv.ID); leaked {
		t.Fatal("collection-local environment was mistakenly saved into global environments")
	}
	updatedCol, _ := h.Svc.Collections.Get(col.ID)
	gotEnv, ok := updatedCol.EnvironmentScope.FindLocal(localEnv.ID)
	if !ok || len(gotEnv.Variables) != 1 || gotEnv.Variables[0].Value != "fresh" {
		t.Fatalf("collection-local env not updated: %+v", gotEnv)
	}
}

func TestPreScriptEnvSetWritesBackByDefaultAndClearsUnresolved(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("协议化打包")
	if err != nil {
		t.Fatal(err)
	}
	localEnv := model.Environment{
		Version: model.SchemaVersion,
		ID:      "prod-local",
		Name:    "生产",
		Variables: []model.KV{
			{Key: "baseUrl", Value: "example.test"},
			{Key: "accessKey", Value: "ak"},
			{Key: "secretKey", Value: "sk"},
		},
	}
	col.EnvironmentScope = &model.CollectionEnvironmentScope{
		ActiveID: localEnv.ID,
		Local:    []model.Environment{localEnv},
	}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	// Open Collection Settings -> Environments beforehand to verify live draft sync.
	settingsTab := h.App.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments)

	req := model.NewRequest("")
	req.Name = "red_web&F3_org"
	req.URL = "http://{{baseUrl}}"
	req.Headers = []model.KV{
		{Key: "X-Access-Key", Value: "{{accessKey}}"},
		{Key: "X-Timestamp", Value: "{{timestamp}}"},
		{Key: "X-Sign", Value: "{{sign}}"},
	}
	req.PreScript = `
		pm.environment.set("timestamp", "1700000000");
		pm.environment.set("sign", "deadbeef");
	`
	req, err = h.Svc.Collections.SaveRequest(col.ID, "", req)
	if err != nil {
		t.Fatal(err)
	}
	h.App.OpenRequest(req, col.ID)
	tab := h.App.Active()
	if unresolved := h.App.UnresolvedVars(); len(unresolved) != 2 {
		t.Fatalf("expected timestamp and sign unresolved before send, got %v", unresolved)
	}

	h.pump()
	h.click(h.App.S.Request.Send)
	h.waitFor("send with pre-script env write-back", func() bool { return !tab.Sending && tab.Response != nil })

	// Default settings must write pm.environment.set back to the active collection environment.
	updatedCol, _ := h.Svc.Collections.Get(col.ID)
	gotEnv, ok := updatedCol.EnvironmentScope.FindLocal(localEnv.ID)
	if !ok {
		t.Fatal("collection-local environment missing after send")
	}
	found := map[string]string{}
	for _, kv := range gotEnv.Variables {
		found[kv.Key] = kv.Value
	}
	if found["timestamp"] != "1700000000" || found["sign"] != "deadbeef" {
		t.Fatalf("pm.environment.set did not persist to active collection environment: %+v", gotEnv.Variables)
	}
	if unresolved := h.App.UnresolvedVars(); len(unresolved) != 0 {
		t.Fatalf("unresolved variables remained after pm.environment.set: %v", unresolved)
	}
	// Already-open clean collection settings tab must reflect the written variables too.
	draftEnv, ok := h.App.collections.settings[settingsTab.ID].environments.scope.FindLocal(localEnv.ID)
	if !ok || len(draftEnv.Variables) != 5 {
		t.Fatalf("open collection settings env draft was not synced: %+v", draftEnv.Variables)
	}

	// Disabling script variable persistence stops write-back.
	s := h.Svc.Settings.Get()
	s.DisablePersistScriptVars = true
	if err := h.Svc.Settings.Save(s); err != nil {
		t.Fatal(err)
	}
	tab.Request.PreScript = `pm.environment.set("sign", "should-not-persist");`
	h.click(h.App.S.Request.Send)
	h.waitFor("second send with write-back disabled", func() bool { return !tab.Sending })
	updatedCol, _ = h.Svc.Collections.Get(col.ID)
	gotEnv, _ = updatedCol.EnvironmentScope.FindLocal(localEnv.ID)
	for _, kv := range gotEnv.Variables {
		if kv.Key == "sign" && kv.Value != "deadbeef" {
			t.Fatalf("write-back happened while DisablePersistScriptVars=true: %+v", gotEnv.Variables)
		}
	}
}
