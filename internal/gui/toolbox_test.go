package gui

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/gui/themes"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/toolbox"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestToolboxTOTP(t *testing.T) {
	h := newHarness(t)
	labels := h.App.S.Toolbox
	h.click(labels.Title)
	h.click(labels.TOTP)
	const key = "JBSWY3DPEHPK3PXP"
	h.typeInto(labels.TOTPKey, key)
	draft := &h.App.toolbox.drafts[toolbox.TOTP]
	if !draft.ready || len(draft.result.text) != 6 || !h.shows(draft.result.text) || h.shows(key) {
		t.Fatal("expected a masked key and a six-digit code")
	}
	h.click(labels.Copy)
	if h.D.Clipboard() != draft.result.text {
		t.Fatal("copy did not put the code on the clipboard")
	}
	h.typeInto(labels.TOTPKey, "!")
	if draft.ready || draft.result.text != "" || !h.shows(labels.KeyError) {
		t.Fatal("invalid edit left a stale code")
	}
	h.click(labels.Clear)
	if draft.input != "" || draft.err != nil || draft.ready {
		t.Fatal("clear did not reset the authenticator")
	}
}

func TestToolboxTOTPRollover(t *testing.T) {
	var state toolboxState
	draft := &state.drafts[toolbox.TOTP]
	draft.input = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	state.updateTOTP(time.Unix(59, 999999999))
	if draft.result.text != "287082" {
		t.Fatal("incorrect code before rollover")
	}
	state.updateTOTP(time.Unix(60, 0))
	if draft.result.text != "359152" {
		t.Fatal("code failed to refresh at rollover")
	}
}

func BenchmarkToolboxTOTPPaint(b *testing.B) {
	a := New(fake.New())
	a.toolbox.selected = toolbox.TOTP
	a.toolbox.drafts[toolbox.TOTP].input = "JBSWY3DPEHPK3PXP"
	page := ui.NewPage(ui.PageConfig{View: a.toolboxPage, Theme: &a.theme})
	d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 960, Height: 600}), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer d.Close()
	b.ReportAllocs()
	for b.Loop() {
		if err := d.Resize(960, 600); err != nil {
			b.Fatal(err)
		}
	}
}

func TestToolboxNavigationConversionAndDrafts(t *testing.T) {
	h := newHarness(t)
	labels := h.App.S.Toolbox
	request := h.App.Active()
	request.Request.URL = "https://example.test/draft"
	h.click(labels.Title)
	if h.App.Main != PageToolbox || !h.shows(labels.Encoding) || !h.shows(labels.Other) {
		t.Fatal("toolbox rail button did not open the grouped tools")
	}
	h.click(labels.Encoding)
	if slices.Contains(h.hitLabels(), "Base64") {
		t.Fatal("encoding group did not collapse")
	}
	h.click(labels.Encoding)
	h.typeInto(labels.Input, "你好")
	h.click(labels.Encode)
	want := base64.StdEncoding.EncodeToString([]byte("你好"))
	h.waitFor("Base64 output", func() bool { return h.shows(want) })
	h.click(labels.Copy)
	if h.D.Clipboard() != want {
		t.Fatalf("clipboard = %q, want %q", h.D.Clipboard(), want)
	}
	h.click("URL")
	h.typeInto(labels.Input, "%GG")
	h.click(labels.Decode)
	h.waitFor("invalid URL encoding message", func() bool { return h.shows(labels.Invalid) })
	h.click("Base64")
	if !h.shows(want) {
		t.Fatal("tool switch lost the Base64 result")
	}
	h.click(h.App.S.Shell.APIs)
	if h.App.Active() != request || request.Request.URL != "https://example.test/draft" {
		t.Fatal("toolbox changed the request draft")
	}
	h.click(labels.Title)
	h.click(labels.Clear)
	if h.shows(want) || h.App.toolbox.drafts[toolbox.Base64].input != "" {
		t.Fatal("clear left the previous input or result")
	}
}

func TestToolboxLayoutAtMinimumWindow(t *testing.T) {
	for _, language := range []string{"zh", "en"} {
		for _, mode := range []string{"light", "dark"} {
			t.Run(language+"/"+mode, func(t *testing.T) {
				h := newHarness(t)
				settings := model.DefaultSettings()
				settings.Language, settings.Theme = language, mode
				h.App.ApplySettings(settings)
				if err := h.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				labels := h.App.S.Toolbox
				h.click(labels.Title)
				h.click("JWT")
				if !h.shows(labels.JWTHint) {
					t.Fatal("JWT inspection did not show the unverified-signature warning")
				}
				h.click(labels.TOTP)
				h.typeInto(labels.TOTPKey, "JBSWY3DPEHPK3PXP")
				for _, problem := range headless.CheckLayout(h.D.Snapshot()) {
					if problem.Bounds.Y >= TitlebarHeight && problem.Bounds.X >= RailWidth {
						t.Errorf("authenticator layout: %+v", problem)
					}
				}
				h.click(labels.AES)
				for _, problem := range headless.CheckLayout(h.D.Snapshot()) {
					if problem.Bounds.Y >= TitlebarHeight && problem.Bounds.X >= RailWidth {
						t.Errorf("toolbox layout: %+v", problem)
					}
				}
				for _, name := range []string{labels.Input, labels.Encrypt, labels.Decrypt} {
					for _, hit := range h.D.Snapshot().Hits {
						if hit.Label != name {
							continue
						}
						bounds := hit.Bounds
						if bounds.Width <= 0 || bounds.Height <= 0 || bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.Width > 960 || bounds.Y+bounds.Height > 600 {
							t.Fatalf("control %q outside the window: %+v", name, bounds)
						}
					}
					if !slices.Contains(h.hitLabels(), name) {
						t.Fatalf("missing control %q", name)
					}
				}
				if dir := os.Getenv("REVA_THEME_CAPTURE_DIR"); dir != "" {
					h.App.toolbox.selected = toolbox.Base64
					page := ui.NewPage(ui.PageConfig{View: h.App.Page, Theme: &h.App.theme})
					session, err := headless.Open(desktop.Configure(page, app.Config{Width: 1280, Height: 800}), nil, headless.Options{Scale: 1})
					if err != nil {
						t.Fatal(err)
					}
					defer session.Close()
					if err := session.Screenshot(filepath.Join(dir, "toolbox-"+language+"-"+mode+".png")); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestToolboxPreviewsLocalImages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 12, 6))); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	job := toolbox.Job{Tool: toolbox.Image}
	local, err := runToolbox(context.Background(), &toolboxWork{job: job, path: path})
	if err != nil || local.image.Width != 12 || local.image.Height != 6 {
		t.Fatalf("local image: %dx%d, %v", local.image.Width, local.image.Height, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	job.Input = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
	inline, err := runToolbox(context.Background(), &toolboxWork{job: job})
	if err != nil || inline.image.Width != 12 || inline.image.Height != 6 {
		t.Fatalf("inline image: %dx%d, %v", inline.image.Width, inline.image.Height, err)
	}
}

func TestToolboxQRCodeGenerationSaveAndCopy(t *testing.T) {
	h := newHarness(t)
	labels := h.App.S.Toolbox
	h.click(labels.Title)
	h.click(labels.QRCode)
	if h.App.toolbox.selected != toolbox.QRCode {
		t.Fatalf("selected = %v, want QRCode", h.App.toolbox.selected)
	}

	// Empty input produces an invalid input message.
	h.click(labels.Generate)
	h.waitFor("QR empty input error", func() bool { return h.shows(labels.Invalid) })

	// Generate QR code with High error correction level and Unicode input.
	h.click(toolbox.QRHigh.String())
	h.typeInto(labels.Input, "https://example.test/hello?name=中文")
	h.click(labels.Generate)
	h.waitFor("QR code bitmap", func() bool {
		draft := &h.App.toolbox.drafts[toolbox.QRCode]
		return draft.ready && draft.result.image.Width > 0 && len(draft.result.png) > 0
	})
	draft := &h.App.toolbox.drafts[toolbox.QRCode]
	if draft.qrLevel != toolbox.QRHigh {
		t.Fatalf("qrLevel = %v, want QRHigh", draft.qrLevel)
	}
	if !h.shows("QR v") {
		t.Fatal("QR code metadata line not displayed")
	}

	// Copy Data URL to clipboard.
	h.click(labels.CopyDataURL)
	clip := h.D.Clipboard()
	if !strings.HasPrefix(clip, "data:image/png;base64,") {
		t.Fatalf("clipboard = %q, want PNG data URL", clip)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(clip, "data:image/png;base64,"))
	if err != nil || !bytes.Equal(decoded, draft.result.png) {
		t.Fatalf("copied data URL did not match PNG bytes: err=%v", err)
	}

	// Save PNG file via file dialog + async effect.
	outPath := filepath.Join(t.TempDir(), "reva-qr.png")
	if err := h.D.QueueSaveFile(outPath, nil); err != nil {
		t.Fatal(err)
	}
	h.click(labels.SavePNG)
	h.waitFor("QR PNG saved", func() bool {
		_, err := os.Stat(outPath)
		return err == nil && h.App.toolbox.saveJob == nil
	})
	saved, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, draft.result.png) {
		t.Fatal("saved PNG does not match generated QR PNG")
	}
	if _, err := png.Decode(bytes.NewReader(saved)); err != nil {
		t.Fatalf("saved file is not a valid PNG: %v", err)
	}

	// Canceling save dialog leaves state intact without starting a write.
	if err := h.D.QueueSaveFile("", app.ErrCanceled); err != nil {
		t.Fatal(err)
	}
	h.click(labels.SavePNG)
	if h.App.toolbox.saveJob != nil {
		t.Fatal("canceled save started a save job")
	}

	// Clear removes input and generated image.
	h.click(labels.Clear)
	if draft.input != "" || draft.ready || draft.result.image.Width != 0 {
		t.Fatal("clear did not reset QR draft")
	}
}

func TestToolboxQRCodeLayoutAtMinimumWindow(t *testing.T) {
	for _, language := range []string{"zh", "en"} {
		for _, mode := range []string{"light", "dark"} {
			t.Run(language+"/"+mode, func(t *testing.T) {
				h := newHarness(t)
				settings := model.DefaultSettings()
				settings.Language, settings.Theme = language, mode
				h.App.ApplySettings(settings)
				if err := h.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				labels := h.App.S.Toolbox
				h.click(labels.Title)
				h.click(labels.Encoding)
				h.click(labels.QRCode)
				h.typeInto(labels.Input, "https://example.test")
				h.click(labels.Generate)
				h.waitFor("QR generated", func() bool {
					return h.App.toolbox.drafts[toolbox.QRCode].ready
				})
				for _, problem := range headless.CheckLayout(h.D.Snapshot()) {
					if problem.Bounds.Y >= TitlebarHeight && problem.Bounds.X >= RailWidth {
						t.Errorf("QR toolbox layout: %+v", problem)
					}
				}
				for _, name := range []string{labels.Input, labels.Generate, labels.SavePNG, labels.CopyDataURL} {
					if !slices.Contains(h.hitLabels(), name) {
						t.Fatalf("missing control %q", name)
					}
				}
			})
		}
	}
}

func TestToolboxOmitsRemovedExtraToolsAndMatchesAllThemes(t *testing.T) {
	removedLabels := []string{
		"扩展工具", "Extra Tools",
		"Cron 表达式", "Cron Parser",
		"文本 Diff", "Text Diff",
		"SQL 格式化", "SQL Formatter",
		"Markdown 预览", "Markdown Preview",
		"中间件客户端", "Middleware Clients",
	}
	for _, language := range []string{"zh", "en"} {
		for _, preset := range themes.Presets {
			t.Run(language+"/"+preset.ID, func(t *testing.T) {
				h := newHarness(t)
				settings := model.DefaultSettings()
				settings.Language = language
				if preset.Dark {
					settings.Theme = themes.ThemeDark
					settings.DarkTheme = preset.ID
				} else {
					settings.Theme = themes.ThemeLight
					settings.LightTheme = preset.ID
				}
				if err := h.Svc.Settings.Save(settings); err != nil {
					t.Fatal(err)
				}
				h.App.ApplySettings(settings)
				if err := h.D.Resize(1280, 800); err != nil {
					t.Fatal(err)
				}
				h.click(h.App.S.Toolbox.Title)
				for _, label := range removedLabels {
					if h.shows(label) {
						t.Fatalf("removed toolbox item %q still shown", label)
					}
				}
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("toolbox layout problems (%s/%s): %+v", language, preset.ID, problems)
				}
			})
		}
	}
}

func TestToolboxGzipCompressDecompressAndLayout(t *testing.T) {
	h := newHarness(t)
	labels := h.App.S.Toolbox
	h.click(labels.Title)
	h.click("Gzip")
	if h.App.toolbox.selected != toolbox.Gzip {
		t.Fatalf("selected = %v, want Gzip", h.App.toolbox.selected)
	}
	if !h.shows(labels.GzipHint) {
		t.Fatal("Gzip hint callout not shown")
	}

	// Base64 mode (default): compress and decompress back to original UTF-8 text.
	const sample = "你好, Reva Gzip 压缩测试!"
	h.typeInto(labels.Input, sample)
	h.click(labels.Compress)
	h.waitFor("Gzip Base64 output", func() bool {
		draft := &h.App.toolbox.drafts[toolbox.Gzip]
		return draft.ready && strings.HasPrefix(draft.result.text, "H4sI")
	})
	compressedB64 := h.App.toolbox.drafts[toolbox.Gzip].result.text

	h.click(labels.Clear)
	h.typeInto(labels.Input, compressedB64)
	h.click(labels.Decompress)
	h.waitFor("Gzip Base64 decompress", func() bool {
		draft := &h.App.toolbox.drafts[toolbox.Gzip]
		return draft.ready && draft.result.text == sample
	})

	// Hex mode: click the Hex format option in the editor (not the Hex tool tile in the left navigation).
	clickedHexOption := false
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == "Hex" && hit.Bounds.X > RailWidth+356 {
			b := hit.Bounds
			if err := h.D.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			clickedHexOption = true
			break
		}
	}
	if !clickedHexOption || !h.App.toolbox.drafts[toolbox.Gzip].alternate {
		t.Fatalf("failed to switch Gzip to Hex mode (clicked=%t, alternate=%t)", clickedHexOption, h.App.toolbox.drafts[toolbox.Gzip].alternate)
	}
	h.click(labels.Clear)
	h.typeInto(labels.Input, "hello hex gzip")
	h.click(labels.Compress)
	h.waitFor("Gzip Hex output", func() bool {
		draft := &h.App.toolbox.drafts[toolbox.Gzip]
		return draft.ready && strings.HasPrefix(draft.result.text, "1f8b")
	})
	compressedHex := h.App.toolbox.drafts[toolbox.Gzip].result.text

	h.click(labels.Clear)
	h.typeInto(labels.Input, compressedHex)
	h.click(labels.Decompress)
	h.waitFor("Gzip Hex decompress", func() bool {
		draft := &h.App.toolbox.drafts[toolbox.Gzip]
		return draft.ready && draft.result.text == "hello hex gzip"
	})

	// Invalid Gzip payload shows error.
	h.click(labels.Clear)
	h.typeInto(labels.Input, "deadbeef")
	h.click(labels.Decompress)
	h.waitFor("Gzip invalid error", func() bool { return h.shows(labels.Invalid) })

	// Clean layout at minimum window across languages and themes.
	for _, language := range []string{"zh", "en"} {
		for _, mode := range []string{"light", "dark"} {
			t.Run(language+"/"+mode, func(t *testing.T) {
				hh := newHarness(t)
				settings := model.DefaultSettings()
				settings.Language, settings.Theme = language, mode
				hh.App.ApplySettings(settings)
				if err := hh.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				lbls := hh.App.S.Toolbox
				hh.click(lbls.Title)
				hh.click("Gzip")
				for _, problem := range headless.CheckLayout(hh.D.Snapshot()) {
					if problem.Bounds.Y >= TitlebarHeight && problem.Bounds.X >= RailWidth {
						t.Errorf("gzip toolbox layout: %+v", problem)
					}
				}
				for _, name := range []string{lbls.Input, lbls.Compress, lbls.Decompress} {
					if !slices.Contains(hh.hitLabels(), name) {
						t.Fatalf("missing control %q", name)
					}
				}
			})
		}
	}
}

func BenchmarkToolboxPaint(b *testing.B) {
	a := New(fake.New())
	a.Main = PageToolbox
	page := ui.NewPage(ui.PageConfig{View: a.Page, Theme: &a.theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1280, Height: 800}), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer driver.Close()
	b.ReportAllocs()
	for b.Loop() {
		if err := driver.Resize(1280, 800); err != nil {
			b.Fatal(err)
		}
	}
}
