package gui

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestCertificateDialogLayout(t *testing.T) {
	for _, tc := range []struct{ lang, theme, size string }{
		{"zh", "light", "medium"}, {"en", "dark", "large"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Language, settings.Theme, settings.FontSize = tc.lang, tc.theme, tc.size
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			h.App.ensureP1().mtlsUI.addOpen = true
			s := &h.App.S.P1
			for _, size := range [][2]int{{1440, 900}, {960, 600}} {
				if err := h.D.Resize(size[0], size[1]); err != nil {
					t.Fatal(err)
				}
				// The footer follows the modal surface even when its body overflows.
				hits := h.D.Snapshot().Hits
				var save gfx.Hit
				for _, hit := range hits {
					if hit.Label == h.App.S.Settings.Save {
						save = hit
					}
				}
				if save.Bounds.Width == 0 || save.Bounds.Bottom() > float32(size[1]) {
					t.Fatalf("save button out of view at %v: %v", size, save.Bounds)
				}
				fields := map[string]int{
					s.CertHost: 1, s.CertPort: 1, s.CertCAPEM: 1, s.CertPEM: 1,
					s.CertKeyPEM: 1, s.CertNote: 1, h.App.S.Request.Browse: 3,
				}
				for _, hit := range hits {
					if _, ok := fields[hit.Label]; !ok || hit.Layer != save.Layer {
						continue
					}
					fields[hit.Label]--
					b := hit.Bounds
					if b.Width <= 0 || b.Height < save.Bounds.Height-Space1 || b.Right() > save.Bounds.Right() || b.Bottom() > save.Bounds.Y {
						t.Errorf("%q outside form at %v: %v, save %v", hit.Label, size, b, save.Bounds)
					}
				}
				for name, missing := range fields {
					if missing != 0 {
						t.Errorf("missing %d %q controls at %v", missing, name, size)
					}
				}
			}
			h.click(h.App.S.Settings.Cancel)
			h.pump()
			if h.App.p1.mtlsUI.addOpen || len(h.App.p1.certs.List()) != 0 {
				t.Fatal("cancel should dismiss the dialog without saving")
			}
		})
	}
}

func TestCertificateDialogTrustsLocalServer(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "local ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	svc := fake.New()
	svc.Requests = request.New()
	h := newHarness(t, svc)
	tab := h.App.Active()
	tab.Request.URL = server.URL
	tab.Request.Options.VerifyTLS = model.ToggleOn
	h.click(h.App.S.Request.Send)
	h.waitFor("untrusted server", func() bool { return !tab.Sending })
	h.pump()
	if tab.diagnostics.failure != responseFailureTLS {
		t.Fatalf("expected a certificate error, got %q", tab.Err)
	}

	h.click(h.App.S.Response.TLSOpenSettings)
	if err := h.D.Resize(1280, 1400); err != nil {
		t.Fatal(err)
	}
	s := &h.App.S.P1
	h.click(s.CertsAdd)
	h.pump()
	h.typeInto(s.CertHost, target.Hostname())
	h.typeInto(s.CertPort, target.Port())
	h.typeInto(s.CertCAPEM, path)
	clickLastHit(t, h, h.App.S.Settings.Save)
	h.pump()
	entries := h.App.ensureP1().certs.List()
	if len(entries) != 1 || entries[0].Host != target.Hostname() || entries[0].Port != target.Port() || entries[0].HasClientCert() {
		t.Fatalf("expected a CA-only entry for %s, dialog error %q", target.Host, h.App.p1.mtlsUI.err)
	}
	h.click(h.App.S.Shell.APIs)
	h.pump()
	h.click(h.App.S.Request.Send)
	h.waitFor("verified local HTTPS response", func() bool { return !tab.Sending })
	if tab.Err != "" || tab.Response == nil || tab.Response.StatusCode != http.StatusOK || tab.Request.Options.VerifyTLS != model.ToggleOn {
		t.Fatalf("expected verified 200 response, got error %q and response %+v", tab.Err, tab.Response)
	}
}

func BenchmarkCertificateDialogPaint(b *testing.B) {
	b.Setenv("REVA_HOME", b.TempDir())
	a := New(fake.New())
	a.ensureP1().mtlsUI.addOpen = true
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme})
	canvas := &gfx.Canvas{}
	paint := func() {
		canvas.Reset()
		canvas.BeginFrame()
		page.Draw(canvas, ui.Rect{Width: 1280, Height: 800}, a.mtlsAddDialog)
		canvas.EndFrame()
	}
	for range 10 {
		paint()
	}
	b.ReportAllocs()
	for b.Loop() {
		paint()
	}
}
