package gui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/importer"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Jobs are immutable snapshots. A new pointer identifies every attempt, including
// loading the same file again; effects never read or mutate the App off-thread.
type importFile struct{ path string }
type importParseJob struct {
	input   string
	url     bool
	options importer.Options
}

type importerState struct {
	source                                             importSource
	paste, details, appendToCollection, locationChosen bool
	basePath, host                                     bool
	fileName, collectionID                             string
	collectionIDs                                      []string
	collectionNames                                    map[string]string
	collectionLabel                                    func(string) string
	open, loading, parsing, committing                 bool
	input, err                                         string
	url                                                string
	file                                               *importFile
	read                                               *ui.EffectState[string, *importFile]
	fileDropTarget                                     gfx.ID
	fileDropOver                                       bool
	job                                                *importParseJob
	parse                                              *ui.EffectState[importer.Result, *importParseJob]
	preview                                            *importer.Result
	reviewedInput                                      string
	acknowledged                                       bool
	continueWithEnvironment                            bool
	environmentHandoff                                 *importEnvironmentHandoff
	warnings                                           *ui.ListState
	filters                                            [3]app.FileFilter
	clipLastSeen                                       string
	clipPromptOpen                                     bool
	clipPromptRaw                                      string
	clipPromptMethod                                   model.Method
	clipPromptURL                                      string
}

type importSource uint8

const (
	importAuto importSource = iota
	importNative
	importPostman
	importApifox
	importApiPost
	importReqable
	importCurl
	importHAR
	importSwagger
	importSwaggerURL
	importUnsupported
)

const maxImportFileSize = importer.MaxInputBytes

var readClipboardText = app.ClipboardText

func readImportFile(ctx context.Context, file *importFile) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f, err := os.Open(file.path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, importer.MaxInputBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > importer.MaxInputBytes {
		return "", &importer.ParseError{Code: "input_too_large", Path: "$"}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return string(data), nil
}

func parseImport(ctx context.Context, job *importParseJob) (importer.Result, error) {
	if err := ctx.Err(); err != nil {
		return importer.Result{}, err
	}
	input, options := job.input, job.options
	if job.url {
		var err error
		input, options.DocumentURL, err = importer.FetchDocument(ctx, job.input)
		if err != nil {
			return importer.Result{}, err
		}
	}
	result, err := importer.ParseWithOptions(input, options)
	if cancel := ctx.Err(); cancel != nil {
		return importer.Result{}, cancel
	}
	return result, err
}

func (s *importerState) content() string {
	if s.usesImportURL() {
		return s.url
	}
	return s.input
}

func (s *importerState) pathOptions() importer.Options {
	if s.environmentHandoff != nil {
		return importer.Options{}
	}
	return importer.Options{AddBasePath: s.basePath, AddHost: s.host}
}

func (s *importerState) invalidateReview() {
	s.preview, s.reviewedInput, s.acknowledged, s.err = nil, "", false, ""
	s.continueWithEnvironment = false
	s.warnings = nil
}

func (s *importerState) dismiss() {
	if s.environmentHandoff != nil {
		s.environmentHandoff = nil
		s.input, s.fileName = "", ""
	}
	s.open, s.loading, s.parsing, s.committing = false, false, false, false
	s.file, s.job = nil, nil
	s.fileDropTarget, s.fileDropOver = gfx.ID{}, false
	s.invalidateReview()
}

func (a *App) openImportDialog() {
	s := &a.importer
	s.dismiss()
	s.collectionIDs = s.collectionIDs[:0]
	s.collectionNames = make(map[string]string)
	for _, col := range a.Svc.Collections.List() {
		s.collectionIDs = append(s.collectionIDs, col.ID)
		s.collectionNames[col.ID] = col.Name
	}
	s.collectionID = ""
	if current := a.workspaceCollectionID(); current != "" {
		if _, ok := s.collectionNames[current]; ok {
			s.collectionID = current
		}
	}
	if s.collectionID == "" && len(s.collectionIDs) > 0 {
		s.collectionID = s.collectionIDs[0]
	}
	s.locationChosen = false
	s.appendToCollection = s.source == importCurl && s.collectionID != ""
	if s.collectionLabel == nil {
		s.collectionLabel = func(id string) string { return s.collectionNames[id] }
	}
	s.open = true
}

func (a *App) openImportCurl(text string) {
	a.openImportDialog()
	s := &a.importer
	s.dismissClipboardPrompt()
	s.clipLastSeen = normalizeClipboardCurl(text)
	s.source = importCurl
	s.appendToCollection = s.collectionID != ""
	s.paste = true
	s.input = text
	s.fileName = ""
	a.reviewImport()
}

func normalizeClipboardCurl(text string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "\ufeff"))
}

func (a *App) ignoreClipboardCurl(text string) {
	a.importer.clipLastSeen = normalizeClipboardCurl(text)
}

// SeedClipboardWatcher records any cURL command already in the system
// clipboard at startup so the first window activation does not prompt for old
// clipboard content. Call this on the native event-loop thread during real app
// startup; Config() leaves it off so headless and off-main-thread tests never
// touch the native pasteboard (which deadlocks via dispatch_sync on macOS).
func (a *App) SeedClipboardWatcher() {
	if text, err := readClipboardText(); err == nil && len(text) <= importer.MaxInputBytes {
		normalized := normalizeClipboardCurl(text)
		if normalized != "" && importer.Detect(normalized) == importer.KindCurl {
			a.importer.clipLastSeen = normalized
		}
	}
}

func (a *App) configureClipboardWatch(cfg app.Config) app.Config {
	if cfg.Invalidator == nil {
		cfg.Invalidator = new(app.Invalidator)
	}
	inv := cfg.Invalidator
	prevActivate := cfg.OnActivate
	cfg.OnActivate = func() {
		if prevActivate != nil {
			prevActivate()
		}
		if a.checkClipboardForCurl() {
			inv.Invalidate()
		}
	}
	cfg.OnFileDrop = a.handleImportFileDrop
	return cfg
}

func (a *App) checkClipboardForCurl() bool {
	s := &a.importer
	text, err := readClipboardText()
	if err != nil {
		return false
	}
	if len(text) > importer.MaxInputBytes {
		s.clipLastSeen = ""
		return false
	}
	normalized := normalizeClipboardCurl(text)
	if normalized == "" || importer.Detect(normalized) != importer.KindCurl {
		s.clipLastSeen = ""
		return false
	}
	if normalized == s.clipLastSeen {
		return false
	}
	s.clipLastSeen = normalized
	if s.open {
		return false
	}
	req, err := importer.Curl(normalized)
	if err != nil {
		return false
	}
	s.clipPromptOpen = true
	s.clipPromptRaw = normalized
	s.clipPromptMethod = req.Method
	s.clipPromptURL = req.URL
	return true
}

func (s *importerState) dismissClipboardPrompt() {
	s.clipPromptOpen = false
	s.clipPromptRaw = ""
	s.clipPromptMethod = ""
	s.clipPromptURL = ""
}

func (a *App) confirmClipboardCurlPrompt() {
	s := &a.importer
	raw := s.clipPromptRaw
	s.dismissClipboardPrompt()
	if raw == "" {
		return
	}
	result, err := importer.ParseWithOptions(raw, importer.Options{})
	if err != nil || result.Request == nil || len(result.Warnings) > 0 {
		a.openImportCurl(raw)
		return
	}
	request, collectionID := result.Request.Clone(), a.workspaceCollectionID()
	if collectionID != "" {
		request.ID = ""
		if strings.TrimSpace(request.Name) == "" {
			request.Name = a.defaultRequestName(request)
		}
		saved, err := a.Svc.Collections.SaveRequest(collectionID, "", request)
		if err != nil {
			a.Toast(a.S.Import.ClipboardCurl, a.S.Import.SaveError, ui.ToastError)
			return
		}
		request = saved
		a.refreshCollections()
	}
	a.SelectSection(SectionAPIs)
	a.OpenRequest(request, collectionID)
	a.Toast(a.S.Import.RequestSuccess, "", ui.ToastSuccess)
}

func clipboardCurlPreviewSnippet(raw string) string {
	const maxRunes = 240
	runes := []rune(raw)
	if len(runes) <= maxRunes {
		return raw
	}
	return string(runes[:maxRunes]) + "…"
}

func (a *App) clipboardCurlPromptDialog(c ui.C) {
	s := &a.importer
	if !s.clipPromptOpen {
		return
	}
	theme, text := c.Theme(), a.S.Import
	ui.Modal(c, &s.clipPromptOpen, text.ClipboardDetectedTitle, ui.ModalSpec{
		Description: text.ClipboardDetectedDescription,
		Width:       Space6 * 22,
	}, func() {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Pad(Space3).
				Radius(theme.Metrics.RadiusControl).Background(a.palette.Surface).Border(1, theme.Border).Children(func() {
				a.MethodBadge(c, s.clipPromptMethod)
				ui.Text(c, s.clipPromptURL).Grow(1).MinWidth(0).Ellipsis()
			})
			ui.Column(c).FillWidth().Pad(Space3).Radius(theme.Metrics.RadiusControl).
				Background(theme.Muted).Border(1, theme.Border).Children(func() {
				ui.Wrap(c, clipboardCurlPreviewSnippet(s.clipPromptRaw)).FillWidth().
					FontSize(theme.Metrics.FontSizeS).Color(theme.MutedForeground)
			})
		})
	}, func() {
		if ui.Button(c, text.ClipboardDetectedIgnore).Outline().Clicked() {
			s.dismissClipboardPrompt()
		}
		if ui.Button(c, text.ClipboardDetectedImport).Clicked() {
			c.After(a.confirmClipboardCurlPrompt)
		}
	})
	if !s.clipPromptOpen {
		s.dismissClipboardPrompt()
	}
}

func (a *App) importCurlFromClipboard() {
	text, err := readClipboardText()
	if err != nil {
		a.Toast(a.S.Import.ClipboardCurl, a.S.Import.ClipboardError, ui.ToastError)
		return
	}
	if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "\ufeff")) == "" {
		a.Toast(a.S.Import.ClipboardCurl, a.S.Import.ClipboardEmpty, ui.ToastError)
		return
	}
	if len(text) > importer.MaxInputBytes {
		a.Toast(a.S.Import.ClipboardCurl, a.S.Import.InputTooLarge, ui.ToastError)
		return
	}
	if importer.Detect(text) != importer.KindCurl {
		a.Toast(a.S.Import.ClipboardCurl, a.S.Import.ClipboardNotCurl, ui.ToastError)
		return
	}
	a.openImportCurl(text)
}

func (a *App) readImportClipboard() {
	s := &a.importer
	if !s.open || s.loading || s.parsing || s.committing {
		return
	}
	text, err := readClipboardText()
	if err != nil {
		s.err = a.S.Import.ClipboardError
		return
	}
	if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "\ufeff")) == "" {
		s.err = a.S.Import.ClipboardEmpty
		return
	}
	if len(text) > importer.MaxInputBytes {
		s.err = a.S.Import.InputTooLarge
		return
	}
	s.invalidateReview()
	s.paste = true
	s.input = text
	s.fileName = ""
}

func (a *App) importDialog(c ui.C) {
	s := &a.importer
	s.fileDropTarget = gfx.ID{}
	if !s.open {
		s.dismiss()
		a.clipboardCurlPromptDialog(c)
		return
	}
	if s.preview != nil && s.reviewedInput != s.content() {
		s.invalidateReview()
	}
	if s.loading {
		ui.Effect(c, s.read, s.file)
		if text, err, ok := s.read.Take(); ok {
			s.loading = false
			if err != nil {
				s.err = a.importError(err, a.S.Import.FileError)
			} else {
				s.invalidateReview()
				s.input = text
				s.fileName = filepath.Base(s.file.path)
			}
		}
	}
	if s.parsing {
		ui.Effect(c, s.parse, s.job)
		if result, err, ok := s.parse.Take(); ok {
			s.parsing = false
			// Even a programmatic edit cannot apply a result for older input.
			if s.job.input == s.content() && s.job.url == s.usesImportURL() && s.job.options == s.pathOptions() {
				if err != nil {
					s.err = a.importError(err, a.S.Import.Unknown)
				} else if !s.accepts(result.Kind) {
					s.err = a.S.Import.SourceMismatch
					if s.environmentHandoff != nil {
						s.err = a.S.Import.HandoffEnvironmentOnly
					}
				} else {
					if !s.locationChosen && s.environmentHandoff == nil && s.source != importCurl {
						s.appendToCollection = result.Request != nil && s.collectionID != ""
					}
					if destinationError := a.importDestinationError(result); destinationError != "" {
						s.err = destinationError
					} else {
						s.preview, s.reviewedInput, s.acknowledged = &result, s.job.input, false
						if handoff := s.environmentHandoff; handoff != nil {
							handoff.candidateURLs = importMissingURLNames(handoff.collection, *result.Environment)
						}
					}
				}
			}
		}
	}
	busy := s.loading || s.parsing || s.committing
	title, description := a.S.Import.ManualTitle, a.S.Import.Description
	if s.environmentHandoff != nil {
		title, description = a.S.Import.HandoffTitle, a.S.Import.HandoffDescription
	}
	ui.Modal(c, &s.open, title, ui.ModalSpec{
		Description: description, Width: Space6 * 44, Height: min(Space6*31, c.Bounds().Height-Space4*2),
	}, func() {
		gap := Space2
		if c.Bounds().Height < Space6*30 {
			gap = Space1
		}
		ui.Column(c).Fill().Gap(gap).Children(func() {
			if s.preview != nil {
				a.importReview(c)
			} else if s.environmentHandoff != nil {
				a.importEnvironmentSetup(c.Key("environment-handoff"), busy)
			} else {
				a.importSetup(c, busy)
			}
			if s.loading {
				ui.Text(c, a.S.Import.Loading).Muted()
			}
			if s.parsing {
				ui.Text(c, a.S.Import.Parsing).Muted()
			}
			if s.err != "" {
				ui.Scroll(c).FillWidth().Height(Space6 * 3).Shrink(0).Scrollbars().Children(func() {
					ui.Wrap(c, s.err).Color(c.Theme().Danger).FillWidth()
				})
			}
		})
	}, func() {
		if ui.Button(c, a.S.Import.Cancel).Outline().Clicked() {
			s.dismiss()
		}
		if s.preview == nil {
			if ui.Button(c, a.S.Import.Review).Disabled(busy || strings.TrimSpace(s.content()) == "").Clicked() {
				a.reviewImport()
			}
		} else {
			if ui.Button(c, a.S.Import.Back).Outline().Disabled(busy).Clicked() {
				s.invalidateReview()
				if s.environmentHandoff == nil {
					s.paste = true
				}
			}
			allowed := s.preview != nil && (len(s.preview.Warnings) == 0 || s.acknowledged)
			if ui.Button(c, a.S.Import.Submit).Disabled(busy || !allowed).Clicked() {
				s.committing = true
				c.After(func() { a.performImport() })
			}
		}
	})
	if s.fileDropTarget.IsZero() {
		s.fileDropOver = false
	}
	// Modal dismissal (Escape, outside click, close) also invalidates late work
	// and a queued commit. The next paint stops declaring its effects.
	if !s.open {
		s.dismiss()
	}
}

func (s *importerState) accepts(kind importer.Kind) bool {
	if s.environmentHandoff != nil {
		return kind == importer.KindPostmanEnvironment || kind == importer.KindNativeEnvironment
	}
	switch s.source {
	case importNative:
		return kind == importer.KindNativeCollection || kind == importer.KindNativeEnvironment
	case importPostman, importApifox:
		return kind == importer.KindPostman || kind == importer.KindPostmanEnvironment
	case importApiPost:
		return kind == importer.KindApiPost || kind == importer.KindSwagger || kind == importer.KindOpenAPI || kind == importer.KindPostman || kind == importer.KindPostmanEnvironment
	case importReqable:
		return kind == importer.KindReqable || kind == importer.KindPostman || kind == importer.KindPostmanEnvironment
	case importCurl:
		return kind == importer.KindCurl
	case importHAR:
		return kind == importer.KindHAR
	case importSwagger, importSwaggerURL:
		return kind == importer.KindSwagger || kind == importer.KindOpenAPI
	default:
		return s.source == importAuto
	}
}

func (a *App) importSourceHelp() string {
	s, text := &a.importer, a.S.Import
	switch s.source {
	case importNative:
		return text.NativeHelp
	case importPostman:
		return text.PostmanHelp
	case importApifox:
		return text.ApifoxHelp
	case importApiPost:
		return text.ApiPostHelp
	case importReqable:
		return text.ReqableHelp
	case importCurl:
		return text.CurlHelp
	case importHAR:
		return text.HARHelp
	case importSwagger:
		return text.SwaggerHelp
	case importSwaggerURL:
		return text.SwaggerURLHelp
	default:
		return text.AutoHelp
	}
}

func (a *App) importSetup(c ui.C, busy bool) {
	s, text, theme := &a.importer, a.S.Import, c.Theme()
	compact := c.Bounds().Height < Space6*30
	ui.Row(c).FillWidth().Items(ui.Center).Children(func() {
		ui.Text(c, text.Sources)
		ui.Spacer(c).Grow(1)
		if compact {
			ui.Text(c, text.MoreSources).FontSize(theme.Metrics.FontSizeS).Muted()
		}
	})
	if compact {
		ui.Scroll(c).FillWidth().Height(theme.Metrics.ControlHeight + Space2).Shrink(0).Scrollbars().Children(func() { a.importSources(c, busy, compact) })
	} else {
		a.importSources(c, busy, compact)
	}
	ui.Divider(c)
	ui.Flow(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
		ui.Text(c, text.Location).Width(Space6 * 4).Shrink(0)
		a.importLocationOption(c, true, text.CurrentCollection, busy || len(s.collectionIDs) == 0)
		a.importLocationOption(c, false, text.NewCollection, busy)
		if s.appendToCollection {
			if busy {
				ui.Text(c, s.collectionNames[s.collectionID]).Ellipsis().MaxWidth(Space6 * 10)
			} else if ui.Select(c, &s.collectionID, s.collectionIDs, s.collectionLabel).Label(text.SelectCollection).Width(Space6 * 10).Changed() {
				s.locationChosen = true
				s.invalidateReview()
			}
		}
	})
	ui.Divider(c)
	ui.Flow(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
		ui.Text(c, text.PathHandling).Width(Space6 * 4).Shrink(0)
		pathDisabled := busy || s.source != importSwagger && s.source != importSwaggerURL && s.source != importApiPost && s.source != importAuto
		ui.Row(c).Gap(Space2).Items(ui.Center).Children(func() {
			ui.Text(c, text.AddBasePath).Muted()
			if ui.Switch(c, &s.basePath, "").Label(text.AddBasePath).Disabled(pathDisabled).Changed() {
				s.invalidateReview()
			}
		})
		ui.Row(c).Gap(Space2).Items(ui.Center).Children(func() {
			ui.Text(c, text.AddHost).Muted()
			if ui.Switch(c, &s.host, "").Label(text.AddHost).Disabled(pathDisabled).Changed() {
				s.invalidateReview()
			}
		})
		ui.Button(c, text.KeepPaths).Icon(icons.Info).IconOnly().Ghost().Tooltip(text.KeepPaths)
	})
	ui.Divider(c)
	if s.source == importSwaggerURL {
		ui.Wrap(c, text.SwaggerURLHelp).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
		if ui.TextField(c, &s.url, text.SchemaURL, text.SchemaURLPlaceholder).FillWidth().Disabled(busy).Changed() {
			s.invalidateReview()
		}
		ui.Spacer(c).Grow(1)
		return
	}
	ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		file := ui.Button(c, text.SelectFile).Small().Ghost().Disabled(busy)
		if !s.paste {
			file.Secondary()
		}
		if file.Clicked() {
			s.paste = false
		}
		paste := ui.Button(c, text.PasteContent).Small().Ghost().Disabled(busy)
		if s.paste {
			paste.Secondary()
		}
		if paste.Clicked() {
			s.paste = true
		}
		ui.Spacer(c).Grow(1)
		if ui.Button(c, text.ReadClipboard).Small().Outline().Icon(icons.Copy).Disabled(busy).Clicked() {
			c.After(a.readImportClipboard)
		}
		if s.paste {
			if ui.Button(c, text.LoadFile).Small().Outline().Icon(icons.Upload).Disabled(busy).Clicked() {
				c.After(func() { a.chooseImportFile() })
			}
		}
		if ui.Button(c, text.Details).Small().Link().Clicked() {
			s.details = !s.details
		}
	})
	if s.details {
		ui.Scroll(c).FillWidth().Height(Space6 * 3).Shrink(1).MinHeight(0).Scrollbars().Children(func() {
			ui.Wrap(c, text.Help).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
		})
	}
	if s.paste {
		if ui.TextArea(c, &s.input, text.Input, text.Placeholder).FillWidth().Grow(1).MinHeight(theme.Metrics.ControlHeight).Disabled(busy).Changed() {
			s.fileName = ""
			s.invalidateReview()
		}
	} else {
		panel := ui.ButtonBase(c, text.LoadFile).FillWidth().Grow(1).MinHeight(theme.Metrics.ControlHeight*2).
			Background(a.palette.TableHeader).Border(Space1/4, theme.Border).Radius(theme.Metrics.RadiusControl).
			Hover(ui.Look{}.Border(theme.Primary).Background(theme.Hover)).Focus(ui.Look{}.Ring(Space1/2, theme.Ring)).Disabled(busy)
		panelID := ui.ID(c)
		panel.HitWith(panelID, text.LoadFile, gfx.HitOptions{Role: gfx.RoleButton, Disabled: busy})
		if !busy {
			s.fileDropTarget = panelID
			if s.fileDropOver {
				panel.Background(theme.Hover).Border(Space1/4, theme.Primary)
			}
		}
		panel.Children(func() {
			ui.Column(c).FillWidth().Center().Pad(Space3).Gap(Space2).Children(func() {
				large := !compact && !s.details && s.err == "" && !busy
				if large {
					ui.Row(c).Size(Space6*2, Space6*2).Center().Radius(theme.Metrics.RadiusSurface).Background(theme.Secondary).Children(func() {
						ui.Icon(c, icons.Upload).Size(Space6, Space6).Color(theme.MutedForeground)
					})
				}
				if s.fileName != "" {
					ui.Text(c, fmt.Sprintf(text.FileLoaded, s.fileName, float64(len(s.input))/1024)).Ellipsis().FillWidth().TextCenter().Color(theme.Primary)
				} else {
					ui.Text(c, text.LoadFile).Color(theme.Primary)
				}
				ui.Wrap(c, a.importSourceHelp()).FillWidth().TextCenter().FontSize(theme.Metrics.FontSizeS).Muted()
				if large {
					ui.Wrap(c, text.UploadHint).FillWidth().TextCenter().FontSize(theme.Metrics.FontSizeS).Muted()
				}
			})
		})
		if !busy && panel.Clicked() {
			c.After(func() { a.chooseImportFile() })
		}
	}
}

func (a *App) importLocationOption(c ui.C, appendToCollection bool, label string, disabled bool) {
	s, theme := &a.importer, c.Theme()
	b := ui.ButtonBase(c, label).Height(theme.Metrics.ControlHeight).Gap(Space2).Disabled(disabled).
		HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleRadio, Disabled: disabled, Checked: s.appendToCollection == appendToCollection})
	if disabled {
		b.Opacity(0.5)
	}
	b.Children(func() {
		icon, color := icons.Circle, theme.Border
		if s.appendToCollection == appendToCollection {
			icon, color = icons.CircleCheck, theme.Primary
		}
		ui.Icon(c, icon).Size(Space4, Space4).Color(color)
		ui.Text(c, label)
	})
	if appendToCollection {
		b.Tooltip(a.S.Import.CurrentHelp)
		if len(s.collectionIDs) == 0 {
			b.Tooltip(a.S.Import.NoCollection)
		}
	}
	if !disabled && b.Clicked() {
		s.appendToCollection = appendToCollection
		s.locationChosen = true
		s.invalidateReview()
	}
}

func (a *App) importSources(c ui.C, busy, compact bool) {
	s, text, theme := &a.importer, a.S.Import, c.Theme()
	sources := [...]struct {
		label  string
		source importSource
	}{
		{text.SwaggerSource, importSwagger}, {text.SwaggerURLSource, importSwaggerURL}, {text.PostmanSource, importPostman}, {text.ApifoxSource, importApifox},
		{text.ApiPostSource, importApiPost}, {text.ReqableSource, importReqable}, {text.CurlSource, importCurl}, {text.HARSource, importHAR},
		{text.NativeSource, importNative}, {text.AutoSource, importAuto}, {text.YAPISource, importUnsupported}, {text.MarkdownSource, importUnsupported},
		{text.InsomniaSource, importUnsupported}, {text.APIDocSource, importUnsupported}, {text.ApizzaSource, importUnsupported}, {text.EolinkSource, importUnsupported},
	}
	if compact {
		// Keep the selected default and useful sources in the first viewport.
		ordered, at := sources, 0
		for _, entry := range sources {
			if entry.source == importAuto {
				ordered[at] = entry
				at++
				break
			}
		}
		for _, entry := range sources {
			if entry.source != importAuto && entry.source != importUnsupported {
				ordered[at] = entry
				at++
			}
		}
		for _, entry := range sources {
			if entry.source == importUnsupported {
				ordered[at] = entry
				at++
			}
		}
		sources = ordered
	}
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		for row := range 4 {
			rowC := c.KeyInt(row)
			ui.Row(rowC).FillWidth().Gap(Space3).Children(func() {
				for col := range 4 {
					i := row*4 + col
					entry, cardC := sources[i], rowC.KeyInt(col)
					selected := s.source == entry.source
					border, background := theme.Border, a.palette.Surface
					if selected {
						border, background = theme.Primary, theme.Accent
					}
					height, pad := theme.Metrics.ControlHeight+Space2, Space2
					card := ui.ButtonBase(cardC, entry.label).Width(0).Grow(1).MinWidth(0).Height(height).Pad(pad).Gap(Space2).
						Background(background).Border(Space1/4, border).Radius(theme.Metrics.RadiusControl).
						Hover(ui.Look{}.Border(theme.Primary)).Focus(ui.Look{}.Ring(Space1/2, theme.Ring)).Disabled(busy || entry.source == importUnsupported).
						HitWith(ui.ID(cardC), entry.label, gfx.HitOptions{Role: gfx.RoleRadio, Disabled: busy || entry.source == importUnsupported, Checked: selected})
					if entry.source == importUnsupported || busy {
						card.Opacity(0.5)
					}
					card.Children(func() {
						icon, color := icons.Braces, theme.Success
						switch entry.source {
						case importPostman, importApifox, importApiPost:
							icon, color = icons.Send, a.palette.Post
						case importReqable:
							icon, color = icons.Reqable, a.palette.Warning
						case importCurl:
							icon, color = icons.SquareTerminal, theme.Primary
						case importHAR:
							icon, color = icons.FilePlus, a.palette.Warning
						case importNative, importAuto:
							icon, color = icons.Layers, theme.Primary
						case importUnsupported:
							color = theme.MutedForeground
						}
						ui.Icon(cardC, icon).Size(Space4, Space4).Color(color).Shrink(0)
						label := ui.Text(cardC, entry.label).Grow(1).MinWidth(0)
						if compact {
							label.FontSize(theme.Metrics.FontSizeS)
						}
						indicator, tint := icons.Circle, theme.Border
						if selected {
							indicator, tint = icons.CircleCheck, theme.Primary
						}
						ui.Icon(cardC, indicator).Size(Space4, Space4).Color(tint).Shrink(0)
					})
					if entry.source == importUnsupported {
						card.Tooltip(text.UnsupportedSource)
					}
					if !busy && entry.source != importUnsupported && card.Clicked() {
						s.source = entry.source
						if !s.locationChosen {
							s.appendToCollection = s.source == importCurl && s.collectionID != ""
						}
						s.invalidateReview()
						if s.source == importCurl {
							s.paste = true
						}
					}
				}
			})
		}
	})
}

func (a *App) importError(err error, fallback string) string {
	var failure *importer.ParseError
	if errors.As(err, &failure) {
		msg := a.S.Import.ErrorMessage(failure.Code)
		if failure.Path == "" || failure.Path == "$" {
			return msg
		}
		return msg + "\n" + failure.Path
	}
	return fallback
}

func (a *App) handleImportFileDrop(event gfx.FileDropEvent) gfx.EventResult {
	s := &a.importer
	if s.open {
		targeted := !s.fileDropTarget.IsZero() && event.Target == s.fileDropTarget
		over := targeted && event.Phase == gfx.FileDropOver
		result := gfx.EventResult{Handled: over, Repaint: s.fileDropOver != over}
		s.fileDropOver = over
		if !targeted || event.Phase != gfx.FileDropDrop || len(event.Paths) == 0 {
			return result
		}
		if len(event.Paths) == 1 {
			s.loadImportFile(event.Paths[0])
		} else {
			s.err = a.S.Import.SingleFileOnly
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if a.Main == PageWorkbench && !a.request.fileDropTarget.IsZero() && event.Target == a.request.fileDropTarget {
		over := event.Phase == gfx.FileDropOver
		result := gfx.EventResult{Handled: over, Repaint: a.request.fileDropOver != over}
		a.request.fileDropOver = over
		if event.Phase != gfx.FileDropDrop || len(event.Paths) == 0 {
			return result
		}
		if n := a.AttachDroppedFiles(a.Active(), event.Paths); n > 0 {
			a.Toast(a.S.P3.EditorFileAttached, filepath.Base(event.Paths[0]), ui.ToastSuccess)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if a.request.fileDropOver {
		a.request.fileDropOver = false
		return gfx.EventResult{Repaint: true}
	}
	return gfx.EventResult{}
}

func (a *App) chooseImportFile() {
	s := &a.importer
	if !s.open || s.loading || s.parsing || s.committing {
		return
	}
	s.filters = [3]app.FileFilter{
		{Name: a.S.Import.JSONFiles, Pattern: "*.json"},
		{Name: a.S.Import.HARFiles, Pattern: "*.har"},
		{Name: a.S.Import.AllFiles, Pattern: "*"},
	}
	filters := s.filters[:]
	if s.environmentHandoff != nil {
		filters[1] = filters[2]
		filters = filters[:2]
	}
	paths, err := app.OpenFiles(app.OpenFileOptions{Title: a.S.Import.LoadFile, Filters: filters})
	if errors.Is(err, app.ErrCanceled) {
		return
	}
	if err != nil || len(paths) == 0 {
		s.err = a.S.Import.FileError
		return
	}
	s.loadImportFile(paths[0])
}

func (s *importerState) loadImportFile(path string) {
	if s.read == nil {
		s.read = ui.NewEffectKeyed(readImportFile)
	}
	s.invalidateReview()
	s.file = &importFile{path: path}
	s.loading = true
}

func (a *App) reviewImport() {
	s := &a.importer
	if !s.open || s.loading || s.parsing || s.committing {
		return
	}
	s.invalidateReview()
	if len(s.content()) > importer.MaxInputBytes {
		s.err = a.S.Import.InputTooLarge
		return
	}
	if s.parse == nil {
		s.parse = ui.NewEffectKeyed(parseImport)
	}
	s.job = &importParseJob{input: s.content(), url: s.usesImportURL(), options: s.pathOptions()}
	s.parsing = true
}

func (a *App) importReview(c ui.C) {
	s, text := &a.importer, a.S.Import
	r := s.preview
	format := text.Curl
	switch r.Kind {
	case importer.KindNativeCollection:
		format = text.NativeCollection
	case importer.KindNativeEnvironment:
		format = text.NativeEnvironment
	case importer.KindPostman:
		format = text.PostmanCollection
	case importer.KindPostmanEnvironment:
		format = text.PostmanEnvironment
	case importer.KindHAR:
		format = text.HAR
	case importer.KindSwagger:
		format = text.SwaggerCollection
	case importer.KindOpenAPI:
		format = text.OpenAPICollection
	case importer.KindApiPost:
		format = text.ApiPostCollection
	case importer.KindReqable:
		format = text.ReqableCollection
	case importer.KindJMX:
		format = text.JMXCollection
	}
	name := text.NewRequest
	requests, folders, variables := 0, 0, 0
	if r.Collection != nil {
		name, variables = r.Collection.Name, len(r.Collection.Variables)
		requests, folders = importCounts(r.Collection.Items)
	}
	if r.Environment != nil {
		name, variables = r.Environment.Name, len(r.Environment.Variables)
	}
	if r.Request != nil {
		requests = 1
		if s.appendToCollection {
			name = a.defaultRequestName(*r.Request)
		}
	}
	ui.Text(c, fmt.Sprintf(text.Format, format)).Bold()
	ui.Wrap(c, fmt.Sprintf(text.Destination, name)).FillWidth().MaxLines(2)
	ui.Text(c, fmt.Sprintf(text.Counts, requests, folders, variables))
	if s.environmentHandoff != nil {
		a.importEnvironmentReadiness(c, true)
	} else if s.appendToCollection {
		if r.Request != nil {
			ui.Wrap(c, fmt.Sprintf(text.AppendRequestDestination, s.collectionNames[s.collectionID])).FillWidth()
		} else {
			ui.Wrap(c, fmt.Sprintf(text.AppendDestination, s.collectionNames[s.collectionID])).FillWidth()
			ui.Wrap(c, text.CurrentHelp).FillWidth().FontSize(c.Theme().Metrics.FontSizeS).Muted()
		}
	} else {
		ui.Wrap(c, text.NewEntity).FillWidth().FontSize(c.Theme().Metrics.FontSizeS).Muted()
	}
	if s.canContinueWithEnvironment(r.Kind) {
		ui.Checkbox(c, &s.continueWithEnvironment, text.HandoffOptIn).Changed()
	}
	if len(r.Warnings) == 0 {
		ui.Wrap(c, text.NoWarnings).Color(c.Theme().Success).FillWidth()
		ui.Spacer(c).Grow(1)
		return
	}
	ui.Text(c, fmt.Sprintf(text.Warnings, len(r.Warnings))).Color(a.palette.Warning)
	if s.warnings == nil {
		s.warnings = &ui.ListState{NoTypeahead: true}
	}
	s.warnings.Label = func(i int) string { return text.WarningMessage(r.Warnings[i].Code) + " " + r.Warnings[i].Path }
	// List declares only visible rows, including when a bounded input produces
	// thousands of diagnostics. Each row has the list's stable index identity.
	ui.List(c, s.warnings, len(r.Warnings), func(row ui.ListRow) {
		warning := r.Warnings[row.Index]
		row.Element.PadY(Space1).Children(func() {
			ui.Column(row.C).FillWidth().Pad(Space2).Gap(Space1).Background(a.palette.TableHeader).Radius(c.Theme().Metrics.RadiusControl).Children(func() {
				ui.Wrap(row.C, text.WarningMessage(warning.Code)).FillWidth()
				ui.Wrap(row.C, warning.Path).FillWidth().FontSize(c.Theme().Metrics.FontSizeS).Muted()
			})
		})
	}).Label(fmt.Sprintf(text.Warnings, len(r.Warnings))).FillWidth().Grow(1).MinHeight(0).Scrollbars()
	ui.Checkbox(c, &s.acknowledged, text.Acknowledge).Changed()
}

func importCounts(items []model.Item) (requests, folders int) {
	for _, item := range items {
		if item.Type == model.ItemFolder {
			folders++
			r, f := importCounts(item.Items)
			requests, folders = requests+r, folders+f
		} else if item.Request != nil {
			requests++
		}
	}
	return
}

// performImport runs only after the confirmation paint, once, on the UI thread.
// Service writes are synchronous/atomic by contract. Failed writes keep review
// and input intact for retry; environment import never creates an empty entity.
func (a *App) performImport() {
	s := &a.importer
	if !s.open || !s.committing || s.preview == nil || s.reviewedInput != s.content() {
		return
	}
	s.committing = false
	r := s.preview
	if len(r.Warnings) > 0 && !s.acknowledged {
		return
	}
	s.err = ""
	if s.err = a.importDestinationError(*r); s.err != "" {
		return
	}
	title, name := a.S.Import.Success, ""
	switch {
	case r.Collection != nil:
		var col model.Collection
		var err error
		if s.appendToCollection {
			col, _ = a.Svc.Collections.Get(s.collectionID)
			// Append to copies: failed saves must not mutate a service's cached tree.
			items := make([]model.Item, len(col.Items), len(col.Items)+1)
			copy(items, col.Items)
			auth := r.Collection.Auth
			if auth.Type == "" {
				auth.Type = model.AuthNone
			}
			col.Items = append(items, model.Item{ID: storage.NewID(), Type: model.ItemFolder, Name: r.Collection.Name, Auth: auth, Items: copyImportItems(r.Collection.Items)})
			variables := make([]model.KV, 0, len(col.Variables)+len(r.Collection.Variables))
			variables = append(variables, col.Variables...)
			col.Variables = append(variables, r.Collection.Variables...)
			err = a.Svc.Collections.Save(col)
		} else {
			col, err = a.Svc.Collections.Import(*r.Collection)
		}
		if err != nil {
			s.err = a.S.Import.SaveError
			return
		}
		a.focusWorkspaceCollection(col.ID)
		a.refreshCollections()
		if s.canContinueWithEnvironment(r.Kind) && s.continueWithEnvironment {
			a.beginEnvironmentHandoff(col)
			return
		}
		name = col.Name
	case r.Environment != nil:
		env := *r.Environment
		env.ID, env.Version = storage.NewID(), model.SchemaVersion
		if err := a.Svc.Environments.Save(env); err != nil {
			s.err = a.S.Import.SaveError
			return
		}
		title, name = a.S.Import.EnvironmentSuccess, env.Name
	case r.Request != nil:
		request, collectionID := r.Request.Clone(), ""
		if s.appendToCollection {
			collectionID = s.collectionID
			request.ID = ""
			if strings.TrimSpace(request.Name) == "" {
				request.Name = a.defaultRequestName(request)
			}
			var err error
			request, err = a.Svc.Collections.SaveRequest(collectionID, "", request)
			if err != nil {
				s.err = a.S.Import.SaveError
				return
			}
			a.selectWorkspaceCollection(collectionID)
			a.SelectSection(SectionAPIs)
			a.refreshCollections()
		}
		a.OpenRequest(request, collectionID)
		title = a.S.Import.RequestSuccess
	default:
		return
	}
	s.dismiss()
	s.input = ""
	s.fileName = ""
	a.Toast(title, name, ui.ToastSuccess)
}

// Recheck immediately before saving, so a deleted destination or a variable
// edited since review cannot silently change the meaning of imported requests.
func (a *App) importDestinationError(result importer.Result) string {
	if a.importer.environmentHandoff != nil || !a.importer.appendToCollection {
		return ""
	}
	col, ok := a.Svc.Collections.Get(a.importer.collectionID)
	if !ok {
		return a.S.Import.MissingDestination
	}
	if result.Environment != nil {
		return a.S.Import.EnvironmentDestination
	}
	if result.Collection != nil {
		if scope := result.Collection.EnvironmentScope; scope != nil && len(scope.Local) > 0 {
			return a.S.Import.CollectionEnvironmentDestination
		}
		type variable struct {
			value    string
			disabled bool
			conflict bool
		}
		existing := make(map[string]variable, len(col.Variables))
		for _, row := range col.Variables {
			prior, found := existing[row.Key]
			conflict := prior.conflict || found && (prior.value != row.Value || prior.disabled != row.Disabled)
			existing[row.Key] = variable{row.Value, row.Disabled, conflict}
		}
		for _, incoming := range result.Collection.Variables {
			if prior, found := existing[incoming.Key]; found && (prior.conflict || incoming.Value != prior.value || incoming.Disabled != prior.disabled) {
				return a.S.Import.VariableConflict
			}
		}
	}
	return ""
}

func copyImportItems(source []model.Item) []model.Item {
	items := make([]model.Item, len(source))
	for i, item := range source {
		item.ID = storage.NewID()
		if item.Request != nil {
			r := item.Request.Clone()
			r.ID = item.ID
			item.Request = &r
		}
		if item.Items != nil {
			item.Items = copyImportItems(item.Items)
		}
		items[i] = item
	}
	return items
}
