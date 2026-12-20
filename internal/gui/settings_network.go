package gui

import (
	"errors"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/mtls"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type proxySettingsUIState struct {
	loaded   bool
	proxyURL string
	noProxy  string
}

type mtlsUIState struct {
	addOpen bool
	host    string
	port    string
	certPEM string
	keyPEM  string
	caPEM   string
	note    string
	err     string
}

// p1RequestSettings renders P1 network/script settings cards inside Settings -> Requests.
func (a *App) p1RequestSettings() {
	p := a.ensureP1()
	s := &a.S.P1
	current := a.Svc.Settings.Get()

	if !p.proxyUI.loaded {
		p.proxyUI.proxyURL = current.ProxyURL
		p.proxyUI.noProxy = current.NoProxy
		p.proxyUI.loaded = true
	}

	// Script variable persistence & persistent cookie jar toggles
	settingsCard(a.S.Scripts.Title, func() {
		persist := current.ScriptVarPersistenceEnabled()
		settingsRow(s.PersistScriptVars, s.PersistScriptVarsDesc, func() {
			if ui.Switch(&persist, "").Label(s.PersistScriptVars).Changed() {
				current.DisablePersistScriptVars = !persist
				current.PersistScriptVars = persist
				a.saveSettingsAfter(current)
			}
		})
		ui.Divider()
		persistCookies := current.PersistentCookies
		settingsRow(s.CookiesPersistent, s.CookiesPersistentDesc, func() {
			ui.Row().Gap(Space2).Items(ui.Center).Children(func() {
				if ui.Button(s.CookiesManager).Icon(icons.Cookie).Small().Outline().Clicked() {
					p.cookiesUI.open = true
				}
				if ui.Switch(&persistCookies, "").Label(s.CookiesPersistent).Changed() {
					current.PersistentCookies = persistCookies
					a.saveSettingsAfter(current)
				}
			})
		})
	})

	// Global Proxy settings card
	settingsCard(s.ProxySection, func() {
		ui.Column().FillWidth().Gap(Space2).PadY(Space2).Children(func() {
			ui.Text(s.ProxyURL)
			ui.Wrap(s.ProxyURLDesc).Muted().FontSize(ui.PageTheme().Metrics.FontSizeS).FillWidth()
			ui.TextField(&p.proxyUI.proxyURL, s.ProxyURL, s.ProxyURLHint).FillWidth()

			ui.Text(s.NoProxy)
			ui.Wrap(s.NoProxyDesc).Muted().FontSize(ui.PageTheme().Metrics.FontSizeS).FillWidth()
			ui.TextField(&p.proxyUI.noProxy, s.NoProxy, s.NoProxyHint).FillWidth()

			dirty := strings.TrimSpace(p.proxyUI.proxyURL) != strings.TrimSpace(current.ProxyURL) ||
				strings.TrimSpace(p.proxyUI.noProxy) != strings.TrimSpace(current.NoProxy)
			ui.Row().FillWidth().Justify(ui.End).Children(func() {
				if ui.Button(a.S.Settings.Save).Icon(icons.Check).Small().Disabled(!dirty).Clicked() {
					next := current
					next.ProxyURL = strings.TrimSpace(p.proxyUI.proxyURL)
					next.NoProxy = strings.TrimSpace(p.proxyUI.noProxy)
					a.saveSettingsAfter(next)
				}
			})
		})
	})

	// Client Certificates (mTLS) card
	settingsCard(s.CertsSection, func() {
		theme := ui.PageTheme()
		ui.Row().FillWidth().Items(ui.Center).Gap(Space2).PadY(Space1).Children(func() {
			ui.Wrap(s.CertsDesc).Muted().FontSize(theme.Metrics.FontSizeS).Grow(1)
			if ui.Button(s.CertsAdd).Icon(icons.Plus).Small().Outline().Clicked() {
				p.mtlsUI = mtlsUIState{addOpen: true}
			}
		})
		certs := p.certs.List()
		if len(certs) == 0 {
			ui.Text(s.CertsEmpty).Muted().FontSize(theme.Metrics.FontSizeS).PadY(Space2)
			return
		}
		for _, cert := range certs {
			entry := cert
			ui.Divider()
			ui.Key("cert-" + entry.ID)
			ui.Row().FillWidth().Gap(Space2).PadY(Space2).Items(ui.Center).Children(func() {
				ui.Icon(icons.LockKeyhole).Size(Space4, Space4).Color(theme.Primary)
				ui.Column().Grow(1).Gap(Space1).Children(func() {
					target := entry.Host
					if entry.Port != "" {
						target += ":" + entry.Port
					}
					ui.Text(target).Bold().Ellipsis()
					detail := s.CertCAOnlyHint
					if entry.HasClientCert() {
						detail = s.CertPrivateHint
					}
					if entry.Note != "" {
						detail = entry.Note + " · " + detail
					}
					ui.Text(detail).Muted().FontSize(theme.Metrics.FontSizeS).Ellipsis()
				})
				enabled := entry.Enabled
				if ui.Switch(&enabled, "").Label(s.CertEnabled + " " + entry.Host).Changed() {
					ui.After(func() {
						entry.Enabled = enabled
						if _, err := p.certs.Upsert(entry); err != nil {
							a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
						}
					})
				}
				if ui.Button(s.CertDelete).Icon(icons.Trash2).Small().Ghost().Color(theme.Danger).Clicked() {
					ui.After(func() {
						if err := p.certs.Delete(entry.ID); err != nil {
							a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
						}
					})
				}
			})
		}
	})
}

func (a *App) mtlsAddDialog() {
	p := a.ensureP1()
	m := &p.mtlsUI
	if !m.addOpen {
		return
	}
	s := &a.S.P1
	theme := ui.PageTheme()
	small := theme.Metrics.FontSizeS
	ui.Modal(&m.addOpen, s.CertsAdd, ui.ModalSpec{Width: Space6 * 25}, func() {
		// Keep the footer reachable even at the minimum window height.
		ui.Scroll().FillWidth().MaxHeight(ui.PageBounds().Height - Space6*8).
			Scrollbars().Follow(m.err != "").Pad(Space1).Gap(Space3).Children(func() {
			ui.Row().FillWidth().Gap(Space3).Children(func() {
				ui.Column().Basis(0).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
					ui.Text(s.CertHost).FontSize(small).Bold()
					ui.TextField(&m.host, s.CertHost, s.CertHostHint).FillWidth()
				})
				ui.Column().Width(Space6 * 6).Gap(Space1).Children(func() {
					ui.Text(s.CertPort).FontSize(small).Bold()
					ui.TextField(&m.port, s.CertPort, s.CertPortHint).FillWidth()
				})
			})
			ui.Row().FillWidth().Children(func() {
				ui.Key("ca")
				a.certPEMField(s.CertCAPEM, s.CertCAPEMHint, &m.caPEM)
			})
			ui.Divider()
			ui.Column().FillWidth().Gap(Space1).Children(func() {
				ui.Wrap(s.CertMTLSHint).FontSize(small).Muted().FillWidth()
				ui.Row().FillWidth().Gap(Space3).Children(func() {
					ui.Key("cert")
					a.certPEMField(s.CertPEM, s.CertPEMHint, &m.certPEM)
					ui.Key("key")
					a.certPEMField(s.CertKeyPEM, s.CertKeyPEMHint, &m.keyPEM)
				})
			})
			ui.Column().FillWidth().Gap(Space1).Children(func() {
				ui.Text(s.CertNote).FontSize(small).Bold()
				ui.TextField(&m.note, s.CertNote, s.CertNoteHint).FillWidth()
			})
			if m.err != "" {
				ui.Wrap(m.err).Color(theme.Danger).FillWidth()
			}
		})
	}, func() {
		if ui.Button(a.S.Settings.Cancel).Outline().Clicked() {
			m.addOpen = false
		}
		if ui.Button(a.S.Settings.Save).Icon(icons.Check).Clicked() {
			ui.After(func() {
				_, err := p.certs.Upsert(mtls.CertEntry{
					Host:    m.host,
					Port:    m.port,
					CertPEM: m.certPEM,
					KeyPEM:  m.keyPEM,
					CAPEM:   m.caPEM,
					Note:    m.note,
					Enabled: true,
				})
				if err != nil {
					m.err = err.Error()
					return
				}
				m.addOpen = false
				m.err = ""
				a.Toast(s.CertSaved, "", ui.ToastSuccess)
			})
		}
	})
}

func (a *App) certPEMField(label, hint string, value *string) {
	ui.Column().Basis(0).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Text(label).FontSize(ui.PageTheme().Metrics.FontSizeS).Bold().Grow(1)
			ui.Key("browse")
			if ui.Button(a.S.Request.Browse).Icon(icons.FolderOpen).Small().Ghost().Color(ui.PageTheme().Primary).Clicked() {
				ui.After(func() {
					paths, err := app.OpenFiles(app.OpenFileOptions{Title: label})
					if err != nil && !errors.Is(err, app.ErrCanceled) {
						a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					} else if len(paths) > 0 {
						*value = paths[0]
					}
				})
			}
		})
		ui.TextArea(value, label, hint).Mono().FillWidth().Height(ui.PageTheme().Metrics.ControlHeight * 2)
	})
}

// requestProxyControls renders per-request proxy override inputs in Request -> Settings.
func (a *App) requestProxyControls(t *Tab) {
	s := &a.S.P1
	options := &t.Request.Options
	ui.Divider()
	ui.Text(s.RequestProxy).Bold()
	if ui.TextField(&options.ProxyURL, s.RequestProxy, s.RequestProxyHint).FillWidth().Changed() {
		t.Dirty = true
	}
	ui.Text(s.RequestNoProxy).Bold()
	if ui.TextField(&options.NoProxy, s.RequestNoProxy, s.RequestNoProxyHint).FillWidth().Changed() {
		t.Dirty = true
	}
}
