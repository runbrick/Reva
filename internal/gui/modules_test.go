package gui

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
)

func TestModuleSharedEnvironmentEditorAndSend(t *testing.T) {
	svc := fake.New()
	col, err := svc.Collections.Create("Shop")
	authMust(t, err)
	env := model.Environment{ID: "dev", Name: "Development"}
	authMust(t, svc.Environments.Save(env))
	h := newHarness(t, svc)
	a := h.App
	if !a.saveModule(collectionNode{collectionID: col.ID}, "Orders") {
		t.Fatal("module")
	}
	col, _ = svc.Collections.Get(col.ID)
	req := model.NewRequest("r")
	req.Name = "Lookup"
	req.URL = "/orders?id=7"
	req, err = svc.Collections.SaveRequest(col.ID, col.Items[0].ID, req)
	authMust(t, err)
	a.selectEnvironment(col.ID, env.ID)
	tab := a.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments)
	requestRepaint(h)
	h.click(a.S.Collections.EditURLs)
	h.typeInto(a.S.Collections.BaseURL+" · Orders", "https://shop.test/v1/")
	requestRepaint(h)
	a.saveCollectionSettings(tab)
	a.OpenRequest(req, col.ID)
	requestRepaint(h)
	want := "https://shop.test/v1/orders?id=7"
	if !h.shows(want) {
		t.Fatalf("no preview: %v", h.hitLabels())
	}
	command, err := a.requestCURLFor(a.Active())
	if err != nil || !strings.Contains(command, want) {
		t.Fatalf("curl %q %v", command, err)
	}
	h.click(a.S.Request.SendAccessible)
	h.waitFor("module response", func() bool { return !a.Active().Sending })
	if a.Active().Response == nil || a.Active().Response.URL != want || a.Active().Request.URL != req.URL {
		t.Fatalf("send %v %v", a.Active().Response, a.Active().Err)
	}
}

func TestModuleConvertAndLocalPrefix(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("Shop")
	authMust(t, err)
	folder, err := h.Svc.Collections.AddFolder(col.ID, "", "Products")
	authMust(t, err)
	a := h.App
	if !a.saveModule(collectionNode{collectionID: col.ID, id: folder.ID}, "") {
		t.Fatal("convert")
	}
	a.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments)
	requestRepaint(h)
	h.click(a.S.Collections.NewLocalEnvironment)
	h.typeInto(a.S.Collections.BaseURL+" · Products", "https://products.test")
	h.click(a.S.Collections.Save)
	authMust(t, h.Svc.Collections.RenameItem(col.ID, folder.ID, "Renamed"))
	stored, _ := h.Svc.Collections.Get(col.ID)
	if stored.Items[0].ID != folder.ID || stored.Items[0].ModuleID == "" || stored.ModulePrefix(model.Request{ModuleID: stored.Items[0].ModuleID}, stored.EnvironmentScope.Local[0].ID) != "https://products.test" {
		t.Fatal("conversion or rename lost settings")
	}

	dup := cloneCollectionForDuplicate(stored, "Copy")
	if dup.ModulePrefix(model.Request{ModuleID: dup.Items[0].ModuleID}, dup.EnvironmentScope.Local[0].ID) != "https://products.test" {
		t.Fatal("duplicate lost module prefix")
	}
}
