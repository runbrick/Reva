package gui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func envReplaceField(h *harness, label, value string) {
	h.t.Helper()
	envClickField(h, label)
	if handled, err := h.D.Shortcut('a'); err != nil || !handled {
		h.t.Fatalf("select field text: handled=%v err=%v", handled, err)
	}
	if err := h.D.Type(value); err != nil {
		h.t.Fatal(err)
	}
}

func envClickField(h *harness, label string) {
	h.t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label && hit.Role == gfx.RoleTextField {
			b := hit.Bounds
			if err := h.D.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				h.t.Fatal(err)
			}
			return
		}
	}
	h.t.Fatalf("no text field %q", label)
}

func envSelect(h *harness, name string) {
	h.t.Helper()
	h.click(h.App.S.Env.SelectEnvironment)
	h.click(name)
}

func envCaptureRequests(h *harness) <-chan model.Request {
	h.t.Helper()
	received := make(chan model.Request, 8)
	h.Svc.Requests.(*fake.Requests).Fn = func(_ context.Context, req model.Request) (model.Response, error) {
		received <- req
		return model.Response{StatusCode: 200, URL: req.URL}, nil
	}
	return received
}

func envSend(h *harness, received <-chan model.Request) model.Request {
	h.t.Helper()
	h.click("Send")
	h.waitFor("environment request", func() bool { return !h.App.Active().Sending && h.App.Active().Response != nil })
	select {
	case req := <-received:
		return req
	default:
		h.t.Fatal("request fake did not receive the send")
		return model.Request{}
	}
}

func envManage(h *harness) {
	h.t.Helper()
	h.click(h.App.S.Env.SelectEnvironment)
	h.click(h.App.S.Env.Manage)
	if h.App.Section != SectionEnvironments || h.App.Main != PageWorkbench || !h.App.envReady() {
		h.t.Fatal("Manage environments did not open the environment page")
	}
}

func envAction(h *harness, name, action string) {
	h.t.Helper()
	h.click(name)
	found := false
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == name {
			found = true
			continue
		}
		if found && hit.Label == h.App.S.Env.Actions {
			b := hit.Bounds
			if err := h.D.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				h.t.Fatal(err)
			}
			h.click(action)
			return
		}
	}
	h.t.Fatalf("no actions for %q", name)
}

// envCreateCollection adds a collection holding the given environments, the
// first of them active.
func envCreateCollection(t *testing.T, svc service.Services, name string, envs ...model.Environment) model.Collection {
	t.Helper()
	col, err := svc.Collections.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range envs {
		addEnv(t, svc, col.ID, env)
	}
	if len(envs) > 0 {
		useEnv(t, svc, col.ID, envs[0].ID)
	}
	col, _ = svc.Collections.Get(col.ID)
	return col
}

func envStored(t *testing.T, svc service.Services, collectionID string) model.CollectionEnvironmentScope {
	t.Helper()
	col, ok := svc.Collections.Get(collectionID)
	if !ok || col.EnvironmentScope == nil {
		t.Fatalf("collection %q has no environments", collectionID)
	}
	return *col.EnvironmentScope
}

// envPickCollection chooses the collection shown on the environment page.
func envPickCollection(h *harness, name string) {
	h.t.Helper()
	h.click(h.App.S.Env.Collection)
	collectionsOption(h, name)
	h.pump()
}

func envURLField(h *harness) string {
	return h.App.S.Collections.BaseURL + " · " + h.App.S.Collections.DefaultModule
}

func TestEnvironmentCreateSelectAndSend(t *testing.T) {
	for _, language := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(language+"/"+theme, func(t *testing.T) {
				svc := fake.New()
				settings := svc.Settings.Get()
				settings.Language, settings.Theme, settings.HistoryLimit = language, theme, 37
				if err := svc.Settings.Save(settings); err != nil {
					t.Fatal(err)
				}
				col := envCreateCollection(t, svc, "Orders")
				h := newHarness(t, svc)
				received := envCaptureRequests(h)
				envManage(h)
				if !h.shows(h.App.S.Env.Empty) {
					t.Fatal("missing empty environment page")
				}
				h.click(h.App.S.Env.New)
				created := envStored(t, svc, col.ID)
				if len(created.Local) != 1 || created.ActiveID != created.Local[0].ID {
					t.Fatalf("the first environment was not stored as active: %+v", created)
				}
				envReplaceField(h, h.App.S.Env.Name, "Development")
				h.click(h.App.S.Common.Add)
				envClickField(h, h.App.S.Common.Key)
				if err := h.D.Type("host"); err != nil {
					t.Fatal(err)
				}
				h.typeInto(h.App.S.Common.Value, "https://dev.example.test")
				h.typeInto(h.App.S.Request.Description, "Development host")
				if !h.shows(h.App.S.Env.Unsaved) || !h.App.env.current().dirty() {
					t.Fatal("editor did not show unsaved changes")
				}
				before := envStored(t, svc, col.ID).Local[0]
				if before.Name == "Development" || len(before.Variables) != 0 {
					t.Fatal("typing changed stored environment before Save")
				}
				h.click(h.App.S.Env.Save)
				envs := envStored(t, svc, col.ID).Local
				want := []model.KV{{Key: "host", Value: "https://dev.example.test", Description: "Development host"}}
				if len(envs) != 1 || envs[0].Name != "Development" || !reflect.DeepEqual(envs[0].Variables, want) || h.App.env.current().dirty() {
					t.Fatalf("saved environments: %+v", envs)
				}
				h.click(h.App.S.Shell.APIs)
				h.App.Active().Request.URL = "{{host}}/users"
				h.pump()
				if req := envSend(h, received); req.URL != "https://dev.example.test/users" {
					t.Fatalf("sent URL %q", req.URL)
				}
				reopened := newHarness(t, svc)
				if reopened.App.env.activeID != envs[0].ID || !reopened.shows("Development") {
					t.Fatal("selection was not restored")
				}
				envSelect(h, h.App.S.Env.NoEnvironment)
				if got := activeEnvID(t, svc, col.ID); got != "" {
					t.Fatalf("No environment left %q active", got)
				}
				if req := envSend(h, received); req.URL != "{{host}}/users" {
					t.Fatalf("No environment sent URL %q", req.URL)
				}
				envManage(h)
				h.click(h.App.S.Env.New)
				if len(envStored(t, svc, col.ID).Local) != 2 || activeEnvID(t, svc, col.ID) != "" {
					t.Fatal("a later environment replaced the user's selection")
				}
			})
		}
	}
}

func TestEnvironmentPageWithoutCollections(t *testing.T) {
	h := newHarness(t)
	h.click(h.App.S.Shell.Environments)
	if !h.shows(h.App.S.Env.NoCollections) {
		t.Fatal("page does not explain that environments need a collection")
	}
	h.click(h.App.S.Env.GoToCollections)
	if h.App.Section != SectionAPIs || len(h.Svc.Collections.List()) != 0 {
		t.Fatal("Go to collections did not navigate, or created data")
	}
}

func TestEnvironmentOverridesCollectionVariables(t *testing.T) {
	h := newHarness(t)
	received := envCaptureRequests(h)
	env := model.Environment{ID: "dev", Name: "Development", Variables: []model.KV{
		{Key: "host", Value: "https://env.example.test"},
		{Key: "host", Value: "https://disabled.example.test", Disabled: true},
	}}
	col := envCreateCollection(t, h.Svc, "Collection", env)
	col.Variables = []model.KV{{Key: "host", Value: "https://collection.example.test"}, {Key: "path", Value: "users"}}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	h.App.Active().CollectionID = col.ID
	h.App.Active().Request.URL = "{{host}}/{{path}}"
	h.pump()
	want := append(append([]model.KV(nil), col.Variables...), env.Variables[0])
	if got := h.App.Vars(); !reflect.DeepEqual(got, want) {
		t.Fatalf("variable precedence: got %+v want %+v", got, want)
	}
	if req := envSend(h, received); req.URL != "https://env.example.test/users" {
		t.Fatalf("environment override: %q", req.URL)
	}
	envSelect(h, h.App.S.Env.NoEnvironment)
	if req := envSend(h, received); req.URL != "https://collection.example.test/users" {
		t.Fatalf("collection fallback: %q", req.URL)
	}
	// Returned variables belong to the send, not the service's backing slice.
	vs := h.App.Vars()
	vs[0].Value = "changed"
	stored, _ := h.Svc.Collections.Get(col.ID)
	if stored.Variables[0].Value != col.Variables[0].Value {
		t.Fatal("Vars aliases stored collection variables")
	}
}

func TestEnvironmentUnresolvedVarsAndTooltip(t *testing.T) {
	h := newHarness(t)
	h.App.Active().Request.URL = "https://{{missing}}/{{ missing }}/{{known}}"
	h.App.Active().Request.Headers = []model.KV{
		{Key: "X-Token", Value: "{{token}}/{{missing}}"},
		{Key: "{{ignored-key}}", Value: "literal"},
		{Key: "X-Disabled", Value: "{{ignored-value}}", Disabled: true},
	}
	envCreateCollection(t, h.Svc, "Collection", model.Environment{ID: "dev", Name: "Development", Variables: []model.KV{
		{Key: "known", Value: "value"}, {Key: "token", Value: "disabled", Disabled: true},
	}})
	if err := h.D.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	if got := h.App.UnresolvedVars(); !reflect.DeepEqual(got, []string{"missing", "token"}) {
		t.Fatalf("unresolved variables: %q", got)
	}
	badge := fmt.Sprintf(h.App.S.Env.Unresolved, 2)
	if h.shows(badge) {
		t.Fatal("warning should be a compact dot, not a text badge")
	}
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == badge {
			if err := h.D.Move(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := h.D.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			if !h.shows(h.App.S.Env.UnresolvedTip + "missing, token") {
				t.Fatal("tooltip does not list unresolved names")
			}
			return
		}
	}
	t.Fatal("warning badge cannot be hovered")
}

func TestEnvironmentSidebarRenameDuplicateDelete(t *testing.T) {
	h := newHarness(t)
	original := model.Environment{Version: model.SchemaVersion, ID: "original", Name: "Original", Variables: []model.KV{{Key: "host", Value: "original", Description: "Original host"}}}
	col := envCreateCollection(t, h.Svc, "Orders", original)
	col.EnvironmentScope.ModuleURLs = []model.ModuleURL{{EnvironmentID: original.ID, ModuleID: model.DefaultModule, URL: "https://original.test"}}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	h.pump()
	envManage(h)
	envAction(h, original.Name, h.App.S.Env.Rename)
	envReplaceField(h, h.App.S.Env.Name, "Renamed")
	h.click(h.App.S.Env.Save)
	if stored := envStored(t, h.Svc, col.ID); stored.Local[0].Name != "Renamed" {
		t.Fatalf("rename did not persist: %+v", stored)
	}
	envAction(h, "Renamed", h.App.S.Env.Duplicate)
	scope := envStored(t, h.Svc, col.ID)
	if len(scope.Local) != 2 || scope.ActiveID != original.ID {
		t.Fatalf("duplicate not persisted or changed the selection: %+v", scope)
	}
	dup := h.App.env.current()
	dupID, dupName := dup.id, dup.name
	if dupID == original.ID || dupName != fmt.Sprintf(h.App.S.Env.CopyName, "Renamed") {
		t.Fatal("duplicate did not get a new identity and name")
	}
	if scope.Prefix(dupID, model.DefaultModule) != "https://original.test" {
		t.Fatalf("duplicate lost module URLs: %+v", scope.ModuleURLs)
	}
	envReplaceField(h, h.App.S.Common.Value, "copy value")
	envReplaceField(h, envURLField(h), "https://copy.test")
	h.click(h.App.S.Env.Save)
	scope = envStored(t, h.Svc, col.ID)
	if v := scope.Local[0].Variables[0]; v.Value != "original" || v.Description != "Original host" || scope.Prefix(original.ID, model.DefaultModule) != "https://original.test" {
		t.Fatalf("duplicate aliases the original: %+v", scope)
	}
	h.click(h.App.S.Shell.APIs)
	envSelect(h, dupName)
	envManage(h)
	envAction(h, dupName, h.App.S.Env.Delete)
	if !h.App.env.deleteOpen || !h.shows(dupName) {
		t.Fatalf("delete missing confirmation: %+v", h.D.Snapshot().Labels)
	}
	h.click(h.App.S.Env.Cancel)
	if len(envStored(t, h.Svc, col.ID).Local) != 2 {
		t.Fatal("cancel deleted the environment")
	}
	envAction(h, dupName, h.App.S.Env.Delete)
	h.click(h.App.S.Env.Delete)
	scope = envStored(t, h.Svc, col.ID)
	if len(scope.Local) != 1 || scope.ActiveID != "" || scope.Prefix(dupID, model.DefaultModule) != "" || len(scope.ModuleURLs) != 1 {
		t.Fatalf("delete did not clear the environment, its URLs and the selection: %+v", scope)
	}
	if h.App.env.current().id != original.ID {
		t.Fatal("deleting selected environment did not choose remaining row")
	}
}

func TestEnvironmentPageDiscardShortcutAndRowIdentity(t *testing.T) {
	h := newHarness(t)
	env := model.Environment{Version: model.SchemaVersion, ID: "dev", Name: "Development", Variables: []model.KV{{Key: "first", Value: "one"}, {Key: "second", Value: "two"}}}
	col := envCreateCollection(t, h.Svc, "Orders", env)
	h.pump()
	envManage(h)
	var secondValueID gfx.ID
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Common.Value {
			secondValueID = hit.ID
		}
	}
	h.click(h.App.S.Common.Delete)
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Common.Value && hit.ID != secondValueID {
			t.Fatal("deleting first row changed surviving field identity")
		}
	}
	envReplaceField(h, h.App.S.Common.Value, "discarded")
	envReplaceField(h, envURLField(h), "https://discarded.test")
	h.click(h.App.S.Env.Discard)
	scope := envStored(t, h.Svc, col.ID)
	if !reflect.DeepEqual(scope.Local[0], env) || len(scope.ModuleURLs) != 0 || h.App.env.current().dirty() || len(h.App.env.current().variables) != 2 {
		t.Fatal("Discard did not restore service snapshot")
	}
	if h.shows("discarded") {
		t.Fatal("discarded text is still on screen")
	}
	envReplaceField(h, h.App.S.Common.Value, "saved by shortcut")
	handled, err := h.D.ShortcutChord(ui.Primary, 's')
	if err != nil || !handled {
		t.Fatalf("Primary+S: handled=%v err=%v", handled, err)
	}
	if envStored(t, h.Svc, col.ID).Local[0].Variables[0].Value != "saved by shortcut" || h.App.env.current().dirty() {
		t.Fatal("Primary+S did not save current environment")
	}
	h.click(h.App.S.Common.Key) // first row's enabled checkbox
	h.click(h.App.S.Env.Save)
	if !envStored(t, h.Svc, col.ID).Local[0].Variables[0].Disabled {
		t.Fatal("enabled toggle was not saved")
	}
}

func TestEnvironmentModuleURLsPersist(t *testing.T) {
	svc, _ := importRegressionServices(t)
	col := envCreateCollection(t, svc, "Shop", model.Environment{ID: "dev", Name: "Development"}, model.Environment{ID: "prod", Name: "Production"})
	h := newHarness(t, svc)
	envManage(h)
	h.typeInto(envURLField(h), "https://dev.shop.test")
	if !h.App.env.current().dirty() || len(envStored(t, svc, col.ID).ModuleURLs) != 0 {
		t.Fatal("URL edit did not stay a draft until Save")
	}
	h.click("Production")
	h.typeInto(envURLField(h), "https://shop.test")
	// The header above the field enables Save on the frame the edit asks for.
	if err := h.D.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if tabsHit(t, h, h.App.S.Env.Save).Disabled {
		t.Fatal("editing a module URL left Save disabled")
	}
	h.click(h.App.S.Env.Save)
	scope := envStored(t, svc, col.ID)
	if scope.Prefix("prod", model.DefaultModule) != "https://shop.test" || scope.Prefix("dev", model.DefaultModule) != "" {
		t.Fatalf("saving one environment wrote the wrong URLs: %+v", scope.ModuleURLs)
	}
	h.click("Development")
	h.click(h.App.S.Env.Save)
	reopened := newHarness(t, svc)
	envManage(reopened)
	if !reopened.shows("https://dev.shop.test") {
		t.Fatal("module URL was not shown after reopening")
	}
	envReplaceField(reopened, envURLField(reopened), "https://changed.test")
	reopened.click(reopened.App.S.Env.Save)
	scope = envStored(t, svc, col.ID)
	if scope.Prefix("dev", model.DefaultModule) != "https://changed.test" || scope.Prefix("prod", model.DefaultModule) != "https://shop.test" {
		t.Fatalf("edited URLs: %+v", scope.ModuleURLs)
	}
}

// Environment IDs are only unique within a collection, so both collections
// here use the same one.
func TestEnvironmentDraftsSurviveRowSectionAndCollectionSwitches(t *testing.T) {
	h := newHarness(t)
	alpha := envCreateCollection(t, h.Svc, "Alpha",
		model.Environment{ID: "shared", Name: "First", Variables: []model.KV{{Key: "host", Value: "alpha"}}},
		model.Environment{ID: "second", Name: "Second"})
	beta := envCreateCollection(t, h.Svc, "Beta",
		model.Environment{ID: "shared", Name: "Third", Variables: []model.KV{{Key: "host", Value: "beta"}}})
	h.pump()
	envManage(h)
	if !h.shows("alpha") {
		t.Fatal("page did not default to the current collection")
	}
	envReplaceField(h, h.App.S.Common.Value, "alpha draft")
	h.click("Second")
	envReplaceField(h, h.App.S.Env.Name, "Second draft")
	envPickCollection(h, "Beta")
	if !h.shows("beta") || h.shows("alpha draft") || h.shows("Second") {
		t.Fatalf("switching collections kept the other collection on screen: %+v", h.D.Snapshot().Labels)
	}
	envReplaceField(h, h.App.S.Common.Value, "beta draft")
	h.click(h.App.S.Shell.APIs)
	h.click(h.App.S.Shell.Environments)
	if h.App.env.collectionID != alpha.ID {
		t.Fatal("reopening the page did not show the current collection")
	}
	envPickCollection(h, "Beta")
	if !h.shows("beta draft") {
		t.Fatal("section switch lost the draft")
	}
	envPickCollection(h, "Alpha")
	h.click("First")
	if !h.shows("alpha draft") || h.shows("beta draft") {
		t.Fatal("collection switch lost a draft or showed the other one")
	}
	h.click(h.App.S.Env.Save)
	if got := envStored(t, h.Svc, alpha.ID); got.Local[0].Variables[0].Value != "alpha draft" || got.Local[1].Name != "Second" {
		t.Fatalf("saving one draft wrote the wrong environments: %+v", got.Local)
	}
	if got := envStored(t, h.Svc, beta.ID); got.Local[0].Variables[0].Value != "beta" {
		t.Fatalf("saving Alpha wrote Beta's draft: %+v", got.Local)
	}
	h.click("Second")
	if h.App.env.current().name != "Second draft" {
		t.Fatal("saving lost another row's draft")
	}
	envPickCollection(h, "Beta")
	h.click(h.App.S.Env.Save)
	if got := envStored(t, h.Svc, beta.ID); got.Local[0].Variables[0].Value != "beta draft" {
		t.Fatalf("Beta draft was not saved: %+v", got.Local)
	}
}

func TestEnvironmentSelectorSwitchesAndEditsCurrent(t *testing.T) {
	h := newHarness(t)
	col := envCreateCollection(t, h.Svc, "Orders", model.Environment{ID: "dev", Name: "Development"}, model.Environment{ID: "prod", Name: "Production"})
	h.pump()
	envSelect(h, "Production")
	if activeEnvID(t, h.Svc, col.ID) != "prod" {
		t.Fatal("selector did not persist the choice")
	}
	envSelect(h, h.App.S.Env.EditCurrent)
	if h.App.Section != SectionEnvironments || h.App.env.current().id != "prod" {
		t.Fatal("Edit current did not open the active environment")
	}
	h.click("Development")
	if activeEnvID(t, h.Svc, col.ID) != "prod" {
		t.Fatal("selecting a row on the page changed the active environment")
	}
	h.click(h.App.S.Shell.APIs)
	envSelect(h, h.App.S.Env.NoEnvironment)
	h.click(h.App.S.Env.SelectEnvironment)
	if slices.Contains(h.hitLabels(), h.App.S.Env.EditCurrent) {
		t.Fatal("Edit current offered without an active environment")
	}
}

func TestEnvironmentSidebarKeyboardContextMenu(t *testing.T) {
	h := newHarness(t)
	col := envCreateCollection(t, h.Svc, "Orders", model.Environment{ID: "dev", Name: "Development"})
	h.pump()
	envManage(h)
	h.click("Development")
	if err := h.D.Key(gfx.KeyF10, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Env.Duplicate)
	if len(envStored(t, h.Svc, col.ID).Local) != 2 {
		t.Fatal("context menu did not duplicate the environment")
	}
}

type envFailCollections struct {
	service.CollectionService
	fail bool
}

func (s *envFailCollections) Save(col model.Collection) error {
	if s.fail {
		return errors.New("write failed")
	}
	return s.CollectionService.Save(col)
}

func envFailingServices() (service.Services, *envFailCollections) {
	svc := fake.New()
	failing := &envFailCollections{CollectionService: svc.Collections}
	svc.Collections = failing
	return svc, failing
}

func TestEnvironmentSaveFailureKeepsDraftForRetry(t *testing.T) {
	svc, failing := envFailingServices()
	col := envCreateCollection(t, svc, "Orders", model.Environment{ID: "dev", Name: "Development"})
	h := newHarness(t, svc)
	envManage(h)
	envReplaceField(h, h.App.S.Env.Name, "Retry")
	failing.fail = true
	h.click(h.App.S.Env.Save)
	if !h.shows("write failed") || h.App.env.current() == nil || !h.App.env.current().dirty() {
		t.Fatal("failed Save lost draft or hid error")
	}
	if envStored(t, svc, col.ID).Local[0].Name != "Development" {
		t.Fatal("failed Save changed the stored environment")
	}
	failing.fail = false
	h.click(h.App.S.Env.Save)
	if envs := envStored(t, svc, col.ID).Local; len(envs) != 1 || envs[0].Name != "Retry" {
		t.Fatalf("retry lost edits: %+v", envs)
	}
}

func TestEnvironmentNameRequiredBeforeSaving(t *testing.T) {
	h := newHarness(t)
	col := envCreateCollection(t, h.Svc, "Orders")
	envManage(h)
	h.click(h.App.S.Env.New)
	envReplaceField(h, h.App.S.Env.Name, "  ")
	h.click(h.App.S.Env.Save)
	if !h.shows(h.App.S.Env.NameRequired) || envStored(t, h.Svc, col.ID).Local[0].Name != h.App.S.Env.NewEnvironment {
		t.Fatal("blank name was saved or validation was hidden")
	}
	envReplaceField(h, h.App.S.Env.Name, "  Development  ")
	h.click(h.App.S.Env.Save)
	if envs := envStored(t, h.Svc, col.ID).Local; len(envs) != 1 || envs[0].Name != "Development" {
		t.Fatalf("name correction was not saved: %+v", envs)
	}
}

func TestEnvironmentSelectionFailureKeepsStoredChoice(t *testing.T) {
	svc, failing := envFailingServices()
	col := envCreateCollection(t, svc, "Orders", model.Environment{ID: "dev", Name: "Development"})
	useEnv(t, svc, col.ID, "")
	h := newHarness(t, svc)
	failing.fail = true
	envSelect(h, "Development")
	if activeEnvID(t, svc, col.ID) != "" || !h.shows(h.App.S.Env.Error) {
		t.Fatal("failed selection was persisted or not reported")
	}
	if len(h.App.Vars()) != 0 || !h.shows(h.App.S.Env.NoEnvironment) {
		t.Fatal("failed selection was used instead of the stored one")
	}
}

func TestEnvironmentDeleteFailureKeepsConfirmationAndCanRetry(t *testing.T) {
	svc, failing := envFailingServices()
	col := envCreateCollection(t, svc, "Orders", model.Environment{ID: "a", Name: "Alpha"})
	h := newHarness(t, svc)
	envManage(h)
	envAction(h, "Alpha", h.App.S.Env.Delete)
	failing.fail = true
	h.click(h.App.S.Env.Delete)
	if !h.shows("write failed") || !h.App.env.deleteOpen || len(envStored(t, svc, col.ID).Local) != 1 || activeEnvID(t, svc, col.ID) != "a" {
		t.Fatal("failed delete lost environment or active selection")
	}
	failing.fail = false
	h.click(h.App.S.Env.Delete)
	if h.App.env.deleteOpen || len(envStored(t, svc, col.ID).Local) != 0 || activeEnvID(t, svc, col.ID) != "" {
		t.Fatal("delete retry did not finish")
	}
	if !h.shows(h.App.S.Env.Empty) {
		t.Fatal("last deletion did not show empty state")
	}
}

func TestEnvironmentWindowCloseSavesDraftsOfEveryCollection(t *testing.T) {
	h := newHarness(t)
	alpha := envCreateCollection(t, h.Svc, "Alpha", model.Environment{ID: "shared", Name: "First"})
	beta := envCreateCollection(t, h.Svc, "Beta", model.Environment{ID: "shared", Name: "Third"})
	h.pump()
	envManage(h)
	envReplaceField(h, h.App.S.Env.Name, "Alpha edited")
	envPickCollection(h, "Beta")
	envReplaceField(h, h.App.S.Env.Name, "  ")
	allowed := false
	saveAndExit := func() {
		t.Helper()
		h.App.handleWindowCloseRequest(func() { allowed = true })
		repaintTabs(t, h)
		if allowed || !h.shows(h.App.S.Titlebar.CloseUnsavedChanges) {
			t.Fatal("window close should explain that there are unsaved changes")
		}
		collectionsOption(h, h.App.S.Titlebar.CloseExit)
		h.pump()
		collectionsOption(h, h.App.S.Titlebar.CloseSaveExit)
		h.pump()
	}
	saveAndExit()
	if allowed || h.App.env.collectionID != beta.ID || !h.shows(h.App.S.Env.NameRequired) {
		t.Fatal("a blank environment name did not stop the exit on its editor")
	}
	envReplaceField(h, h.App.S.Env.Name, "Beta edited")
	h.click(h.App.S.Shell.APIs)
	saveAndExit()
	if !allowed {
		t.Fatal("Save & Exit did not close")
	}
	if envStored(t, h.Svc, alpha.ID).Local[0].Name != "Alpha edited" || envStored(t, h.Svc, beta.ID).Local[0].Name != "Beta edited" {
		t.Fatal("Save & Exit lost an environment draft")
	}
}

func TestEnvironmentPageLayoutAtNarrowWidth(t *testing.T) {
	long := "A very long environment name that has to be shortened somewhere 一个非常长的环境名称需要被截断"
	for _, language := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(language+"/"+theme, func(t *testing.T) {
				svc := fake.New()
				settings := svc.Settings.Get()
				settings.Language, settings.Theme = language, theme
				if err := svc.Settings.Save(settings); err != nil {
					t.Fatal(err)
				}
				envCreateCollection(t, svc, long, model.Environment{ID: "dev", Name: long, Variables: []model.KV{{Key: "host", Value: "v"}}})
				h := newHarness(t, svc)
				if err := h.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				envManage(h)
				envReplaceField(h, h.App.S.Env.Name, long+" edited")
				// A long name may be cut off inside its own control, but must not
				// be drawn over or out of another.
				for _, problem := range headless.CheckLayout(h.D.Snapshot()) {
					if problem.Kind != "clipped" {
						t.Fatalf("layout problem: %+v", problem)
					}
				}
				for _, name := range []string{h.App.S.Env.Save, h.App.S.Env.Discard} {
					if b := tabsHit(t, h, name).Bounds; b.X+b.Width > 960 || b.Width < Space6 {
						t.Fatalf("%s is off screen or squeezed: %+v", name, b)
					}
				}
			})
		}
	}
}

func BenchmarkEnvironmentPaint(b *testing.B) {
	for _, editor := range []bool{false, true} {
		b.Run(fmt.Sprintf("editor=%v", editor), func(b *testing.B) {
			svc := fake.New()
			addEnv(b, svc, "", model.Environment{ID: "dev", Name: "Development", Variables: []model.KV{{Key: "host", Value: "https://example.test"}}})
			a := New(svc)
			if editor {
				a.openEnvironments()
			}
			page := ui.NewPage(ui.PageConfig{View: a.Page, Theme: &a.theme})
			config := desktop.Configure(page, app.Config{Width: 1280, Height: 800})
			d, err := app.NewDriver(config, nil)
			if err != nil {
				b.Fatal(err)
			}
			defer d.Close()
			for range 5 {
				config.Invalidator.Invalidate()
				if err := d.Pump(); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				config.Invalidator.Invalidate()
				if err := d.Pump(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
