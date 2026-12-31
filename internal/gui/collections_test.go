package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// A direct application mutation has no native input event to request a paint.
func collectionsPaint(h *harness) {
	h.t.Helper()
	if err := h.D.Resize(1280, 800); err != nil {
		h.t.Fatal(err)
	}
}

func collectionsTreeHasItem(h *harness, itemID string) bool {
	for _, node := range h.App.collections.visible {
		if node.id == itemID {
			return true
		}
	}
	return false
}

func collectionsOption(h *harness, name string) {
	h.t.Helper()
	var selected *gfx.Hit
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == name && !hit.Container && (selected == nil || hit.Layer >= selected.Layer) {
			hit := hit
			selected = &hit
		}
	}
	if selected == nil {
		h.t.Fatalf("option %q missing", name)
	}
	b := selected.Bounds
	if err := h.D.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
		h.t.Fatal(err)
	}
}

func collectionsReplace(h *harness, name, value string) {
	h.t.Helper()
	h.click(name)
	if err := h.D.Key(gfx.KeyHome, 0); err != nil {
		h.t.Fatal(err)
	}
	if err := h.D.Key(gfx.KeyEnd, gfx.ModifierShift); err != nil {
		h.t.Fatal(err)
	}
	if err := h.D.Type(value); err != nil {
		h.t.Fatal(err)
	}
}

func collectionsContext(h *harness, name, action string) {
	h.t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label != name || hit.Expandable {
			continue
		}
		b := hit.Bounds
		if err := h.D.ClickButton(b.X+b.Width/2, b.Y+b.Height/2, gfx.PointerButtonSecondary); err != nil {
			h.t.Fatal(err)
		}
		collectionsOption(h, action)
		h.pump()
		return
	}
	h.t.Fatalf("no collection row %q; have %q", name, h.hitLabels())
}

func collectionsCreate(h *harness, name string) model.Collection {
	h.t.Helper()
	h.click(h.App.S.Collections.Collection)
	collectionsOption(h, h.App.S.Collections.NewCollection)
	h.typeInto(h.App.S.Collections.Name, name)
	h.click(h.App.S.Collections.Create)
	h.pump()
	for _, col := range h.Svc.Collections.List() {
		if col.Name == name {
			return col
		}
	}
	h.t.Fatalf("collection %q was not stored", name)
	return model.Collection{}
}

func TestCollectionsCreateCollectionAndNestedFolder(t *testing.T) {
	h := newHarness(t)
	if !workspaceSidebarShows(h, h.App.S.Collections.WorkspaceEmpty) {
		t.Fatal("missing empty state")
	}
	col := collectionsCreate(h, "Payments")
	if !h.shows("Payments") || workspaceSidebarShows(h, h.App.S.Collections.WorkspaceEmpty) {
		t.Fatal("tree did not replace empty state")
	}
	collectionsContext(h, "Payments", h.App.S.Collections.NewFolder)
	h.typeInto(h.App.S.Collections.Name, "Invoices")
	h.click(h.App.S.Collections.Create)
	h.pump()
	collectionsContext(h, "Invoices", h.App.S.Collections.NewFolder)
	h.typeInto(h.App.S.Collections.Name, "Archived")
	h.click(h.App.S.Collections.Create)
	h.pump()
	stored, _ := h.Svc.Collections.Get(col.ID)
	if len(stored.Items) != 1 || stored.Items[0].Name != "Invoices" || len(stored.Items[0].Items) != 1 || stored.Items[0].Items[0].Name != "Archived" {
		t.Fatalf("wrong hierarchy: %+v", stored.Items)
	}
	if !h.shows("Archived") {
		t.Fatal("nested folder missing from tree")
	}
}

func TestCollectionsSaveRequestAndSaveAgainInPlace(t *testing.T) {
	h := newHarness(t)
	col := collectionsCreate(h, "Payments")
	collectionsContext(h, "Payments", h.App.S.Collections.NewFolder)
	h.typeInto(h.App.S.Collections.Name, "Invoices")
	h.click(h.App.S.Collections.Create)
	h.pump()
	tab := h.App.Active()
	tab.Request.URL, tab.Dirty = "https://example.test/invoices?limit=10", true
	h.App.RequestSave(tab)
	collectionsPaint(h)
	if !h.App.collections.saveOpen || h.App.collections.saveName != "example.test/invoices" {
		t.Fatal("save did not open with URL-derived name")
	}
	collectionsReplace(h, h.App.S.Collections.Name, "List invoices")
	h.click(h.App.S.Collections.Folder)
	collectionsOption(h, "Invoices")
	collectionsOption(h, h.App.S.Collections.Save)
	h.pump()
	stored, _ := h.Svc.Collections.Get(col.ID)
	if tab.CollectionID != col.ID || tab.Request.Name != "List invoices" || tab.Dirty || h.App.collections.saveOpen {
		t.Fatalf("tab was not saved: %+v", tab)
	}
	if len(stored.Items[0].Items) != 1 || stored.Items[0].Items[0].Request.URL != tab.Request.URL {
		t.Fatal("request not saved inside selected folder")
	}
	tab.Request.URL, tab.Dirty = "https://example.test/invoices?limit=20", true
	h.App.RequestSave(tab)
	collectionsPaint(h)
	stored, _ = h.Svc.Collections.Get(col.ID)
	if h.App.collections.saveOpen || tab.Dirty || len(stored.Items) != 1 || len(stored.Items[0].Items) != 1 || stored.Items[0].Items[0].Request.URL != tab.Request.URL {
		t.Fatal("second save did not update the same nested request")
	}
	if !h.shows(h.App.S.Collections.Saved) {
		t.Fatal("success toast missing")
	}
}

func TestCollectionsSaveCreatesCollectionInline(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	tab.Request.Name, tab.Dirty = "Health check", true
	h.App.RequestSave(tab)
	collectionsPaint(h)
	h.typeInto(h.App.S.Collections.CollectionName, "Monitoring")
	collectionsOption(h, h.App.S.Collections.Save)
	h.pump()
	cols := h.Svc.Collections.List()
	if len(cols) != 1 || cols[0].Name != "Monitoring" || len(cols[0].Items) != 1 || cols[0].Items[0].Name != "Health check" || tab.CollectionID != cols[0].ID || tab.Dirty {
		t.Fatalf("inline save failed: %+v", cols)
	}
}

func TestCollectionsTreeOpensRequestAndTogglesFolders(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	folder, _ := svc.Collections.AddFolder(col.ID, "", "Invoices")
	r := model.NewRequest("list-invoices")
	r.Name, r.URL, r.Method = "List invoices", "https://example.test/invoices", model.MethodPost
	_, _ = svc.Collections.SaveRequest(col.ID, folder.ID, r)
	h := newHarness(t, svc)
	h.click(h.App.S.Collections.ExpandAll)
	if !h.shows("POST") {
		t.Fatal("method badge missing")
	}
	h.click("List invoices")
	h.pump()
	if h.App.Active().Request.ID != r.ID || h.App.Active().CollectionID != col.ID || len(h.App.Tabs()) != 1 {
		t.Fatal("choosing tree request did not open it in active tab")
	}
	row := collectionsRowHit(h, folder.Name)
	if !row.Expandable || !row.Expanded {
		t.Fatal("folder row does not expose its expanded state")
	}
	label := collectionLayoutText(t, h, folder.Name, false)
	x, y := label.X+label.Width/2, row.Bounds.Y+row.Bounds.Height/2
	authMust(t, h.D.Click(x, y))
	if !collectionsTreeHasItem(h, r.ID) {
		t.Fatal("single click collapsed the folder")
	}
	authMust(t, h.D.DoubleClick(x, y))
	if collectionsTreeHasItem(h, r.ID) || collectionsRowHit(h, folder.Name).Expanded {
		t.Fatal("double click did not collapse the folder")
	}
	authMust(t, h.D.DoubleClick(row.Bounds.X+collectionFolderIconSize/2, y))
	if !collectionsTreeHasItem(h, r.ID) || !collectionsRowHit(h, folder.Name).Expanded {
		t.Fatal("double click on the folder icon did not reopen the folder")
	}
	authMust(t, h.D.Key(gfx.KeyEnter, 0))
	if collectionsTreeHasItem(h, r.ID) {
		t.Fatal("Enter did not collapse the focused folder")
	}
}

func TestCollectionsRenameAndDeleteTreeNodes(t *testing.T) {
	h := newHarness(t)
	col := collectionsCreate(h, "Payments")
	collectionsContext(h, "Payments", h.App.S.Collections.NewFolder)
	h.typeInto(h.App.S.Collections.Name, "Invoices")
	h.click(h.App.S.Collections.Create)
	h.pump()
	collectionsContext(h, "Invoices", h.App.S.Collections.Rename)
	collectionsReplace(h, h.App.S.Collections.Name, "Receipts")
	h.click(h.App.S.Collections.Rename)
	h.pump()
	if h.shows("Invoices") || !h.shows("Receipts") {
		t.Fatal("renamed folder not reflected in tree")
	}
	collectionsContext(h, "Receipts", h.App.S.Collections.Delete)
	if !h.shows(h.App.S.Collections.DeleteTitle) {
		t.Fatal("delete confirmation missing")
	}
	stored, _ := h.Svc.Collections.Get(col.ID)
	if len(stored.Items) != 1 {
		t.Fatal("deleted before confirmation")
	}
	h.click(h.App.S.Collections.Cancel)
	h.pump()
	if !h.shows("Receipts") {
		t.Fatal("cancelled deletion removed folder")
	}
	collectionsContext(h, "Receipts", h.App.S.Collections.Delete)
	h.click(h.App.S.Collections.Delete)
	h.pump()
	stored, _ = h.Svc.Collections.Get(col.ID)
	if len(stored.Items) != 0 || h.shows("Receipts") {
		t.Fatal("confirmed deletion did not update tree")
	}
	collectionsContext(h, "Payments", h.App.S.Collections.Rename)
	collectionsReplace(h, h.App.S.Collections.Name, "Billing")
	h.click(h.App.S.Collections.Rename)
	h.pump()
	if !h.shows("Billing") || h.shows("Payments") {
		t.Fatal("collection rename not reflected in tree")
	}
	collectionsContext(h, "Billing", h.App.S.Collections.Delete)
	h.click(h.App.S.Collections.Delete)
	h.pump()
	if len(h.Svc.Collections.List()) != 0 || !workspaceSidebarShows(h, h.App.S.Collections.WorkspaceEmpty) {
		t.Fatal("deleted collection still shown")
	}
}

func TestCollectionsNewRequestDuplicateRenameAndDelete(t *testing.T) {
	h := newHarness(t)
	col := collectionsCreate(h, "Payments")
	collectionsContext(h, "Payments", h.App.S.Collections.NewRequest)
	r := h.App.Active().Request
	if r.ID == "" || r.Method != model.MethodGet || h.App.Active().CollectionID != col.ID {
		t.Fatal("new request was not saved and opened")
	}
	collectionsContext(h, r.Name, h.App.S.Collections.Rename)
	collectionsReplace(h, h.App.S.Collections.Name, "Get payment")
	h.click(h.App.S.Collections.Rename)
	h.pump()
	if h.App.Active().Request.Name != "Get payment" {
		t.Fatal("open editor retained the old request name")
	}
	collectionsContext(h, "Get payment", h.App.S.Collections.Duplicate)
	copyName := fmt.Sprintf(h.App.S.Collections.CopyName, "Get payment")
	copy := h.App.Active().Request
	if copy.ID == r.ID || copy.Name != copyName || !collectionsTreeHasItem(h, copy.ID) {
		t.Fatal("duplicate was not stored with a new ID")
	}
	stored, _ := h.Svc.Collections.Get(col.ID)
	if len(stored.Items) != 2 {
		t.Fatal("duplicate replaced the original")
	}
	collectionsContext(h, copyName, h.App.S.Collections.Delete)
	h.click(h.App.S.Collections.Delete)
	h.pump()
	if collectionsTreeHasItem(h, copy.ID) || !collectionsTreeHasItem(h, r.ID) {
		t.Fatal("request deletion affected wrong row")
	}
}

func TestCollectionsDuplicateNestedFolder(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, err := svc.Collections.Create("Payments")
	authMust(t, err)
	parent, err := svc.Collections.AddFolder(col.ID, "", "Invoices")
	authMust(t, err)
	folder, err := svc.Collections.AddFolder(col.ID, parent.ID, "Overdue")
	authMust(t, err)
	nested, err := svc.Collections.AddFolder(col.ID, folder.ID, "Archived")
	authMust(t, err)
	empty, err := svc.Collections.AddFolder(col.ID, folder.ID, "Empty folder")
	authMust(t, err)
	request := model.NewRequest("invoice")
	request.Name, request.Method, request.URL = "Get invoice", model.MethodPost, "https://example.test/invoices"
	request.Auth.Type = model.AuthInherit
	request.Headers = []model.KV{{Key: "X-Client", Value: "payments", Description: "Caller"}}
	request.Body = model.Body{Mode: model.BodyJSON, Text: `{"id": 7}`}
	request.PreScript, request.TestScript = "const before = 1;", "const after = 2;"
	request.Options.TimeoutMs = 5000
	_, err = svc.Collections.SaveRequest(col.ID, nested.ID, request)
	authMust(t, err)
	col, _ = svc.Collections.Get(col.ID)
	folderAuth := model.Auth{Type: model.AuthBearer, Token: "token"}
	model.FindItem(col.Items, folder.ID).Auth = folderAuth
	authMust(t, svc.Collections.Save(col))

	h := newHarness(t, svc)
	h.click(h.App.S.Collections.ExpandAll)
	collectionsContext(h, request.Name, h.App.S.Collections.Open)
	originalTab := h.App.Active()
	originalTab.Request.Headers[0].Value, originalTab.Dirty = "draft", true
	labels := h.App.S.Collections
	collectionsContext(h, folder.Name, labels.DuplicateFolder)
	stored, _ := svc.Collections.Get(col.ID)
	children := stored.Items[0].Items
	if len(stored.Items) != 1 || len(children) != 2 || children[0].ID != folder.ID {
		t.Fatal("duplicate did not appear beside the original folder")
	}
	dup := children[1]
	name := fmt.Sprintf(labels.CopyName, folder.Name)
	if dup.ID == "" || dup.ID == folder.ID || dup.Name != name || dup.Auth != folderAuth || !h.shows(name) {
		t.Fatal("duplicate folder lost its identity, display name, or authentication")
	}
	if len(dup.Items) != 2 || dup.Items[0].ID == nested.ID || dup.Items[0].Name != nested.Name || len(dup.Items[0].Items) != 1 || dup.Items[1].ID == empty.ID || dup.Items[1].Name != empty.Name || len(dup.Items[1].Items) != 0 {
		t.Fatal("duplicate folder lost child folders, their order, or their independent identities")
	}
	item := dup.Items[0].Items[0]
	if item.Request == nil || item.ID == "" || item.ID == request.ID || item.ID != item.Request.ID {
		t.Fatal("duplicate request did not receive a new matching item and request ID")
	}
	want := request
	want.ID = item.ID
	if !reflect.DeepEqual(*item.Request, want) || h.App.Active() != originalTab || !originalTab.Dirty || originalTab.Request.Headers[0].Value != "draft" {
		t.Fatal("duplicate lost saved request settings or changed the open draft")
	}
	item.Request.Headers[0].Value = "edited copy"
	if original := model.FindItem(stored.Items, request.ID); !reflect.DeepEqual(*original.Request, request) {
		t.Fatal("editing a copy changed the original saved request")
	}

	collectionsContext(h, folder.Name, labels.DuplicateFolder)
	stored, _ = svc.Collections.Get(col.ID)
	children = stored.Items[0].Items
	if len(children) != 3 || children[1].Name != fmt.Sprintf(labels.NumberedCopyName, name, 2) || children[2].ID != dup.ID {
		t.Fatal("second duplicate did not get a distinct name beside the source")
	}
}

func TestCollectionsDuplicateModuleFolderPersistsPrefixes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	disk, err := store.Open(dir)
	authMust(t, err)
	svc := fake.New()
	svc.Collections = disk.Collections()
	settings := svc.Settings.Get()
	settings.Language, settings.Theme = "en", "dark"
	authMust(t, svc.Settings.Save(settings))
	col, err := svc.Collections.Create("Shop")
	authMust(t, err)
	folder, err := svc.Collections.AddFolder(col.ID, "", "Orders")
	authMust(t, err)
	col, _ = svc.Collections.Get(col.ID)
	col.Items[0].ModuleID = "orders"
	col.EnvironmentScope.ModuleURLs = []model.ModuleURL{
		{EnvironmentID: "dev", ModuleID: "orders", URL: "https://dev.example.test"},
		{EnvironmentID: "prod", ModuleID: "orders", URL: "https://prod.example.test"},
		{EnvironmentID: "prod", ModuleID: model.DefaultModule, URL: "https://shop.example.test"},
	}
	authMust(t, svc.Collections.Save(col))
	for _, moduleID := range []string{"", "orders", model.DefaultModule} {
		r := model.NewRequest("")
		r.Name, r.URL, r.ModuleID = "List orders", "/orders", moduleID
		_, err := svc.Collections.SaveRequest(col.ID, folder.ID, r)
		authMust(t, err)
	}
	h := newHarness(t, svc)
	collectionsContext(h, folder.Name, h.App.S.Collections.DuplicateFolder)
	reopened, err := store.Open(dir)
	authMust(t, err)
	stored, ok := reopened.Collections().Get(col.ID)
	if !ok || len(stored.Items) != 2 || stored.Items[1].Name != "Orders copy" {
		t.Fatal("module copy did not persist as a new root folder")
	}
	dup := stored.Items[1]
	if dup.ModuleID == "" || dup.ModuleID == "orders" || len(dup.Items) != 3 {
		t.Fatal("module copy lost its own identity or requests")
	}
	for i, wantModule := range []string{"", dup.ModuleID, model.DefaultModule} {
		r := dup.Items[i].Request
		original := stored.Items[0].Items[i].Request
		if r.ModuleID != wantModule || stored.ModulePrefix(*r, "dev") != stored.ModulePrefix(*original, "dev") || stored.ModulePrefix(*r, "prod") != stored.ModulePrefix(*original, "prod") {
			t.Fatalf("request %d did not preserve its module choice and prefixes", i)
		}
	}
}

func TestCollectionsDuplicateFolderSaveFailureCanRetry(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, err := svc.Collections.Create("Payments")
	authMust(t, err)
	parent, err := svc.Collections.AddFolder(col.ID, "", "Invoices")
	authMust(t, err)
	folder, err := svc.Collections.AddFolder(col.ID, parent.ID, "Overdue")
	authMust(t, err)
	failing := &collectionsFailingSave{CollectionService: svc.Collections, sourceID: col.ID}
	svc.Collections = failing
	h := newHarness(t, svc)
	labels := h.App.S.Collections
	h.click(labels.ExpandAll)
	name := fmt.Sprintf(labels.CopyName, folder.Name)
	collectionsContext(h, folder.Name, labels.DuplicateFolder)
	stored, _ := svc.Collections.Get(col.ID)
	if len(stored.Items[0].Items) != 1 || h.shows(name) || !h.shows("disk unavailable") {
		t.Fatal("failed copy changed the saved tree or did not report the error")
	}
	failing.sourceID = ""
	collectionsContext(h, folder.Name, labels.DuplicateFolder)
	stored, _ = svc.Collections.Get(col.ID)
	if len(stored.Items[0].Items) != 2 || stored.Items[0].Items[1].Name != name || !h.shows(name) {
		t.Fatal("retry did not create exactly one copy of the empty folder")
	}
}

func TestCollectionsContextCopyAsCURL(t *testing.T) {
	h := newHarness(t)
	col := collectionsCreate(h, "API")
	col.Variables = []model.KV{{Key: "baseUrl", Value: "https://api.example.test"}}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	httpReq := model.NewRequest("req-http")
	httpReq.Name = "Health"
	httpReq.Method = model.MethodGet
	httpReq.URL = "{{baseUrl}}/health"
	if _, err := h.Svc.Collections.SaveRequest(col.ID, "", httpReq); err != nil {
		t.Fatal(err)
	}
	wsReq := model.NewRequest("req-ws")
	wsReq.Name = "Socket"
	wsReq.Method = webSocketMethod
	wsReq.URL = "wss://api.example.test/ws"
	if _, err := h.Svc.Collections.SaveRequest(col.ID, "", wsReq); err != nil {
		t.Fatal(err)
	}
	grpcReq := model.NewRequest("req-grpc")
	grpcReq.Name = "Unary"
	grpcReq.Method = model.MethodGRPC
	grpcReq.URL = "grpc://api.example.test/pkg.Svc/Call"
	if _, err := h.Svc.Collections.SaveRequest(col.ID, "", grpcReq); err != nil {
		t.Fatal(err)
	}
	collectionsPaint(h)

	// Unopened HTTP request copies resolved cURL from saved collection data.
	collectionsContext(h, "Health", h.App.S.Request.CopyCURL)
	if got := h.D.Clipboard(); !strings.Contains(got, "curl -X 'GET'") || !strings.Contains(got, "'https://api.example.test/health'") {
		t.Fatalf("unopened request cURL = %q", got)
	}

	// Open HTTP request with unsaved edits copies the live tab draft.
	collectionsContext(h, "Health", h.App.S.Collections.Open)
	h.App.Active().Request.URL = "{{baseUrl}}/ready"
	collectionsPaint(h)
	collectionsContext(h, "Health", h.App.S.Request.CopyCURL)
	if got := h.D.Clipboard(); !strings.Contains(got, "'https://api.example.test/ready'") {
		t.Fatalf("open request cURL = %q", got)
	}

	// WebSocket and gRPC requests do not show Copy as cURL in context menu.
	for _, name := range []string{"Socket", "Unary"} {
		for _, hit := range h.D.Snapshot().Hits {
			if hit.Label != name || hit.Expandable {
				continue
			}
			b := hit.Bounds
			if err := h.D.ClickButton(b.X+b.Width/2, b.Y+b.Height/2, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			h.pump()
			if h.shows(h.App.S.Request.CopyCURL) {
				t.Fatalf("%s request should not show Copy as cURL", name)
			}
			if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			h.pump()
			break
		}
	}
}

func TestCollectionsSavingDeletedRequestOpensDialog(t *testing.T) {
	h := newHarness(t)
	col := collectionsCreate(h, "Payments")
	collectionsContext(h, "Payments", h.App.S.Collections.NewRequest)
	tab := h.App.Active()
	if err := h.Svc.Collections.DeleteItem(col.ID, tab.Request.ID); err != nil {
		t.Fatal(err)
	}
	tab.Dirty = true
	h.App.RequestSave(tab)
	collectionsPaint(h)
	if !h.App.collections.saveOpen || !tab.Dirty {
		t.Fatal("deleted request should ask where to save")
	}
}

type collectionsFailing struct {
	service.CollectionService
	fail bool
}

func (s *collectionsFailing) SaveRequest(colID, parentID string, r model.Request) (model.Request, error) {
	if s.fail {
		return r, errors.New("disk unavailable")
	}
	return s.CollectionService.SaveRequest(colID, parentID, r)
}

func TestCollectionsSaveErrorRetainsDialogAndDirtyRequest(t *testing.T) {
	svc := fake.New()
	failing := &collectionsFailing{CollectionService: svc.Collections, fail: true}
	svc.Collections = failing
	if _, err := svc.Collections.Create("Payments"); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	tab := h.App.Active()
	tab.Dirty = true
	h.App.RequestSave(tab)
	collectionsPaint(h)
	collectionsOption(h, h.App.S.Collections.Save)
	h.pump()
	if !h.App.collections.saveOpen || !tab.Dirty || tab.CollectionID != "" || !h.shows(h.App.S.Common.Error) || !h.shows("disk unavailable") {
		t.Fatal("failed save lost edits or did not report error")
	}
	failing.fail = false
	collectionsOption(h, h.App.S.Collections.Save)
	h.pump()
	if len(h.Svc.Collections.List()) != 1 || h.App.collections.saveOpen || tab.Dirty {
		t.Fatal("retry failed or created an extra collection")
	}
	tab.Dirty = true
	failing.fail = true
	h.App.RequestSave(tab)
	collectionsPaint(h)
	if !tab.Dirty || h.App.collections.saveOpen {
		t.Fatal("failed in-place save lost dirty state")
	}
}

func TestCollectionsExternalChangesRefreshTree(t *testing.T) {
	h := newHarness(t)
	col, _ := h.Svc.Collections.Create("Imported")
	r := model.NewRequest("imported")
	r.Name = "Imported request"
	_, _ = h.Svc.Collections.SaveRequest(col.ID, "", r)
	collectionsPaint(h)
	if !h.shows("Imported request") {
		t.Fatal("external collection change not shown")
	}
	r.URL = "https://example.test/latest"
	_, _ = h.Svc.Collections.SaveRequest(col.ID, "", r)
	collectionsPaint(h)
	h.click("Imported request")
	if h.App.Active().Request.URL != r.URL {
		t.Fatal("tree opened stale request contents")
	}
}

func BenchmarkCollectionsPanePaint(b *testing.B) {
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	for i := range 20 {
		r := model.NewRequest(fmt.Sprintf("request-%d", i))
		r.Name = fmt.Sprintf("Request %d", i)
		_, _ = svc.Collections.SaveRequest(col.ID, "", r)
	}
	a := New(svc)
	page := ui.NewPage(ui.PageConfig{View: a.collectionsPane, Theme: &a.theme})
	d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 260, Height: 700}), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer d.Close()
	for range 5 {
		if err := d.Pump(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := d.Resize(260, 700); err != nil {
			b.Fatal(err)
		}
	}
}

func collectionsRowHit(h *harness, name string) gfx.Hit {
	h.t.Helper()
	for _, hit := range slices.Backward(h.D.Snapshot().Hits) {
		if hit.Label == name && !hit.Container && hit.Bounds.X >= RailWidth && hit.Bounds.X < RailWidth+h.App.sideSplit.Pos {
			return hit
		}
	}
	h.t.Fatalf("missing row %q; have %q", name, h.hitLabels())
	return gfx.Hit{}
}

func collectionsDrag(h *harness, from, to string) {
	h.t.Helper()
	source, target := collectionsRowHit(h, from).Bounds, collectionsRowHit(h, to).Bounds
	x, y := source.X+source.Width/3, source.Y+source.Height/2
	tx, ty := target.X+target.Width/3, target.Y+target.Height/2
	if err := h.D.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		h.t.Fatal(err)
	}
	for _, step := range []float32{0.5, 1} {
		if err := h.D.Move(x+(tx-x)*step, y+(ty-y)*step); err != nil {
			h.t.Fatal(err)
		}
	}
	if err := h.D.Release(tx, ty, gfx.PointerButtonPrimary); err != nil {
		h.t.Fatal(err)
	}
	h.pump()
}

func TestCollectionsActiveRowAndContextMenuRename(t *testing.T) {
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	r := model.NewRequest("invoice")
	r.Name = "List invoices"
	_, _ = svc.Collections.SaveRequest(col.ID, "", r)
	h := newHarness(t, svc)
	h.click(r.Name)
	h.pump()
	if !collectionsRowHit(h, r.Name).Selected {
		t.Fatal("active request has no selected row highlight")
	}
	collectionsContext(h, r.Name, h.App.S.Collections.Rename)
	collectionsReplace(h, h.App.S.Collections.Name, "All invoices")
	h.click(h.App.S.Collections.Rename)
	h.pump()
	stored, _ := svc.Collections.Get(col.ID)
	if model.FindItem(stored.Items, r.ID).Name != "All invoices" || h.App.Active().Request.Name != "All invoices" {
		t.Fatal("context menu rename did not persist")
	}
	if !collectionsRowHit(h, "All invoices").Selected {
		t.Fatal("rename lost the active highlight")
	}
}

func TestCollectionsDragRequestBetweenFolders(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	first, _ := svc.Collections.AddFolder(col.ID, "", "Invoices")
	second, _ := svc.Collections.AddFolder(col.ID, "", "Receipts")
	r := model.NewRequest("invoice")
	r.Name = "List invoices"
	_, _ = svc.Collections.SaveRequest(col.ID, first.ID, r)
	h := newHarness(t, svc)
	h.click(h.App.S.Collections.ExpandAll)
	h.click(r.Name)
	collectionsDrag(h, r.Name, "Receipts")
	stored, _ := svc.Collections.Get(col.ID)
	if len(model.FindItem(stored.Items, first.ID).Items) != 0 || model.FindItem(model.FindItem(stored.Items, second.ID).Items, r.ID) == nil {
		t.Fatal("drag did not move request between folders")
	}
	if h.App.Active().CollectionID != col.ID || h.App.Active().Request.ID != r.ID {
		t.Fatal("drag changed the open editor's request or collection")
	}
}

func TestCollectionsMoveRequestBetweenCollections(t *testing.T) {
	svc := fake.New()
	source, err := svc.Collections.Create("Archive")
	authMust(t, err)
	target, err := svc.Collections.Create("Payments")
	authMust(t, err)
	request := model.NewRequest("archive-entry")
	request.Name = "Get archive entry"
	request, err = svc.Collections.SaveRequest(source.ID, "", request)
	authMust(t, err)
	h := newHarness(t, svc)
	h.click(request.Name)
	open := h.App.Active()
	h.App.moveCollectionItem(collectionNode{collectionID: source.ID, id: request.ID}, collectionNode{collectionID: target.ID})
	source, _ = svc.Collections.Get(source.ID)
	target, _ = svc.Collections.Get(target.ID)
	if model.FindItem(source.Items, request.ID) != nil || model.FindItem(target.Items, request.ID) == nil {
		t.Fatal("move did not transfer the request between collections")
	}
	if h.App.Active() != open || open.CollectionID != target.ID {
		t.Fatal("moving request left the open editor in its original collection")
	}
}

func TestCollectionsRejectFolderDropIntoChild(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	parent, _ := svc.Collections.AddFolder(col.ID, "", "Invoices")
	child, _ := svc.Collections.AddFolder(col.ID, parent.ID, "Archived")
	h := newHarness(t, svc)
	h.click(h.App.S.Collections.ExpandAll)
	collectionsDrag(h, "Invoices", "Archived")
	stored, _ := svc.Collections.Get(col.ID)
	if len(stored.Items) != 1 || stored.Items[0].ID != parent.ID || len(stored.Items[0].Items) != 1 || stored.Items[0].Items[0].ID != child.ID {
		t.Fatal("invalid drop changed folder hierarchy")
	}
	collectionsDrag(h, "Invoices", "Invoices")
	stored, _ = svc.Collections.Get(col.ID)
	if len(stored.Items) != 1 || stored.Items[0].ID != parent.ID {
		t.Fatal("folder dropped into itself")
	}
}

func TestCollectionsNewRequestMenuAndLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
		t.Run(string(lang), func(t *testing.T) {
			h := newHarness(t)
			settings := h.Svc.Settings.Get()
			settings.Language = string(lang)
			h.App.ApplySettings(settings)
			collectionsPaint(h)
			if !h.shows(h.App.S.Collections.Title) || h.shows(h.App.S.Collections.NewRequest) {
				t.Fatal("localized sidebar missing or removed footer button still visible")
			}
			before := len(h.App.Tabs())
			h.click(h.App.S.Collections.Add)
			collectionsOption(h, h.App.S.Collections.NewRequest)
			h.pump()
			if len(h.App.Tabs()) != before+1 || h.App.Main != PageWorkbench || h.App.Section != SectionAPIs {
				t.Fatal("creation menu did not open a new workbench tab")
			}
			_, _ = h.Svc.Collections.Create("Payments")
			collectionsPaint(h)
			if !h.shows("Payments") || h.shows(h.App.S.Collections.NewRequest) {
				t.Fatal("collection tree missing or removed footer button still visible")
			}
		})
	}
}

func TestCollectionsFilterKeepsMatchingParents(t *testing.T) {
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	folder, _ := svc.Collections.AddFolder(col.ID, "", "Invoices")
	r := model.NewRequest("invoice")
	r.Name = "List invoices"
	_, _ = svc.Collections.SaveRequest(col.ID, folder.ID, r)
	_, _ = svc.Collections.AddFolder(col.ID, "", "Unrelated")
	other, err := svc.Collections.Create("Z Archive")
	authMust(t, err)
	otherRequest := model.NewRequest("archived-invoice")
	otherRequest.Name = "List archived invoices"
	_, err = svc.Collections.SaveRequest(other.ID, "", otherRequest)
	authMust(t, err)
	h := newHarness(t, svc)
	collectionsDrag(h, "Invoices", "Invoices")
	h.typeInto(h.App.S.Collections.WorkspaceFilter, "LIST")
	h.pump()
	if !workspaceHasSidebarHit(h, "Payments") || !workspaceHasSidebarHit(h, "Invoices") ||
		!workspaceHasSidebarHit(h, r.Name) || workspaceHasSidebarHit(h, "Unrelated") || workspaceHasSidebarHit(h, otherRequest.Name) {
		t.Fatalf("filter failed to preserve matching request ancestry: %+v", h.App.collections.visible)
	}
	collectionsReplace(h, h.App.S.Collections.WorkspaceFilter, "archived")
	h.pump()
	if !workspaceSidebarShows(h, h.App.S.Collections.WorkspaceNoMatches) || workspaceHasSidebarHit(h, otherRequest.Name) {
		t.Fatal("a match in another collection hid the current collection's no-matches feedback")
	}
	collectionsReplace(h, h.App.S.Collections.WorkspaceFilter, "")
	h.pump()
	if !h.shows("Unrelated") {
		t.Fatal("clearing filter did not restore tree")
	}
}

func TestCollectionsContextVariablesSaveCancelAndExport(t *testing.T) {
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	col.Variables = []model.KV{{Key: "host", Value: "before"}}
	_ = svc.Collections.Save(col)
	h := newHarness(t, svc)
	collectionsContext(h, "Payments", h.App.S.Collections.Variables)
	collectionsReplace(h, h.App.S.Common.Value, "after")
	h.click(h.App.S.Collections.DiscardReload)
	h.pump()
	stored, _ := svc.Collections.Get(col.ID)
	if stored.Variables[0].Value != "before" {
		t.Fatal("cancel persisted variables")
	}
	collectionsContext(h, "Payments", h.App.S.Collections.Variables)
	collectionsReplace(h, h.App.S.Common.Value, "after")
	collectionsOption(h, h.App.S.Collections.Save)
	h.pump()
	stored, _ = svc.Collections.Get(col.ID)
	if stored.Variables[0].Value != "after" || !h.shows(h.App.S.Collections.SettingsSaved) {
		t.Fatal("collection menu did not save edited variables")
	}
	path := filepath.Join(t.TempDir(), "collection.json")
	if err := h.D.QueueSaveFile(path, nil); err != nil {
		t.Fatal(err)
	}
	collectionsContext(h, "Payments", h.App.S.Collections.Export)
	h.pump()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var exported model.Collection
	if err = json.Unmarshal(data, &exported); err != nil {
		t.Fatal(err)
	}
	if exported.ID != col.ID || exported.Variables[0].Value != "after" {
		t.Fatal("exported collection does not contain saved variables")
	}
	if !h.shows(h.App.S.Collections.Exported) {
		t.Fatal("export feedback missing")
	}
}

func TestCollectionsLayoutBothThemesAndLanguages(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				h := newHarness(t)
				settings := h.Svc.Settings.Get()
				settings.Language, settings.Theme = lang, theme
				h.App.ApplySettings(settings)
				h.App.sideSplit.Pos = 220
				collectionsPaint(h)
				check := func() {
					h.click(h.App.S.Shell.APIs)
					collectionsPaint(h)
					for _, issue := range headless.CheckLayout(h.D.Snapshot()) {
						if issue.Bounds.X >= RailWidth && issue.Bounds.X < RailWidth+220 && issue.Bounds.Y > 48 {
							t.Errorf("collections sidebar: %s: %q (%s)", issue.Kind, issue.Text, issue.Detail)
						}
					}
				}
				check()
				col, _ := h.Svc.Collections.Create("Payments")
				folder, _ := h.Svc.Collections.AddFolder(col.ID, "", "Invoices")
				r := model.NewRequest("invoice")
				r.Name = "List invoices"
				_, _ = h.Svc.Collections.SaveRequest(col.ID, folder.ID, r)
				check()
			})
		}
	}
}

func TestCollectionsAddMenuUsesSelectedFolder(t *testing.T) {
	h := newHarness(t)
	col := collectionsCreate(h, "Payments")
	h.click("Payments")
	h.click(h.App.S.Collections.Add)
	collectionsOption(h, h.App.S.Collections.NewFolder)
	h.typeInto(h.App.S.Collections.Name, "Invoices")
	h.click(h.App.S.Collections.Create)
	h.pump()
	h.click("Invoices")
	h.click(h.App.S.Collections.Add)
	collectionsOption(h, h.App.S.Collections.NewRequest)
	h.pump()
	stored, _ := h.Svc.Collections.Get(col.ID)
	if len(stored.Items) != 1 || len(stored.Items[0].Items) != 1 || stored.Items[0].Items[0].ID != h.App.Active().Request.ID {
		t.Fatal("creation menu ignored selected folder")
	}
}

func TestCollectionsMoveFolderPreservesChildrenAndOpenTab(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	folder, _ := svc.Collections.AddFolder(col.ID, "", "Invoices")
	other, _ := svc.Collections.Create("Archive")
	r := model.NewRequest("invoice")
	r.Name = "List invoices"
	_, _ = svc.Collections.SaveRequest(col.ID, folder.ID, r)
	h := newHarness(t, svc)
	workspacePick(h, col.Name)
	h.click(h.App.S.Collections.ExpandAll)
	h.click(r.Name)
	h.App.moveCollectionItem(collectionNode{collectionID: col.ID, id: folder.ID}, collectionNode{collectionID: other.ID})
	source, _ := svc.Collections.Get(col.ID)
	target, _ := svc.Collections.Get(other.ID)
	if model.FindItem(source.Items, folder.ID) != nil || model.FindItem(target.Items, r.ID) == nil || h.App.Active().CollectionID != other.ID {
		t.Fatal("folder move lost children or open editor ownership")
	}
}

type collectionsFailingSave struct {
	service.CollectionService
	sourceID string
}

func (s *collectionsFailingSave) Save(col model.Collection) error {
	if col.ID == s.sourceID {
		return errors.New("disk unavailable")
	}
	return s.CollectionService.Save(col)
}

func TestCollectionsFailedCrossCollectionMoveKeepsOriginal(t *testing.T) {
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	other, _ := svc.Collections.Create("Archive")
	r := model.NewRequest("invoice")
	r.Name = "List invoices"
	_, _ = svc.Collections.SaveRequest(col.ID, "", r)
	svc.Collections = &collectionsFailingSave{CollectionService: svc.Collections, sourceID: col.ID}
	h := newHarness(t, svc)
	workspacePick(h, col.Name)
	h.click(r.Name)
	h.App.moveCollectionItem(collectionNode{collectionID: col.ID, id: r.ID}, collectionNode{collectionID: other.ID})
	collectionsPaint(h)
	source, _ := svc.Collections.Get(col.ID)
	target, _ := svc.Collections.Get(other.ID)
	if model.FindItem(source.Items, r.ID) == nil || model.FindItem(target.Items, r.ID) != nil || h.App.Active().CollectionID != col.ID {
		t.Fatal("failed move lost or duplicated original request")
	}
	if !h.shows("disk unavailable") {
		t.Fatal("failed move did not report error")
	}
}

func collectionsDragEdge(h *harness, from, to string, yFraction float32) {
	h.t.Helper()
	source, target := collectionsRowHit(h, from).Bounds, collectionsRowHit(h, to).Bounds
	x, y := source.X+source.Width/3, source.Y+source.Height/2
	tx, ty := target.X+target.Width/3, target.Y+target.Height*yFraction
	if err := h.D.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		h.t.Fatal(err)
	}
	for _, step := range []float32{0.5, 1} {
		if err := h.D.Move(x+(tx-x)*step, y+(ty-y)*step); err != nil {
			h.t.Fatal(err)
		}
	}
	if err := h.D.Release(tx, ty, gfx.PointerButtonPrimary); err != nil {
		h.t.Fatal(err)
	}
	h.pump()
}

func TestCollectionsDragReorderAndMoveOutOfFolder(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	reqA := model.NewRequest("req-a")
	reqA.Name = "Health"
	_, _ = svc.Collections.SaveRequest(col.ID, "", reqA)
	folder1, _ := svc.Collections.AddFolder(col.ID, "", "Auth")
	child1 := model.NewRequest("child-1")
	child1.Name = "Login"
	_, _ = svc.Collections.SaveRequest(col.ID, folder1.ID, child1)
	child2 := model.NewRequest("child-2")
	child2.Name = "Logout"
	_, _ = svc.Collections.SaveRequest(col.ID, folder1.ID, child2)
	folder2, _ := svc.Collections.AddFolder(col.ID, "", "Billing")
	reqB := model.NewRequest("req-b")
	reqB.Name = "Ping"
	_, _ = svc.Collections.SaveRequest(col.ID, "", reqB)

	h := newHarness(t, svc)
	h.click(h.App.S.Collections.ExpandAll)
	// Initial top-level order: Health, Auth(Login, Logout), Billing, Ping.

	// 1. Reorder top-level request Health after Ping (bottom edge).
	collectionsDragEdge(h, "Health", "Ping", 0.88)
	stored, _ := svc.Collections.Get(col.ID)
	if len(stored.Items) != 4 || stored.Items[0].ID != folder1.ID || stored.Items[2].ID != reqB.ID || stored.Items[3].ID != reqA.ID {
		t.Fatalf("top-level reorder after failed: %+v", stored.Items)
	}

	// 2. Reorder folder Billing before folder Auth (top edge).
	collectionsDragEdge(h, "Billing", "Auth", 0.12)
	stored, _ = svc.Collections.Get(col.ID)
	if stored.Items[0].ID != folder2.ID || stored.Items[1].ID != folder1.ID {
		t.Fatalf("folder reorder before failed: %+v", stored.Items)
	}

	// 3. Reorder child Logout to become first child of expanded folder Auth (bottom edge of Auth).
	collectionsDragEdge(h, "Logout", "Auth", 0.88)
	stored, _ = svc.Collections.Get(col.ID)
	authFolder := model.FindItem(stored.Items, folder1.ID)
	if len(authFolder.Items) != 2 || authFolder.Items[0].ID != child2.ID || authFolder.Items[1].ID != child1.ID {
		t.Fatalf("reorder inside expanded folder failed: %+v", authFolder.Items)
	}

	// 4. Drag child Login OUT of folder Auth to top level before Billing.
	collectionsDragEdge(h, "Login", "Billing", 0.12)
	stored, _ = svc.Collections.Get(col.ID)
	authFolder = model.FindItem(stored.Items, folder1.ID)
	if len(stored.Items) != 5 || stored.Items[0].ID != child1.ID || len(authFolder.Items) != 1 {
		t.Fatalf("drag out of folder to top level failed: top=%d first=%q authChildren=%d", len(stored.Items), stored.Items[0].ID, len(authFolder.Items))
	}

	// 5. Verify mid-drag visual ghost has clean layout and Escape cancels without moving.
	source, target := collectionsRowHit(h, "Ping").Bounds, collectionsRowHit(h, "Login").Bounds
	if err := h.D.Press(source.X+source.Width/3, source.Y+source.Height/2, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Move(target.X+target.Width/3, target.Y+target.Height*0.12); err != nil {
		t.Fatal(err)
	}
	if !h.App.collections.tree.Dragging() {
		t.Fatal("tree drag did not activate on move")
	}
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatalf("tree drag ghost caused layout problems: %+v", problems)
	}
	if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Release(target.X+target.Width/3, target.Y+target.Height*0.12, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.pump()
	stored, _ = svc.Collections.Get(col.ID)
	if stored.Items[0].ID != child1.ID {
		t.Fatal("Escape did not cancel tree drag")
	}
}

func TestCollectionsExpandAndCollapseAllFolders(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, _ := svc.Collections.Create("Payments")
	topReq := model.NewRequest("top-req")
	topReq.Name = "Health"
	_, _ = svc.Collections.SaveRequest(col.ID, "", topReq)

	// Without folders the expand/collapse toggle stays hidden.
	h := newHarness(t, svc)
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Collections.ExpandAll || hit.Label == h.App.S.Collections.CollapseAll {
			t.Fatalf("unexpected expand/collapse button when collection has no folders: %q", hit.Label)
		}
	}

	// Add nested folders and a second collection to verify workspace isolation.
	authFolder, _ := svc.Collections.AddFolder(col.ID, "", "Auth")
	nestedFolder, _ := svc.Collections.AddFolder(col.ID, authFolder.ID, "OAuth")
	nestedReq := model.NewRequest("nested-req")
	nestedReq.Name = "Token"
	_, _ = svc.Collections.SaveRequest(col.ID, nestedFolder.ID, nestedReq)
	billingFolder, _ := svc.Collections.AddFolder(col.ID, "", "Billing")
	billingReq := model.NewRequest("billing-req")
	billingReq.Name = "Invoice"
	_, _ = svc.Collections.SaveRequest(col.ID, billingFolder.ID, billingReq)

	other, _ := svc.Collections.Create("Z Other")
	otherFolder, _ := svc.Collections.AddFolder(other.ID, "", "Archive")
	otherKey := other.ID + "/" + otherFolder.ID
	h.App.collections.expanded[otherKey] = true

	collectionsPaint(h)
	s := h.App.S.Collections

	if collectionsTreeHasItem(h, nestedReq.ID) || collectionsTreeHasItem(h, billingReq.ID) {
		t.Fatal("folders should start collapsed")
	}
	h.click(s.ExpandAll)
	h.pump()
	h.click(s.CollapseAll)
	h.pump()
	if collectionsTreeHasItem(h, nestedFolder.ID) || collectionsTreeHasItem(h, nestedReq.ID) || collectionsTreeHasItem(h, billingReq.ID) {
		t.Fatal("CollapseAll did not collapse all folders")
	}
	if !collectionsTreeHasItem(h, topReq.ID) || !collectionsTreeHasItem(h, authFolder.ID) || !collectionsTreeHasItem(h, billingFolder.ID) {
		t.Fatal("CollapseAll hid top-level items")
	}

	// Button now offers ExpandAll -> clicking expands every folder including nested ones.
	h.click(s.ExpandAll)
	h.pump()
	if !collectionsTreeHasItem(h, nestedFolder.ID) || !collectionsTreeHasItem(h, nestedReq.ID) || !collectionsTreeHasItem(h, billingReq.ID) {
		t.Fatal("ExpandAll did not expand all folders including nested ones")
	}
	if !h.App.collections.expanded[otherKey] {
		t.Fatal("bulk controls modified folder state of another collection")
	}

	// Collapsing a single nested folder flips the toggle back to ExpandAll.
	delete(h.App.collections.expanded, col.ID+"/"+nestedFolder.ID)
	h.App.collections.flattenVisible()
	collectionsPaint(h)
	if collectionsTreeHasItem(h, nestedReq.ID) {
		t.Fatal("manual collapse did not hide nested request")
	}
	h.click(s.ExpandAll)
	h.pump()
	if !collectionsTreeHasItem(h, nestedReq.ID) {
		t.Fatal("ExpandAll did not re-expand partially collapsed nested folder")
	}

	// Context menu on collection root can collapse and expand all as well.
	collectionsContext(h, col.Name, s.CollapseAll)
	if collectionsTreeHasItem(h, billingReq.ID) {
		t.Fatal("context menu CollapseAll did not collapse folders")
	}
	collectionsContext(h, col.Name, s.ExpandAll)
	if !collectionsTreeHasItem(h, nestedReq.ID) || !collectionsTreeHasItem(h, billingReq.ID) {
		t.Fatal("context menu ExpandAll did not expand folders")
	}

	// Layout stays clean in both zh and en.
	for _, lang := range []string{"zh", "en"} {
		settings := h.Svc.Settings.Get()
		settings.Language = lang
		h.App.ApplySettings(settings)
		collectionsPaint(h)
		if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
			t.Fatalf("layout problems in %s: %+v", lang, problems)
		}
	}
}

func TestCollectionsRestoreFolderExpansionOnRestart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	h := newDiskHarness(t, dir)
	settings := h.Svc.Settings.Get()
	settings.SingleClickFolders = true
	authMust(t, h.Svc.Settings.Save(settings))
	col, err := h.Svc.Collections.Create("Payments")
	authMust(t, err)
	folder, err := h.Svc.Collections.AddFolder(col.ID, "", "Invoices")
	authMust(t, err)
	nested, err := h.Svc.Collections.AddFolder(col.ID, folder.ID, "Archive")
	authMust(t, err)
	request := model.NewRequest("list-invoices")
	request.Name = "List invoices"
	_, err = h.Svc.Collections.SaveRequest(col.ID, nested.ID, request)
	authMust(t, err)
	col, _ = h.Svc.Collections.Get(col.ID)
	moduleRequest := model.NewRequest("module-status")
	moduleRequest.Name = "Module status"
	col.Items = append(col.Items, model.Item{
		ID: "module", Name: "Billing", Type: model.ItemFolder, ModuleID: "billing",
		Items: []model.Item{{ID: moduleRequest.ID, Name: moduleRequest.Name, Type: model.ItemRequest, Request: &moduleRequest}},
	})
	authMust(t, h.Svc.Collections.Save(col))
	collectionsPaint(h)
	if collectionsRowHit(h, folder.Name).Expanded || collectionsRowHit(h, "Billing").Expanded ||
		collectionsTreeHasItem(h, nested.ID) || collectionsTreeHasItem(h, moduleRequest.ID) {
		t.Fatal("first launch should show folders and modules collapsed")
	}

	h.click(folder.Name)
	h.click(nested.Name)
	h.click(folder.Name)
	h.click("Billing")
	h.typeInto(h.App.S.Collections.WorkspaceFilter, request.Name)
	if !collectionsTreeHasItem(h, request.ID) {
		t.Fatal("search should show matches inside collapsed folders")
	}
	h.click(folder.Name)
	h.D.Close()

	reopened := newDiskHarness(t, dir)
	if collectionsRowHit(reopened, folder.Name).Expanded || !collectionsRowHit(reopened, "Billing").Expanded ||
		collectionsTreeHasItem(reopened, request.ID) || !collectionsTreeHasItem(reopened, moduleRequest.ID) {
		t.Fatal("restart did not restore the folder and module expansion states")
	}
	reopened.click(folder.Name)
	if !collectionsRowHit(reopened, nested.Name).Expanded || !collectionsTreeHasItem(reopened, request.ID) {
		t.Fatal("restart lost the nested folder state under a collapsed parent")
	}
}

func TestCollectionsSaveModalDefaultsToWorkspaceCollection(t *testing.T) {
	svc := fake.New()
	_, err := svc.Collections.Create("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Collections.Create("Zeta")
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	h.App.focusWorkspaceCollection(second.ID)
	collectionsPaint(h)

	tab := h.App.Active()
	tab.Request.URL, tab.Dirty = "https://example.test/orders", true
	h.App.RequestSave(tab)
	collectionsPaint(h)

	if !h.App.collections.saveOpen || h.App.collections.saveCollection != second.ID {
		t.Fatalf("save modal defaulted to open=%t collection=%q, want true/%q", h.App.collections.saveOpen, h.App.collections.saveCollection, second.ID)
	}
}

func TestCollectionsDragBelowExpandedLastFolder(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	for _, from := range []string{"Health", "Login"} {
		t.Run(from, func(t *testing.T) {
			svc := fake.New()
			col, _ := svc.Collections.Create("Payments")
			req := model.NewRequest("health")
			req.Name = "Health"
			_, _ = svc.Collections.SaveRequest(col.ID, "", req)
			folder, _ := svc.Collections.AddFolder(col.ID, "", "Auth")
			child := model.NewRequest("login")
			child.Name = "Login"
			_, _ = svc.Collections.SaveRequest(col.ID, folder.ID, child)
			h := newHarness(t, svc)
			h.click(h.App.S.Collections.ExpandAll)
			collectionsDragEdge(h, from, "Login", 1.8)
			saved, _ := svc.Collections.Get(col.ID)
			if saved.Items[len(saved.Items)-1].Name != from || h.shows(h.App.S.Collections.MoveToRootEnd) {
				t.Fatalf("expected %s at root end and drop hint dismissed, got %v", from, saved.Items)
			}
		})
	}
}

func TestCollectionsDropAtAncestorGuide(t *testing.T) {
	for _, tc := range []struct {
		name, from string
		level      int
		fraction   float32
		parent     string
		index      int
		anchor     string
	}{
		{"before outer", "root-ws", 0, .2, "", 1, "Invoices"},
		{"already before outer", "root-http", 0, .2, "", 0, "Invoices"},
		{"already after outer", "root-ws", 0, .8, "", 2, "Invoices"},
		{"after outer", "root-http", 0, .8, "", 1, "Invoices"},
		{"before nested", "root-http", 1, .2, "folder", 2, "Events"},
		{"after nested", "root-http", 1, .8, "folder", 3, "Events"},
		{"move child out", "graphql", 0, .8, "", 2, "Invoices"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, col := collectionLayoutFixture(t)
			src := collectionsRowHit(h, tc.from).Bounds
			target := collectionsRowHit(h, "nested-ws").Bounds
			x := RailWidth + collectionTreePadding + (float32(tc.level)+.5)*h.App.collections.dropIndent
			y := target.Y + target.Height*tc.fraction
			authMust(t, h.D.Press(src.X+src.Width/2, src.Y+src.Height/2, gfx.PointerButtonPrimary))
			authMust(t, h.D.Move(x, y))
			h.pump()
			format := h.App.S.Collections.DropBefore
			if tc.fraction > .5 {
				format = h.App.S.Collections.DropAfter
			}
			if !h.shows(fmt.Sprintf(format, tc.anchor)) {
				t.Errorf("missing guide hint for %s", tc.anchor)
			}
			authMust(t, h.D.Release(x, y, gfx.PointerButtonPrimary))
			h.pump()
			saved, _ := h.Svc.Collections.Get(col.ID)
			items := saved.Items
			if tc.parent != "" {
				items = model.FindItem(items, tc.parent).Items
			}
			if len(items) <= tc.index || items[tc.index].Name != tc.from {
				t.Fatalf("expected %s at index %d, got %v", tc.from, tc.index, items)
			}
		})
	}
}
