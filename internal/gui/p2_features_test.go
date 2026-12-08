package gui

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/headless"
)

func TestP2PagesLayoutClean(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	pages := []struct {
		name string
		page MainPage
	}{
		{name: "mockserver", page: PageMockServer},
		{name: "workspace", page: PageWorkspace},
	}
	for _, themeName := range []string{"light", "dark"} {
		for _, tc := range pages {
			t.Run(themeName+"/"+tc.name, func(t *testing.T) {
				h := newHarness(t)
				settings := model.DefaultSettings()
				settings.Theme = themeName
				if err := h.Svc.Settings.Save(settings); err != nil {
					t.Fatal(err)
				}
				h.App.ApplySettings(settings)
				h.App.Main = tc.page
				h.pump()
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("layout problems on %s (%s): %+v", tc.name, themeName, problems)
				}
			})
		}
	}
}

func enableAllExperimentalRail(t *testing.T, h *harness) {
	t.Helper()
	s := h.Svc.Settings.Get()
	s.HiddenRail.ShowMockServer = true
	s.HiddenRail.ShowWorkspace = true
	s.HiddenRail.ShowLoadTest = true
	s.HiddenRail.ShowCapture = true
	s.HiddenRail.ShowPlugins = true
	if err := h.Svc.Settings.Save(s); err != nil {
		t.Fatal(err)
	}
	h.App.ApplySettings(s)
	if err := h.D.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
}

func TestMockServerGUICreateStartStopAndCopyCLI(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	enableAllExperimentalRail(t, h)
	h.click(h.App.S.MockServer.Title)
	if h.App.Main != PageMockServer {
		t.Fatal("did not navigate to Mock Server page")
	}

	h.click(h.App.S.MockServer.NewServer)
	h.pump()
	if len(h.App.mockserver.servers) != 1 {
		t.Fatalf("expected 1 mock server, got %d", len(h.App.mockserver.servers))
	}

	// Use port 0 so Start never collides in CI.
	h.App.mockserver.portText = "0"
	h.click(h.App.S.MockServer.Start)
	h.pump()
	addr, running := h.App.mockserver.mgr.Running(h.App.mockserver.selectedID)
	if !running || addr == "" {
		t.Fatal("mock server did not start from GUI")
	}
	t.Cleanup(h.App.mockserver.mgr.StopAll)

	h.click(h.App.S.MockServer.CopyCLI)
	h.pump()
	if !strings.Contains(h.D.Clipboard(), "reva-mock") {
		t.Fatalf("expected reva-mock CLI in clipboard, got %q", h.D.Clipboard())
	}

	h.click(h.App.S.MockServer.Stop)
	h.pump()
	if _, stillRunning := h.App.mockserver.mgr.Running(h.App.mockserver.selectedID); stillRunning {
		t.Fatal("mock server did not stop from GUI")
	}
}

func TestWorkspaceAndMCPQuickCopyGUI(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	h := newHarness(t)
	enableAllExperimentalRail(t, h)
	h.click(h.App.S.Workspace.Title)
	if h.App.Main != PageWorkspace {
		t.Fatal("did not navigate to Workspace page")
	}

	h.typeInto(h.App.S.Workspace.WorkspaceName, "Staging WS")
	h.click(h.App.S.Workspace.Create)
	h.pump()
	if len(h.App.workspace.workspaces) < 2 {
		t.Fatalf("expected >= 2 workspaces, got %d", len(h.App.workspace.workspaces))
	}

	// Verify MCP client config quick-copy from Settings -> Data.
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Settings.Data)
	h.click(h.App.S.MCP.CopyConfig)
	h.pump()
	if !strings.Contains(h.D.Clipboard(), `"reva-mcp"`) {
		t.Fatalf("expected MCP client config in clipboard, got %q", h.D.Clipboard())
	}
}
