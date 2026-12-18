package gui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/headless"
)

func collectionManageFixture(t *testing.T, lang, theme string) (*harness, []model.Collection) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(storage.EnvHome, dir)
	disk, err := store.Open(dir)
	authMust(t, err)
	svc := fake.New()
	svc.Collections = disk.Collections()
	svc.Environments = disk.Environments()
	svc.Settings = disk.Settings()
	svc.History = disk.History()

	settings := svc.Settings.Get()
	settings.Language = lang
	settings.Theme = theme
	authMust(t, svc.Settings.Save(settings))

	alpha, err := svc.Collections.Create("Alpha API")
	authMust(t, err)
	alpha.Variables = []model.KV{{Key: "baseUrl", Value: "https://alpha.example"}, {Key: "shared", Value: "from-alpha"}}
	alpha.Auth = model.Auth{Type: model.AuthBearer, Token: "alpha-secret"}
	authMust(t, svc.Collections.Save(alpha))
	f1, err := svc.Collections.AddFolder(alpha.ID, "", "Users")
	authMust(t, err)
	r1 := model.NewRequest(storage.NewID())
	r1.Name, r1.URL = "List users", "https://alpha.example/users"
	_, err = svc.Collections.SaveRequest(alpha.ID, f1.ID, r1)
	authMust(t, err)
	r2 := model.NewRequest(storage.NewID())
	r2.Name, r2.URL = "Create user", "https://alpha.example/users"
	r2.Method = model.MethodPost
	_, err = svc.Collections.SaveRequest(alpha.ID, f1.ID, r2)
	authMust(t, err)

	beta, err := svc.Collections.Create("Beta Billing")
	authMust(t, err)
	beta.Variables = []model.KV{{Key: "shared", Value: "from-beta"}, {Key: "billingKey", Value: "b-123"}}
	authMust(t, svc.Collections.Save(beta))
	r3 := model.NewRequest(storage.NewID())
	r3.Name, r3.URL = "Get invoice", "https://beta.example/invoices"
	_, err = svc.Collections.SaveRequest(beta.ID, "", r3)
	authMust(t, err)

	_, err = svc.Collections.Create("Gamma Empty")
	authMust(t, err)

	h := newHarness(t, svc)
	h.pump()
	return h, svc.Collections.List()
}

func collectionManageOpen(h *harness) {
	h.t.Helper()
	h.click(h.App.S.Collections.ManageEntry)
	h.pump()
}

func TestCollectionManageEntryPointsAndNavigation(t *testing.T) {
	h, cols := collectionManageFixture(t, "zh", "light")
	text := h.App.S.Collections

	// 1. Manage collections lives in the left navigation rail, not the titlebar picker.
	if !railShowsItem(h, text.ManageEntry) {
		t.Fatal("manage collections button is not visible in the left rail")
	}
	h.click(text.Collection)
	if h.shows(text.ManageEntry) {
		t.Fatal("titlebar collection picker should not show manage collections")
	}
	// Close picker and open from left rail.
	h.click(text.Collection)
	collectionManageOpen(h)
	if h.App.Main != PageCollections {
		t.Fatalf("Main = %v, want PageCollections", h.App.Main)
	}
	if !h.shows(text.ManageTitle) || !h.shows("Alpha API") || !h.shows("Beta Billing") || !h.shows("Gamma Empty") {
		t.Fatal("collection management page did not display all collections")
	}

	// 2. Return to workbench via Back button.
	h.click(text.ManageBack)
	h.pump()
	if h.App.Main != PageWorkbench || h.App.Section != SectionAPIs {
		t.Fatalf("back button left Main=%v Section=%v", h.App.Main, h.App.Section)
	}

	// 3. Re-open from left rail and open a specific collection using row action button.
	collectionManageOpen(h)
	h.click(fmt.Sprintf(text.ManageRowOpen, cols[1].Name))
	h.pump()
	if h.App.Main != PageWorkbench || h.App.workspaceCollectionID() != cols[1].ID {
		t.Fatalf("row open: Main=%v workspace=%q, want workbench/%q", h.App.Main, h.App.workspaceCollectionID(), cols[1].ID)
	}
}

func TestCollectionManageFilterSortAndSelection(t *testing.T) {
	h, _ := collectionManageFixture(t, "en", "light")
	text := h.App.S.Collections
	collectionManageOpen(h)

	// Default sort is Name A-Z: Alpha, Beta, Gamma.
	gotOrder := func() []string {
		out := make([]string, len(h.App.collectionManage.rows))
		for i, r := range h.App.collectionManage.rows {
			out[i] = r.name
		}
		return out
	}
	if want := []string{"Alpha API", "Beta Billing", "Gamma Empty"}; !slices.Equal(gotOrder(), want) {
		t.Fatalf("default order = %v, want %v", gotOrder(), want)
	}

	// Sort by Most requests: Alpha (2), Beta (1), Gamma (0); then Fewest requests: Gamma (0), Beta (1), Alpha (2).
	h.click(text.ManageSort)
	collectionsOption(h, text.ManageSortReqAsc)
	h.pump()
	if want := []string{"Gamma Empty", "Beta Billing", "Alpha API"}; !slices.Equal(gotOrder(), want) {
		t.Fatalf("fewest-requests order = %v, want %v", gotOrder(), want)
	}

	// Filter to "Billing" and click Select all -> only Beta Billing should be selected.
	h.typeInto(text.Filter, "billing")
	h.pump()
	if want := []string{"Beta Billing"}; !slices.Equal(gotOrder(), want) {
		t.Fatalf("filtered order = %v, want %v", gotOrder(), want)
	}
	h.click(text.ManageSelectAll)
	h.pump()
	if len(h.App.collectionManage.selected) != 1 {
		t.Fatalf("selected count after filtered select-all = %d, want 1", len(h.App.collectionManage.selected))
	}

	// Clear filter -> Beta Billing stays selected; Invert selects Alpha and Gamma instead.
	h.click(text.ClearFilter)
	h.pump()
	if len(h.App.collectionManage.rows) != 3 {
		t.Fatalf("rows after clear filter = %d, want 3", len(h.App.collectionManage.rows))
	}
	h.click(text.ManageInvert)
	h.pump()
	if len(h.App.collectionManage.selected) != 2 {
		t.Fatalf("selected count after invert = %d, want 2", len(h.App.collectionManage.selected))
	}

	// Clear selection empties selected map.
	h.click(text.ManageClear)
	h.pump()
	if len(h.App.collectionManage.selected) != 0 {
		t.Fatalf("selected count after clear = %d, want 0", len(h.App.collectionManage.selected))
	}
}

func TestCollectionManageBatchDeleteClosesTabsAndPersists(t *testing.T) {
	h, cols := collectionManageFixture(t, "zh", "light")
	text := h.App.S.Collections

	// Open a request tab and a settings tab belonging to Alpha API.
	alpha := cols[0]
	var alphaReq model.Request
	model.WalkRequests(alpha.Items, func(r *model.Request) {
		if alphaReq.ID == "" {
			alphaReq = *r
		}
	})
	h.App.OpenRequest(alphaReq, alpha.ID)
	h.App.openCollectionSettings(collectionNode{collectionID: alpha.ID, name: alpha.Name, branch: true}, collectionSettingsGeneral)

	collectionManageOpen(h)

	// Select Alpha API and Gamma Empty.
	h.click(fmt.Sprintf(text.ManageSelectItem, "Alpha API"))
	h.click(fmt.Sprintf(text.ManageSelectItem, "Gamma Empty"))
	h.pump()
	if len(h.App.collectionManage.selected) != 2 {
		t.Fatalf("selected = %d, want 2", len(h.App.collectionManage.selected))
	}

	// Open confirmation dialog and confirm deletion.
	h.click(text.ManageBatchDelete)
	h.pump()
	if !h.App.collectionManage.confirmDelete || !h.shows(text.ManageDeleteTitle) {
		t.Fatal("batch delete confirmation modal did not open")
	}
	collectionsOption(h, text.ManageBatchDelete)
	h.pump()

	remaining := h.Svc.Collections.List()
	if len(remaining) != 1 || remaining[0].Name != "Beta Billing" {
		t.Fatalf("remaining collections = %+v, want only Beta Billing", remaining)
	}
	for _, tab := range h.App.Tabs() {
		if tab.CollectionID == alpha.ID {
			t.Fatalf("tab for deleted collection %q remained open", alpha.Name)
		}
	}
	if len(h.App.collectionManage.selected) != 0 {
		t.Fatalf("selection not cleared after delete: %v", h.App.collectionManage.selected)
	}
}

func TestCollectionManageBatchDuplicateClonesWithFreshIDs(t *testing.T) {
	h, cols := collectionManageFixture(t, "en", "light")
	text := h.App.S.Collections
	collectionManageOpen(h)

	h.click(fmt.Sprintf(text.ManageSelectItem, "Alpha API"))
	h.click(fmt.Sprintf(text.ManageSelectItem, "Beta Billing"))
	h.pump()
	h.click(text.ManageBatchDuplicate)
	h.pump()

	after := h.Svc.Collections.List()
	if len(after) != 5 {
		t.Fatalf("collection count after batch duplicate = %d, want 5", len(after))
	}
	var alphaCopy model.Collection
	for _, col := range after {
		if col.Name == fmt.Sprintf(text.CopyName, "Alpha API") {
			alphaCopy = col
		}
	}
	if alphaCopy.ID == "" || alphaCopy.ID == cols[0].ID {
		t.Fatalf("duplicate did not receive a fresh collection ID: %+v", alphaCopy)
	}
	if alphaCopy.Auth != cols[0].Auth || len(alphaCopy.Variables) != len(cols[0].Variables) {
		t.Fatalf("duplicate did not preserve auth/variables: %+v", alphaCopy)
	}
	origIDs := make(map[string]bool)
	model.WalkRequests(cols[0].Items, func(r *model.Request) { origIDs[r.ID] = true })
	copyCount := 0
	model.WalkRequests(alphaCopy.Items, func(r *model.Request) {
		copyCount++
		if origIDs[r.ID] {
			t.Fatalf("duplicate request reused original ID %q", r.ID)
		}
	})
	if copyCount != 2 {
		t.Fatalf("duplicate request count = %d, want 2", copyCount)
	}
}

func TestCollectionManageBatchMergeNewAndExisting(t *testing.T) {
	h, cols := collectionManageFixture(t, "en", "light")
	text := h.App.S.Collections
	collectionManageOpen(h)

	// 1. Merge Alpha + Beta into a new collection wrapped in folders, keeping sources.
	h.click(fmt.Sprintf(text.ManageSelectItem, "Alpha API"))
	h.click(fmt.Sprintf(text.ManageSelectItem, "Beta Billing"))
	h.pump()
	h.click(text.ManageBatchMerge)
	h.pump()
	h.typeInto(text.ManageMergeName, "Combined Services")
	collectionsOption(h, text.ManageMergeConfirm)
	h.pump()

	afterNew := h.Svc.Collections.List()
	if len(afterNew) != 4 {
		t.Fatalf("count after merge-to-new = %d, want 4", len(afterNew))
	}
	var combined model.Collection
	for _, col := range afterNew {
		if col.Name == "Combined Services" {
			combined = col
		}
	}
	if combined.ID == "" || len(combined.Items) != 2 || combined.Items[0].Type != model.ItemFolder || combined.Items[1].Type != model.ItemFolder {
		t.Fatalf("merged collection did not wrap sources in folders: %+v", combined.Items)
	}
	httpCount, _, _ := collectionRequestCounts(combined.Items)
	if httpCount != 3 {
		t.Fatalf("merged request count = %d, want 3", httpCount)
	}
	// Variables merged without duplicating "shared".
	if len(combined.Variables) != 3 {
		t.Fatalf("merged variables = %+v, want 3 unique keys", combined.Variables)
	}

	// 2. Merge Beta into existing Gamma Empty without folder wrapping, deleting source Beta.
	h.click(fmt.Sprintf(text.ManageSelectItem, "Beta Billing"))
	h.pump()
	h.click(text.ManageBatchMerge)
	h.pump()
	collectionsOption(h, text.ManageMergeExisting)
	h.pump()
	collectionsOption(h, text.ManageMergeTargetCollection)
	collectionsOption(h, "Gamma Empty")
	h.pump()
	h.click(text.ManageMergeWrapFolders)
	h.click(text.ManageMergeDeleteSources)
	h.pump()
	collectionsOption(h, text.ManageMergeConfirm)
	h.pump()

	if _, ok := h.Svc.Collections.Get(cols[1].ID); ok {
		t.Fatal("source collection Beta Billing was not deleted after merge")
	}
	gamma, ok := h.Svc.Collections.Get(cols[2].ID)
	if !ok {
		t.Fatal("target collection Gamma Empty missing")
	}
	if len(gamma.Items) != 1 || gamma.Items[0].Type != model.ItemRequest || gamma.Items[0].Name != "Get invoice" {
		t.Fatalf("unwrapped merge into Gamma Empty produced unexpected items: %+v", gamma.Items)
	}
}

func TestCollectionManageBatchSetAuth(t *testing.T) {
	h, cols := collectionManageFixture(t, "en", "light")
	text := h.App.S.Collections
	collectionManageOpen(h)

	h.click(fmt.Sprintf(text.ManageSelectItem, "Beta Billing"))
	h.click(fmt.Sprintf(text.ManageSelectItem, "Gamma Empty"))
	h.pump()
	h.click(text.ManageBatchAuth)
	h.pump()
	collectionsOption(h, h.App.S.Request.Bearer)
	h.pump()
	requestType(h, h.App.S.Request.Token, "batch-token-xyz", true)
	h.click(text.ManageAuthApply)
	h.pump()

	alpha, _ := h.Svc.Collections.Get(cols[0].ID)
	beta, _ := h.Svc.Collections.Get(cols[1].ID)
	gamma, _ := h.Svc.Collections.Get(cols[2].ID)
	if alpha.Auth.Token != "alpha-secret" {
		t.Fatalf("unselected Alpha API auth changed: %+v", alpha.Auth)
	}
	if beta.Auth.Type != model.AuthBearer || beta.Auth.Token != "batch-token-xyz" {
		t.Fatalf("Beta Billing auth not updated: %+v", beta.Auth)
	}
	if gamma.Auth.Type != model.AuthBearer || gamma.Auth.Token != "batch-token-xyz" {
		t.Fatalf("Gamma Empty auth not updated: %+v", gamma.Auth)
	}
}

func TestCollectionManageBatchExportSanitizesAndDeduplicates(t *testing.T) {
	h, _ := collectionManageFixture(t, "en", "light")
	// Add two collections whose sanitized names collide.
	_, err := h.Svc.Collections.Create("Ops:Prod")
	authMust(t, err)
	_, err = h.Svc.Collections.Create("Ops/Prod")
	authMust(t, err)

	exportDir := t.TempDir()
	h.App.collectionManage.chooseExportDir = func(string) (string, error) {
		return exportDir, nil
	}

	text := h.App.S.Collections
	collectionManageOpen(h)
	h.click(text.ManageSelectAll)
	h.pump()
	h.click(text.ManageBatchExport)
	h.pump()

	entries, err := os.ReadDir(exportDir)
	authMust(t, err)
	if len(entries) != 5 {
		t.Fatalf("exported file count = %d, want 5 (%v)", len(entries), entries)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
		raw, readErr := os.ReadFile(filepath.Join(exportDir, e.Name()))
		authMust(t, readErr)
		var decoded model.Collection
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("exported file %q is not valid JSON: %v", e.Name(), err)
		}
		if decoded.Name == "" || decoded.Version != model.SchemaVersion {
			t.Fatalf("exported file %q missing metadata: %+v", e.Name(), decoded)
		}
	}
	if !slices.Contains(names, "Ops_Prod.json") || !slices.Contains(names, "Ops_Prod-2.json") {
		t.Fatalf("expected deduplicated sanitized filenames, got %v", names)
	}
}

func TestCollectionManageLayoutCleanAtMinAndDefaultWidths(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			for _, size := range [][2]int{{1280, 800}, {960, 600}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", lang, theme, size[0], size[1]), func(t *testing.T) {
					h, _ := collectionManageFixture(t, lang, theme)
					h.App.openCollectionsManager()
					studioResize(t, h, size[0], size[1])
					if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
						t.Fatalf("layout problems: %+v", problems)
					}
				})
			}
		}
	}
}
