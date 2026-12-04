package gui

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/headless"
)

func TestMainPagesLayoutClean(t *testing.T) {
	pages := []struct {
		name  string
		setup func(h *harness)
	}{
		{name: "workbench", setup: func(h *harness) { h.App.Main = PageWorkbench; h.App.Section = SectionAPIs }},
		{name: "environments", setup: func(h *harness) { h.App.Main = PageWorkbench; h.App.Section = SectionEnvironments }},
		{name: "history", setup: func(h *harness) { h.App.Main = PageHistory; h.App.p1.historyTab = historyTabList }},
		{name: "netlog", setup: func(h *harness) { h.App.Main = PageHistory; h.App.p1.historyTab = historyTabNetLog }},
		{name: "stats", setup: func(h *harness) { h.App.Main = PageHistory; h.App.p1.historyTab = historyTabStats }},
		{name: "settings", setup: func(h *harness) { h.App.Main = PageSettings }},
		{name: "toolbox", setup: func(h *harness) { h.App.Main = PageToolbox }},
		{name: "mockserver", setup: func(h *harness) { h.App.Main = PageMockServer }},
		{name: "workspace", setup: func(h *harness) { h.App.Main = PageWorkspace }},
		{name: "functional", setup: func(h *harness) { h.App.Main = PageFunctional }},
		{name: "loadtest", setup: func(h *harness) { h.App.Main = PageLoadTest }},
		{name: "capture", setup: func(h *harness) { h.App.Main = PageCapture }},
		{name: "plugins", setup: func(h *harness) { h.App.Main = PagePlugins }},
	}
	for _, dark := range []bool{false, true} {
		themeName := "light"
		if dark {
			themeName = "dark"
		}
		for _, tc := range pages {
			t.Run(themeName+"/"+tc.name, func(t *testing.T) {
				t.Setenv("REVA_HOME", t.TempDir())
				h := newHarness(t)
				settings := model.DefaultSettings()
				settings.Theme = themeName
				if err := h.Svc.Settings.Save(settings); err != nil {
					t.Fatal(err)
				}
				h.App.ApplySettings(settings)
				tc.setup(h)
				h.pump()
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("layout problems on %s (%s): %+v", tc.name, themeName, problems)
				}
			})
		}
	}
}
