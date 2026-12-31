// Package vars substitutes {{name}} placeholders, supporting nested variable
// references (with cycle detection and depth cap) and built-in dynamic variables.
package vars

import (
	"strings"

	"github.com/runbrick/reva/internal/model"
)

// MaxExpandDepth caps recursive variable expansion to prevent runaway nesting.
const MaxExpandDepth = 10

// Lookup returns the value of the last enabled variable named name, so that
// later scopes (e.g. environment after collection after global) override earlier ones.
func Lookup(vars []model.KV, name string) (string, bool) {
	for i := len(vars) - 1; i >= 0; i-- {
		if !vars[i].Disabled && vars[i].Key == name {
			return vars[i].Value, true
		}
	}
	return "", false
}

// Expand replaces every {{name}} in s (whitespace inside the braces is
// ignored) with its value, recursively expanding nested references up to
// MaxExpandDepth while detecting cycles. Built-in dynamic variables ($timestamp,
// $randomInt, $uuid, etc.) are evaluated when not shadowed by an explicit variable.
// Unknown names and cyclic references are left as written.
func Expand(s string, vars []model.KV) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	return expandRecursive(s, vars, 0, nil, true)
}

// ExpandDefined is Expand without the built-in dynamic variables, which would
// otherwise yield a different value on every call.
func ExpandDefined(s string, vars []model.KV) string {
	return expandRecursive(s, vars, 0, nil, false)
}

func expandRecursive(s string, vars []model.KV, depth int, visiting map[string]bool, dynamic bool) string {
	if depth >= MaxExpandDepth || !strings.Contains(s, "{{") {
		return s
	}
	var b strings.Builder
	for {
		start := strings.Index(s, "{{")
		if start < 0 {
			break
		}
		end := strings.Index(s[start+2:], "}}")
		if end < 0 {
			break
		}
		end += start + 2
		if nextOpen := strings.LastIndex(s[start+2:end], "{{"); nextOpen >= 0 {
			start += 2 + nextOpen
		}
		name := strings.TrimSpace(s[start+2 : end])
		b.WriteString(s[:start])
		if name == "" {
			b.WriteString(s[start : end+2])
		} else if visiting[name] {
			// Cycle detected: keep placeholder literal.
			b.WriteString(s[start : end+2])
		} else if v, ok := Lookup(vars, name); ok {
			if strings.Contains(v, "{{") {
				if visiting == nil {
					visiting = make(map[string]bool, 4)
				}
				visiting[name] = true
				v = expandRecursive(v, vars, depth+1, visiting, dynamic)
				delete(visiting, name)
			}
			b.WriteString(v)
		} else if v, ok := LookupDynamic(name); ok && dynamic {
			b.WriteString(v)
		} else {
			b.WriteString(s[start : end+2])
		}
		s = s[end+2:]
	}
	b.WriteString(s)
	return b.String()
}

// Unresolved returns the distinct names in s (and in referenced variable values,
// up to MaxExpandDepth) that vars does not define and that are not built-in
// dynamic variables.
func Unresolved(s string, vars []model.KV) []string {
	var out []string
	collectUnresolved(s, vars, 0, nil, &out)
	return out
}

func collectUnresolved(s string, vars []model.KV, depth int, visiting map[string]bool, out *[]string) {
	if depth >= MaxExpandDepth || !strings.Contains(s, "{{") {
		return
	}
	for {
		start := strings.Index(s, "{{")
		if start < 0 {
			return
		}
		end := strings.Index(s[start+2:], "}}")
		if end < 0 {
			return
		}
		end += start + 2
		if nextOpen := strings.LastIndex(s[start+2:end], "{{"); nextOpen >= 0 {
			start += 2 + nextOpen
		}
		name := strings.TrimSpace(s[start+2 : end])
		if name != "" && !visiting[name] {
			if v, ok := Lookup(vars, name); ok {
				if strings.Contains(v, "{{") {
					if visiting == nil {
						visiting = make(map[string]bool, 4)
					}
					visiting[name] = true
					collectUnresolved(v, vars, depth+1, visiting, out)
					delete(visiting, name)
				}
			} else if !IsDynamic(name) && !contains(*out, name) {
				*out = append(*out, name)
			}
		}
		s = s[end+2:]
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ExpandKVs returns a copy of kvs with keys and values expanded.
func ExpandKVs(kvs []model.KV, vars []model.KV) []model.KV {
	out := make([]model.KV, len(kvs))
	for i, kv := range kvs {
		kv.Key, kv.Value = Expand(kv.Key, vars), Expand(kv.Value, vars)
		out[i] = kv
	}
	return out
}

// Apply returns a copy of req with every user-editable string expanded:
// URL, params, headers, body text/form/urlencoded/file path and auth fields.
func Apply(req model.Request, vars []model.KV) model.Request {
	r := req.Clone()
	r.URL = Expand(r.URL, vars)
	r.Params = ExpandKVs(r.Params, vars)
	r.Headers = ExpandKVs(r.Headers, vars)
	r.Body.Text = Expand(r.Body.Text, vars)
	r.Body.ContentType = Expand(r.Body.ContentType, vars)
	r.Body.FilePath = Expand(r.Body.FilePath, vars)
	r.Body.URLEncoded = ExpandKVs(r.Body.URLEncoded, vars)
	for i := range r.Body.Form {
		r.Body.Form[i].Key = Expand(r.Body.Form[i].Key, vars)
		r.Body.Form[i].Value = Expand(r.Body.Form[i].Value, vars)
	}
	a := &r.Auth
	a.Token = Expand(a.Token, vars)
	a.Username = Expand(a.Username, vars)
	a.Password = Expand(a.Password, vars)
	a.Key = Expand(a.Key, vars)
	a.Value = Expand(a.Value, vars)
	return r
}
