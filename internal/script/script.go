// Package script runs isolated, time-limited pre-request and response JavaScript.
package script

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/robertkrimen/otto"
	"github.com/robertkrimen/otto/parser"
	"github.com/runbrick/reva/internal/cookies"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/responsejson"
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

var apiProgram = func() *otto.Script {
	program, err := otto.New().Compile("reva-api.js", apiSource)
	if err != nil {
		panic(err)
	}
	return program
}()

// A private panic value bypasses JavaScript catch blocks and is recovered only
// at the runner boundary, as required by Otto's Interrupt API.
type timeoutSignal struct{}

type runner struct {
	vm              *otto.Otto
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
		vm:            otto.New(),
		vars:          append([]model.KV(nil), values...),
		globals:       append([]model.KV(nil), opts.Globals...),
		iterationData: append([]model.KV(nil), opts.IterationData...),
		ctx:           ctx,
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
		"getRequestHeader": func(key string) otto.Value {
			for _, h := range req.Headers {
				if !h.Disabled && strings.EqualFold(h.Key, key) {
					return stringValue(h.Value)
				}
			}
			return otto.UndefinedValue()
		},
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
		"getQuery": func(key string) otto.Value {
			ensureParamsSeeded()
			for _, p := range req.Params {
				if !p.Disabled && p.Key == key {
					return stringValue(p.Value)
				}
			}
			return otto.UndefinedValue()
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
		"setBodyURLEncoded": func(call otto.FunctionCall) otto.Value {
			rows := extractKVSlice(call.Argument(0))
			req.Body.Mode = model.BodyURLEncoded
			req.Body.URLEncoded = rows
			return otto.UndefinedValue()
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
		"setBodyFormData": func(call otto.FunctionCall) otto.Value {
			rows := extractKVSlice(call.Argument(0))
			req.Body.Mode = model.BodyFormData
			form := make([]model.FormField, 0, len(rows))
			for _, kv := range rows {
				form = append(form, model.FormField{Key: kv.Key, Value: kv.Value})
			}
			req.Body.Form = form
			return otto.UndefinedValue()
		},
		// Variables, Environment, Globals, IterationData
		"getEnvVar": func(key string) otto.Value {
			if value, ok := vars.Lookup(r.vars, key); ok {
				return stringValue(value)
			}
			return otto.UndefinedValue()
		},
		"getVar": func(key string) otto.Value {
			if value, ok := vars.Lookup(r.vars, key); ok {
				return stringValue(value)
			}
			if value, ok := vars.Lookup(r.iterationData, key); ok {
				return stringValue(value)
			}
			if value, ok := vars.Lookup(r.globals, key); ok {
				return stringValue(value)
			}
			return otto.UndefinedValue()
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
		"getGlobal": func(key string) otto.Value {
			if value, ok := vars.Lookup(r.globals, key); ok {
				return stringValue(value)
			}
			return otto.UndefinedValue()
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
		"getIterationData": func(key string) otto.Value {
			if value, ok := vars.Lookup(r.iterationData, key); ok {
				return stringValue(value)
			}
			return otto.UndefinedValue()
		},
		"iterationDataObject": func() map[string]string {
			return kvToMap(r.iterationData)
		},
		"replaceIn": func(template string) string {
			combined := make([]model.KV, 0, len(r.globals)+len(r.iterationData)+len(r.vars))
			combined = append(combined, r.globals...)
			combined = append(combined, r.iterationData...)
			combined = append(combined, r.vars...)
			return vars.Expand(template, combined)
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
		"cookieGet": func(name string) otto.Value {
			if resp != nil {
				for _, c := range resp.Cookies {
					if c.Name == name {
						return stringValue(c.Value)
					}
				}
			}
			return otto.UndefinedValue()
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
		"sendRequest": func(call otto.FunctionCall) otto.Value {
			res := r.execSubRequest(call.Argument(0), sender)
			val, err := r.vm.ToValue(res)
			if err != nil {
				return otto.UndefinedValue()
			}
			return val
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
				panic(r.vm.MakeCustomError("InvalidCharacterError", err.Error()))
			}
			return decoded
		},
		"aesEncrypt": func(plain, pass string) string {
			ct, err := aesEncrypt(plain, pass)
			if err != nil {
				panic(r.vm.MakeCustomError("CryptoError", err.Error()))
			}
			return ct
		},
		"aesDecrypt": func(ct, pass string) string {
			plain, err := aesDecrypt(ct, pass)
			if err != nil {
				panic(r.vm.MakeCustomError("CryptoError", err.Error()))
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
		"result": func(name string, passed bool, message string) {
			r.results = append(r.results, Result{Name: name, Passed: passed, Error: message})
		},
	}
	if resp != nil {
		host["response"] = map[string]any{
			"code": resp.StatusCode, "status": resp.Status,
			"responseTime": float64(resp.Duration) / float64(time.Millisecond),
		}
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
		host["header"] = func(name string) otto.Value {
			for _, h := range resp.Headers {
				if !h.Disabled && strings.EqualFold(h.Key, name) {
					return stringValue(h.Value)
				}
			}
			return otto.UndefinedValue()
		}
	}
	if err := r.vm.Set("__revaHost", host); err != nil {
		panic(err)
	}
	return r
}

func (r *runner) execSubRequest(arg otto.Value, sender SubRequestSender) map[string]any {
	if r.subReqCount >= MaxSubRequests {
		return map[string]any{"err": fmt.Sprintf("pm.sendRequest limit (%d) exceeded", MaxSubRequests)}
	}
	r.subReqCount++

	obj := arg.Object()
	if obj == nil {
		return map[string]any{"err": "invalid sendRequest specification"}
	}
	req := model.NewRequest("subreq")
	if v, err := obj.Get("url"); err == nil && v.IsDefined() {
		req.URL, _ = v.ToString()
	}
	if v, err := obj.Get("method"); err == nil && v.IsDefined() {
		if m, err := v.ToString(); err == nil && m != "" {
			req.Method = model.Method(strings.ToUpper(m))
		}
	}
	if v, err := obj.Get("headers"); err == nil && v.IsDefined() {
		req.Headers = extractKVSlice(v)
	}
	if v, err := obj.Get("body"); err == nil && v.IsObject() {
		bObj := v.Object()
		modeStr := ""
		if mv, err := bObj.Get("mode"); err == nil && mv.IsDefined() {
			modeStr, _ = mv.ToString()
		}
		switch strings.ToLower(modeStr) {
		case "json":
			req.Body.Mode = model.BodyJSON
			if rv, err := bObj.Get("raw"); err == nil && rv.IsDefined() {
				req.Body.Text, _ = rv.ToString()
			}
		case "urlencoded":
			req.Body.Mode = model.BodyURLEncoded
			if uv, err := bObj.Get("urlencoded"); err == nil {
				req.Body.URLEncoded = extractKVSlice(uv)
			}
		case "formdata", "form-data":
			req.Body.Mode = model.BodyFormData
			if fv, err := bObj.Get("formdata"); err == nil {
				for _, kv := range extractKVSlice(fv) {
					req.Body.Form = append(req.Body.Form, model.FormField{Key: kv.Key, Value: kv.Value})
				}
			}
		default:
			req.Body.Mode = model.BodyRaw
			if rv, err := bObj.Get("raw"); err == nil && rv.IsDefined() {
				req.Body.Text, _ = rv.ToString()
			}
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

	resp, err := sender(subCtx, req)
	if err != nil {
		return map[string]any{"err": err.Error()}
	}
	hdrs := make([]map[string]any, 0, len(resp.Headers))
	for _, h := range resp.Headers {
		hdrs = append(hdrs, map[string]any{"key": h.Key, "value": h.Value})
	}
	return map[string]any{
		"code":         resp.StatusCode,
		"status":       resp.Status,
		"responseTime": float64(resp.Duration) / float64(time.Millisecond),
		"headers":      hdrs,
		"body":         string(resp.Body),
	}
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

func extractKVSlice(v otto.Value) []model.KV {
	if !v.IsObject() {
		return nil
	}
	obj := v.Object()
	lengthVal, err := obj.Get("length")
	if err != nil || !lengthVal.IsDefined() {
		return nil
	}
	n, err := lengthVal.ToInteger()
	if err != nil || n <= 0 {
		return nil
	}
	out := make([]model.KV, 0, n)
	for i := int64(0); i < n; i++ {
		elem, err := obj.Get(fmt.Sprintf("%d", i))
		if err != nil || !elem.IsObject() {
			continue
		}
		eObj := elem.Object()
		kVal, _ := eObj.Get("key")
		vVal, _ := eObj.Get("value")
		k, _ := kVal.ToString()
		val := ""
		if vVal.IsDefined() && !vVal.IsNull() {
			val, _ = vVal.ToString()
		}
		if k != "" {
			out = append(out, model.KV{Key: k, Value: val})
		}
	}
	return out
}

func splitURLParts(raw string) (base, query, fragment string) {
	beforeFrag, frag, hasFrag := strings.Cut(raw, "#")
	if hasFrag {
		fragment = "#" + frag
	}
	base, query, _ = strings.Cut(beforeFrag, "?")
	return base, query, fragment
}

// encodeQueryPartPreservingVars URL-encodes s while keeping {{...}} variable
// placeholders intact so later vars.Apply expansion can resolve them.
func encodeQueryPartPreservingVars(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		open := strings.Index(s[i:], "{{")
		if open < 0 {
			b.WriteString(url.QueryEscape(s[i:]))
			break
		}
		open += i
		closeIdx := strings.Index(s[open+2:], "}}")
		if closeIdx < 0 {
			b.WriteString(url.QueryEscape(s[i:]))
			break
		}
		end := open + 2 + closeIdx + 2
		b.WriteString(url.QueryEscape(s[i:open]))
		b.WriteString(s[open:end])
		i = end
	}
	return b.String()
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

func stringValue(s string) otto.Value {
	value, err := otto.ToValue(s)
	if err != nil {
		panic(err)
	}
	return value
}

func (r *runner) run(src string, timeout time.Duration) (err error) {
	expired := false
	defer func() {
		if caught := recover(); caught != nil {
			if _, ok := caught.(timeoutSignal); ok {
				err = ErrTimeout
			} else {
				panic(caught)
			}
		}
		if expired {
			err = ErrTimeout
		}
	}()
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	r.deadline = time.Now().Add(timeout)
	interrupt := make(chan func(), 1)
	r.vm.Interrupt = interrupt
	var halt func()
	halt = func() {
		expired = true
		interrupt <- halt
		panic(timeoutSignal{})
	}
	timer := time.AfterFunc(timeout, func() {
		select {
		case interrupt <- halt:
		default:
		}
	})
	defer timer.Stop()
	if _, err := r.vm.Run(apiProgram); err != nil {
		return err
	}
	_, err = r.vm.Run(src)
	return formatScriptError(err, src)
}

// formatScriptError expands otto's parser.ErrorList so every syntax error (and
// its source line) is visible instead of collapsing to "(and N more errors)".
func formatScriptError(err error, src string) error {
	if err == nil {
		return nil
	}
	var list *parser.ErrorList
	if !errors.As(err, &list) || list == nil || len(*list) == 0 {
		return err
	}
	errs := *list
	lines := strings.Split(src, "\n")
	const maxErrors = 20
	limit := min(len(errs), maxErrors)
	var b strings.Builder
	hasES6Decl := false
	for i := range limit {
		item := errs[i]
		if item == nil {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(item.Error())
		if lineIdx := item.Position.Line - 1; lineIdx >= 0 && lineIdx < len(lines) {
			snippet := strings.TrimSpace(lines[lineIdx])
			if strings.Contains(item.Message, "Unexpected reserved word") &&
				(strings.HasPrefix(snippet, "const ") || strings.HasPrefix(snippet, "let ") ||
					strings.Contains(snippet, " const ") || strings.Contains(snippet, " let ")) {
				hasES6Decl = true
			}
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
	if hasES6Decl {
		b.WriteString("\nHint: scripts run in ES5; use var instead of const/let.")
	}
	return errors.New(b.String())
}
