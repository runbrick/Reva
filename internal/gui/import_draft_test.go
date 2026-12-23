package gui

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

type draftWrites struct {
	service.CollectionService
	attempts int
	fail     bool
}

func (s *draftWrites) SaveRequest(collectionID, folderID string, request model.Request) (model.Request, error) {
	s.attempts++
	if s.fail {
		return request, errors.New("simulated write failure")
	}
	return s.CollectionService.SaveRequest(collectionID, folderID, request)
}

func TestImportDraftPasteCancelAndSaveRetryAcrossRestart(t *testing.T) {
	svc, dir := importRegressionServices(t)
	source, err := svc.Collections.Create("Catalog")
	if err != nil {
		t.Fatal(err)
	}
	target, err := svc.Collections.Create("Orders")
	if err != nil {
		t.Fatal(err)
	}
	env, err := svc.Environments.Create("Staging")
	if err != nil {
		t.Fatal(err)
	}
	source.EnvironmentScope.VisibleIDs = []string{env.ID}
	source.EnvironmentScope.ActiveID = env.ID
	if err := svc.Collections.Save(source); err != nil {
		t.Fatal(err)
	}
	folder, err := svc.Collections.AddFolder(target.ID, "", "Order details")
	if err != nil {
		t.Fatal(err)
	}
	existing := model.NewRequest("")
	existing.Name, existing.URL = "Get order", "https://example.test/existing"
	existing, err = svc.Collections.SaveRequest(target.ID, folder.ID, existing)
	if err != nil {
		t.Fatal(err)
	}
	writes := &draftWrites{CollectionService: svc.Collections}
	svc.Collections = writes
	var sends atomic.Int32
	svc.Requests = &fake.Requests{Fn: func(context.Context, model.Request) (model.Response, error) {
		sends.Add(1)
		return model.Response{}, nil
	}}
	h := newHarness(t, svc)
	h.App.focusWorkspaceCollection(source.ID)
	original := h.App.Active()
	original.Request.URL, original.Request.Name, original.Dirty = "https://example.test/original?keep=1", "Original draft", true
	original.Request.Headers = []model.KV{{Key: "X-Draft", Value: "keep"}}
	collectionsPaint(h)
	before, tabs := original.Request.Clone(), len(h.App.Tabs())

	paste := func() {
		t.Helper()
		h.D.SetClipboard("curl 'http://127.0.0.1:18080/orders/42'")
		h.click(h.App.S.Request.URL)
		for _, key := range []rune{'a', 'v'} {
			if _, err := h.D.ShortcutChord(ui.Primary, key); err != nil {
				t.Fatal(err)
			}
		}
		h.waitFor("cURL review", func() bool { return h.App.importer.preview != nil })
	}
	assertOriginal := func() {
		t.Helper()
		if !reflect.DeepEqual(before, original.Request.Clone()) || !original.Dirty || sends.Load() != 0 {
			t.Fatalf("original draft or send count changed: sends=%d before=%+v after=%+v", sends.Load(), before, original.Request)
		}
	}
	paste()
	h.click(h.App.S.Import.Cancel)
	assertOriginal()
	if h.App.Active() != original || len(h.App.Tabs()) != tabs {
		t.Fatal("cancel did not return to the original tab")
	}
	paste()
	h.click(h.App.S.Import.Submit)
	assertOriginal()
	draft := h.App.Active()
	draftID := draft.Request.ID
	if len(h.App.Tabs()) != tabs+1 || draft.Request.ID == original.Request.ID || !draft.Dirty || draft.CollectionID != "" || draft.Request.URL != "http://127.0.0.1:18080/orders/42" || writes.attempts != 0 {
		t.Fatal("confirmation did not open an independent, unwritten draft")
	}
	for _, lang := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			settings := svc.Settings.Get()
			settings.Language, settings.Theme = lang, theme
			h.App.ApplySettings(settings)
			collectionsPaint(h)
			breadcrumbHitInBar(t, h, h.App.draftSaveLabel(draft))
			if !h.shows(env.Name) {
				t.Fatal("current environment is missing")
			}
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("draft layout problems (%s/%s): %+v", lang, theme, problems)
			}
		}
	}
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.draftSaveLabel(draft)))
	h.click(h.App.S.Collections.Cancel)
	if _, err := h.D.ShortcutChord(ui.Primary, 's'); err != nil {
		t.Fatal(err)
	}
	h.pump()
	s := &h.App.collections
	if !s.saveOpen || s.saveTab != draft || s.saveCollection != source.ID {
		t.Fatal("breadcrumb and shortcut did not open the same save flow")
	}
	collectionsOption(h, h.App.S.Collections.Collection)
	collectionsOption(h, target.Name)
	h.click(h.App.S.Collections.Folder)
	collectionsOption(h, folder.Name)
	if !h.shows(target.Name + " / " + folder.Name) {
		t.Fatal("save form did not show the selected destination path")
	}
	collectionsReplace(h, h.App.S.Collections.Name, existing.Name)
	collectionsOption(h, h.App.S.Collections.Save)
	if writes.attempts != 0 || s.saveError != h.App.S.Breadcrumb.DuplicateName {
		t.Fatalf("same-name save: writes=%d name=%q error=%q", writes.attempts, s.saveName, s.saveError)
	}
	collectionsReplace(h, h.App.S.Collections.Name, "Get order 42")
	writes.fail = true
	collectionsOption(h, h.App.S.Collections.Save)
	if writes.attempts != 1 || !s.saveOpen || s.saveName != "Get order 42" || s.saveCollection != target.ID || s.saveFolder != folder.ID || !draft.Dirty || draft.CollectionID != "" {
		t.Fatal("failed save lost the draft or its destination")
	}
	writes.fail = false
	collectionsOption(h, h.App.S.Collections.Save)
	h.App.saveCollectionRequest()
	assertOriginal()
	if writes.attempts != 2 || s.saveOpen || draft.Dirty || draft.CollectionID != target.ID {
		t.Fatal("retry did not commit exactly once")
	}
	reopened, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := reopened.Collections().Get(target.ID)
	items := model.FindItem(stored.Items, folder.ID).Items
	if len(items) != 2 || !reflect.DeepEqual(items[0].Request, &existing) || items[1].ID != draftID || items[1].Request.URL != draft.Request.URL {
		t.Fatalf("reopened destination did not contain the original and the new request: %+v", items)
	}
}

func TestImportDraftSaveRejectsRemovedDestination(t *testing.T) {
	for _, removeCollection := range []bool{true, false} {
		name := "folder"
		if removeCollection {
			name = "collection"
		}
		t.Run(name, func(t *testing.T) {
			svc, _ := importRegressionServices(t)
			target, err := svc.Collections.Create("Destination")
			if err != nil {
				t.Fatal(err)
			}
			fallback, err := svc.Collections.Create("Fallback")
			if err != nil {
				t.Fatal(err)
			}
			folder, err := svc.Collections.AddFolder(target.ID, "", "Orders")
			if err != nil {
				t.Fatal(err)
			}
			writes := &draftWrites{CollectionService: svc.Collections}
			svc.Collections = writes
			h := newHarness(t, svc)
			h.App.focusWorkspaceCollection(target.ID)
			request := model.NewRequest("")
			request.Name = "List orders"
			h.App.openImportedDraft(request)
			draft := h.App.Active()
			h.App.RequestSave(draft)
			collectionsPaint(h)
			h.click(h.App.S.Collections.Folder)
			collectionsOption(h, folder.Name)
			if removeCollection {
				err = svc.Collections.Delete(target.ID)
			} else {
				err = svc.Collections.DeleteItem(target.ID, folder.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			collectionsPaint(h)
			collectionsOption(h, h.App.S.Collections.Save)
			s := &h.App.collections
			if writes.attempts != 0 || !s.saveOpen || !draft.Dirty || s.saveError != h.App.S.Breadcrumb.MissingTarget {
				t.Fatalf("removed destination: writes=%d open=%t dirty=%t selected=%q/%q error=%q",
					writes.attempts, s.saveOpen, draft.Dirty, s.saveCollection, s.saveFolder, s.saveError)
			}
			collectionsOption(h, h.App.S.Collections.Collection)
			collectionsOption(h, fallback.Name)
			collectionsOption(h, h.App.S.Collections.Save)
			if writes.attempts != 1 || draft.Dirty || draft.CollectionID != fallback.ID {
				t.Fatal("choosing a replacement destination did not save the draft")
			}
		})
	}
}

func TestImportDraftCancelFirstCollection(t *testing.T) {
	svc, dir := importRegressionServices(t)
	h := newHarness(t, svc)
	h.App.openImportedDraft(model.NewRequest(""))
	draft := h.App.Active()
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.draftSaveLabel(draft)))
	h.typeInto(h.App.S.Collections.CollectionName, "Never created")
	h.click(h.App.S.Collections.Cancel)
	reopened, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if h.App.Active() != draft || !draft.Dirty || len(reopened.Collections().List()) != 0 {
		t.Fatal("cancel created a collection or lost the draft")
	}
}
