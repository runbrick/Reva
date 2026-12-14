package request

import (
	"crypto/tls"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/runbrick/reva/internal/model"
)

const traceBodyPreviewLimit = 8 * 1024

type traceBodySummary struct {
	mode    model.BodyMode
	preview string
	size    int64
	cut     bool
}

// sendTrace records redirect responses, full per-hop wire diagnostics, and the
// final hop's detailed phases. Phase offsets are relative to the entire send's start.
type sendTrace struct {
	base            http.RoundTripper
	start           time.Time
	last            *hopTrace
	redirects       redirectTrace
	hops            []model.TraceHop
	body            traceBodySummary
	proxyFor        func(*http.Request) string
	followRedirects bool
	verifyTLS       bool
}

type interval struct {
	kind       model.PhaseKind
	start, end time.Time
}

// httptrace callbacks may run concurrently, including after RoundTrip returns.
type hopTrace struct {
	mu                            sync.Mutex
	dns, connect, tls, send, wait interval
	connects                      map[string]time.Time
	firstByte                     time.Time
	dnsAddrs                      []string
	dialedAddr                    string
	remoteAddr                    string
	reusedConn                    bool
	tlsVersion                    string
	tlsServerName                 string
}

func (s *sendTrace) RoundTrip(req *http.Request) (*http.Response, error) {
	h := &hopTrace{connects: make(map[string]time.Time)}
	s.last = h
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.dns = interval{kind: model.PhaseDNS, start: time.Now()}
		},
		DNSDone: func(info httptrace.DNSDoneInfo) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.dns.end = time.Now()
			if len(info.Addrs) > 0 {
				addrs := make([]string, 0, len(info.Addrs))
				for _, addr := range info.Addrs {
					if ip := addr.IP.String(); ip != "" {
						addrs = append(addrs, ip)
					}
				}
				h.dnsAddrs = addrs
			}
		},
		ConnectStart: func(network, addr string) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.connects[network+"\x00"+addr] = time.Now()
			if h.dialedAddr == "" && addr != "" {
				h.dialedAddr = addr
			}
		},
		ConnectDone: func(network, addr string, err error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			if addr != "" {
				h.dialedAddr = addr
			}
			if err == nil && h.connect.end.IsZero() {
				h.connect = interval{model.PhaseConnect, h.connects[network+"\x00"+addr], time.Now()}
			}
		},
		TLSHandshakeStart: func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.tls = interval{kind: model.PhaseTLS, start: time.Now()}
		},
		TLSHandshakeDone: func(state tls.ConnectionState, err error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.tls.end = time.Now()
			if err == nil && state.Version != 0 {
				h.tlsVersion = tlsVersionName(state.Version)
				h.tlsServerName = state.ServerName
			}
		},
		GotConn: func(info httptrace.GotConnInfo) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.reusedConn = info.Reused
			if info.Conn != nil && info.Conn.RemoteAddr() != nil {
				h.remoteAddr = info.Conn.RemoteAddr().String()
			}
			if info.Reused {
				h.dns, h.connect, h.tls = interval{}, interval{}, interval{}
			}
			h.send = interval{kind: model.PhaseSend, start: time.Now()}
		},
		WroteRequest: func(httptrace.WroteRequestInfo) {
			h.mu.Lock()
			defer h.mu.Unlock()
			now := time.Now()
			h.send.end = now
			h.wait = interval{model.PhaseWait, now, h.firstByte}
		},
		GotFirstResponseByte: func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.firstByte = time.Now()
			h.wait.end = h.firstByte
		},
	}
	method := diagnosticMethod(req.Method)
	reqMethod := model.Method(req.Method)
	if reqMethod == "" {
		reqMethod = model.MethodGet
	}
	reqHeaders := responseHeaders(req.Header)
	reqURL := ""
	reqHost := req.Host
	if req.URL != nil {
		reqURL = req.URL.Redacted()
		if reqHost == "" {
			reqHost = req.URL.Host
		}
	}
	proxy := ""
	if s.proxyFor != nil {
		proxy = s.proxyFor(req)
	}
	hopIndex := len(s.hops)
	hasBody := hopIndex == 0 && s.body.mode != "" && s.body.mode != model.BodyNone
	if hopIndex > 0 && req.Body != nil && req.Body != http.NoBody && s.body.mode != "" && s.body.mode != model.BodyNone {
		hasBody = true
	}

	s.redirects.lastHadAuth = s.redirects.hasAuth(req.Header)
	started := time.Now()
	resp, err := s.base.RoundTrip(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	hopDuration := max(time.Since(started), time.Nanosecond)
	s.redirects.observe(req, method, resp, err, hopDuration)

	if len(s.hops) < redirectLimit+2 {
		h.mu.Lock()
		remoteAddr := h.remoteAddr
		if remoteAddr == "" {
			remoteAddr = h.dialedAddr
		}
		dnsAddrs := append([]string(nil), h.dnsAddrs...)
		tlsVersion := h.tlsVersion
		tlsServerName := h.tlsServerName
		reusedConn := h.reusedConn
		h.mu.Unlock()

		hop := model.TraceHop{
			Method:         reqMethod,
			URL:            reqURL,
			Host:           reqHost,
			Proxy:          proxy,
			RemoteAddr:     remoteAddr,
			DNSAddrs:       dnsAddrs,
			TLSVersion:     tlsVersion,
			TLSServerName:  tlsServerName,
			ReusedConn:     reusedConn,
			RequestHeaders: reqHeaders,
			Duration:       hopDuration,
		}
		if hasBody {
			hop.RequestBodyMode = s.body.mode
			hop.RequestBody = s.body.preview
			hop.RequestBodySize = s.body.size
			hop.RequestBodyCut = s.body.cut
		}
		if resp != nil {
			hop.StatusCode = resp.StatusCode
			hop.Status = resp.Status
			hop.Proto = resp.Proto
			hop.Location = resp.Header.Get("Location")
			hop.ResponseHeaders = responseHeaders(resp.Header)
			if hop.TLSVersion == "" && resp.TLS != nil && resp.TLS.Version != 0 {
				hop.TLSVersion = tlsVersionName(resp.TLS.Version)
				hop.TLSServerName = resp.TLS.ServerName
			}
		}
		if err != nil {
			hop.Error = err.Error()
		}
		s.hops = append(s.hops, hop)
	}
	return resp, err
}

func (s *sendTrace) requestTrace() *model.RequestTrace {
	if len(s.hops) == 0 {
		return nil
	}
	proxy := ""
	for i := len(s.hops) - 1; i >= 0; i-- {
		if s.hops[i].Proxy != "" {
			proxy = s.hops[i].Proxy
			break
		}
	}
	return &model.RequestTrace{
		Proxy:           proxy,
		FollowRedirects: s.followRedirects,
		VerifyTLS:       s.verifyTLS,
		Hops:            append([]model.TraceHop(nil), s.hops...),
	}
}

func tlsVersionName(version uint16) string {
	switch version {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	default:
		return ""
	}
}

func summarizeRequestBody(body model.Body, contentLength int64) traceBodySummary {
	switch body.Mode {
	case "", model.BodyNone:
		return traceBodySummary{}
	case model.BodyJSON, model.BodyRaw:
		preview, cut := truncateUTF8(body.Text, traceBodyPreviewLimit)
		return traceBodySummary{mode: body.Mode, preview: preview, size: int64(len(body.Text)), cut: cut}
	case model.BodyURLEncoded:
		values := make(url.Values)
		for _, row := range body.URLEncoded {
			if !row.Disabled && row.Key != "" {
				values.Add(row.Key, row.Value)
			}
		}
		encoded := values.Encode()
		preview, cut := truncateUTF8(encoded, traceBodyPreviewLimit)
		return traceBodySummary{mode: body.Mode, preview: preview, size: int64(len(encoded)), cut: cut}
	case model.BodyFormData:
		var lines []string
		for _, field := range body.Form {
			if field.Disabled || field.Key == "" {
				continue
			}
			if field.File {
				lines = append(lines, field.Key+" = @"+filepath.Base(field.Value))
			} else {
				lines = append(lines, field.Key+" = "+field.Value)
			}
		}
		joined := strings.Join(lines, "\n")
		preview, cut := truncateUTF8(joined, traceBodyPreviewLimit)
		return traceBodySummary{mode: body.Mode, preview: preview, size: contentLength, cut: cut}
	case model.BodyBinary:
		name := filepath.Base(body.FilePath)
		if name == "." || name == "" {
			name = body.FilePath
		}
		return traceBodySummary{mode: body.Mode, preview: name, size: contentLength}
	default:
		return traceBodySummary{mode: body.Mode, size: contentLength}
	}
}

func truncateUTF8(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	end := limit
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end], true
}

func resolveHopProxy(base http.RoundTripper, options model.RequestOptions) func(*http.Request) string {
	rawProxy := strings.TrimSpace(options.ProxyURL)
	if strings.EqualFold(rawProxy, "direct") || strings.EqualFold(rawProxy, "none") {
		return func(*http.Request) string { return "" }
	}
	if rawProxy != "" {
		if parsed, err := url.Parse(rawProxy); err == nil {
			redacted := parsed.Redacted()
			return func(req *http.Request) string {
				if req == nil || req.URL == nil {
					return redacted
				}
				port := req.URL.Port()
				if port == "" {
					switch strings.ToLower(req.URL.Scheme) {
					case "https":
						port = "443"
					case "http":
						port = "80"
					}
				}
				if shouldBypassProxy(req.URL.Hostname(), port, options.NoProxy) {
					return ""
				}
				return redacted
			}
		}
	}
	if tr, ok := base.(*http.Transport); ok && tr.Proxy != nil {
		return func(req *http.Request) string {
			if req == nil {
				return ""
			}
			u, err := tr.Proxy(req)
			if err != nil || u == nil {
				return ""
			}
			return u.Redacted()
		}
	}
	return nil
}

func (s *sendTrace) timeline(downloadStart, end time.Time) []model.Phase {
	h := s.last
	h.mu.Lock()
	intervals := []interval{h.dns, h.connect, h.tls, h.send, h.wait,
		{model.PhaseDownload, downloadStart, end}}
	h.mu.Unlock()
	sort.SliceStable(intervals, func(i, j int) bool { return intervals[i].start.Before(intervals[j].start) })
	var phases []model.Phase
	previousEnd := time.Duration(0)
	duration := end.Sub(s.start)
	for _, p := range intervals {
		if p.start.IsZero() || p.end.IsZero() {
			continue
		}
		// DNS/dials can overlap, and an early response can arrive before the
		// upload finishes. Attribute overlapping time once, in start order.
		phaseStart := min(duration, max(previousEnd, p.start.Sub(s.start)))
		phaseEnd := min(duration, max(phaseStart, p.end.Sub(s.start)))
		phases = append(phases, model.Phase{Kind: p.kind, Start: phaseStart, Duration: phaseEnd - phaseStart})
		previousEnd = phaseEnd
	}
	return phases
}
