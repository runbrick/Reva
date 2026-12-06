package gui

import (
	"slices"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/vivaui/viva/gfx"
)

func TestCollectionEnvironmentSelectionAndVisibilityPersist(t *testing.T) {
	svc, dir := importRegressionServices(t)
	global := model.Environment{ID: "shared-dev", Name: "Development", Variables: []model.KV{{Key: "host", Value: "dev.example.test"}}}
	other := model.Environment{ID: "shared-stage", Name: "Staging", Variables: []model.KV{{Key: "host", Value: "stage.example.test"}}}
	authMust(t, svc.Environments.Save(global))
	authMust(t, svc.Environments.Save(other))
	settings := svc.Settings.Get()
	settings.Language, settings.ActiveEnvID = "en", global.ID
	authMust(t, svc.Settings.Save(settings))
	first, err := svc.Collections.Create("First workspace")
	authMust(t, err)
	second, err := svc.Collections.Create("Second workspace")
	authMust(t, err)
	h := newHarness(t, svc)
	firstRequest := model.NewRequest("first")
	firstRequest.URL = "https://{{host}}/first"
	secondRequest := model.NewRequest("second")
	secondRequest.URL = "https://{{host}}/second"
	h.App.OpenRequest(firstRequest, first.ID)
	firstTab := h.App.Active()
	requestRepaint(h)
	if h.App.env.activeID != "" {
		t.Fatal("new collection inherited the unfiled selection")
	}
	envSelect(h, global.Name)
	h.App.OpenRequest(secondRequest, second.ID)
	requestRepaint(h)
	envSelect(h, other.Name)
	updated, _ := svc.Environments.Get(global.ID)
	updated.Variables[0].Value = "new-dev.example.test"
	authMust(t, svc.Environments.Save(updated))
	firstCol, _ := svc.Collections.Get(first.ID)
	if env, ok := h.App.activeEnvironment(firstCol); !ok || env.Name != global.Name {
		t.Fatalf("background collection did not keep its own shared selection: %+v (%v)", env, ok)
	}
	secondCol, _ := svc.Collections.Get(second.ID)
	if env, ok := h.App.activeEnvironment(secondCol); !ok || env.Name != other.Name {
		t.Fatalf("second collection used a different selection: %+v (%v)", env, ok)
	}
	if got := h.App.VarsFor(firstTab); len(got) != 1 || got[0].Value != "new-dev.example.test" {
		t.Fatalf("background collection did not see the shared edit: %+v", got)
	}
	h.App.openCollectionSettings(collectionNode{collectionID: first.ID}, collectionSettingsGeneral)
	requestRepaint(h)
	collectionsOption(h, h.App.S.Collections.Environments)
	clickCollectionEnvironmentCheckbox(h, global.Name)
	if h.App.env.activeID != global.ID || !h.App.Active().Dirty {
		t.Fatal("an unsaved visibility edit changed the live picker or did not mark the tab dirty")
	}
	h.click(h.App.S.Collections.DiscardReload)
	if h.App.Active().Dirty || h.App.env.activeID != global.ID {
		t.Fatal("discard did not restore the visibility draft")
	}
	clickCollectionEnvironmentCheckbox(h, global.Name)
	clickCollectionEnvironmentCheckbox(h, other.Name)
	h.click(h.App.S.Collections.Save)
	h.click(h.App.S.Env.SelectEnvironment)
	if h.App.env.activeID != "" {
		t.Fatal("hidden environment was still active")
	}
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Layer > 0 && (hit.Label == global.Name || hit.Label == other.Name) {
			t.Fatalf("hidden environment %q was offered by the picker", hit.Label)
		}
	}
	if svc.Settings.Get() != settings || len(h.App.VarsFor(firstTab)) != 0 {
		t.Fatal("hiding a collection environment affected unrelated settings or request variables")
	}
	reopened, err := store.Open(dir)
	authMust(t, err)
	savedFirst, _ := reopened.Collections().Get(first.ID)
	savedSecond, _ := reopened.Collections().Get(second.ID)
	if savedFirst.EnvironmentScope.VisibleIDs == nil || len(savedFirst.EnvironmentScope.VisibleIDs) != 0 || savedFirst.EnvironmentScope.ActiveID != "" || savedSecond.EnvironmentScope.ActiveID != other.ID {
		t.Fatalf("unexpected environment state after reload: first=%+v second=%+v", savedFirst.EnvironmentScope, savedSecond.EnvironmentScope)
	}
}

func TestCollectionOnlyEnvironmentEditorAndRunner(t *testing.T) {
	h := newHarness(t)
	owner, err := h.Svc.Collections.Create("Owner")
	authMust(t, err)
	other, err := h.Svc.Collections.Create("Other")
	authMust(t, err)
	h.App.openCollectionSettings(collectionNode{collectionID: owner.ID}, collectionSettingsEnvironments)
	requestRepaint(h)
	h.click(h.App.S.Collections.NewLocalEnvironment)
	envReplaceField(h, h.App.S.Env.Name, "Owner sandbox")
	collectionsOption(h, h.App.S.Common.Add)
	envClickField(h, h.App.S.Common.Key)
	authMust(t, h.D.Type("scope"))
	h.typeInto(h.App.S.Common.Value, "owner-only")
	h.click(h.App.S.Collections.Save)
	stored, _ := h.Svc.Collections.Get(owner.ID)
	if len(stored.EnvironmentScope.Local) != 1 || len(h.Svc.Environments.List()) != 0 {
		t.Fatal("collection environment did not stay in its owner")
	}
	private := stored.EnvironmentScope.Local[0]
	h.click(h.App.S.Env.SelectEnvironment)
	collectionsOption(h, private.Name)
	if got := h.App.Vars(); len(got) != 1 || got[0].Value != "owner-only" {
		t.Fatalf("private environment was not applied: %+v", got)
	}
	h.App.openCollectionRunner(other.ID)
	if slices.Contains(h.App.collections.runner.environmentIDs, private.ID) {
		t.Fatal("different collection's runner offered a private environment")
	}
	h.App.dismissCollectionRunner()
	h.App.openCollectionRunner(owner.ID)
	if !slices.Contains(h.App.collections.runner.environmentIDs, private.ID) {
		t.Fatal("owning collection's runner omitted a private environment")
	}
	h.App.dismissCollectionRunner()
	requestRepaint(h)
	h.click(h.App.S.Env.Edit)
	h.click(h.App.S.Env.Delete)
	h.click(h.App.S.Collections.Save)
	stored, _ = h.Svc.Collections.Get(owner.ID)
	if len(stored.EnvironmentScope.Local) != 0 || stored.EnvironmentScope.ActiveID != "" || h.App.env.activeID != "" {
		t.Fatal("deleting the selected environment left it active")
	}
}

func clickCollectionEnvironmentCheckbox(h *harness, label string) {
	h.t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Role == gfx.RoleCheckbox && hit.Label == label {
			bounds := hit.Bounds
			authMust(h.t, h.D.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2))
			return
		}
	}
	h.t.Fatalf("no environment checkbox %q; controls: %q", label, h.hitLabels())
}

func TestEnvironmentPickerAndVarScopeDistinguishCollectionVsGlobal(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			h := newHarness(t)
			settings := h.Svc.Settings.Get()
			settings.Language = lang
			authMust(t, h.Svc.Settings.Save(settings))
			h.App.ApplySettings(settings)

			globalEnv := model.Environment{
				ID:        "global-dev",
				Name:      "Shared Dev",
				Variables: []model.KV{{Key: "host", Value: "global.example.test"}},
			}
			authMust(t, h.Svc.Environments.Save(globalEnv))

			col, err := h.Svc.Collections.Create("Orders")
			authMust(t, err)
			localEnv := model.Environment{
				ID:        "col-local",
				Name:      "Orders Local",
				Variables: []model.KV{{Key: "host", Value: "local.example.test"}},
			}
			col.EnvironmentScope = &model.CollectionEnvironmentScope{
				Local: []model.Environment{localEnv},
			}
			authMust(t, h.Svc.Collections.Save(col))

			req := model.NewRequest("List orders")
			req.URL = "https://{{host}}/orders"
			h.App.OpenRequest(req, col.ID)
			requestRepaint(h)

			// Dropdown must display both scope section headers distinctly.
			h.click(h.App.S.Env.SelectEnvironment)
			if !h.shows(h.App.S.Env.ScopeCollection) || !h.shows(h.App.S.Env.ScopeGlobal) {
				t.Fatalf("picker missing scope headings (%q, %q)", h.App.S.Env.ScopeCollection, h.App.S.Env.ScopeGlobal)
			}

			// Selecting collection-only environment shows collection short badge and collection var scope.
			collectionsOption(h, localEnv.Name)
			if !h.shows(h.App.S.Env.ScopeCollectionShort) {
				t.Fatalf("titlebar trigger missing collection badge %q", h.App.S.Env.ScopeCollectionShort)
			}
			localInfo := h.App.resolveVarInfo(h.App.Active(), "host")
			if localInfo.Value != "local.example.test" || localInfo.Scope != h.App.S.Request.VarScopeCollectionEnv[:len(h.App.S.Request.VarScopeCollectionEnv)-2]+localEnv.Name {
				t.Fatalf("unexpected local var scope: %+v", localInfo)
			}

			// Selecting global environment shows global short badge and global var scope.
			envSelect(h, globalEnv.Name)
			if !h.shows(h.App.S.Env.ScopeGlobalShort) {
				t.Fatalf("titlebar trigger missing global badge %q", h.App.S.Env.ScopeGlobalShort)
			}
			globalInfo := h.App.resolveVarInfo(h.App.Active(), "host")
			if globalInfo.Value != "global.example.test" || globalInfo.Scope != h.App.S.Request.VarScopeGlobalEnv[:len(h.App.S.Request.VarScopeGlobalEnv)-2]+globalEnv.Name {
				t.Fatalf("unexpected global var scope: %+v", globalInfo)
			}
		})
	}
}

func TestWorkspaceCollectionSwitchUpdatesEnvironmentPickerAndVars(t *testing.T) {
	h := newHarness(t)
	first, err := h.Svc.Collections.Create("Alpha")
	authMust(t, err)
	firstEnv := model.Environment{
		ID:        "alpha-local",
		Name:      "Alpha Env",
		Variables: []model.KV{{Key: "baseUrl", Value: "https://alpha.example.test"}},
	}
	first.EnvironmentScope = &model.CollectionEnvironmentScope{
		ActiveID: firstEnv.ID,
		Local:    []model.Environment{firstEnv},
	}
	authMust(t, h.Svc.Collections.Save(first))

	second, err := h.Svc.Collections.Create("Beta")
	authMust(t, err)
	secondEnv := model.Environment{
		ID:        "beta-local",
		Name:      "Beta Env",
		Variables: []model.KV{{Key: "baseUrl", Value: "https://beta.example.test"}},
	}
	second.EnvironmentScope = &model.CollectionEnvironmentScope{
		ActiveID: secondEnv.ID,
		Local:    []model.Environment{secondEnv},
	}
	authMust(t, h.Svc.Collections.Save(second))

	// Standalone unsaved tab (CollectionID == "") follows workspace collection switches.
	h.App.focusWorkspaceCollection(first.ID)
	requestRepaint(h)
	if h.App.Active().CollectionID != "" {
		t.Fatalf("expected standalone tab, got CollectionID %q", h.App.Active().CollectionID)
	}
	if h.App.env.activeID != firstEnv.ID || !h.shows(firstEnv.Name) {
		t.Fatalf("picker did not show first collection environment: activeID=%q", h.App.env.activeID)
	}
	if got := h.App.resolveVarInfo(h.App.Active(), "baseUrl"); got.Value != "https://alpha.example.test" {
		t.Fatalf("first collection var = %+v", got)
	}
	h.click(h.App.S.Env.SelectEnvironment)
	if !h.shows(h.App.S.Env.ScopeCollection) || !h.shows(firstEnv.Name) || h.shows(secondEnv.Name) {
		t.Fatalf("picker did not list only first collection's local env")
	}
	// Close picker before switching collections.
	h.click(h.App.S.Env.SelectEnvironment)

	// Switch to second collection via focusWorkspaceCollection: picker and vars must update dynamically.
	h.App.focusWorkspaceCollection(second.ID)
	requestRepaint(h)
	if h.App.env.activeID != secondEnv.ID || !h.shows(secondEnv.Name) {
		t.Fatalf("picker did not dynamically switch to second collection environment: activeID=%q", h.App.env.activeID)
	}
	if got := h.App.resolveVarInfo(h.App.Active(), "baseUrl"); got.Value != "https://beta.example.test" {
		t.Fatalf("second collection var = %+v", got)
	}
	h.click(h.App.S.Env.SelectEnvironment)
	if !h.shows(h.App.S.Env.ScopeCollection) || !h.shows(secondEnv.Name) || h.shows(firstEnv.Name) {
		t.Fatalf("picker did not dynamically update dropdown to second collection's local env")
	}
}
