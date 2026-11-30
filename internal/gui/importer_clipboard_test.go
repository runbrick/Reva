package gui

import (
	"errors"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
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
