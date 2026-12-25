package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/headless"
)

func TestRestorePagesSettingAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(storage.EnvHome, dir)
	disk := workspaceStore(t)
	first, one := workspaceFixtureRequest(t, disk, "First", "One")
	second, two := workspaceFixtureRequest(t, disk, "Second", "Two")
	h := startCollectionWorkspace(t)
	assertBlankStartup(t, h)
	authMust(t, h.D.Resize(1280, 950))
	h.click(h.App.S.Settings.Title)
	label := h.App.S.Settings.RestorePages
	settingsAssertChecked(t, h, label, false)
	h.click(label)
	settingsAssertChecked(t, h, label, true)
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatal(problems)
	}
	a := h.App
	a.OpenRequest(one, first.ID)
	a.NewTab().Request.URL = "discard-me"
	a.openCollectionSettings(collectionNode{collectionID: first.ID}, collectionSettingsVariables)
	a.OpenRequest(two, second.ID)
	a.Active().Request.URL = "discard-me"
	a.Main = PageHistory
	a.Config().OnClosed()
	data, err := os.ReadFile(filepath.Join(dir, pageSessionFile))
	authMust(t, err)
	if strings.Contains(string(data), "discard-me") {
		t.Fatal("session stored draft data")
	}
	next := startCollectionWorkspace(t)
	b := next.App
	if b.Main != PageHistory || len(b.tabs) != 3 || b.tabs[0].Request.ID != one.ID || b.tabs[1].Kind != collectionSettingsTabKind || b.collections.settings[b.tabs[1].ID].section != collectionSettingsVariables || b.Active().Request.URL != two.URL {
		t.Fatal("did not restore page, tab order and active saved request")
	}
	b.active = 1
	b.Main = PageWorkbench
	b.Config().OnClosed()
	authMust(t, workspaceStore(t).Collections().Delete(first.ID))
	last := startCollectionWorkspace(t)
	if len(last.App.tabs) != 1 || last.App.Active().Request.ID != two.ID {
		t.Fatal("deleted collection was restored or surviving request lost")
	}
	authMust(t, last.D.Resize(1280, 950))
	last.click(last.App.S.Settings.Title)
	settingsAssertChecked(t, last, label, true)
	last.click(label)
	settingsAssertChecked(t, last, label, false)
	last.App.Config().OnClosed()
	assertBlankStartup(t, startCollectionWorkspace(t))
}

func TestRestorePagesInvalidSession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(storage.EnvHome, dir)
	authMust(t, os.WriteFile(filepath.Join(dir, pageSessionFile), []byte("{"), 0600))
	assertBlankStartup(t, startCollectionWorkspace(t))
}
