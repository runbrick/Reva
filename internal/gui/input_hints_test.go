package gui

import (
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/headless"
)

func assertShowsAll(t *testing.T, h *harness, ctx string, texts ...string) {
	t.Helper()
	for _, want := range texts {
		if want == "" {
			t.Fatalf("%s: empty expected string", ctx)
		}
		if !h.shows(want) {
			t.Fatalf("%s: expected screen to show %q", ctx, want)
		}
	}
}

func assertLayoutClean(t *testing.T, h *harness, ctx string) {
	t.Helper()
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
		t.Fatalf("%s: layout problems: %+v", ctx, problems)
	}
}

func TestAuthInputLabelsAndPlaceholders(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
		t.Run(string(lang), func(t *testing.T) {
			h := newHarness(t)
			h.App.S = i18n.For(lang)
			tab := h.App.Active()
			h.App.requestTab(tab).section = requestAuth
			labels := &h.App.S.Request

			tab.Request.Auth = model.Auth{Type: model.AuthBearer}
			requestRepaint(h)
			assertShowsAll(t, h, "bearer", labels.Token, labels.TokenPlaceholder)
			assertLayoutClean(t, h, "bearer")

			tab.Request.Auth = model.Auth{Type: model.AuthBasic}
			requestRepaint(h)
			assertShowsAll(t, h, "basic",
				labels.Username, labels.UsernamePlaceholder,
				labels.Password, labels.PasswordPlaceholder,
			)
			assertLayoutClean(t, h, "basic")

			tab.Request.Auth = model.Auth{Type: model.AuthAPIKey}
			requestRepaint(h)
			assertShowsAll(t, h, "apikey",
				labels.APIKeyName, labels.APIKeyNamePlaceholder,
				labels.APIKeyValue, labels.APIKeyValuePlaceholder,
				labels.APIKeyLocation,
			)
			assertLayoutClean(t, h, "apikey")
		})
	}
}

func TestSyncModalLabelsPlaceholdersAndLayout(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
		t.Run(string(lang), func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			h := newHarness(t)
			h.App.S = i18n.For(lang)
			h.App.Main = PageSettings
			s := &h.App.settings.sync
			labels := &h.App.S.Settings

			cases := []struct {
				provider string
				want     []string
			}{
				{
					provider: "webdav",
					want: []string{
						labels.Address, "https://example.com/dav/",
						labels.Username, labels.UsernamePlaceholder,
						labels.RemoteFile, "reva/backup.revabak",
						labels.ServerPassword, labels.ServerPasswordPlaceholder,
						labels.BackupPassword, labels.BackupPasswordPlaceholder,
					},
				},
				{
					provider: "s3",
					want: []string{
						labels.Endpoint, "https://s3.example.com",
						labels.Region, "us-east-1",
						labels.Bucket, labels.BucketPlaceholder,
						labels.ObjectKey,
						labels.AccessKey, labels.AccessKeyPlaceholder,
						labels.SecretKey, labels.SecretKeyPlaceholder,
						labels.PathStyle,
						labels.BackupPassword, labels.BackupPasswordPlaceholder,
					},
				},
				{
					provider: "github",
					want: []string{
						labels.SnippetID, labels.SnippetIDPlaceholder,
						labels.SnippetFile,
						labels.APIAddress, labels.APIAddressPlaceholder,
						labels.ServerPassword, labels.AccessTokenPlaceholder,
						labels.BackupPassword, labels.BackupPasswordPlaceholder,
					},
				},
				{
					provider: "gitee",
					want: []string{
						labels.SnippetID, labels.SnippetIDPlaceholder,
						labels.SnippetFile,
						labels.APIAddress, labels.APIAddressPlaceholder,
						labels.ServerPassword, labels.AccessTokenPlaceholder,
						labels.BackupPassword, labels.BackupPasswordPlaceholder,
					},
				},
			}

			for _, tc := range cases {
				s.open = true
				s.exportOpen = false
				s.restoreOpen = false
				s.editProvider = tc.provider
				s.editURL, s.editUser, s.editFile = "", "", ""
				s.editRegion, s.editBucket, s.editAccessKey = "", "", ""
				s.editSnippetID, s.editAPIAddress = "", ""
				s.editServerPassword, s.editBackupPassword = "", ""
				requestRepaint(h)
				assertShowsAll(t, h, "sync/"+tc.provider, tc.want...)
				assertLayoutClean(t, h, "sync/"+tc.provider)
			}

			s.open = false
			s.exportOpen = true
			s.restoreOpen = false
			s.exportFile = ""
			s.editBackupPassword = ""
			s.editConfirmPassword = ""
			requestRepaint(h)
			assertShowsAll(t, h, "sync/export",
				labels.BackupPath, labels.BackupPathPlaceholder,
				labels.BackupPassword, labels.BackupPasswordPlaceholder,
				labels.ConfirmPassword, labels.ConfirmPasswordPlaceholder,
			)
			assertLayoutClean(t, h, "sync/export")

			s.exportOpen = false
			s.restoreOpen = true
			s.restoreFile = ""
			s.editBackupPassword = ""
			requestRepaint(h)
			assertShowsAll(t, h, "sync/restore",
				labels.BackupFile, labels.RestoreFilePlaceholder,
				labels.BackupPassword, labels.RestorePasswordPlaceholder,
			)
			assertLayoutClean(t, h, "sync/restore")
		})
	}
}

func TestCollectionsDialogsLabelsAndPlaceholders(t *testing.T) {
	h := newHarness(t)
	c := &h.App.collections
	labels := &h.App.S.Collections

	c.saveOpen = true
	c.saveTab = h.App.Active()
	c.saveName = ""
	c.inlineCollection = true
	c.newCollectionName = ""
	requestRepaint(h)
	assertShowsAll(t, h, "save-dialog",
		labels.Name, labels.RequestNamePlaceholder,
		labels.CollectionName, labels.CollectionNamePlaceholder,
	)
	assertLayoutClean(t, h, "save-dialog")

	c.saveOpen = false
	for _, tc := range []struct {
		kind        collectionDialog
		placeholder string
	}{
		{collectionCreate, labels.CollectionNamePlaceholder},
		{collectionFolder, labels.FolderNamePlaceholder},
		{collectionRename, labels.NamePlaceholder},
	} {
		c.dialogOpen = true
		c.dialog = tc.kind
		c.name = ""
		requestRepaint(h)
		assertShowsAll(t, h, "collection-dialog", labels.Name, tc.placeholder)
		assertLayoutClean(t, h, "collection-dialog")
	}
}

func TestRequestBodyAndCookieManagerInputHints(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	reqLabels := &h.App.S.Request
	h.App.requestTab(tab).section = requestBody

	tab.Request.Body = model.Body{Mode: model.BodyRaw}
	requestRepaint(h)
	assertShowsAll(t, h, "raw-body", reqLabels.ContentType, reqLabels.BodyTextPlaceholder)

	tab.Request.Body = model.Body{Mode: model.BodyBinary}
	requestRepaint(h)
	assertShowsAll(t, h, "binary-body", reqLabels.FilePathPlaceholder)

	tab.Request.Body = model.Body{Mode: model.BodyRaw, ContentType: "text/xml", Text: "<Envelope/>"}
	tab.Request.Headers = []model.KV{{Key: "SOAPAction", Value: ""}}
	requestRepaint(h)
	assertShowsAll(t, h, "soap11", h.App.S.SOAP.Action, h.App.S.SOAP.ActionPlaceholder)

	p := h.App.ensureP1()
	p.cookiesUI.open = true
	p.cookiesUI.editing = true
	requestRepaint(h)
	p1 := &h.App.S.P1
	assertShowsAll(t, h, "cookies-manager",
		p1.CookiesDomain, p1.CookiesPath, p1.CookiesName, p1.CookiesValue,
	)
	assertLayoutClean(t, h, "cookies-manager")
}

func TestStudioPagesInputLabelsAndLayout(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)

	// Mock server page
	h.App.Main = PageMockServer
	requestRepaint(h)
	h.click(h.App.S.MockServer.NewServer)
	requestRepaint(h)
	ml := &h.App.S.MockServer
	assertShowsAll(t, h, "mockserver",
		ml.ServerName, ml.Host, ml.Port, ml.DefaultDelayMs, ml.APIKey, ml.GlobalScript,
	)
	assertLayoutClean(t, h, "mockserver")

	// Plugins page
	h.App.Main = PagePlugins
	requestRepaint(h)
	pl := &h.App.S.P3
	assertShowsAll(t, h, "plugins",
		pl.PluginsID, pl.PluginsName, pl.PluginsVersion, pl.PluginsCommand, pl.PluginsArgs,
	)
	assertLayoutClean(t, h, "plugins")

	// Capture page
	h.App.Main = PageCapture
	requestRepaint(h)
	assertShowsAll(t, h, "capture", pl.CaptureListenAddr, pl.CaptureFilter)
	assertLayoutClean(t, h, "capture")
}
