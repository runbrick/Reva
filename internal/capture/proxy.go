// Package capture implements a local explicit HTTP proxy server that records
// HTTP requests and responses into a bounded ring buffer and converts them into
// Reva model.Request values.
package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

const (
	// DefaultCapacity is the default bounded ring buffer size.
	DefaultCapacity = 500
	// MaxCapturedBody caps captured request/response bodies to avoid unbounded memory.
	MaxCapturedBody = 256 << 10
)

// Entry represents a single captured HTTP exchange or CONNECT tunnel.
type Entry struct {
	ID              string        `json:"id"`
	Timestamp       time.Time     `json:"timestamp"`
	Method          string        `json:"method"`
	URL             string        `json:"url"`
	Host            string        `json:"host"`
	RequestHeaders  []model.KV    `json:"requestHeaders,omitempty"`
	RequestBody     string        `json:"requestBody,omitempty"`
	StatusCode      int           `json:"statusCode"`
	Status          string        `json:"status,omitempty"`
	ResponseHeaders []model.KV    `json:"responseHeaders,omitempty"`
	ResponseBody    string        `json:"responseBody,omitempty"`
	Duration        time.Duration `json:"duration"`
	Tunnel          bool          `json:"tunnel,omitempty"`
	Error           string        `json:"error,omitempty"`
}

// ToRequest converts a captured HTTP exchange into a Reva model.Request.
func (e Entry) ToRequest() model.Request {
	req := model.NewRequest(storage.NewID())
	req.Name = fmt.Sprintf("%s %s", e.Method, e.Host)
	if e.Method != "" && e.Method != http.MethodConnect {
		req.Method = model.Method(e.Method)
	}
	req.URL = e.URL
	if e.Tunnel && !strings.HasPrefix(req.URL, "http://") && !strings.HasPrefix(req.URL, "https://") {
		req.URL = "https://" + e.Host
	}
	for _, h := range e.RequestHeaders {
		if strings.EqualFold(h.Key, "Proxy-Connection") || strings.EqualFold(h.Key, "Proxy-Authorization") {
			continue
		}
		req.Headers = append(req.Headers, h)
	}
	if e.RequestBody != "" {
		ct := headerValue(e.RequestHeaders, "Content-Type")
		if strings.Contains(strings.ToLower(ct), "json") {
			req.Body = model.Body{Mode: model.BodyJSON, Text: e.RequestBody}
		} else {
			req.Body = model.Body{Mode: model.BodyRaw, ContentType: ct, Text: e.RequestBody}
		}
	}
	return req
}

func headerValue(kvs []model.KV, key string) string {
	for _, kv := range kvs {
		if strings.EqualFold(kv.Key, key) {
			return kv.Value
		}
	}
	return ""
}

// RingBuffer is a thread-safe bounded buffer of captured traffic entries.
type RingBuffer struct {
	mu      sync.RWMutex
	cap     int
	entries []Entry
	version atomic.Uint64
}

// NewRingBuffer creates a bounded ring buffer with capacity cap (defaults to DefaultCapacity).
func NewRingBuffer(cap int) *RingBuffer {
	if cap <= 0 {
		cap = DefaultCapacity
	}
	return &RingBuffer{cap: cap}
}

// Add appends an entry, dropping the oldest when at capacity.
func (b *RingBuffer) Add(e Entry) {
	b.mu.Lock()
	if e.ID == "" {
		e.ID = storage.NewID()
	}
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	if len(b.entries) >= b.cap {
		copy(b.entries, b.entries[1:])
		b.entries[len(b.entries)-1] = e
	} else {
		b.entries = append(b.entries, e)
	}
	b.mu.Unlock()
	b.version.Add(1)
}

// Entries returns a copy of captured entries, newest first.
func (b *RingBuffer) Entries() []Entry {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]Entry, len(b.entries))
	for i := range b.entries {
		out[i] = b.entries[len(b.entries)-1-i]
	}
	return out
}

// Filter returns newest-first entries matching method (if non-empty) and substring query.
func (b *RingBuffer) Filter(query, method string) []Entry {
	all := b.Entries()
	q := strings.ToLower(strings.TrimSpace(query))
	m := strings.ToUpper(strings.TrimSpace(method))
	if q == "" && m == "" {
		return all
	}
	var out []Entry
	for _, e := range all {
		if m != "" && m != "ALL" && !strings.EqualFold(e.Method, m) {
			continue
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(e.URL), q) &&
				!strings.Contains(strings.ToLower(e.Host), q) &&
				!strings.Contains(strings.ToLower(e.Method), q) &&
				!strings.Contains(strings.ToLower(e.Status), q) {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// Clear empties the buffer.
func (b *RingBuffer) Clear() {
	b.mu.Lock()
	b.entries = nil
	b.mu.Unlock()
	b.version.Add(1)
}

// Version returns a monotonically increasing change counter.
func (b *RingBuffer) Version() uint64 {
	return b.version.Load()
}

// Proxy is a local explicit HTTP/HTTPS-CONNECT proxy server.
type Proxy struct {
	mu        sync.Mutex
	addr      string
	server    *http.Server
	listener  net.Listener
	buffer    *RingBuffer
	transport http.RoundTripper
	running   bool
}

// NewProxy constructs a Proxy backed by a bounded RingBuffer.
func NewProxy(capacity int) *Proxy {
	return &Proxy{
		buffer: NewRingBuffer(capacity),
		transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
}

// Buffer returns the underlying RingBuffer.
func (p *Proxy) Buffer() *RingBuffer {
	return p.buffer
}

// Addr returns the actual bound address when running, or empty when stopped.
func (p *Proxy) Addr() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.addr
}

// Running reports whether the proxy server is currently accepting connections.
func (p *Proxy) Running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// Start binds to listenAddr (e.g. "127.0.0.1:8888" or "127.0.0.1:0") and starts serving.
func (p *Proxy) Start(listenAddr string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running {
		return p.addr, nil
	}
	if listenAddr == "" {
		listenAddr = "127.0.0.1:8888"
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return "", err
	}
	srv := &http.Server{
		Handler:           p,
		ReadHeaderTimeout: 15 * time.Second,
	}
	p.listener = ln
	p.server = srv
	p.addr = ln.Addr().String()
	p.running = true

	go func() {
		_ = srv.Serve(ln)
	}()
	return p.addr, nil
}

// Stop shuts down the running proxy server.
func (p *Proxy) Stop(ctx context.Context) error {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return nil
	}
	srv := p.server
	p.running = false
	p.addr = ""
	p.server = nil
	p.listener = nil
	p.mu.Unlock()
	return srv.Shutdown(ctx)
}

// ServeHTTP handles explicit HTTP proxy requests and CONNECT tunnels.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleConnect(w, r)
		return
	}
	p.handleHTTP(w, r)
}

func (p *Proxy) handleHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	targetURL := r.URL.String()
	if !r.URL.IsAbs() {
		targetURL = "http://" + r.Host + r.URL.RequestURI()
	}

	var reqBodyBytes []byte
	var outBody io.Reader
	if r.Body != nil {
		defer r.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(r.Body, MaxCapturedBody+1))
		reqBodyBytes = raw
		if len(raw) > MaxCapturedBody {
			outBody = io.MultiReader(bytes.NewReader(raw), r.Body)
		} else {
			outBody = bytes.NewReader(raw)
		}
	}

	outReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, outBody)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		p.buffer.Add(Entry{
			Method:         r.Method,
			URL:            targetURL,
			Host:           r.Host,
			RequestHeaders: flattenHeaders(r.Header),
			RequestBody:    truncateBody(reqBodyBytes),
			Duration:       time.Since(start),
			Error:          err.Error(),
		})
		return
	}
	copyHeaders(outReq.Header, r.Header)
	stripHopByHopHeaders(outReq.Header)

	resp, err := p.transport.RoundTrip(outReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		p.buffer.Add(Entry{
			Method:         r.Method,
			URL:            targetURL,
			Host:           r.Host,
			RequestHeaders: flattenHeaders(r.Header),
			RequestBody:    truncateBody(reqBodyBytes),
			Duration:       time.Since(start),
			Error:          err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	respBodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, MaxCapturedBody+1))
	copyHeaders(w.Header(), resp.Header)
	stripHopByHopHeaders(w.Header())
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBodyBytes)
	if len(respBodyBytes) > MaxCapturedBody {
		_, _ = io.Copy(w, resp.Body)
	}

	entry := Entry{
		Method:          r.Method,
		URL:             targetURL,
		Host:            r.Host,
		RequestHeaders:  flattenHeaders(r.Header),
		RequestBody:     truncateBody(reqBodyBytes),
		StatusCode:      resp.StatusCode,
		Status:          resp.Status,
		ResponseHeaders: flattenHeaders(resp.Header),
		ResponseBody:    truncateBody(respBodyBytes),
		Duration:        time.Since(start),
	}
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		entry.Error = readErr.Error()
	}
	p.buffer.Add(entry)
}

func (p *Proxy) handleConnect(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	upstream, err := net.DialTimeout("tcp", r.Host, 10*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		p.buffer.Add(Entry{
			Method:   http.MethodConnect,
			URL:      "https://" + r.Host,
			Host:     r.Host,
			Tunnel:   true,
			Duration: time.Since(start),
			Error:    err.Error(),
		})
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		upstream.Close()
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	clientConn, bufRW, err := hj.Hijack()
	if err != nil {
		upstream.Close()
		return
	}
	_, _ = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	p.buffer.Add(Entry{
		Method:     http.MethodConnect,
		URL:        "https://" + r.Host,
		Host:       r.Host,
		StatusCode: http.StatusOK,
		Status:     "200 Connection Established",
		Tunnel:     true,
		Duration:   time.Since(start),
	})

	var clientReader io.Reader = clientConn
	if bufRW != nil && bufRW.Reader.Buffered() > 0 {
		clientReader = io.MultiReader(bufRW.Reader, clientConn)
	}
	type closeWriter interface{ CloseWrite() error }
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(upstream, clientReader)
		if cw, ok := upstream.(closeWriter); ok {
			_ = cw.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(clientConn, upstream)
		if cw, ok := clientConn.(closeWriter); ok {
			_ = cw.CloseWrite()
		}
	}()
	go func() {
		wg.Wait()
		_ = upstream.Close()
		_ = clientConn.Close()
	}()
}

func stripHopByHopHeaders(h http.Header) {
	for _, connVal := range h.Values("Connection") {
		for _, token := range strings.Split(connVal, ",") {
			if name := strings.TrimSpace(token); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range []string{
		"Connection",
		"Keep-Alive",
		"Proxy-Authenticate",
		"Proxy-Authorization",
		"Proxy-Connection",
		"Te",
		"Trailer",
		"Trailers",
		"Transfer-Encoding",
		"Upgrade",
	} {
		h.Del(name)
	}
}

func flattenHeaders(h http.Header) []model.KV {
	var keys []string
	for k := range h {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var out []model.KV
	for _, k := range keys {
		for _, v := range h[k] {
			out = append(out, model.KV{Key: k, Value: v})
		}
	}
	return out
}

func copyHeaders(dst, src http.Header) {
	for k, vals := range src {
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func truncateBody(b []byte) string {
	if len(b) > MaxCapturedBody {
		return string(b[:MaxCapturedBody]) + "\n... [truncated]"
	}
	return string(b)
}
