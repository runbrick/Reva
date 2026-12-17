package gui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/gist"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/s3"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/syncing"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var syncProviders = []string{"webdav", "s3", "github", "gitee"}

type syncTestSeverity uint8

const (
	syncTestNone syncTestSeverity = iota
	syncTestSuccess
	syncTestWarning
	syncTestError
)

type syncConfig struct {
	Provider       string `json:"provider"`
	URL            string `json:"url,omitempty"`
	User           string `json:"user,omitempty"`
	File           string `json:"file,omitempty"`
	Region         string `json:"region,omitempty"`
	Bucket         string `json:"bucket,omitempty"`
	AccessKey      string `json:"accessKey,omitempty"`
	SnippetID      string `json:"snippetId,omitempty"`
	APIAddress     string `json:"apiAddress,omitempty"`
	PathStyle      bool   `json:"pathStyle,omitempty"`
	Auto           bool   `json:"auto,omitempty"`
	ServerPassword string `json:"serverPassword,omitempty"`
	BackupPassword string `json:"backupPassword,omitempty"`
}

type syncState struct {
	config                                                                             syncConfig
	serverPassword, backupPassword                                                     string
	editURL, editUser, editFile, editServerPassword, editBackupPassword                string
	editConfirmPassword                                                                string
	editProvider, editRegion, editBucket, editAccessKey, editSnippetID, editAPIAddress string
	editPathStyle                                                                      bool
	exportFile, restoreFile                                                            string
	useSyncPassword                                                                    bool
	open, confirm, disconnectConfirm                                                   bool
	exportOpen, restoreOpen                                                            bool
	action                                                                             string
	lastFailedAction                                                                   string
	errorText                                                                          string
	modalError                                                                         string
	testSeverity                                                                       syncTestSeverity
	testMessage                                                                        string
	testing                                                                            bool
	testJob                                                                            *syncTestJob
	testEffect                                                                         *ui.EffectState[syncTestResult, *syncTestJob]
	running                                                                            bool
	job                                                                                *syncJob
	effect                                                                             *ui.EffectState[syncResult, *syncJob]
	last                                                                               time.Time
	autoStarted                                                                        bool
	autoFingerprint                                                                    [32]byte
}

type syncJob struct {
	action, file, dir, password string
	server                      syncing.WebDAVConfig
	config                      syncConfig
	local, base                 syncing.Snapshot
}

type syncResult struct {
	action    string
	snapshot  syncing.Snapshot
	base      syncing.Snapshot
	remote    syncing.Snapshot
	missing   bool
	file      string
	snippetID string
}

type syncTestJob struct {
	config         syncConfig
	secret         string
	backupPassword string
}

type syncTestResult struct {
	missing          bool
	passwordMismatch bool
	collections      int
	environments     int
}

type remoteTester interface {
	Test(context.Context) error
}

func (a *App) syncConfigured() bool {
	s := &a.settings.sync
	return s.config.Provider != "" && len(s.backupPassword) >= 8
}

func (a *App) triggerRailSync() {
	a.ensureSettingsInitialized()
	if a.settings.sync.running {
		return
	}
	if !a.syncConfigured() {
		a.settings.section = studioData
		a.openSettings()
		return
	}
	a.startSync("sync", "")
}

func (a *App) loadSyncSettings() {
	s := &a.settings.sync
	if a.settings.dirError == nil {
		var config syncConfig
		if err := storage.ReadJSON(filepath.Join(a.settings.dir, "sync-config.json"), &config); err == nil {
			s.config = config
			s.serverPassword, s.backupPassword = config.ServerPassword, config.BackupPassword
		} else if !errors.Is(err, os.ErrNotExist) {
			s.errorText = err.Error()
		}
	}
	s.autoStarted = true
}

func (a *App) syncProviderLabel(provider string) string {
	labels := &a.S.Settings
	switch provider {
	case "s3":
		return labels.S3
	case "github":
		return labels.GitHub
	case "gitee":
		return labels.Gitee
	default:
		return labels.WebDAV
	}
}

func (a *App) syncServerTarget(cfg syncConfig) string {
	labels := &a.S.Settings
	switch cfg.Provider {
	case "s3":
		if cfg.Bucket != "" {
			if cfg.URL != "" {
				return cfg.Bucket + " · " + cfg.URL
			}
			return cfg.Bucket
		}
		return cfg.URL
	case "github", "gitee":
		if cfg.SnippetID != "" {
			return cfg.SnippetID
		}
		return labels.AutoCreateSnippet
	default:
		if cfg.URL != "" {
			return cfg.URL
		}
		return labels.NotConfigured
	}
}

func (a *App) syncRemoteFileDisplay(cfg syncConfig) string {
	switch cfg.Provider {
	case "s3":
		return defaultSyncFile(cfg.File, s3.DefaultKey)
	case "github", "gitee":
		return defaultSyncFile(cfg.File, gist.DefaultFile)
	default:
		return defaultSyncFile(cfg.File, "reva/backup.revabak")
	}
}

func (a *App) syncWorkingLabel(action string) string {
	labels := &a.S.Settings
	switch action {
	case "export":
		return labels.WorkingExport
	case "restore":
		return labels.WorkingRestore
	case "remote-restore":
		return labels.WorkingRemoteRestore
	case "sync":
		return labels.WorkingSync
	default:
		return labels.Working
	}
}

func (a *App) openSyncConfigDialog(provider string) {
	s := &a.settings.sync
	if provider == "" {
		provider = s.config.Provider
	}
	if provider == "" {
		provider = "webdav"
	}
	s.editProvider = provider
	s.editBackupPassword = ""
	a.loadSyncEditFieldsForProvider(provider)
	s.open = true
	s.modalError = ""
	s.testSeverity = syncTestNone
	s.testMessage = ""
}

func (a *App) loadSyncEditFieldsForProvider(provider string) {
	s := &a.settings.sync
	if provider == s.config.Provider && provider != "" {
		s.editURL, s.editUser, s.editFile = s.config.URL, s.config.User, s.config.File
		s.editRegion, s.editBucket, s.editAccessKey = s.config.Region, s.config.Bucket, s.config.AccessKey
		s.editSnippetID, s.editAPIAddress, s.editPathStyle = s.config.SnippetID, s.config.APIAddress, s.config.PathStyle
	} else {
		s.editURL, s.editUser, s.editFile = "", "", ""
		s.editRegion, s.editBucket, s.editAccessKey = "", "", ""
		s.editSnippetID, s.editAPIAddress, s.editPathStyle = "", "", false
	}
	s.editServerPassword = ""
	s.modalError = ""
	s.testSeverity = syncTestNone
	s.testMessage = ""
}

func (a *App) openExportDialog() {
	s := &a.settings.sync
	s.exportOpen = true
	s.restoreOpen = false
	s.exportFile = ""
	s.editBackupPassword = ""
	s.editConfirmPassword = ""
	s.useSyncPassword = false
	s.modalError = ""
}

func (a *App) openRestoreDialog() {
	s := &a.settings.sync
	s.restoreOpen = true
	s.exportOpen = false
	s.restoreFile = ""
	s.editBackupPassword = ""
	s.useSyncPassword = false
	s.modalError = ""
}

func (a *App) syncSettings(c ui.C) {
	s := &a.settings.sync
	labels := &a.S.Settings
	theme := c.Theme()
	configured := a.syncConfigured()

	statusBadge := func() {
		switch {
		case s.running:
			ui.Row(c).Shrink(0).Items(ui.Center).Gap(Space1).PadX(Space2).PadY(2).Radius(gfx.RadiusFull).
				Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).Children(func() {
				ui.Spinner(c)
				ui.Text(c, labels.SyncStatusWorking).FontSize(11).Bold().Color(theme.Primary).Shrink(0)
			})
		case s.errorText != "":
			ui.Text(c, labels.SyncStatusError).FontSize(11).Bold().Color(theme.Danger).
				Background(theme.Danger.WithAlpha(0.12)).Border(1, theme.Danger.WithAlpha(0.32)).
				Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
		case configured && !s.last.IsZero():
			ui.Text(c, fmt.Sprintf(labels.SyncStatusSyncedAt, s.last.Format("15:04"))).FontSize(11).Bold().Color(theme.Success).
				Background(theme.Success.WithAlpha(0.12)).Border(1, theme.Success.WithAlpha(0.32)).
				Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
		case configured:
			ui.Text(c, labels.SyncStatusConnected).FontSize(11).Bold().Color(theme.Primary).
				Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).
				Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
		default:
			ui.Text(c, labels.NotConfigured).FontSize(11).Muted().
				Background(a.palette.Subtle).Border(1, theme.Border).
				Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
		}
	}

	studioCardWithAction(c, labels.BackupSync, icons.RefreshCw, statusBadge, func() {
		// Section 1: Cloud Sync
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Text(c, labels.CloudSync).Bold()
			if !configured {
				ui.Column(c).FillWidth().Gap(Space3).Pad(Space3).
					Background(a.palette.Subtle).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Wrap(c, labels.CloudSyncSetupHint).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
					ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						for _, provider := range syncProviders {
							id := provider
							if ui.Button(c.Key(id), a.syncProviderLabel(id)).Outline().Disabled(s.running).Clicked() {
								a.openSyncConfigDialog(id)
							}
						}
					})
				})
			} else {
				target := a.syncServerTarget(s.config)
				meta := a.syncRemoteFileDisplay(s.config)
				if !s.last.IsZero() {
					meta += " · " + fmt.Sprintf(labels.LastSyncAt, s.last.Format("15:04:05"))
				} else {
					meta += " · " + labels.NeverSynced
				}
				ui.Row(c).FillWidth().Gap(Space3).Pad(Space3).Items(ui.Center).
					Background(a.palette.Subtle).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
						ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
							ui.Text(c, a.syncProviderLabel(s.config.Provider)).FontSize(10).Bold().Color(theme.Primary).
								Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).
								Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
							ui.Text(c, target).Bold().Grow(1).MinWidth(0).Ellipsis()
						})
						ui.Text(c, meta).FontSize(theme.Metrics.FontSizeS).Muted().FillWidth().Ellipsis()
					})
					ui.Row(c).Shrink(0).Gap(Space2).Items(ui.Center).Children(func() {
						if ui.Button(c, labels.SyncNow).Icon(icons.RefreshCw).Disabled(s.running).Clicked() {
							c.After(func() { a.startSync("sync", "") })
						}
						if ui.Button(c, labels.EditSyncConfig).Icon(icons.Pencil).Outline().Disabled(s.running).Clicked() {
							a.openSyncConfigDialog(s.config.Provider)
						}
						if ui.Button(c, labels.RestoreRemote).Icon(icons.Download).Outline().Disabled(s.running).Clicked() {
							s.confirm = true
						}
					})
				})

				settingsRow(c, labels.AutoSync, labels.AutoSyncDescription, func() {
					if ui.Switch(c, &s.config.Auto, "").Label(labels.AutoSync).Disabled(s.running).Changed() {
						c.After(func() { a.saveSyncConfig() })
					}
				})
			}

			if s.running && !s.exportOpen && !s.restoreOpen {
				action := ""
				if s.job != nil {
					action = s.job.action
				}
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
					Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.28)).
					Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Spinner(c)
					ui.Text(c, a.syncWorkingLabel(action)).FontSize(theme.Metrics.FontSizeS).Color(theme.Primary).Grow(1).MinWidth(0).Ellipsis()
				})
			}

			if s.errorText != "" {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
					Background(theme.Danger.WithAlpha(0.08)).Border(1, theme.Danger.WithAlpha(0.32)).
					Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Icon(c, icons.TriangleAlert).Size(15, 15).Color(theme.Danger).Shrink(0)
					ui.Wrap(c, s.errorText).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
					if configured && (s.lastFailedAction == "sync" || s.lastFailedAction == "remote-restore") {
						retryAction := s.lastFailedAction
						if ui.Button(c, labels.RetrySync).Icon(icons.RefreshCw).Small().Outline().Disabled(s.running).Clicked() {
							c.After(func() { a.startSync(retryAction, "") })
						}
					}
					if ui.Button(c, labels.DismissError).Icon(icons.X).IconOnly().Ghost().Small().Tooltip(labels.DismissError).Clicked() {
						s.errorText = ""
						s.lastFailedAction = ""
					}
				})
			}
		})

		ui.Divider(c)

		// Section 2: Local Encrypted Backup
		settingsRow(c, labels.BackupFile, labels.BackupDescription, func() {
			if ui.Button(c, labels.Export).Icon(icons.Download).Outline().Disabled(s.running).Clicked() {
				a.openExportDialog()
			}
			if ui.Button(c, labels.Restore).Icon(icons.Upload).Outline().Disabled(s.running).Clicked() {
				a.openRestoreDialog()
			}
		})
	})
}

func (a *App) saveSyncConfig() {
	s := &a.settings.sync
	if a.settings.dirError != nil {
		s.errorText = a.settings.dirError.Error()
		return
	}
	if err := storage.WriteJSON(filepath.Join(a.settings.dir, "sync-config.json"), s.config); err != nil {
		s.errorText = err.Error()
	}
}

func (a *App) syncDialog(c ui.C) {
	a.syncConfigureModal(c)
	a.syncExportModal(c)
	a.syncRestoreModal(c)
	a.syncRemoteRestoreModal(c)
	a.syncDisconnectModal(c)
}

func (a *App) syncConfigureModal(c ui.C) {
	s := &a.settings.sync
	if !s.open {
		return
	}
	labels, theme := &a.S.Settings, c.Theme()
	editingSameProvider := s.editProvider == s.config.Provider && s.config.Provider != ""
	hasSavedSecret := editingSameProvider && s.serverPassword != ""
	hasSavedBackupPassword := len(s.backupPassword) >= 8

	secretPlaceholder := func(defaultPlaceholder string) string {
		if hasSavedSecret {
			return labels.PasswordSavedPlaceholder
		}
		return defaultPlaceholder
	}
	backupPlaceholder := labels.BackupPasswordPlaceholder
	if hasSavedBackupPassword {
		backupPlaceholder = labels.PasswordSavedPlaceholder
	}

	ui.Modal(c, &s.open, labels.Configure, ui.ModalSpec{Width: 580, NoClose: s.testing}, func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			labeledField(c, labels.SyncProviderLabel, func() {
				if !s.testing {
					if ui.Choice(c, &s.editProvider, syncProviders, a.syncProviderLabel).Changed() {
						a.loadSyncEditFieldsForProvider(s.editProvider)
					}
				} else {
					ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).PadY(Space1).Children(func() {
						ui.Text(c, a.syncProviderLabel(s.editProvider)).FontSize(theme.Metrics.FontSizeS).Bold().Color(theme.Primary).
							Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).
							Radius(gfx.RadiusFull).PadX(Space2)
					})
				}
			})

			switch s.editProvider {
			case "s3":
				labeledField(c, labels.Endpoint, func() {
					ui.TextField(c, &s.editURL, labels.Endpoint, "https://s3.example.com").FillWidth()
				})
				ui.Row(c).FillWidth().Gap(Space2).Children(func() {
					labeledFieldGrow(c, labels.Region, 1, func() {
						ui.TextField(c, &s.editRegion, labels.Region, "us-east-1").FillWidth()
					})
					labeledFieldGrow(c, labels.Bucket, 2, func() {
						ui.TextField(c, &s.editBucket, labels.Bucket, labels.BucketPlaceholder).FillWidth()
					})
				})
				labeledField(c, labels.ObjectKey, func() {
					ui.TextField(c, &s.editFile, labels.ObjectKey, s3.DefaultKey).FillWidth()
				})
				ui.Row(c).FillWidth().Gap(Space2).Children(func() {
					labeledFieldGrow(c, labels.AccessKey, 1, func() {
						ui.TextField(c, &s.editAccessKey, labels.AccessKey, labels.AccessKeyPlaceholder).FillWidth()
					})
					labeledFieldGrow(c, labels.SecretKey, 1, func() {
						ui.TextField(c, &s.editServerPassword, labels.SecretKey, secretPlaceholder(labels.SecretKeyPlaceholder)).FillWidth().Secure()
					})
				})
				ui.Switch(c, &s.editPathStyle, labels.PathStyle).Disabled(s.testing)
			case "github", "gitee":
				ui.Row(c).FillWidth().Gap(Space2).Children(func() {
					labeledFieldGrow(c, labels.SnippetID, 1, func() {
						ui.TextField(c, &s.editSnippetID, labels.SnippetID, labels.SnippetIDPlaceholder).FillWidth()
					})
					labeledFieldGrow(c, labels.SnippetFile, 1, func() {
						ui.TextField(c, &s.editFile, labels.SnippetFile, gist.DefaultFile).FillWidth()
					})
				})
				labeledField(c, labels.ServerPassword, func() {
					ui.TextField(c, &s.editServerPassword, labels.ServerPassword, secretPlaceholder(labels.AccessTokenPlaceholder)).FillWidth().Secure()
				})
				labeledField(c, labels.APIAddress, func() {
					ui.TextField(c, &s.editAPIAddress, labels.APIAddress, labels.APIAddressPlaceholder).FillWidth()
				})
			default:
				labeledField(c, labels.Address, func() {
					ui.TextField(c, &s.editURL, labels.Address, "https://example.com/dav/").FillWidth()
				})
				ui.Row(c).FillWidth().Gap(Space2).Children(func() {
					labeledFieldGrow(c, labels.Username, 1, func() {
						ui.TextField(c, &s.editUser, labels.Username, labels.UsernamePlaceholder).FillWidth()
					})
					labeledFieldGrow(c, labels.ServerPassword, 1, func() {
						ui.TextField(c, &s.editServerPassword, labels.ServerPassword, secretPlaceholder(labels.ServerPasswordPlaceholder)).FillWidth().Secure()
					})
				})
				labeledField(c, labels.RemoteFile, func() {
					ui.TextField(c, &s.editFile, labels.RemoteFile, "reva/backup.revabak").FillWidth()
				})
			}

			ui.Divider(c)

			labeledField(c, labels.BackupPassword, func() {
				ui.TextField(c, &s.editBackupPassword, labels.BackupPassword, backupPlaceholder).FillWidth().Secure()
			})
			ui.Wrap(c, labels.PasswordHint).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()

			if s.testing {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
					Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.28)).
					Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Spinner(c)
					ui.Wrap(c, labels.TestingConnection).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(theme.Primary)
				})
			} else if s.testMessage != "" {
				var icon gfx.Icon
				var color ui.Color
				switch s.testSeverity {
				case syncTestSuccess:
					icon, color = icons.CircleCheck, theme.Success
				case syncTestWarning:
					icon, color = icons.TriangleAlert, a.palette.Warning
				default:
					icon, color = icons.TriangleAlert, theme.Danger
				}
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
					Background(color.WithAlpha(0.10)).Border(1, color.WithAlpha(0.35)).
					Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Icon(c, icon).Size(15, 15).Color(color).Shrink(0)
					ui.Wrap(c, s.testMessage).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(color)
				})
			}

			if s.modalError != "" {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
					Background(theme.Danger.WithAlpha(0.08)).Border(1, theme.Danger.WithAlpha(0.32)).
					Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Icon(c, icons.TriangleAlert).Size(15, 15).Color(theme.Danger).Shrink(0)
					ui.Wrap(c, s.modalError).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
				})
			}
		})
	}, func() {
		if a.syncConfigured() {
			if ui.Button(c, labels.DisconnectSync).Icon(icons.Trash2).Outline().Disabled(s.testing).Clicked() {
				s.open = false
				s.modalError = ""
				s.disconnectConfirm = true
			}
		}
		if ui.Button(c, labels.TestConnection).Icon(icons.Link).Outline().Disabled(s.testing).Clicked() {
			c.After(func() { a.startSyncTest() })
		}
		ui.Spacer(c)
		if ui.Button(c, labels.Cancel).Outline().Disabled(s.testing).Clicked() {
			s.open = false
			s.modalError = ""
		}
		if ui.Button(c, labels.Save).Outline().Disabled(s.testing).Clicked() {
			c.After(func() { a.configureSync(false) })
		}
		if ui.Button(c, labels.SaveAndSync).Icon(icons.RefreshCw).Disabled(s.testing || s.running).Clicked() {
			c.After(func() { a.configureSync(true) })
		}
	})
}

func (a *App) syncExportModal(c ui.C) {
	s := &a.settings.sync
	if !s.exportOpen {
		return
	}
	labels, theme := &a.S.Settings, c.Theme()
	busy := s.running && s.job != nil && s.job.action == "export"
	hasSyncPassword := len(s.backupPassword) >= 8

	ui.Modal(c, &s.exportOpen, labels.ExportTitle, ui.ModalSpec{Width: 520, NoClose: busy}, func() {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			if busy {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadY(Space2).Children(func() {
					ui.Spinner(c)
					ui.Wrap(c, labels.WorkingExport).Grow(1).MinWidth(0)
				})
				return
			}

			summary := fmt.Sprintf(labels.ExportSummary,
				len(a.Svc.Collections.List()),
				len(a.Svc.Environments.List()),
				len(a.Svc.History.List()))
			ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
				Background(a.palette.Subtle).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Icon(c, icons.LockKeyhole).Size(15, 15).Color(theme.Primary).Shrink(0)
				ui.Wrap(c, summary).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Muted()
			})

			labeledField(c, labels.BackupPath, func() {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.TextField(c, &s.exportFile, labels.BackupPath, labels.BackupPathPlaceholder).Grow(1).MinWidth(0)
					if ui.Button(c, labels.BrowseSave).Icon(icons.FolderOpen).Outline().Clicked() {
						c.After(func() { a.browseExportFile() })
					}
				})
			})

			if hasSyncPassword {
				if ui.Checkbox(c, &s.useSyncPassword, labels.UseSyncPassword).Changed() {
					s.modalError = ""
				}
			}

			if !hasSyncPassword || !s.useSyncPassword {
				labeledField(c, labels.BackupPassword, func() {
					ui.TextField(c, &s.editBackupPassword, labels.BackupPassword, labels.BackupPasswordPlaceholder).FillWidth().Secure()
				})
				labeledField(c, labels.ConfirmPassword, func() {
					ui.TextField(c, &s.editConfirmPassword, labels.ConfirmPassword, labels.ConfirmPasswordPlaceholder).FillWidth().Secure()
				})
			}

			ui.Wrap(c, labels.ExportPasswordWarning).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()

			if s.modalError != "" {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
					Background(theme.Danger.WithAlpha(0.08)).Border(1, theme.Danger.WithAlpha(0.32)).
					Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Icon(c, icons.TriangleAlert).Size(15, 15).Color(theme.Danger).Shrink(0)
					ui.Wrap(c, s.modalError).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
				})
			}
		})
	}, func() {
		if busy {
			return
		}
		if ui.Button(c, labels.Cancel).Outline().Clicked() {
			s.exportOpen = false
			s.modalError = ""
		}
		if ui.Button(c, labels.ExportConfirm).Icon(icons.Download).Clicked() {
			c.After(func() { a.submitExportBackup() })
		}
	})
}

func (a *App) syncRestoreModal(c ui.C) {
	s := &a.settings.sync
	if !s.restoreOpen {
		return
	}
	labels, theme := &a.S.Settings, c.Theme()
	busy := s.running && s.job != nil && s.job.action == "restore"
	hasSyncPassword := len(s.backupPassword) >= 8

	ui.Modal(c, &s.restoreOpen, labels.RestoreTitle, ui.ModalSpec{Width: 520, NoClose: busy}, func() {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			if busy {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadY(Space2).Children(func() {
					ui.Spinner(c)
					ui.Wrap(c, labels.WorkingRestore).Grow(1).MinWidth(0)
				})
				return
			}

			labeledField(c, labels.BackupFile, func() {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.TextField(c, &s.restoreFile, labels.BackupFile, labels.RestoreFilePlaceholder).Grow(1).MinWidth(0)
					if ui.Button(c, labels.BrowseOpen).Icon(icons.FolderOpen).Outline().Clicked() {
						c.After(func() { a.browseRestoreFile() })
					}
				})
			})

			if hasSyncPassword {
				if ui.Checkbox(c, &s.useSyncPassword, labels.UseSyncPassword).Changed() {
					s.modalError = ""
				}
			}

			if !hasSyncPassword || !s.useSyncPassword {
				labeledField(c, labels.BackupPassword, func() {
					ui.TextField(c, &s.editBackupPassword, labels.BackupPassword, labels.RestorePasswordPlaceholder).FillWidth().Secure()
				})
			}

			ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
				Background(a.palette.Warning.WithAlpha(0.10)).Border(1, a.palette.Warning.WithAlpha(0.35)).
				Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Icon(c, icons.TriangleAlert).Size(15, 15).Color(a.palette.Warning).Shrink(0)
				ui.Wrap(c, labels.LocalRestoreWarning).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning)
			})

			if s.modalError != "" {
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
					Background(theme.Danger.WithAlpha(0.08)).Border(1, theme.Danger.WithAlpha(0.32)).
					Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Icon(c, icons.TriangleAlert).Size(15, 15).Color(theme.Danger).Shrink(0)
					ui.Wrap(c, s.modalError).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
				})
			}
		})
	}, func() {
		if busy {
			return
		}
		if ui.Button(c, labels.Cancel).Outline().Clicked() {
			s.restoreOpen = false
			s.modalError = ""
		}
		if ui.Button(c, labels.RestoreConfirm).Icon(icons.Upload).Destructive().Clicked() {
			c.After(func() { a.submitRestoreBackup() })
		}
	})
}

func (a *App) syncRemoteRestoreModal(c ui.C) {
	s := &a.settings.sync
	if !s.confirm {
		return
	}
	labels, theme := &a.S.Settings, c.Theme()
	ui.Modal(c, &s.confirm, labels.ConfirmRestore, ui.ModalSpec{Width: 520}, func() {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Column(c).FillWidth().Gap(Space1).PadX(Space3).PadY(Space2).
				Background(a.palette.Subtle).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Text(c, labels.RemoteTargetLabel).FontSize(theme.Metrics.FontSizeS).Muted()
				ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(c, a.syncProviderLabel(s.config.Provider)).FontSize(10).Bold().Color(theme.Primary).
						Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).
						Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
					ui.Text(c, a.syncServerTarget(s.config)).Bold().Grow(1).MinWidth(0).Ellipsis()
				})
				ui.Text(c, a.syncRemoteFileDisplay(s.config)).FontSize(theme.Metrics.FontSizeS).Muted().Mono().FillWidth().Ellipsis()
			})
			ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).PadX(Space3).PadY(Space2).
				Background(a.palette.Warning.WithAlpha(0.10)).Border(1, a.palette.Warning.WithAlpha(0.35)).
				Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Icon(c, icons.TriangleAlert).Size(15, 15).Color(a.palette.Warning).Shrink(0)
				ui.Wrap(c, labels.RestoreWarning).Grow(1).MinWidth(0).FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning)
			})
		})
	}, func() {
		if ui.Button(c, labels.Cancel).Outline().Clicked() {
			s.confirm = false
		}
		if ui.Button(c, labels.RestoreRemoteConfirm).Icon(icons.Download).Destructive().Clicked() {
			c.After(func() { s.confirm = false; a.startSync("remote-restore", "") })
		}
	})
}

func (a *App) syncDisconnectModal(c ui.C) {
	s := &a.settings.sync
	if !s.disconnectConfirm {
		return
	}
	labels := &a.S.Settings
	ui.Modal(c, &s.disconnectConfirm, labels.DisconnectConfirmTitle, ui.ModalSpec{Width: 480, Description: labels.DisconnectConfirmDesc}, func() {}, func() {
		if ui.Button(c, labels.Cancel).Outline().Clicked() {
			s.disconnectConfirm = false
		}
		if ui.Button(c, labels.DisconnectConfirmBtn).Icon(icons.Trash2).Destructive().Clicked() {
			c.After(func() { a.disconnectSync() })
		}
	})
}

func (a *App) buildSyncConfigFromEdit() (syncConfig, string, string, error) {
	s := &a.settings.sync
	backup := s.editBackupPassword
	if backup == "" {
		backup = s.backupPassword
	}
	if len(backup) < 8 {
		return syncConfig{}, "", "", errors.New(a.S.Settings.ShortPassword)
	}
	secret := s.editServerPassword
	if secret == "" && s.editProvider == s.config.Provider {
		secret = s.serverPassword
	}
	config := syncConfig{
		Provider:       s.editProvider,
		Auto:           s.config.Auto,
		ServerPassword: secret,
		BackupPassword: backup,
	}
	switch s.editProvider {
	case "s3":
		config.URL = strings.TrimSpace(s.editURL)
		config.Region = strings.TrimSpace(s.editRegion)
		config.Bucket = strings.TrimSpace(s.editBucket)
		config.File = strings.TrimSpace(s.editFile)
		config.AccessKey = strings.TrimSpace(s.editAccessKey)
		config.PathStyle = s.editPathStyle
	case "github", "gitee":
		config.SnippetID = strings.TrimSpace(s.editSnippetID)
		config.File = strings.TrimSpace(s.editFile)
		config.APIAddress = strings.TrimSpace(s.editAPIAddress)
	default:
		config.Provider = "webdav"
		config.URL = strings.TrimSpace(s.editURL)
		config.User = strings.TrimSpace(s.editUser)
		config.File = strings.TrimSpace(s.editFile)
	}
	if _, _, err := makeRemote(config, secret); err != nil {
		return syncConfig{}, "", "", err
	}
	return config, secret, backup, nil
}

func (a *App) startSyncTest() {
	s := &a.settings.sync
	if s.testing {
		return
	}
	s.modalError = ""
	s.testSeverity = syncTestNone
	s.testMessage = ""
	config, secret, backup, err := a.buildSyncConfigFromEdit()
	if err != nil {
		s.modalError = err.Error()
		return
	}
	s.testJob = &syncTestJob{config: config, secret: secret, backupPassword: backup}
	s.testEffect = ui.NewEffectKeyed(runSyncTestJob)
	s.testing = true
}

func runSyncTestJob(ctx context.Context, job *syncTestJob) (syncTestResult, error) {
	server, _, err := makeRemote(job.config, job.secret)
	if err != nil {
		return syncTestResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if tester, ok := server.(remoteTester); ok {
		if err := tester.Test(ctx); err != nil {
			return syncTestResult{}, err
		}
	}
	remote, _, missing, err := syncing.Download(ctx, server, job.backupPassword)
	if errors.Is(err, syncing.ErrPassword) {
		return syncTestResult{passwordMismatch: true}, nil
	}
	if err != nil {
		return syncTestResult{}, err
	}
	if missing {
		return syncTestResult{missing: true}, nil
	}
	return syncTestResult{
		collections:  len(remote.Collections),
		environments: len(remote.Environments),
	}, nil
}

func (a *App) configureSync(syncAfter bool) {
	s := &a.settings.sync
	s.modalError = ""
	config, secret, backup, err := a.buildSyncConfigFromEdit()
	if err != nil {
		s.modalError = err.Error()
		return
	}
	if a.settings.dirError != nil {
		s.modalError = a.settings.dirError.Error()
		return
	}
	if s.config.Provider != config.Provider || s.config.URL != config.URL || s.config.Bucket != config.Bucket || s.config.SnippetID != config.SnippetID || s.config.File != config.File {
		// A different remote starts with no common baseline.
		if err := os.Remove(filepath.Join(a.settings.dir, "sync-baseline.revabak")); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.modalError = err.Error()
			return
		}
	}
	s.config, s.serverPassword, s.backupPassword = config, secret, backup
	if err := storage.WriteJSON(filepath.Join(a.settings.dir, "sync-config.json"), s.config); err != nil {
		s.modalError = err.Error()
		return
	}
	s.open = false
	s.errorText = ""
	s.lastFailedAction = ""
	s.testSeverity = syncTestNone
	s.testMessage = ""
	a.Toast(a.S.Settings.ConfigSaved, "", ui.ToastSuccess)
	if syncAfter {
		a.startSync("sync", "")
	}
}

func (a *App) disconnectSync() {
	s := &a.settings.sync
	if a.settings.dirError == nil && a.settings.dir != "" {
		_ = os.Remove(filepath.Join(a.settings.dir, "sync-config.json"))
		_ = os.Remove(filepath.Join(a.settings.dir, "sync-baseline.revabak"))
	}
	s.config = syncConfig{}
	s.serverPassword = ""
	s.backupPassword = ""
	s.last = time.Time{}
	s.errorText = ""
	s.modalError = ""
	s.lastFailedAction = ""
	s.testSeverity = syncTestNone
	s.testMessage = ""
	s.autoFingerprint = [32]byte{}
	s.disconnectConfirm = false
	a.Toast(a.S.Settings.SyncDisconnected, "", ui.ToastSuccess)
}

func (a *App) browseExportFile() {
	s := &a.settings.sync
	filter := []app.FileFilter{{Name: a.S.Settings.FileType, Pattern: "*.revabak"}}
	suggested := fmt.Sprintf("reva-%s.revabak", time.Now().Format("20060102"))
	path, err := app.SaveFile(app.SaveFileOptions{Title: a.S.Settings.ExportTitle, SuggestedName: suggested, Filters: filter})
	if errors.Is(err, app.ErrCanceled) {
		return
	}
	if err != nil || strings.TrimSpace(path) == "" {
		s.modalError = a.S.Settings.FileError
		return
	}
	s.exportFile = filepath.Clean(path)
	s.modalError = ""
}

func (a *App) browseRestoreFile() {
	s := &a.settings.sync
	filter := []app.FileFilter{{Name: a.S.Settings.FileType, Pattern: "*.revabak"}}
	paths, err := app.OpenFiles(app.OpenFileOptions{Title: a.S.Settings.RestoreTitle, Filters: filter})
	if errors.Is(err, app.ErrCanceled) {
		return
	}
	if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
		s.modalError = a.S.Settings.FileError
		return
	}
	s.restoreFile = filepath.Clean(paths[0])
	s.modalError = ""
}

func (a *App) submitExportBackup() {
	s := &a.settings.sync
	s.modalError = ""
	password := s.editBackupPassword
	if s.useSyncPassword && len(s.backupPassword) >= 8 {
		password = s.backupPassword
	} else {
		if len(password) < 8 {
			s.modalError = a.S.Settings.ShortPassword
			return
		}
		if password != s.editConfirmPassword {
			s.modalError = a.S.Settings.PasswordMismatch
			return
		}
	}
	path := strings.TrimSpace(s.exportFile)
	if path == "" {
		a.browseExportFile()
		path = strings.TrimSpace(s.exportFile)
		if path == "" {
			return
		}
	}
	a.startSyncWithPassword("export", path, password)
}

func (a *App) submitRestoreBackup() {
	s := &a.settings.sync
	s.modalError = ""
	password := s.editBackupPassword
	if s.useSyncPassword && len(s.backupPassword) >= 8 {
		password = s.backupPassword
	} else if len(password) < 8 {
		s.modalError = a.S.Settings.ShortPassword
		return
	}
	path := strings.TrimSpace(s.restoreFile)
	if path == "" {
		a.browseRestoreFile()
		path = strings.TrimSpace(s.restoreFile)
		if path == "" {
			return
		}
	}
	a.startSyncWithPassword("restore", path, password)
}

func (a *App) startSync(action, file string) {
	a.startSyncWithPassword(action, file, a.settings.sync.backupPassword)
}

func (a *App) startSyncWithPassword(action, file, password string) {
	s := &a.settings.sync
	if s.running {
		return
	}
	isLocal := action == "export" || action == "restore"
	setErr := func(msg string) {
		if isLocal {
			s.modalError = msg
		} else {
			s.errorText = msg
		}
	}
	if a.settings.dir == "" {
		setErr(a.S.Settings.FileError)
		return
	}
	if action == "sync" || action == "remote-restore" {
		if !a.syncConfigured() {
			setErr(a.S.Settings.NotConfigured)
			return
		}
	}
	var base syncing.Snapshot
	if action == "sync" {
		var err error
		base, err = syncing.Baseline(a.settings.dir, password)
		if err != nil {
			setErr(err.Error())
			return
		}
	}
	local := syncing.Capture(a.Svc)
	if action == "sync" {
		local = syncing.Shared(a.Svc)
	}
	s.job = &syncJob{
		action:   action,
		file:     file,
		dir:      a.settings.dir,
		password: password,
		config:   s.config,
		server:   syncing.WebDAVConfig{URL: s.config.URL, User: s.config.User, File: s.config.File, Password: s.serverPassword},
		local:    local,
		base:     base,
	}
	s.effect = ui.NewEffectKeyed(runSyncJob)
	s.running = true
	if isLocal {
		s.modalError = ""
	} else {
		s.errorText = ""
	}
}

func runSyncJob(ctx context.Context, job *syncJob) (syncResult, error) {
	result := syncResult{action: job.action, file: job.file, base: job.base}
	switch job.action {
	case "export":
		data, err := syncing.Seal(job.local, job.password)
		if err != nil {
			return result, err
		}
		return result, storage.WriteFileAtomic(job.file, data)
	case "restore":
		data, err := os.ReadFile(job.file)
		if err != nil {
			return result, err
		}
		result.snapshot, err = syncing.Open(data, job.password)
		return result, err
	}
	server, snippet, err := makeRemote(job.config, job.server.Password)
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	remote, tag, missing, err := syncing.Download(ctx, server, job.password)
	if err != nil {
		return result, err
	}
	result.remote, result.missing = remote, missing
	if job.action == "remote-restore" {
		if missing {
			return result, os.ErrNotExist
		}
		result.snapshot = remote
		return result, nil
	}
	result.snapshot = syncing.Merge(job.base, job.local, remote, time.Now())
	merged, _ := json.Marshal(result.snapshot)
	original, _ := json.Marshal(remote)
	if missing || string(merged) != string(original) {
		if err := syncing.Upload(ctx, server, result.snapshot, job.password, tag); err != nil {
			return result, err
		}
	}
	if snippet != nil {
		result.snippetID = snippet.ID()
	}
	return result, nil
}

func makeRemote(config syncConfig, secret string) (syncing.Remote, *gist.Client, error) {
	switch config.Provider {
	case "s3":
		store, err := s3.New(s3.Config{Endpoint: config.URL, Region: config.Region, Bucket: config.Bucket,
			Key: defaultSyncFile(config.File, s3.DefaultKey), AccessKey: config.AccessKey, Secret: secret, PathStyle: config.PathStyle}, nil)
		return store, nil, err
	case "github", "gitee":
		provider := gist.GitHub
		if config.Provider == "gitee" {
			provider = gist.Gitee
		}
		store, err := gist.New(gist.Config{Provider: provider, Token: secret, ID: config.SnippetID,
			File: defaultSyncFile(config.File, gist.DefaultFile), APIBase: config.APIAddress}, nil)
		return store, store, err
	case "webdav":
		store, err := syncing.NewWebDAV(syncing.WebDAVConfig{URL: config.URL, User: config.User, File: config.File, Password: secret})
		return store, nil, err
	default:
		return nil, nil, errors.New("unsupported sync provider")
	}
}

func defaultSyncFile(file, fallback string) string {
	if file == "" {
		return fallback
	}
	return file
}

func redactSyncSecret(message, secret string) string {
	if secret == "" {
		return message
	}
	message = strings.ReplaceAll(message, secret, "***")
	message = strings.ReplaceAll(message, url.QueryEscape(secret), "***")
	return message
}

func (a *App) declareSync(c ui.C) {
	s := &a.settings.sync
	a.scheduleAutoSync(c)

	if s.testing && s.testEffect != nil {
		ui.Effect(c.Part("sync-test"), s.testEffect, s.testJob)
		if res, err, ok := s.testEffect.Take(); ok {
			secret := ""
			if s.testJob != nil {
				secret = s.testJob.secret
			}
			s.testing, s.testEffect, s.testJob = false, nil, nil
			if err != nil {
				s.testSeverity = syncTestError
				s.testMessage = redactSyncSecret(err.Error(), secret)
			} else if res.passwordMismatch {
				s.testSeverity = syncTestWarning
				s.testMessage = a.S.Settings.TestPasswordMismatch
			} else if res.missing {
				s.testSeverity = syncTestSuccess
				s.testMessage = a.S.Settings.TestSuccessEmpty
			} else {
				s.testSeverity = syncTestSuccess
				s.testMessage = fmt.Sprintf(a.S.Settings.TestSuccessWithBackup, res.collections, res.environments)
			}
		}
	}

	if !s.running || s.effect == nil {
		return
	}
	ui.Effect(c.Part("sync-job"), s.effect, s.job)
	if result, err, ok := s.effect.Take(); ok {
		job := s.job
		s.running, s.effect = false, nil
		if err == nil {
			err = a.finishSync(result, job)
		}
		if err != nil {
			message := err.Error()
			if errors.Is(err, syncing.ErrPassword) {
				message = a.S.Settings.WrongBackupPassword
			}
			message = redactSyncSecret(message, s.serverPassword)
			if result.action == "export" || result.action == "restore" {
				s.modalError = message
				return
			}
			s.errorText = message
			s.lastFailedAction = result.action
			a.Toast(a.S.Settings.SyncError, message, ui.ToastError)
			return
		}
		if result.action == "export" {
			s.exportOpen = false
			s.modalError = ""
			a.Toast(a.S.Settings.BackupDone, filepath.Base(result.file), ui.ToastSuccess)
			return
		}
		if result.action == "restore" {
			s.restoreOpen = false
			s.modalError = ""
			a.Toast(a.S.Settings.RestoreDone, "", ui.ToastSuccess)
			return
		}
		s.errorText = ""
		s.lastFailedAction = ""
		message := a.S.Settings.SyncDone
		if result.action == "remote-restore" {
			message = a.S.Settings.RestoreDone
		}
		a.Toast(message, "", ui.ToastSuccess)
	}
}

func (a *App) scheduleAutoSync(c ui.C) {
	s := &a.settings.sync
	if !s.running && s.autoStarted && s.config.Auto && s.config.Provider != "" && len(s.backupPassword) >= 8 {
		fingerprint := syncFingerprint(syncing.Shared(a.Svc))
		if fingerprint != s.autoFingerprint {
			s.autoFingerprint = fingerprint
			c.After(func() { a.startSync("sync", "") })
		}
	}
}

func (a *App) finishSync(result syncResult, job *syncJob) error {
	s := &a.settings.sync
	if result.action == "export" {
		return nil
	}
	password := s.backupPassword
	if job != nil && job.password != "" {
		password = job.password
	}
	if result.action == "sync" {
		current, _ := json.Marshal(syncing.Shared(a.Svc))
		original, _ := json.Marshal(job.local)
		if string(current) != string(original) {
			return errors.New(a.S.Settings.LocalChanges)
		}
	}
	previous := syncing.Capture(a.Svc)
	data, err := syncing.Seal(previous, password)
	if err != nil {
		return err
	}
	name := "before-sync.revabak"
	if result.action == "remote-restore" || result.action == "restore" {
		name = "before-restore.revabak"
	}
	if err := storage.WriteFileAtomic(filepath.Join(a.settings.dir, name), data); err != nil {
		return err
	}
	toApply := result.snapshot
	if result.action == "sync" || result.action == "remote-restore" {
		settings := a.Svc.Settings.Get()
		toApply.Settings.Theme, toApply.Settings.LightTheme, toApply.Settings.DarkTheme, toApply.Settings.FontSize, toApply.Settings.Language, toApply.Settings.ActiveEnvID =
			settings.Theme, settings.LightTheme, settings.DarkTheme, settings.FontSize, settings.Language, settings.ActiveEnvID
		found := toApply.Settings.ActiveEnvID == ""
		for _, env := range toApply.Environments {
			found = found || env.ID == toApply.Settings.ActiveEnvID
		}
		if !found {
			toApply.Settings.ActiveEnvID = ""
		}
	}
	before, _ := json.Marshal(previous)
	after, _ := json.Marshal(toApply)
	if !bytes.Equal(before, after) {
		if err := syncing.Apply(a.Svc, toApply); err != nil {
			return errors.Join(err, syncing.Apply(a.Svc, previous))
		}
		a.env.drafts = nil
		a.env.selected = ""
	}
	priorCollections, _ := json.Marshal(previous.Collections)
	nextCollections, _ := json.Marshal(toApply.Collections)
	if result.action == "remote-restore" || result.action == "restore" || !bytes.Equal(priorCollections, nextCollections) {
		a.tabs = nil
		a.active = 0
		a.NewTab()
	}
	if result.action == "sync" || result.action == "remote-restore" {
		if err := syncing.SaveBaseline(a.settings.dir, result.snapshot, password); err != nil {
			return err
		}
		if result.snippetID != "" && s.config.SnippetID == "" {
			s.config.SnippetID = result.snippetID
			a.saveSyncConfig()
		}
		s.last = time.Now()
	}
	a.ApplySettings(a.Svc.Settings.Get())
	s.autoFingerprint = syncFingerprint(syncing.Shared(a.Svc))
	return nil
}

func syncFingerprint(snapshot syncing.Snapshot) [32]byte {
	data, _ := json.Marshal(snapshot)
	return sha256.Sum256(data)
}
