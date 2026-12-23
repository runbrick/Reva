package gui

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type responseFailure uint8

const (
	responseFailureNone responseFailure = iota
	responseFailureCanceled
	responseFailureTransport
	responseFailureTimeout
	responseFailureTLS
)

type responseDiagnosticsState struct {
	failure          responseFailure
	failedAssertions int
	firstFailure     int
	jumpToFailure    bool
	locateFailure    bool
	showTrace        bool
	details          ui.TextSelectionState
}

func (s *responseDiagnosticsState) record(r execution.Result) {
	if r.Response != nil {
		for i, assertion := range r.Tests.Assertions {
			if assertion.Passed {
				continue
			}
			if s.failedAssertions == 0 {
				s.firstFailure = i
			}
			s.failedAssertions++
		}
	}
	if r.Err == nil || r.Stage != execution.StageTransport {
		return
	}
	s.failure = responseFailureTransport
	var timeout net.Error
	switch {
	case isTLSCertError(r.Err):
		s.failure = responseFailureTLS
	case errors.Is(r.Err, context.DeadlineExceeded), errors.As(r.Err, &timeout) && timeout.Timeout():
		s.failure = responseFailureTimeout
	}
}

func isTLSCertError(err error) bool {
	var verify *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	return errors.As(err, &verify) || errors.As(err, &authority) ||
		errors.As(err, &invalid) || errors.As(err, &hostname)
}

func (a *App) responseResultDiagnostic(t *Tab, v *responseView) {
	status := t.Response.StatusCode
	s := &t.diagnostics
	if status != http.StatusUnauthorized && status != http.StatusNoContent && s.failedAssertions == 0 {
		return
	}
	labels := i18n.ResponseDiagnosticsFor(a.S.Lang)
	theme := ui.PageTheme()
	color, icon := theme.Danger, icons.CircleX
	var title string
	switch {
	case status == http.StatusUnauthorized:
		title = labels.Unauthorized
	case s.failedAssertions != 0:
		pattern := labels.AssertionFailures
		if status >= 200 && status < 300 {
			pattern = labels.SuccessfulWithFailures
		}
		title = fmt.Sprintf(pattern, s.failedAssertions)
	case status == http.StatusNoContent:
		title, color, icon = labels.NoContent, theme.Success, icons.CircleCheck
	}

	ui.Row().FillWidth().Shrink(0).PadX(Space2).PadY(Space1).Children(func() {
		responseDiagnosticBanner(title, color, icon, func() {
			switch {
			case status == http.StatusUnauthorized:
				a.responseAuthAction(t, labels.ViewAuth)
			case s.failedAssertions == 0 && status == http.StatusNoContent:
				responseDiagnosticAction("headers", labels.ViewHeaders, func() { v.section = responseHeaders })
			}
			if s.failedAssertions != 0 {
				label := labels.ViewTests
				if status == http.StatusUnauthorized {
					label = fmt.Sprintf(labels.ViewFailedTests, s.failedAssertions)
				}
				responseDiagnosticAction("tests", label, func() {
					v.section = responseTests
					s.jumpToFailure = true
					s.locateFailure = true
				})
			}
		})
	})
}

// Keep the 401 destination here so the request preview can replace it later.
func (a *App) responseAuthAction(t *Tab, label string) {
	responseDiagnosticAction("auth", label, func() { a.requestTab(t).section = requestAuth })
}

func responseDiagnosticAction(key, label string, navigate func()) {
	ui.Key(key)
	if ui.Button(label).Small().Ghost().Clicked() {
		ui.After(navigate)
	}
}

func responseDiagnosticBanner(title string, color ui.Color, icon gfx.Icon, actions func()) {
	theme := ui.PageTheme()
	ui.Flow().FillWidth().Shrink(0).PadX(Space2).PadY(Space1).Gap(Space2).Items(ui.Center).
		Background(color.WithAlpha(0.08)).Border(1, color.WithAlpha(0.30)).
		Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row().Grow(1).Gap(Space2).Items(ui.Center).Children(func() {
			ui.Icon(icon).Size(Space4, Space4).Color(color).Shrink(0)
			ui.Wrap(title).Grow(1).MinWidth(0).Color(color).Bold().FontSize(theme.Metrics.FontSizeS)
		})
		if actions != nil {
			actions()
		}
	})
}

func (a *App) responseFailureTitle(t *Tab) bool {
	labels := i18n.ResponseDiagnosticsFor(a.S.Lang)
	theme := ui.PageTheme()
	s := &t.diagnostics
	switch s.failure {
	case responseFailureCanceled:
		responseDiagnosticBanner(labels.Canceled, theme.MutedForeground, icons.CircleX, nil)
	case responseFailureTimeout:
		responseDiagnosticBanner(labels.Timeout, a.palette.Warning, icons.Clock, func() {
			if t.failedTrace != nil {
				a.responseFailedTraceAction(t, labels.ViewTrace)
			} else {
				responseDiagnosticAction("timeout", labels.ViewTimeout, func() {
					a.requestTab(t).section = requestSettings
				})
			}
		})
	case responseFailureTLS:
		a.responseTLSErrorHelp()
	case responseFailureTransport:
		responseDiagnosticBanner(labels.TransportFailure, theme.Danger, icons.CircleX, nil)
	default:
		return false
	}
	return true
}

func (t *Tab) resetResponseDiagnostics() {
	t.diagnostics = responseDiagnosticsState{}
	t.failedRedirects = nil
	t.failedTrace = nil
}
