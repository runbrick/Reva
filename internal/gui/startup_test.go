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
	for _, label := range h.D.Snapshot().Labels {
		if label.Bounds.X >= RailWidth+h.App.sideSplit.Pos && label.Bounds.Y >= TitlebarHeight && label.Bounds.Y < 600-StatusBarHeight {
			t.Fatalf("unexpected startup workbench label %q", label.Value)
		}
	}
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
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
