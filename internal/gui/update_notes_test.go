package gui

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/update"
)

func TestUpdateDialogRendersReleaseNotesMarkdownAndEmptyFallback(t *testing.T) {
	majorStr, _, _ := strings.Cut(settingsVersion, ".")
	major, err := strconv.Atoi(majorStr)
	if err != nil {
		t.Fatal(err)
	}
	nextVersion := strconv.Itoa(major+1) + ".0.0"

	notes := "## 新功能\n\n- 支持 Reqable 集合导入。\n- 响应区新增请求全链路查看。\n\n## 修复\n\n- 关闭窗口前提醒保存未保存修改。\n"

	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Language = lang
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			state := &h.App.settings
			h.App.ConfigureUpdates(func() {}, false)
			state.install = func(context.Context, func(update.InstallProgress)) error { return nil }
			state.check = func(context.Context) (update.Release, error) {
				return update.Release{
					Version: nextVersion,
					URL:     "https://github.com/runbrick/Reva/releases/tag/v" + nextVersion,
					Notes:   notes,
				}, nil
			}
			s := h.App.S.Settings
			h.click(s.Title)
			h.click(s.About)
			h.click(s.CheckUpdates)
			h.waitFor(s.UpdateAvailable+" v"+nextVersion, func() bool {
				return state.checked && h.shows(s.UpdateAvailable+" v"+nextVersion)
			})
			h.click(s.DownloadUpdate)
			h.pump()

			for _, want := range []string{
				s.UpdateNotesTitle,
				"新功能",
				"支持 Reqable 集合导入。",
				"响应区新增请求全链路查看。",
				"修复",
				"关闭窗口前提醒保存未保存修改。",
			} {
				if !settingsShowsWrapped(h, want) {
					t.Errorf("%s: update dialog missing release note text %q", lang, want)
				}
			}

			// Empty notes fall back cleanly to UpdateNotesEmpty.
			state.latest.release.Notes = ""
			responsePaint(h)
			if !settingsShowsWrapped(h, s.UpdateNotesEmpty) {
				t.Errorf("%s: empty release notes did not render fallback %q", lang, s.UpdateNotesEmpty)
			}
		})
	}
}

func TestManualUpdateCanOpenReleaseNotesDialogFromAbout(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	majorStr, _, _ := strings.Cut(settingsVersion, ".")
	major, err := strconv.Atoi(majorStr)
	if err != nil {
		t.Fatal(err)
	}
	nextVersion := strconv.Itoa(major+1) + ".0.0"

	svc := fake.New()
	settings := svc.Settings.Get()
	settings.Language = "zh"
	if err := svc.Settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	h.App.ConfigureUpdates(func() {}, false)
	h.App.settings.check = func(context.Context) (update.Release, error) {
		return update.Release{
			Version: nextVersion,
			URL:     "https://github.com/runbrick/Reva/releases/tag/v" + nextVersion,
			Notes:   "## 新功能\n\n- 升级弹窗可直接预览版本更新说明。\n",
		}, nil
	}

	s := h.App.S.Settings
	h.click(s.Title)
	h.click(s.About)
	h.click(s.CheckUpdates)
	h.waitFor(s.UpdateAvailable+" v"+nextVersion, func() bool {
		return h.App.settings.checked && h.shows(s.UpdateAvailable+" v"+nextVersion)
	})
	h.click(s.ViewUpdateNotes)
	h.pump()

	if !settingsShowsWrapped(h, "升级弹窗可直接预览版本更新说明。") {
		t.Fatal("manual update dialog did not render release notes")
	}
	if !settingsShowsWrapped(h, s.UpdateManualOnly) {
		t.Fatal("manual update dialog missing manual-only notice")
	}
}
