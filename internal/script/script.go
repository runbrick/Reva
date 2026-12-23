// Package script runs isolated, time-limited pre-request and response JavaScript.
package script

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dlclark/regexp2/v2"
	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
	"github.com/runbrick/reva/internal/cookies"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/responsejson"
	"github.com/runbrick/reva/internal/urlquery"
	"github.com/runbrick/reva/internal/vars"
)

// DefaultTimeout bounds scripts whose caller does not supply a positive timeout.
const DefaultTimeout = 2 * time.Second

// ErrTimeout is returned when execution exceeds its time budget.
var ErrTimeout = errors.New("script timed out")

// Result records one pm.test callback, including assertion or JavaScript errors.
type Result struct {
	Name   string
	Passed bool
	Error  string
}

// VarMutation records a pm.environment.set/unset or pm.globals.set/unset call
// for optional persistent write-back.
type VarMutation struct {
	Key   string
	Value string
	Unset bool
}

// RunOptions supplies extended context for Postman-compatible script APIs.
type RunOptions struct {
	Context        context.Context
	EventName      string
	Globals        []model.KV
	IterationData  []model.KV
	Iteration      int
	IterationCount int
	CookieJar      *cookies.Store
	ModuleDir      string
	SendRequest    SubRequestSender
}

// RunOutcome holds all outputs of a script execution.
type RunOutcome struct {
	Vars            []model.KV
	Globals         []model.KV
	Results         []Result
	Logs            []string
	Captures        []model.KV
	EnvMutations    []VarMutation
	GlobalMutations []VarMutation
	Err             error
}

//go:embed api.js
var apiSource string

//go:embed moment.js
var momentSource string

func init() {
	// Goja's native regexp fallback cannot be interrupted by the VM.
	regexp2.DefaultMatchTimeout = DefaultTimeout
}

var apiProgram = func() *goja.Program {
	program, err := goja.Compile("reva-api.js", momentSource+"\n"+apiSource, false)
	if err != nil {
		panic(err)
	}
	return program
}()

type runner struct {
	vm              *goja.Runtime
	vars            []model.KV
	globals         []model.KV
	iterationData   []model.KV
	logs            []string
	results         []Result
	captures        []model.KV
	envMutations    []VarMutation
	globalMutations []VarMutation
	subReqCount     int
	ctx             context.Context
	deadline        time.Time
}

// RunPre executes src and writes request mutations back immediately. Variables
// are copied; changes apply to this send without modifying the caller's scopes.
func RunPre(src string, req *model.Request, values []model.KV, timeout time.Duration) (newVars []model.KV, logs []string, err error) {
	out := RunPreWithOptions(src, req, values, timeout, RunOptions{EventName: "prerequest"})
	return out.Vars, out.Logs, out.Err
}

// RunPreWithOptions executes a pre-request script with extended pm.* APIs.
func RunPreWithOptions(src string, req *model.Request, values []model.KV, timeout time.Duration, opts RunOptions) RunOutcome {
	if req == nil {
		return RunOutcome{Vars: append([]model.KV(nil), values...), Globals: append([]model.KV(nil), opts.Globals...), Err: errors.New("script request is nil")}
	}
	if opts.EventName == "" {
		opts.EventName = "prerequest"
	}
	r := newRunner(req, nil, values, opts)
	err := r.run(src, timeout)
	return RunOutcome{
		Vars:            r.vars,
		Globals:         r.globals,
		Results:         r.results,
		Logs:            r.logs,
		Captures:        r.captures,
		EnvMutations:    r.envMutations,
		GlobalMutations: r.globalMutations,
		Err:             err,
	}
}

// RunTests executes src against a request snapshot and response. Failed tests
// are results; syntax errors, uncaught exceptions and timeouts also return err.
func RunTests(src string, req model.Request, resp model.Response, values []model.KV, timeout time.Duration) (results []Result, logs []string, err error) {
	results, logs, _, err = RunTestsWithCaptures(src, req, resp, values, timeout)
	return results, logs, err
}

func RunTestsWithCaptures(src string, req model.Request, resp model.Response, values []model.KV, timeout time.Duration) (results []Result, logs []string, captures []model.KV, err error) {
	out := RunTestsWithOptions(src, req, resp, values, timeout, RunOptions{EventName: "test"})
	return out.Results, out.Logs, out.Captures, out.Err
}

// RunTestsWithOptions executes a response test script with extended pm.* APIs.
func RunTestsWithOptions(src string, req model.Request, resp model.Response, values []model.KV, timeout time.Duration, opts RunOptions) RunOutcome {
	req = req.Clone()
	if opts.EventName == "" {
		opts.EventName = "test"
	}
	r := newRunner(&req, &resp, values, opts)
	err := r.run(src, timeout)
	return RunOutcome{
		Vars:            r.vars,
		Globals:         r.globals,
		Results:         r.results,
		Logs:            r.logs,
		Captures:        r.captures,
		EnvMutations:    r.envMutations,
		GlobalMutations: r.globalMutations,
		Err:             err,
	}
}

func newRunner(req *model.Request, resp *model.Response, values []model.KV, opts RunOptions) *runner {
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	r := &runner{
		vm:            goja.New(),
		vars:          append([]model.KV(nil), values...),
		globals:       append([]model.KV(nil), opts.Globals...),
		iterationData: append([]model.KV(nil), opts.IterationData...),
		ctx:           ctx,
	}
	// Source map references in pasted code must not read local files.
	r.vm.SetParserOptions(parser.WithDisableSourceMaps)
	r.vm.SetMaxCallStackSize(1024)
	errorConstructor := r.vm.Get("Error")
	scriptError := func(name string, cause error) *goja.Object {
		obj, err := r.vm.New(errorConstructor, r.vm.ToValue(cause.Error()))
		if err != nil {
			panic(err)
		}
		if err := obj.Set("name", name); err != nil {
			panic(err)
		}
		return obj
	}
	sender := opts.SendRequest
	if sender == nil {
		sender = defaultSubRequestSend
	}
	jar := opts.CookieJar
	if jar == nil {
		jar = cookies.NewMemory()
	}

	paramsSeeded := false
	syncURLFromParams := func() {
		base, _, fragment := splitURLParts(req.URL)
		var parts []string
		for _, p := range req.Params {
			if !p.Disabled && p.Key != "" {
				parts = append(parts, encodeQueryPartPreservingVars(p.Key)+"="+encodeQueryPartPreservingVars(p.Value))
			}
		}
		if len(parts) > 0 {
			req.URL = base + "?" + strings.Join(parts, "&") + fragment
		} else {
			req.URL = base + fragment
		}
	}

	ensureParamsSeeded := func() {
		if paramsSeeded {
			return
		}
		paramsSeeded = true
		_, rawQuery, _ := splitURLParts(req.URL)
		if rawQuery == "" {
			return
		}
		type pair struct{ key, value string }
		existing := make(map[pair]int)
		for _, p := range req.Params {
			if !p.Disabled {
				existing[pair{p.Key, p.Value}]++
			}
		}
		var seeded []model.KV
		for _, seg := range strings.Split(rawQuery, "&") {
			if seg == "" {
				continue
			}
			kRaw, vRaw, _ := strings.Cut(seg, "=")
			k, errK := url.QueryUnescape(kRaw)
			if errK != nil {
				k = kRaw
			}
			v, errV := url.QueryUnescape(vRaw)
			if errV != nil {
				v = vRaw
			}
			if existing[pair{k, v}] > 0 {
				existing[pair{k, v}]--
				continue
			}
			seeded = append(seeded, model.KV{Key: k, Value: v})
		}
		if len(seeded) > 0 {
			req.Params = append(seeded, req.Params...)
		}
	}

	host := map[string]any{
		"url": func() string { return req.URL },
		"setURL": func(v string) {
			req.URL = v
			paramsSeeded = false
		},
		"method":    func() string { return string(req.Method) },
		"setMethod": func(v string) { req.Method = model.Method(v) },
		"addHeader": func(key, value string) {
			req.Headers = append(req.Headers, model.KV{Key: key, Value: value})
		},
		"getRequestHeader": func(key string) goja.Value {
			for _, h := range req.Headers {
				if !h.Disabled && strings.EqualFold(h.Key, key) {
					return r.vm.ToValue(h.Value)
				}
			}
			return goja.Undefined()
		},
		"requestHeaders": func() []map[string]string { return enabledHeaders(req.Headers) },
		"removeHeader": func(key string) {
			out := req.Headers[:0]
			for _, h := range req.Headers {
				if !strings.EqualFold(h.Key, key) {
					out = append(out, h)
				}
			}
			req.Headers = out
		},
		"upsertHeader": func(key, value string) {
			out := req.Headers[:0]
			found := false
			for _, h := range req.Headers {
				if strings.EqualFold(h.Key, key) {
					if found {
						continue
					}
					h = model.KV{Key: key, Value: value}
					found = true
				}
				out = append(out, h)
			}
			if !found {
				out = append(out, model.KV{Key: key, Value: value})
			}
			req.Headers = out
		},
		// Query param mutations
		"addQuery": func(key, value string) {
			ensureParamsSeeded()
			req.Params = append(req.Params, model.KV{Key: key, Value: value})
			syncURLFromParams()
		},
		"upsertQuery": func(key, value string) {
			ensureParamsSeeded()
			out := req.Params[:0]
			found := false
			for _, p := range req.Params {
				if p.Key == key {
					if found {
						continue
					}
					p = model.KV{Key: key, Value: value}
					found = true
				}
				out = append(out, p)
			}
			if !found {
				out = append(out, model.KV{Key: key, Value: value})
			}
			req.Params = out
			syncURLFromParams()
		},
		"removeQuery": func(key string) {
			ensureParamsSeeded()
			out := req.Params[:0]
			for _, p := range req.Params {
				if p.Key != key {
					out = append(out, p)
				}
			}
			req.Params = out
			syncURLFromParams()
		},
		"getQuery": func(key string) goja.Value {
			ensureParamsSeeded()
			for _, p := range req.Params {
				if !p.Disabled && p.Key == key {
					return r.vm.ToValue(p.Value)
				}
			}
			return goja.Undefined()
		},
		"allQuery": func() []map[string]any {
			ensureParamsSeeded()
			out := make([]map[string]any, 0, len(req.Params))
			for _, p := range req.Params {
				if !p.Disabled {
					out = append(out, map[string]any{"key": p.Key, "value": p.Value})
				}
			}
			return out
		},
		// Body read/write mutations
		"bodyMode": func() string { return string(req.Body.Mode) },
		"setBodyMode": func(mode string) {
			switch strings.ToLower(strings.TrimSpace(mode)) {
			case "raw":
				req.Body.Mode = model.BodyRaw
			case "json":
				req.Body.Mode = model.BodyJSON
			case "urlencoded":
				req.Body.Mode = model.BodyURLEncoded
			case "formdata", "form-data":
				req.Body.Mode = model.BodyFormData
			case "binary":
				req.Body.Mode = model.BodyBinary
			default:
				req.Body.Mode = model.BodyNone
			}
		},
		"bodyRaw": func() string { return req.Body.Text },
		"setBodyRaw": func(text string) {
			if req.Body.Mode != model.BodyRaw && req.Body.Mode != model.BodyJSON {
				req.Body.Mode = model.BodyRaw
			}
			req.Body.Text = text
		},
		"bodyURLEncoded": func() []map[string]any {
			out := make([]map[string]any, 0, len(req.Body.URLEncoded))
			for _, kv := range req.Body.URLEncoded {
				if !kv.Disabled {
					out = append(out, map[string]any{"key": kv.Key, "value": kv.Value})
				}
			}
			return out
		},
		"setBodyURLEncoded": func(call goja.FunctionCall) goja.Value {
			rows := r.extractKVSlice(call.Argument(0))
			req.Body.Mode = model.BodyURLEncoded
			req.Body.URLEncoded = rows
			return goja.Undefined()
		},
		"bodyFormData": func() []map[string]any {
			out := make([]map[string]any, 0, len(req.Body.Form))
			for _, f := range req.Body.Form {
				if !f.Disabled {
					out = append(out, map[string]any{"key": f.Key, "value": f.Value})
				}
			}
			return out
		},
		"setBodyFormData": func(call goja.FunctionCall) goja.Value {
			rows := r.extractKVSlice(call.Argument(0))
			req.Body.Mode = model.BodyFormData
			form := make([]model.FormField, 0, len(rows))
			for _, kv := range rows {
				form = append(form, model.FormField{Key: kv.Key, Value: kv.Value, Disabled: kv.Disabled})
			}
			req.Body.Form = form
			return goja.Undefined()
		},
		// Variables, Environment, Globals, IterationData
		"getEnvVar": func(key string) goja.Value {
			if value, ok := vars.Lookup(r.vars, key); ok {
				return r.vm.ToValue(value)
			}
			return goja.Undefined()
		},
		"getVar": func(key string) goja.Value {
			if value, ok := vars.Lookup(r.vars, key); ok {
				return r.vm.ToValue(value)
			}
			if value, ok := vars.Lookup(r.iterationData, key); ok {
				return r.vm.ToValue(value)
			}
			if value, ok := vars.Lookup(r.globals, key); ok {
				return r.vm.ToValue(value)
			}
			return goja.Undefined()
		},
		"setVar": func(key, value string) {
			r.setKV(&r.vars, key, value)
		},
		"unsetVar": func(key string) {
			r.unsetKV(&r.vars, key)
		},
		"setEnvVar": func(key, value string) {
			r.setKV(&r.vars, key, value)
			r.recordMutation(&r.envMutations, VarMutation{Key: key, Value: value})
		},
		"unsetEnvVar": func(key string) {
			r.unsetKV(&r.vars, key)
			r.recordMutation(&r.envMutations, VarMutation{Key: key, Unset: true})
		},
		"varsObject": func() map[string]string {
			return kvToMap(r.vars)
		},
		"getGlobal": func(key string) goja.Value {
			if value, ok := vars.Lookup(r.globals, key); ok {
				return r.vm.ToValue(value)
			}
			return goja.Undefined()
		},
		"setGlobal": func(key, value string) {
			r.setKV(&r.globals, key, value)
			r.recordMutation(&r.globalMutations, VarMutation{Key: key, Value: value})
		},
		"unsetGlobal": func(key string) {
			r.unsetKV(&r.globals, key)
			r.recordMutation(&r.globalMutations, VarMutation{Key: key, Unset: true})
		},
		"globalsObject": func() map[string]string {
			return kvToMap(r.globals)
		},
		"getIterationData": func(key string) goja.Value {
			if value, ok := vars.Lookup(r.iterationData, key); ok {
				return r.vm.ToValue(value)
			}
			return goja.Undefined()
		},
		"iterationDataObject": func() map[string]string {
			return kvToMap(r.iterationData)
		},
		"replaceIn": func(template string) string {
			return vars.Expand(template, r.effectiveVars())
		},
		// Info & Utility helpers
		"info": map[string]any{
			"eventName":      opts.EventName,
			"requestName":    req.Name,
			"requestId":      req.ID,
			"iteration":      opts.Iteration,
			"iterationCount": opts.IterationCount,
		},
		"uuid":      func() string { return vars.NewUUID() },
		"timestamp": func() int64 { return time.Now().Unix() },
		// Cookies & Jar
		"cookieGet": func(name string) goja.Value {
			if resp != nil {
				for _, c := range resp.Cookies {
					if c.Name == name {
						return r.vm.ToValue(c.Value)
					}
				}
			}
			return goja.Undefined()
		},
		"cookiesObject": func() map[string]string {
			out := make(map[string]string)
			if resp != nil {
				for _, c := range resp.Cookies {
					out[c.Name] = c.Value
				}
			}
			return out
		},
		"jarGet": func(rawURL, name string) map[string]any {
			u, err := parseJarURL(rawURL)
			if err != nil {
				return map[string]any{"err": err.Error()}
			}
			for _, c := range jar.Cookies(u) {
				if c.Name == name {
					return map[string]any{"value": c.Value}
				}
			}
			return map[string]any{}
		},
		"jarGetAll": func(rawURL string) map[string]any {
			u, err := parseJarURL(rawURL)
			if err != nil {
				return map[string]any{"err": err.Error()}
			}
			list := jar.Cookies(u)
			out := make([]map[string]any, 0, len(list))
			for _, c := range list {
				out = append(out, map[string]any{"name": c.Name, "value": c.Value})
			}
			return map[string]any{"cookies": out}
		},
		"jarSet": func(rawURL, name, value string) string {
			u, err := parseJarURL(rawURL)
			if err != nil {
				return err.Error()
			}
			jar.SetCookies(u, []*http.Cookie{{Name: name, Value: value, Path: "/"}})
			return ""
		},
		"jarUnset": func(rawURL, name string) string {
			u, err := parseJarURL(rawURL)
			if err != nil {
				return err.Error()
			}
			if err := jar.DeleteForURL(u, name); err != nil {
				return err.Error()
			}
			return ""
		},
		"jarClear": func(rawURL string) string {
			u, err := parseJarURL(rawURL)
			if err != nil {
				return err.Error()
			}
			if err := jar.ClearForURL(u); err != nil {
				return err.Error()
			}
			return ""
		},
		// Bounded pm.sendRequest
		"sendRequest": func(call goja.FunctionCall) goja.Value {
			return r.vm.ToValue(r.execSubRequest(call.Argument(0), sender))
		},
		// CryptoJS host primitives
		"cryptoHash":   cryptoHashHex,
		"cryptoHmac":   cryptoHmacHex,
		"hexToBase64":  hexToBase64,
		"base64ToHex":  base64ToHex,
		"utf8ToHex":    utf8ToHex,
		"hexToUtf8":    hexToUtf8,
		"base64Encode": base64Encode,
		"base64Decode": func(b64 string) string {
			decoded, err := base64Decode(b64)
			if err != nil {
				panic(scriptError("InvalidCharacterError", err))
			}
			return decoded
		},
		"aesEncrypt": func(plain, pass string) string {
			ct, err := aesEncrypt(plain, pass)
			if err != nil {
				panic(scriptError("CryptoError", err))
			}
			return ct
		},
		"aesDecrypt": func(ct, pass string) string {
			plain, err := aesDecrypt(ct, pass)
			if err != nil {
				panic(scriptError("CryptoError", err))
			}
			return plain
		},
		// Sandboxed require() loader
		"loadModule": func(name string) map[string]any {
			id, src, err := loadSandboxedModule(opts.ModuleDir, name)
			if err != nil {
				return map[string]any{"err": err.Error()}
			}
			return map[string]any{"id": id, "source": src}
		},
		"log": func(line string) { r.logs = append(r.logs, line) },
		"startTest": func(name string) int {
			index := len(r.results)
			r.results = append(r.results, Result{Name: name, Error: "Test did not finish"})
			return index
		},
		"finishTest": func(index int, passed bool, message string) {
			r.results[index].Passed = passed
			r.results[index].Error = message
		},
	}
	if resp != nil {
		host["response"] = responseMetadata(*resp)
		host["responseHeaders"] = func() []map[string]string { return enabledHeaders(resp.Headers) }
		host["text"] = func() string { return string(resp.Body) }
		document := sync.OnceValue(func() *responsejson.Document {
			mediaType, _, _ := strings.Cut(resp.Header("Content-Type"), ";")
			if resp.Truncated || strings.EqualFold(strings.TrimSpace(mediaType), "text/event-stream") {
				return nil
			}
			parsed, _ := responsejson.Parse(resp.Body)
			return parsed
		})
		host["hasJSONField"] = func(pointer string) bool { return document().Lookup(pointer) != nil }
		host["jsonFieldEquals"] = func(pointer, expected string) bool {
			value := document().Lookup(pointer)
			return value != nil && value.EqualsJSONScalar(expected)
		}
		host["captureJSON"] = func(pointer, name string) bool {
			if !responsejson.ValidVariable(name) {
				return false
			}
			value := document().Lookup(pointer)
			if value == nil {
				return false
			}
			text, ok := value.Scalar()
			return ok && r.capture(name, text)
		}
		host["header"] = func(name string) goja.Value {
			for _, h := range resp.Headers {
				if !h.Disabled && strings.EqualFold(h.Key, name) {
					return r.vm.ToValue(h.Value)
				}
			}
			return goja.Undefined()
		}
	}
	if err := r.vm.Set("__revaHost", host); err != nil {
		panic(err)
	}
	return r
}

func (r *runner) execSubRequest(arg goja.Value, sender SubRequestSender) map[string]any {
	if r.subReqCount >= MaxSubRequests {
		return map[string]any{"err": fmt.Sprintf("pm.sendRequest limit (%d) exceeded", MaxSubRequests)}
	}
	r.subReqCount++

	obj, ok := arg.(*goja.Object)
	if !ok {
		return map[string]any{"err": "invalid sendRequest specification"}
	}
	req := model.NewRequest("subreq")
	req.URL = jsString(obj.Get("url"))
	if method := jsString(obj.Get("method")); method != "" {
		req.Method = model.Method(strings.ToUpper(method))
	}
	req.Headers = r.extractKVSlice(obj.Get("headers"))
	if body, ok := obj.Get("body").(*goja.Object); ok {
		switch strings.ToLower(jsString(body.Get("mode"))) {
		case "json":
			req.Body.Mode = model.BodyJSON
			req.Body.Text = jsString(body.Get("raw"))
		case "urlencoded":
			req.Body.Mode = model.BodyURLEncoded
			req.Body.URLEncoded = r.extractKVSlice(body.Get("urlencoded"))
		case "formdata", "form-data":
			req.Body.Mode = model.BodyFormData
			for _, kv := range r.extractKVSlice(body.Get("formdata")) {
				req.Body.Form = append(req.Body.Form, model.FormField{Key: kv.Key, Value: kv.Value, Disabled: kv.Disabled})
			}
		default:
			req.Body.Mode = model.BodyRaw
			req.Body.Text = jsString(body.Get("raw"))
		}
	}

	subCtx := r.ctx
	var cancel context.CancelFunc
	budget := DefaultSubRequestTimeout
	if !r.deadline.IsZero() {
		if rem := time.Until(r.deadline); rem > 0 && rem < budget {
			budget = rem
		} else if rem <= 0 {
			return map[string]any{"err": ErrTimeout.Error()}
		}
	}
	subCtx, cancel = context.WithTimeout(subCtx, budget)
	defer cancel()

	resp, err := sender(subCtx, vars.Apply(req, r.effectiveVars()))
	if err != nil {
		return map[string]any{"err": err.Error()}
	}
	out := responseMetadata(resp)
	out["headers"] = enabledHeaders(resp.Headers)
	out["body"] = string(resp.Body)
	return out
}

func enabledHeaders(headers []model.KV) []map[string]string {
	rows := make([]map[string]string, 0, len(headers))
	for _, h := range headers {
		if !h.Disabled {
			rows = append(rows, map[string]string{"key": h.Key, "value": h.Value})
		}
	}
	return rows
}

func responseMetadata(resp model.Response) map[string]any {
	return map[string]any{
		"code":         resp.StatusCode,
		"status":       resp.Status,
		"responseTime": float64(resp.Duration) / float64(time.Millisecond),
		"responseSize": max(resp.Size, int64(len(resp.Body))),
	}
}

func (r *runner) effectiveVars() []model.KV {
	combined := make([]model.KV, 0, len(r.globals)+len(r.iterationData)+len(r.vars))
	combined = append(combined, r.globals...)
	combined = append(combined, r.iterationData...)
	return append(combined, r.vars...)
}

func (r *runner) setKV(list *[]model.KV, key, value string) {
	for i := len(*list) - 1; i >= 0; i-- {
		if (*list)[i].Key == key {
			(*list)[i].Value, (*list)[i].Disabled = value, false
			return
		}
	}
	*list = append(*list, model.KV{Key: key, Value: value})
}

func (r *runner) unsetKV(list *[]model.KV, key string) {
	*list = slices.DeleteFunc(*list, func(kv model.KV) bool { return kv.Key == key })
}

func (r *runner) recordMutation(list *[]VarMutation, m VarMutation) {
	for i := range *list {
		if (*list)[i].Key == m.Key {
			(*list)[i] = m
			return
		}
	}
	*list = append(*list, m)
}

func kvToMap(list []model.KV) map[string]string {
	out := make(map[string]string, len(list))
	for _, kv := range list {
		if !kv.Disabled && kv.Key != "" {
			out[kv.Key] = kv.Value
		}
	}
	return out
}

func (r *runner) extractKVSlice(v goja.Value) []model.KV {
	obj, ok := v.(*goja.Object)
	if !ok {
		return nil
	}
	length := obj.Get("length")
	if length == nil || goja.IsUndefined(length) {
		return nil
	}
	n := length.ToInteger()
	if n <= 0 {
		return nil
	}
	out := make([]model.KV, 0, min(n, 128))
	for i := int64(0); i < n; i++ {
		if !time.Now().Before(r.deadline) {
			r.vm.Interrupt(ErrTimeout)
			break
		}
		elem, ok := obj.Get(fmt.Sprintf("%d", i)).(*goja.Object)
		if !ok {
			continue
		}
		if key := jsString(elem.Get("key")); key != "" {
			disabled := elem.Get("disabled")
			out = append(out, model.KV{Key: key, Value: jsString(elem.Get("value")), Disabled: disabled != nil && disabled.ToBoolean()})
		}
	}
	return out
}

func jsString(value goja.Value) string {
	if value == nil || goja.IsUndefined(value) || goja.IsNull(value) {
		return ""
	}
	return value.String()
}

func splitURLParts(raw string) (base, query, fragment string) {
	beforeFrag, frag, hasFrag := strings.Cut(raw, "#")
	if hasFrag {
		fragment = "#" + frag
	}
	base, query, _ = strings.Cut(beforeFrag, "?")
	return base, query, fragment
}

// encodeQueryPartPreservingVars URL-encodes s while keeping RFC 3986
// query-safe characters (such as "/") and {{...}} variable placeholders intact
// so later vars.Apply expansion can resolve them.
func encodeQueryPartPreservingVars(s string) string {
	return urlquery.EscapePreservingVars(s)
}

func parseJarURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("cookie jar URL is empty")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("invalid cookie jar URL %q", raw)
	}
	return u, nil
}

func (r *runner) capture(name, value string) bool {
	for index, row := range r.captures {
		if row.Key == name {
			r.captures[index].Value = value
			return true
		}
	}
	if len(r.captures) >= responsejson.MaxCaptures {
		return false
	}
	r.captures = append(r.captures, model.KV{Key: name, Value: value})
	return true
}

func (r *runner) run(src string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	r.deadline = time.Now().Add(timeout)
	timer := time.AfterFunc(timeout, func() { r.vm.Interrupt(ErrTimeout) })
	defer timer.Stop()

	if _, err := r.vm.RunProgram(apiProgram); err != nil {
		return err
	}
	tree, err := parser.ParseFile(nil, "", src, 0, parser.WithDisableSourceMaps)
	topLevelAwait := false
	if err != nil && strings.Contains(src, "await") && !strings.Contains(err.Error(), "Illegal return statement") {
		// Goja parses await inside async functions. Preserve the existing script
		// scope and parser diagnostics for sources that do not need this wrapper.
		wrapped, wrapErr := parser.ParseFile(nil, "", "(async () => {\n"+src+"\n})()", 0, parser.WithDisableSourceMaps)
		if wrapErr == nil {
			tree, err, topLevelAwait = wrapped, nil, true
		}
	}
	if err != nil {
		return formatScriptError(err, src)
	}
	program, err := goja.CompileAST(tree, false)
	if err != nil {
		return err
	}
	toString, _ := goja.AssertFunction(r.vm.Get("String"))
	unhandled := make(map[*goja.Promise]struct{})
	r.vm.SetPromiseRejectionTracker(func(p *goja.Promise, operation goja.PromiseRejectionOperation) {
		if operation == goja.PromiseRejectionReject {
			unhandled[p] = struct{}{}
		} else {
			delete(unhandled, p)
		}
	})
	value, err := r.vm.RunProgram(program)
	if errors.Is(err, ErrTimeout) || !time.Now().Before(r.deadline) {
		return ErrTimeout
	}
	if err != nil {
		return err
	}
	if len(unhandled) > 1 {
		return fmt.Errorf("%d unhandled Promise rejections", len(unhandled))
	}
	for promise := range unhandled {
		// Convert the rejection using JS under the same interruption budget.
		// An object supplied by a script may run custom code on conversion.
		message, err := toString(goja.Undefined(), promise.Result())
		if errors.Is(err, ErrTimeout) || !time.Now().Before(r.deadline) {
			return ErrTimeout
		}
		if err == nil && goja.IsString(message) {
			return fmt.Errorf("unhandled Promise rejection: %s", message)
		}
		return errors.New("unhandled Promise rejection")
	}
	if topLevelAwait {
		if value.ExportType() != reflect.TypeFor[*goja.Promise]() {
			return errors.New("expected an async script to return a Promise")
		}
		if value.Export().(*goja.Promise).State() == goja.PromiseStatePending {
			return errors.New("script did not finish awaiting a Promise")
		}
	}
	return nil
}

// formatScriptError shows each parser diagnostic with its source line.
func formatScriptError(err error, src string) error {
	if err == nil {
		return nil
	}
	var errs parser.ErrorList
	if !errors.As(err, &errs) || len(errs) == 0 {
		return err
	}
	lines := strings.Split(src, "\n")
	const maxErrors = 20
	limit := min(len(errs), maxErrors)
	var b strings.Builder
	for i := range limit {
		item := errs[i]
		if item == nil {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(item.Error())
		if lineIdx := item.File.Position(item.Offset).Line - 1; lineIdx >= 0 && lineIdx < len(lines) {
			snippet := strings.TrimSpace(lines[lineIdx])
			if len(snippet) > 120 {
				snippet = snippet[:120] + "…"
			}
			if snippet != "" {
				b.WriteString("\n  > ")
				b.WriteString(snippet)
			}
		}
	}
	if len(errs) > limit {
		fmt.Fprintf(&b, "\n... (%d more errors)", len(errs)-limit)
	}
	return errors.New(b.String())
}
