package gui

import (
	"errors"
	"fmt"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestImportCurlFromClipboardAddMenu(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
		t.Run(string(lang), func(t *testing.T) {
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Language = string(lang)
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			h.D.SetClipboard(`curl 'https://example.test/orders?status=open' -H 'Authorization: Bearer {{token}}' -d '{"item":"book"}'`)

			h.click(h.App.S.Collections.Add)
			collectionsOption(h, h.App.S.Import.ClipboardCurl)
			h.waitFor("clipboard curl review", func() bool { return !h.App.importer.parsing && h.App.importer.preview != nil })
			h.pump()

			if !h.App.importer.open || h.App.importer.source != importCurl || !h.App.importer.paste {
				t.Fatalf("unexpected importer state: open=%t source=%v paste=%t", h.App.importer.open, h.App.importer.source, h.App.importer.paste)
			}
			h.click(h.App.S.Import.Submit)
			r := h.App.Active().Request
			if r.URL != "https://example.test/orders" || r.Method != model.MethodPost || r.Body.Mode != model.BodyJSON || r.Body.Text != `{"item":"book"}` || len(r.Params) != 1 || r.Params[0] != (model.KV{Key: "status", Value: "open"}) || len(r.Headers) != 1 || r.Headers[0].Key != "Authorization" {
				t.Fatalf("imported request = %#v", r)
			}
			if h.App.importer.open || h.App.Active().CollectionID != "" {
				t.Fatal("clipboard curl import should close and open an unsaved request")
			}
		})
	}
}

func TestImportCurlFromClipboardErrors(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		h := newHarness(t)
		h.D.SetClipboard("   \n\t ")
		h.click(h.App.S.Collections.Add)
		collectionsOption(h, h.App.S.Import.ClipboardCurl)
		h.pump()
		if h.App.importer.open || !h.shows(h.App.S.Import.ClipboardEmpty) {
			t.Fatal("empty clipboard should stay closed and show empty clipboard toast")
		}
	})

	t.Run("not curl", func(t *testing.T) {
		h := newHarness(t)
		h.D.SetClipboard(`{"hello":"world"}`)
		h.click(h.App.S.Collections.Add)
		collectionsOption(h, h.App.S.Import.ClipboardCurl)
		h.pump()
		if h.App.importer.open || !h.shows(h.App.S.Import.ClipboardNotCurl) {
			t.Fatal("non-curl clipboard should stay closed and show not-curl toast")
		}
	})

	t.Run("read failure", func(t *testing.T) {
		orig := readClipboardText
		readClipboardText = func() (string, error) { return "", errors.New("clipboard unavailable") }
		t.Cleanup(func() { readClipboardText = orig })

		h := newHarness(t)
		h.click(h.App.S.Collections.Add)
		collectionsOption(h, h.App.S.Import.ClipboardCurl)
		h.pump()
		if h.App.importer.open || !h.shows(h.App.S.Import.ClipboardError) {
			t.Fatal("clipboard error should stay closed and show error toast")
		}
	})

	t.Run("invalid curl stays in dialog", func(t *testing.T) {
		h := newHarness(t)
		cmd := "curl --request POST"
		h.D.SetClipboard(cmd)
		h.click(h.App.S.Collections.Add)
		collectionsOption(h, h.App.S.Import.ClipboardCurl)
		h.waitFor("invalid curl parse", func() bool { return !h.App.importer.parsing && h.App.importer.err != "" })
		h.pump()
		if !h.App.importer.open || !h.App.importer.paste || h.App.importer.input != cmd || h.App.importer.preview != nil {
			t.Fatalf("invalid clipboard curl should remain open for editing: open=%t paste=%t input=%q err=%q", h.App.importer.open, h.App.importer.paste, h.App.importer.input, h.App.importer.err)
		}
	})

	t.Run("warnings require acknowledgement", func(t *testing.T) {
		h := newHarness(t)
		h.D.SetClipboard("curl -k https://example.test/insecure")
		h.click(h.App.S.Collections.Add)
		collectionsOption(h, h.App.S.Import.ClipboardCurl)
		h.waitFor("warning review", func() bool { return !h.App.importer.parsing && h.App.importer.preview != nil })
		h.pump()
		if len(h.App.importer.preview.Warnings) == 0 {
			t.Fatal("expected transport warning for -k")
		}
		h.click(h.App.S.Import.Acknowledge)
		h.click(h.App.S.Import.Submit)
		if h.App.importer.open || h.App.Active().Request.URL != "https://example.test/insecure" {
			t.Fatalf("acknowledged clipboard curl did not import: url=%q", h.App.Active().Request.URL)
		}
	})
}

func TestImportCurlFromClipboardSendMenu(t *testing.T) {
	h := newHarness(t)
	h.D.SetClipboard(`curl -X DELETE https://example.test/items/42`)
	h.click(h.App.S.Request.SendMenu)
	h.click(h.App.S.Import.ClipboardCurl)
	h.waitFor("send menu clipboard curl review", func() bool { return !h.App.importer.parsing && h.App.importer.preview != nil })
	h.pump()
	h.click(h.App.S.Import.Submit)
	r := h.App.Active().Request
	if r.Method != model.MethodDelete || r.URL != "https://example.test/items/42" {
		t.Fatalf("imported request from send menu = %#v", r)
	}
}

func TestImportDialogReadClipboardButton(t *testing.T) {
	h := newHarness(t)
	openImportForTest(h)

	// Empty clipboard keeps existing input and displays inline error.
	importTypeInto(h, "keep me")
	h.D.SetClipboard("")
	h.click(h.App.S.Import.ReadClipboard)
	h.pump()
	if h.App.importer.input != "keep me" || h.App.importer.err != h.App.S.Import.ClipboardEmpty {
		t.Fatalf("empty clipboard in dialog: input=%q err=%q", h.App.importer.input, h.App.importer.err)
	}

	// Valid clipboard content switches to paste mode, fills input, and clears error.
	h.click(h.App.S.Import.SelectFile)
	cmd := `curl https://example.test/from-dialog-clipboard`
	h.D.SetClipboard(cmd)
	h.click(h.App.S.Import.ReadClipboard)
	h.pump()
	if !h.App.importer.paste || h.App.importer.input != cmd || h.App.importer.err != "" {
		t.Fatalf("read clipboard in dialog: paste=%t input=%q err=%q", h.App.importer.paste, h.App.importer.input, h.App.importer.err)
	}
	reviewImportForTest(h)
	h.click(h.App.S.Import.Submit)
	if h.App.Active().Request.URL != "https://example.test/from-dialog-clipboard" {
		t.Fatalf("imported request url = %q", h.App.Active().Request.URL)
	}
}

func TestPasteCurlIntoURLBarOpensImportReview(t *testing.T) {
	h := newHarness(t)
	h.App.Active().Request.URL = "https://existing.test/keep"
	h.pump()

	h.D.SetClipboard(`curl -X PUT https://example.test/pasted -H 'X-Mode: paste'`)
	h.click(h.App.S.Request.URL)
	if _, err := h.D.ShortcutChord(ui.Primary, 'a'); err != nil {
		t.Fatal(err)
	}
	if _, err := h.D.ShortcutChord(ui.Primary, 'v'); err != nil {
		t.Fatal(err)
	}
	h.waitFor("pasted url curl review", func() bool { return !h.App.importer.parsing && h.App.importer.preview != nil })
	h.pump()

	if h.App.Active().Request.URL != "https://existing.test/keep" || h.App.Active().Dirty {
		t.Fatalf("pasting curl mutated existing tab before confirmation: url=%q dirty=%t", h.App.Active().Request.URL, h.App.Active().Dirty)
	}
	h.click(h.App.S.Import.Submit)
	r := h.App.Active().Request
	if r.Method != model.MethodPut || r.URL != "https://example.test/pasted" || len(r.Headers) != 1 || r.Headers[0].Key != "X-Mode" {
		t.Fatalf("pasted curl request = %#v", r)
	}
}

func TestImportDialogLayoutCleanWithReadClipboard(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
		for _, dark := range []bool{false, true} {
			name := string(lang) + "/light"
			if dark {
				name = string(lang) + "/dark"
			}
			t.Run(name, func(t *testing.T) {
				svc := fake.New()
				settings := svc.Settings.Get()
				settings.Language = string(lang)
				if dark {
					settings.Theme = "dark"
				} else {
					settings.Theme = "light"
				}
				if err := svc.Settings.Save(settings); err != nil {
					t.Fatal(err)
				}
				h := newHarness(t, svc)
				openImportForTest(h)
				h.click(h.App.S.Import.PasteContent)
				h.pump()
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("layout problems in import dialog (%s): %+v", name, problems)
				}
			})
		}
	}
}

func newClipboardMonitorHarness(t *testing.T, lang i18n.Lang) *harness {
	t.Helper()
	svc := fake.New()
	settings := svc.Settings.Get()
	settings.Language = string(lang)
	if err := svc.Settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	a := New(svc)
	d, err := app.NewDriver(a.Config(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	a.importer.clipLastSeen = ""
	return &harness{t: t, App: a, Svc: svc, D: d}
}

func TestClipboardMonitorDetectsCurlOnFocusAndImports(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.Zh, i18n.En} {
		t.Run(string(lang), func(t *testing.T) {
			h := newClipboardMonitorHarness(t, lang)
			cmd := `curl -X 'GET' 'http://127.0.0.1:8787/health'`
			h.D.SetClipboard(cmd)
			h.pump()

			if h.App.importer.clipPromptOpen {
				t.Fatal("clipboard curl prompted before window gained focus")
			}

			if err := h.D.ActivateWindow(); err != nil {
				t.Fatal(err)
			}
			h.pump()

			if !h.App.importer.clipPromptOpen || !h.shows(h.App.S.Import.ClipboardDetectedTitle) || !h.shows("http://127.0.0.1:8787/health") {
				t.Fatalf("clipboard prompt did not appear on focus: open=%t title=%q", h.App.importer.clipPromptOpen, h.App.S.Import.ClipboardDetectedTitle)
			}
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("layout problems in clipboard curl prompt (%s): %+v", lang, problems)
			}

			h.click(h.App.S.Import.ClipboardDetectedImport)
			h.pump()
			r := h.App.Active().Request
			if h.App.importer.clipPromptOpen || r.Method != model.MethodGet || r.URL != "http://127.0.0.1:8787/health" {
				t.Fatalf("confirmed clipboard curl did not open request: promptOpen=%t req=%#v", h.App.importer.clipPromptOpen, r)
			}
		})
	}
}

func TestClipboardMonitorActivateFallbackAndDeduplication(t *testing.T) {
	h := newClipboardMonitorHarness(t, i18n.Zh)
	cmd := `curl -X 'GET' 'http://127.0.0.1:8787/health'`
	h.D.SetClipboard(cmd)
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if !h.App.importer.clipPromptOpen {
		t.Fatal("window activation did not detect new clipboard curl")
	}

	h.click(h.App.S.Import.ClipboardDetectedIgnore)
	h.pump()
	if h.App.importer.clipPromptOpen {
		t.Fatal("ignore did not close clipboard prompt")
	}

	// Switching back with the same clipboard content must not re-prompt.
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if h.App.importer.clipPromptOpen {
		t.Fatal("same clipboard curl re-prompted after ignore")
	}

	// Copying unrelated text clears last-seen curl so copying the same curl again prompts.
	h.D.SetClipboard("plain text")
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if h.App.importer.clipPromptOpen {
		t.Fatal("plain text triggered clipboard curl prompt")
	}

	h.D.SetClipboard(cmd)
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if !h.App.importer.clipPromptOpen {
		t.Fatal("re-copied curl did not prompt after clipboard changed")
	}
}

func TestClipboardMonitorWarningsOpenReviewDialog(t *testing.T) {
	h := newClipboardMonitorHarness(t, i18n.En)
	h.D.SetClipboard("curl -k https://example.test/insecure")
	h.pump()
	if h.App.importer.clipPromptOpen {
		t.Fatal("clipboard prompt opened before window gained focus")
	}
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if !h.App.importer.clipPromptOpen {
		t.Fatal("clipboard prompt did not open for warned curl")
	}

	h.click(h.App.S.Import.ClipboardDetectedImport)
	h.waitFor("warned clipboard curl review", func() bool { return !h.App.importer.parsing && h.App.importer.preview != nil })
	h.pump()
	if !h.App.importer.open || len(h.App.importer.preview.Warnings) == 0 {
		t.Fatalf("warned curl should open review dialog: open=%t warnings=%d", h.App.importer.open, len(h.App.importer.preview.Warnings))
	}
}

func TestClipboardMonitorIgnoresOwnCopyCurlAndInvalidText(t *testing.T) {
	h := newClipboardMonitorHarness(t, i18n.Zh)

	// Non-executable prose starting with "curl" must not trigger a prompt.
	h.D.SetClipboard("curl is a command line tool")
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if h.App.importer.clipPromptOpen {
		t.Fatal("invalid curl text triggered clipboard prompt")
	}

	// Copying a request as cURL from Reva itself must not prompt to re-import it.
	col, err := h.Svc.Collections.Create("Clipboard test")
	if err != nil {
		t.Fatal(err)
	}
	req := model.NewRequest("req-health")
	req.Name = "Health check"
	req.Method = model.MethodGet
	req.URL = "http://127.0.0.1:8787/health"
	saved, err := h.Svc.Collections.SaveRequest(col.ID, "", req)
	if err != nil {
		t.Fatal(err)
	}
	h.App.OpenRequest(saved, col.ID)
	collectionsPaint(h)
	collectionsContext(h, "Health check", h.App.S.Request.CopyCURL)
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if h.App.importer.clipPromptOpen {
		t.Fatal("Reva's own Copy as cURL triggered clipboard import prompt")
	}
}

func TestConfigDoesNotReadClipboardBeforeWindowActivates(t *testing.T) {
	origRead := readClipboardText
	reads := 0
	readClipboardText = func() (string, error) {
		reads++
		return "curl https://example.test/seeded", nil
	}
	t.Cleanup(func() {
		readClipboardText = origRead
	})

	a := New(fake.New())
	cfg := a.Config()
	if reads != 0 {
		t.Fatalf("Config() read clipboard %d times before window activated", reads)
	}
	d, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if reads != 0 {
		t.Fatalf("headless NewDriver initial paint read clipboard %d times, want 0", reads)
	}
	d.SetClipboard("curl https://example.test/background")
	if err := d.Pump(); err != nil {
		t.Fatal(err)
	}
	if reads != 0 || a.importer.clipPromptOpen {
		t.Fatalf("clipboard change without focus read clipboard %d times (promptOpen=%t), want 0", reads, a.importer.clipPromptOpen)
	}
	if err := d.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	if reads != 1 || !a.importer.clipPromptOpen {
		t.Fatalf("ActivateWindow() read clipboard %d times (promptOpen=%t), want 1 and open", reads, a.importer.clipPromptOpen)
	}

	b := New(fake.New())
	b.SeedClipboardWatcher()
	if reads != 2 || b.importer.clipLastSeen != "curl https://example.test/seeded" {
		t.Fatalf("SeedClipboardWatcher() = reads:%d lastSeen:%q", reads, b.importer.clipLastSeen)
	}
	bd, err := app.NewDriver(b.Config(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Close)
	if reads != 2 {
		t.Fatalf("Config()/NewDriver after SeedClipboardWatcher read clipboard %d times, want 2", reads)
	}
	if err := bd.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	if reads != 3 || b.importer.clipPromptOpen {
		t.Fatalf("ActivateWindow() after SeedClipboardWatcher = reads:%d promptOpen:%t, want 3 and false", reads, b.importer.clipPromptOpen)
	}
}

func TestImportCurlDefaultsToCurrentWorkspaceCollection(t *testing.T) {
	svc, dir := importRegressionServices(t)
	first, err := svc.Collections.Create("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Collections.Create("协议采集标准化")
	if err != nil {
		t.Fatal(err)
	}
	a := New(svc)
	d, err := app.NewDriver(a.Config(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	h := &harness{t: t, App: a, Svc: svc, D: d}
	h.App.focusWorkspaceCollection(second.ID)
	h.pump()

	// 1. Add menu -> Import cURL from clipboard saves directly to the current collection.
	cmd1 := `curl 'http://119.3.193.162:7688/api_check/web/index.php'`
	h.D.SetClipboard(cmd1)
	h.click(h.App.S.Collections.Add)
	collectionsOption(h, h.App.S.Import.ClipboardCurl)
	h.waitFor("clipboard curl review", func() bool { return !h.App.importer.parsing && h.App.importer.preview != nil })
	h.pump()

	if !h.App.importer.appendToCollection || h.App.importer.collectionID != second.ID {
		t.Fatalf("clipboard curl destination = append:%t col:%q, want true/%q", h.App.importer.appendToCollection, h.App.importer.collectionID, second.ID)
	}
	if !h.shows(fmt.Sprintf(h.App.S.Import.AppendRequestDestination, second.Name)) {
		t.Fatal("review modal did not show current collection destination")
	}
	for _, lang := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			settings := h.Svc.Settings.Get()
			settings.Language, settings.Theme = lang, theme
			h.App.ApplySettings(settings)
			h.pump()
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("layout problems in request import review (%s/%s): %+v", lang, theme, problems)
			}
		}
	}
	h.click(h.App.S.Import.Submit)
	h.pump()

	tab := h.App.Active()
	if h.App.importer.open || tab.CollectionID != second.ID || tab.Request.URL != "http://119.3.193.162:7688/api_check/web/index.php" || tab.Request.Name == "" {
		t.Fatalf("imported clipboard curl tab = open:%t col:%q req:%#v", h.App.importer.open, tab.CollectionID, tab.Request)
	}
	// Editing and saving updates in place without opening the Save Request modal.
	tab.Request.URL, tab.Dirty = "http://119.3.193.162:7688/api_check/web/v2", true
	h.App.RequestSave(tab)
	h.pump()
	if h.App.collections.saveOpen || tab.Dirty || tab.CollectionID != second.ID {
		t.Fatalf("saving imported request unexpectedly opened save modal or stayed dirty: saveOpen=%t dirty=%t col=%q", h.App.collections.saveOpen, tab.Dirty, tab.CollectionID)
	}

	// 2. Add menu -> Import (Auto detect) with cURL also defaults to the current collection.
	openImportForTest(h)
	h.click(h.App.S.Import.AutoSource)
	if h.App.importer.appendToCollection {
		t.Fatal("switching to Auto source before explicit choice should keep NewCollection for projects")
	}
	importTypeInto(h, `curl 'https://example.test/from-dialog-auto'`)
	reviewImportForTest(h)
	if !h.App.importer.appendToCollection || h.App.importer.collectionID != second.ID {
		t.Fatalf("auto-detected cURL destination = append:%t col:%q, want true/%q", h.App.importer.appendToCollection, h.App.importer.collectionID, second.ID)
	}
	h.click(h.App.S.Import.Submit)
	h.pump()
	if h.App.importer.open || h.App.Active().CollectionID != second.ID || h.App.Active().Request.URL != "https://example.test/from-dialog-auto" {
		t.Fatalf("dialog auto cURL import did not save to current collection: col=%q url=%q", h.App.Active().CollectionID, h.App.Active().Request.URL)
	}

	// 3. Switching source to cURL auto-selects current collection; explicitly choosing NewCollection overrides it.
	openImportForTest(h)
	h.click(h.App.S.Import.CurlSource)
	if !h.App.importer.appendToCollection || h.App.importer.collectionID != second.ID {
		t.Fatalf("selecting cURL source did not default to current collection: append=%t col=%q", h.App.importer.appendToCollection, h.App.importer.collectionID)
	}
	h.click(h.App.S.Import.PostmanSource)
	if h.App.importer.appendToCollection {
		t.Fatal("switching from cURL to Postman without explicit location choice should reset appendToCollection")
	}
	h.click(h.App.S.Import.CurlSource)
	h.click(h.App.S.Import.NewCollection)
	importTypeInto(h, `curl 'https://example.test/explicit-unsaved'`)
	reviewImportForTest(h)
	if h.App.importer.appendToCollection {
		t.Fatal("explicit NewCollection choice was overridden on review")
	}
	h.click(h.App.S.Import.Submit)
	h.pump()
	if h.App.importer.open || h.App.Active().CollectionID != "" || h.App.Active().Request.URL != "https://example.test/explicit-unsaved" {
		t.Fatalf("explicit unsaved cURL import failed: col=%q url=%q", h.App.Active().CollectionID, h.App.Active().Request.URL)
	}

	// 4. Clipboard monitor prompt imports directly into the current workspace collection.
	h.App.importer.clipLastSeen = ""
	h.D.SetClipboard(`curl 'https://example.test/from-monitor'`)
	if err := h.D.ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if !h.App.importer.clipPromptOpen {
		t.Fatal("clipboard monitor prompt did not open")
	}
	h.click(h.App.S.Import.ClipboardDetectedImport)
	h.pump()
	if h.App.importer.clipPromptOpen || h.App.Active().CollectionID != second.ID || h.App.Active().Request.URL != "https://example.test/from-monitor" {
		t.Fatalf("clipboard monitor import did not save to current collection: col=%q url=%q", h.App.Active().CollectionID, h.App.Active().Request.URL)
	}

	// Verify disk persistence: 0 in first collection, 3 in second collection.
	reloaded, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	gotFirst, _ := reloaded.Collections().Get(first.ID)
	gotSecond, _ := reloaded.Collections().Get(second.ID)
	if len(gotFirst.Items) != 0 || len(gotSecond.Items) != 3 {
		t.Fatalf("persisted counts = first:%d second:%d, want 0 and 3", len(gotFirst.Items), len(gotSecond.Items))
	}
	if gotSecond.Items[0].Request == nil || gotSecond.Items[0].Request.URL != "http://119.3.193.162:7688/api_check/web/v2" {
		t.Fatalf("in-place save did not persist updated URL: %#v", gotSecond.Items[0])
	}
}
