package gui

import (
	"testing"

	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func assertBlankStartup(t *testing.T, h *harness) {
	t.Helper()
	if len(h.App.Tabs()) != 0 || h.App.Active() != nil {
		t.Fatal("startup opened a tab")
	}
	snapshot := h.D.Snapshot()
	for _, label := range []string{h.App.S.Search.NewRequest, h.App.S.Search.Import, h.App.S.Shortcuts.Search} {
		if !h.shows(label) {
			t.Fatalf("missing workbench action %q", label)
		}
	}
	if problems := headless.CheckLayout(snapshot); len(problems) > 0 {
		t.Fatalf("startup layout: %v", problems)
	}
}

func TestStartupOpensOnlySelectedRequest(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	col, req := workspaceFixtureRequest(t, workspaceStore(t), "API", "Ping")
	h := startCollectionWorkspace(t)
	assertBlankStartup(t, h)
	h.click(req.Name)
	if len(h.App.Tabs()) != 1 || h.App.Active().CollectionID != col.ID || h.App.Active().Request.ID != req.ID {
		t.Fatal("expected only the selected request")
	}
	assertTabsEditorURL(t, h, req.URL)
}

func TestStartupNewRequestShortcut(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := startCollectionWorkspace(t)
	_, err := h.D.ShortcutChord(ui.Primary, 'w')
	authMust(t, err)
	assertBlankStartup(t, h)
	_, err = h.D.ShortcutChord(ui.Primary, 't')
	authMust(t, err)
	if len(h.App.Tabs()) != 1 || h.App.Active().Dirty {
		t.Fatal("expected one clean tab")
	}
	assertTabsEditorURL(t, h, "")
}

func BenchmarkStartupPagePaint(b *testing.B) {
	a := NewDesktop(fake.New())
	d, err := app.NewDriver(a.Config(), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(d.Close)
	b.ReportAllocs()
	for b.Loop() {
		if err := d.Resize(960, 600); err != nil {
			b.Fatal(err)
		}
	}
}

func TestEmptyWorkbenchActions(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := startCollectionWorkspace(t)
	a := h.App
	h.click(a.S.Search.NewRequest)
	if len(a.Tabs()) != 1 || a.Active().Dirty {
		t.Fatal("new request should open one clean tab")
	}
	clickTabsClose(t, h, 0)
	h.click(a.S.Collections.NewWebSocket)
	if len(a.Tabs()) != 1 || a.Active().Request.Method != webSocketMethod {
		t.Fatal("expected a WebSocket tab")
	}
	h = startCollectionWorkspace(t)
	clickTabsContextItem(t, h, h.App.S.Search.Import)
	if !h.App.importer.open {
		t.Fatal("import did not open")
	}
	h = startCollectionWorkspace(t)
	clickTabsContextItem(t, h, h.App.S.Shortcuts.Search)
	if !h.App.search.open {
		t.Fatal("search did not open")
	}
}
