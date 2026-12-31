// Package model holds the plain data types Reva stores on disk and passes
// between services and the UI. It has no behavior beyond small helpers and
// imports nothing outside the standard library.
//
// Every type serializes to indented JSON with stable field names so that a
// data directory can be kept in Git.
package model

import (
	"strings"
	"time"
)

// SchemaVersion is written into every file Reva persists.
const SchemaVersion = 1

// Method identifies an HTTP method or a dedicated request protocol.
type Method string

const (
	MethodGet     Method = "GET"
	MethodPost    Method = "POST"
	MethodPut     Method = "PUT"
	MethodPatch   Method = "PATCH"
	MethodDelete  Method = "DELETE"
	MethodHead    Method = "HEAD"
	MethodOptions Method = "OPTIONS"
	MethodGRPC    Method = "GRPC"
)

// Methods lists the methods offered in the method picker, in display order.
var Methods = []Method{MethodGet, MethodPost, MethodPut, MethodPatch, MethodDelete, MethodHead, MethodOptions}

// KV is one row of a key/value table (query params, headers, url-encoded
// form fields, variables). Disabled rows are kept but not sent.
type KV struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	// Description is the user's note for the row; it is never sent.
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

// BodyMode selects how Request.Body is encoded.
type BodyMode string

const (
	BodyNone       BodyMode = "none"
	BodyJSON       BodyMode = "json"
	BodyRaw        BodyMode = "raw"
	BodyFormData   BodyMode = "form-data"
	BodyURLEncoded BodyMode = "urlencoded"
	BodyBinary     BodyMode = "binary"
)

// BodyModes lists the body modes in display order.
var BodyModes = []BodyMode{BodyNone, BodyJSON, BodyRaw, BodyFormData, BodyURLEncoded, BodyBinary}

// FormField is one multipart/form-data part. When File is true, Value is a
// path on the local disk whose contents are sent as the part.
type FormField struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	File     bool   `json:"file,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// Body is a request body. Only the fields that belong to Mode are used.
type Body struct {
	Mode BodyMode `json:"mode"`
	// Text is the body for BodyJSON and BodyRaw.
	Text string `json:"text,omitempty"`
	// ContentType overrides the Content-Type sent for BodyRaw (default text/plain).
	ContentType string      `json:"contentType,omitempty"`
	Form        []FormField `json:"form,omitempty"`
	URLEncoded  []KV        `json:"urlencoded,omitempty"`
	// FilePath is the file sent for BodyBinary.
	FilePath string `json:"filePath,omitempty"`
}

// AuthType selects Request.Auth's scheme.
type AuthType string

const (
	AuthInherit AuthType = "inherit"
	AuthNone    AuthType = "none"
	AuthBearer  AuthType = "bearer"
	AuthBasic   AuthType = "basic"
	AuthAPIKey  AuthType = "apikey"
)

// AuthTypes lists the auth schemes in display order.
var AuthTypes = []AuthType{AuthNone, AuthBearer, AuthBasic, AuthAPIKey}

// APIKeyIn says where an API key is placed.
type APIKeyIn string

const (
	APIKeyInHeader APIKeyIn = "header"
	APIKeyInQuery  APIKeyIn = "query"
)

// Auth is a request's authentication. Only the fields that belong to Type are used.
type Auth struct {
	Type     AuthType `json:"type"`
	Token    string   `json:"token,omitempty"`    // bearer
	Username string   `json:"username,omitempty"` // basic
	Password string   `json:"password,omitempty"` // basic
	Key      string   `json:"key,omitempty"`      // apikey name
	Value    string   `json:"value,omitempty"`    // apikey value
	In       APIKeyIn `json:"in,omitempty"`       // apikey placement
}

// Request is everything needed to send one HTTP request. Any string field
// may still contain {{variables}}; they are resolved before sending.
type Request struct {
	// ModuleID is ignored: a request belongs to the module whose folder holds it.
	// It is kept so data written by earlier versions still loads.
	ModuleID string `json:"moduleId,omitempty"` // empty inherits, "default" selects the root
	ID       string `json:"id"`
	Name     string `json:"name"`
	Method   Method `json:"method"`
	URL      string `json:"url"`
	Params   []KV   `json:"params,omitempty"`
	Headers  []KV   `json:"headers,omitempty"`
	Body     Body   `json:"body"`
	Auth     Auth   `json:"auth"`
	// PreScript and TestScript are legacy single-script mirrors. New data uses
	// the ordered lists below, while the mirrors keep older readers compatible.
	PreScript   string   `json:"preScript,omitempty"`
	TestScript  string   `json:"testScript,omitempty"`
	PreScripts  []Script `json:"preScripts,omitempty"`
	TestScripts []Script `json:"testScripts,omitempty"`
	// Options are this request's transport settings.
	Options RequestOptions `json:"options,omitzero"`
}

// Toggle is a per-request on/off override of a global setting.
type Toggle string

const (
	ToggleInherit Toggle = ""    // use the global setting
	ToggleOn      Toggle = "on"  // force on
	ToggleOff     Toggle = "off" // force off
)

// NoTimeout disables the request timeout in Settings.RequestTimeoutSec and
// RequestOptions.TimeoutMs. Zero continues to mean unset/inherit.
const NoTimeout = -1

// RequestOptions are a request's transport settings. Zero values inherit the
// global Settings. The GUI resolves them (Resolve) before handing the request
// to the RequestService, which then always sees TimeoutMs > 0 (or NoTimeout)
// and explicit toggles; a zero value reaching the service means the safe default.
type RequestOptions struct {
	// TimeoutMs bounds the whole send; 0 inherits Settings.RequestTimeoutSec,
	// and NoTimeout disables the timeout.
	TimeoutMs       int    `json:"timeoutMs,omitempty"`
	FollowRedirects Toggle `json:"followRedirects,omitempty"`
	VerifyTLS       Toggle `json:"verifyTls,omitempty"`
	// ProxyURL overrides Settings.ProxyURL; empty inherits, "direct"/"none" bypasses proxy.
	ProxyURL string `json:"proxyUrl,omitempty"`
	// NoProxy overrides Settings.NoProxy when ProxyURL is set or non-empty.
	NoProxy string `json:"noProxy,omitempty"`
}

// Resolve returns o with every inherited value replaced by the one s gives.
func (o RequestOptions) Resolve(s Settings) RequestOptions {
	if o.TimeoutMs == 0 {
		switch {
		case s.RequestTimeoutSec == NoTimeout:
			o.TimeoutMs = NoTimeout
		case s.RequestTimeoutSec > 0:
			o.TimeoutMs = s.RequestTimeoutSec * 1000
		default:
			o.TimeoutMs = 60 * 1000
		}
	} else if o.TimeoutMs < 0 {
		o.TimeoutMs = NoTimeout
	}
	if o.FollowRedirects == ToggleInherit {
		o.FollowRedirects = ToggleOn
		if s.NoFollowRedirects {
			o.FollowRedirects = ToggleOff
		}
	}
	if o.VerifyTLS == ToggleInherit {
		o.VerifyTLS = ToggleOn
		if s.InsecureTLS {
			o.VerifyTLS = ToggleOff
		}
	}
	proxy := strings.TrimSpace(o.ProxyURL)
	if proxy == "" {
		o.ProxyURL = strings.TrimSpace(s.ProxyURL)
		if strings.TrimSpace(o.NoProxy) == "" {
			o.NoProxy = strings.TrimSpace(s.NoProxy)
		}
	} else if strings.EqualFold(proxy, "direct") || strings.EqualFold(proxy, "none") {
		o.ProxyURL = "direct"
	} else {
		o.ProxyURL = proxy
	}
	return o
}

// NewRequest returns an empty GET request with the given id.
func NewRequest(id string) Request {
	return Request{ID: id, Method: MethodGet, Body: Body{Mode: BodyNone}, Auth: Auth{Type: AuthNone}}
}

// Clone returns a deep copy of r, so that editing the copy's slices does not
// change r.
func (r Request) Clone() Request {
	r.Params = append([]KV(nil), r.Params...)
	r.Headers = append([]KV(nil), r.Headers...)
	r.Body.Form = append([]FormField(nil), r.Body.Form...)
	r.Body.URLEncoded = append([]KV(nil), r.Body.URLEncoded...)
	r.PreScripts = append([]Script(nil), r.PreScripts...)
	r.TestScripts = append([]Script(nil), r.TestScripts...)
	return r
}

// Response is the result of sending a Request.
type Response struct {
	StatusCode int    `json:"statusCode"`
	Status     string `json:"status"` // e.g. "200 OK"
	Proto      string `json:"proto"`
	Headers    []KV   `json:"headers"`
	Body       []byte `json:"body"`
	// Size is the number of body bytes received, which may exceed len(Body)
	// when Truncated is true.
	Size      int64         `json:"size"`
	Truncated bool          `json:"truncated,omitempty"`
	Duration  time.Duration `json:"duration"`
	// URL is the final URL after variable substitution and redirects.
	URL string `json:"url"`
	// Cookies are the Set-Cookie values the response carried, parsed.
	Cookies []Cookie `json:"cookies,omitempty"`
	// Timeline is how Duration was spent, in order. Phases the transport
	// skipped (a reused connection has no DNS, connect or TLS) are absent.
	Timeline []Phase `json:"timeline,omitempty"`
	// Redirects are redacted diagnostics for this send, held only in memory.
	Redirects []RedirectHop `json:"-"`
	// Trace holds in-memory wire-level diagnostics for every hop of this send.
	// Never persisted to history, examples, or CLI reports.
	Trace *RequestTrace `json:"-"`
}

// RequestTrace records the complete in-memory request/response chain for a
// single send, including variable-expanded wire URLs, headers, connection
// metadata, and every redirect hop. It is never serialized to disk.
type RequestTrace struct {
	Proxy           string     // resolved proxy URL (redacted credentials) or "" for direct
	FollowRedirects bool       // whether redirects were enabled for this send
	VerifyTLS       bool       // whether TLS verification was enabled
	Hops            []TraceHop // chronological wire hops attempted
}

// TraceHop records one HTTP round trip within a RequestTrace.
type TraceHop struct {
	Method          Method
	URL             string
	Host            string
	Proto           string
	Proxy           string
	RemoteAddr      string
	DNSAddrs        []string
	TLSVersion      string
	TLSServerName   string
	ReusedConn      bool
	RequestHeaders  []KV
	RequestBodyMode BodyMode
	RequestBody     string // bounded UTF-8 preview or summary for display
	RequestBodySize int64
	RequestBodyCut  bool
	StatusCode      int
	Status          string
	Location        string
	ResponseHeaders []KV
	Duration        time.Duration
	Error           string
}

// RedirectReason describes the observed outcome of a redirect response.
type RedirectReason string

const (
	RedirectFollowed        RedirectReason = "followed"
	RedirectDisabled        RedirectReason = "disabled"
	RedirectLimit           RedirectReason = "limit"
	RedirectPolicy          RedirectReason = "policy"
	RedirectMissingTarget   RedirectReason = "missing_target"
	RedirectMalformedTarget RedirectReason = "malformed_target"
	RedirectNotSent         RedirectReason = "not_sent"
	RedirectTransportError  RedirectReason = "transport_error"
)

// RedirectHop describes a received redirect response. Target is a redacted
// origin. NextMethod is the candidate method, updated by the actual transport
// attempt if made. Followed means a response was received on the next hop.
type RedirectHop struct {
	Method, NextMethod Method
	StatusCode         int
	Target             string
	Duration           time.Duration
	Followed           bool
	Reason             RedirectReason
	AuthRemoved        bool
}

// Cookie is one Set-Cookie of a response.
type Cookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain,omitempty"`
	Path     string    `json:"path,omitempty"`
	Expires  time.Time `json:"expires,omitzero"`
	MaxAge   int       `json:"maxAge,omitempty"`
	HTTPOnly bool      `json:"httpOnly,omitempty"`
	Secure   bool      `json:"secure,omitempty"`
	SameSite string    `json:"sameSite,omitempty"`
	HostOnly bool      `json:"hostOnly,omitempty"`
}

// PhaseKind names a step of sending a request.
type PhaseKind string

const (
	PhaseDNS      PhaseKind = "dns"      // name lookup
	PhaseConnect  PhaseKind = "connect"  // TCP connect
	PhaseTLS      PhaseKind = "tls"      // TLS handshake
	PhaseSend     PhaseKind = "send"     // writing the request
	PhaseWait     PhaseKind = "wait"     // waiting for the first response byte
	PhaseDownload PhaseKind = "download" // reading the body
)

// Phase is how long one step of a send took, and when it started relative
// to the start of the send.
type Phase struct {
	Kind     PhaseKind     `json:"kind"`
	Start    time.Duration `json:"start"`
	Duration time.Duration `json:"duration"`
}

// Header returns the first value of the named response header, case-insensitively.
func (r *Response) Header(name string) string {
	for _, h := range r.Headers {
		if strings.EqualFold(h.Key, name) {
			return h.Value
		}
	}
	return ""
}

// HistoryEntry records one sent request.
type HistoryEntry struct {
	ID         string        `json:"id"`
	At         time.Time     `json:"at"`
	Request    Request       `json:"request"`
	StatusCode int           `json:"statusCode,omitempty"`
	Duration   time.Duration `json:"duration,omitempty"`
	Error      string        `json:"error,omitempty"`
}

// ItemType distinguishes collection folders from requests.
type ItemType string

const (
	ItemFolder  ItemType = "folder"
	ItemRequest ItemType = "request"
)

// Item is a node in a collection: a folder holding more items, or a request.
type Item struct {
	Scenarios []Scenario        `json:"scenarios,omitempty"`
	Examples  []ResponseExample `json:"examples,omitempty"`
	ModuleID  string            `json:"moduleId,omitempty"` // stable across collection import, root folders only
	Type      ItemType          `json:"type"`
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	// Auth is used only by folders. Request items use Request.Auth.
	Auth    Auth     `json:"auth,omitzero"`
	Request *Request `json:"request,omitempty"`
	Items   []Item   `json:"items,omitempty"`
}

// Collection is a named tree of folders and requests, stored as one file.
type Collection struct {
	Version          int                         `json:"version"`
	ID               string                      `json:"id"`
	Name             string                      `json:"name"`
	Auth             Auth                        `json:"auth,omitzero"`
	Items            []Item                      `json:"items"`
	Variables        []KV                        `json:"variables,omitempty"`
	EnvironmentScope *CollectionEnvironmentScope `json:"environmentScope,omitempty"`
	// PreScript and TestScript are legacy collection-level mirrors. New data
	// uses the ordered lists below.
	PreScript   string   `json:"preScript,omitempty"`
	TestScript  string   `json:"testScript,omitempty"`
	PreScripts  []Script `json:"preScripts,omitempty"`
	TestScripts []Script `json:"testScripts,omitempty"`
}

// Environment is a named set of variables substituted into {{name}} placeholders.
type Environment struct {
	Version   int    `json:"version"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Variables []KV   `json:"variables"`
}

// RailHidden controls optional navigation rail icon visibility relative to defaults.
// Core optional items (Environments, History, MockServer, Toolbox) are visible by default and hidden when true.
// Load testing is hidden by default until ShowLoadTest is enabled.
// The zero value is the default rail layout.
type RailHidden struct {
	Environments bool `json:"environments,omitempty"`
	History      bool `json:"history,omitempty"`
	MockServer   bool `json:"mockServer,omitempty"`
	Toolbox      bool `json:"toolbox,omitempty"`
	Collections  bool `json:"collections,omitempty"`
	ShowLoadTest bool `json:"showLoadTest,omitempty"`
}

// AnyHidden reports whether any optional rail item differs from its default visibility.
func (r RailHidden) AnyHidden() bool {
	return r != (RailHidden{})
}

const (
	// WorkbenchLayoutHorizontal places the request editor and response viewer side by side (default).
	WorkbenchLayoutHorizontal = "horizontal"
	// WorkbenchLayoutVertical stacks the request editor above the response viewer.
	WorkbenchLayoutVertical = "vertical"
)

// NormalizedWorkbenchLayout returns WorkbenchLayoutVertical when value is
// "vertical" and WorkbenchLayoutHorizontal otherwise.
func NormalizedWorkbenchLayout(value string) string {
	if value == WorkbenchLayoutVertical {
		return WorkbenchLayoutVertical
	}
	return WorkbenchLayoutHorizontal
}

// Settings are the user's preferences.
type Settings struct {
	Version         int    `json:"version"`
	Theme           string `json:"theme"`                     // "light", "dark" or "system"
	LightTheme      string `json:"lightTheme,omitempty"`      // preferred light preset ID (see themes.Presets)
	DarkTheme       string `json:"darkTheme,omitempty"`       // preferred dark preset ID (see themes.Presets)
	FontSize        string `json:"fontSize,omitempty"`        // "small", "medium" or "large"
	WorkbenchLayout string `json:"workbenchLayout,omitempty"` // "horizontal" (default) or "vertical"
	Language        string `json:"language"`                  // "zh" or "en"
	ActiveEnvID     string `json:"activeEnvId,omitempty"`
	HistoryLimit    int    `json:"historyLimit"`

	Shortcuts ShortcutSettings `json:"shortcuts,omitzero"`

	// RequestTimeoutSec is the default send timeout; 0 means 60, NoTimeout disables it.
	RequestTimeoutSec int `json:"requestTimeoutSec,omitempty"`
	// The zero value keeps module routing enabled for existing settings files.
	DisableModuleURLs bool `json:"disableModuleUrls,omitempty"`

	// NoFollowRedirects and InsecureTLS are the global transport defaults;
	// their zero values are the safe ones (follow redirects, verify TLS).
	NoFollowRedirects bool `json:"noFollowRedirects,omitempty"`
	InsecureTLS       bool `json:"insecureTls,omitempty"`
	// StripJSONComments removes // comments from JSON request bodies before
	// pre-request scripts run. The transport still strips comments before send.
	StripJSONComments bool `json:"stripJsonComments,omitempty"`
	// ProxyURL is the global HTTP/HTTPS/SOCKS5 proxy URL; NoProxy is a comma-separated bypass list.
	ProxyURL string `json:"proxyUrl,omitempty"`
	NoProxy  string `json:"noProxy,omitempty"`
	// PersistScriptVars is kept for backwards compatibility with older settings
	// files; script variable persistence is now enabled by default unless
	// DisablePersistScriptVars is true.
	PersistScriptVars        bool `json:"persistScriptVars,omitempty"`
	DisablePersistScriptVars bool `json:"disablePersistScriptVars,omitempty"`
	// PersistentCookies enables the persistent domain cookie jar across sends.
	PersistentCookies bool `json:"persistentCookies,omitempty"`
	// HiddenRail hides optional icons from the left navigation rail.
	HiddenRail RailHidden `json:"hiddenRail,omitzero"`
	// SingleClickFolders makes one click toggle a sidebar folder.
	SingleClickFolders bool `json:"singleClickFolders,omitempty"`
	// DisableAutoUpdate stops Reva from automatically opening the update
	// dialog when a newer release is found on startup; instead, a download
	// button appears in the rail when an update is available.
	DisableAutoUpdate bool `json:"disableAutoUpdate,omitempty"`
	// AllowMultipleInstances allows launching more than one Reva desktop
	// instance at a time; when false (the default), a second launch activates
	// the existing window and exits.
	AllowMultipleInstances bool `json:"allowMultipleInstances,omitempty"`
	// DisableCloseToTray makes closing the main window exit Reva immediately
	// instead of hiding the window to the system tray.
	DisableCloseToTray bool `json:"disableCloseToTray,omitempty"`

	CollectionWorkspaceInitialized bool   `json:"collectionWorkspaceInitialized,omitempty"`
	WorkspaceCollectionID          string `json:"workspaceCollectionId,omitempty"`
}

// ScriptVarPersistenceEnabled reports whether pm.environment.set and
// pm.globals.set should write back to the active environment / collection.
func (s Settings) ScriptVarPersistenceEnabled() bool {
	return !s.DisablePersistScriptVars
}

// DefaultSettings returns the settings used before the user changes any.
func DefaultSettings() Settings {
	return Settings{Version: SchemaVersion, Theme: "light", Language: "zh", HistoryLimit: 200, RequestTimeoutSec: 60}
}
