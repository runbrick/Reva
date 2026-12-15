// Package urlquery encodes and merges HTTP URL query strings while preserving
// parameter order and RFC 3986 query-safe characters such as "/".
package urlquery

import (
	"net/url"
	"strings"

	"github.com/runbrick/reva/internal/auth"
	"github.com/runbrick/reva/internal/model"
)

const upperhex = "0123456789ABCDEF"

// Escape encodes a query parameter key or value while keeping RFC 3986
// query-safe characters (such as "/", ":", "@", ",") unescaped so servers and
// gateways matching raw query parameters behave like Postman and browsers.
// Spaces encode as "+" and query delimiters ("&", "=", "#", "%", "+", ";") are
// percent-encoded so url.ParseQuery always round-trips the result losslessly.
func Escape(s string) string {
	spaceCount, hexCount := 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' {
			spaceCount++
		} else if shouldEscape(c) {
			hexCount++
		}
	}
	if spaceCount == 0 && hexCount == 0 {
		return s
	}
	var out strings.Builder
	out.Grow(len(s) + 2*hexCount)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ' ':
			out.WriteByte('+')
		case shouldEscape(c):
			out.WriteByte('%')
			out.WriteByte(upperhex[c>>4])
			out.WriteByte(upperhex[c&15])
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// EscapePreservingVars encodes s with Escape while keeping complete {{...}}
// variable placeholders byte-for-byte intact.
func EscapePreservingVars(s string) string {
	var out strings.Builder
	for {
		start := strings.Index(s, "{{")
		if start < 0 {
			out.WriteString(Escape(s))
			break
		}
		end := strings.Index(s[start+2:], "}}")
		if end < 0 {
			out.WriteString(Escape(s))
			break
		}
		end += start + 4
		out.WriteString(Escape(s[:start]))
		out.WriteString(s[start:end])
		s = s[end:]
	}
	return out.String()
}

// Build merges an existing raw URL query string, request Params rows, and
// query-based API key authentication without reordering parameters or
// force-escaping existing RFC 3986 query-safe characters.
func Build(rawQuery string, params []model.KV, authCfg model.Auth) (string, error) {
	if err := auth.Validate(authCfg); err != nil {
		return "", err
	}
	type entry struct {
		key   string
		value string
		raw   string
	}
	var entries []entry
	if rawQuery != "" {
		for seg := range strings.SplitSeq(rawQuery, "&") {
			if seg == "" {
				continue
			}
			rawKey, rawVal, _ := strings.Cut(seg, "=")
			key, err := url.QueryUnescape(rawKey)
			if err != nil {
				return "", err
			}
			val, err := url.QueryUnescape(rawVal)
			if err != nil {
				return "", err
			}
			entries = append(entries, entry{
				key:   key,
				value: val,
				raw:   sanitizeRawSegment(seg),
			})
		}
	}

	// The editor mirrors URL query entries in Params, while importers may
	// populate Params alone. Match each row against one original occurrence
	// so neither shape duplicates entries or loses intentional repetitions.
	type pair struct{ key, value string }
	remaining := make(map[pair]int, len(entries))
	for _, e := range entries {
		remaining[pair{e.key, e.value}]++
	}
	for _, row := range params {
		if row.Disabled || row.Key == "" {
			continue
		}
		if p := (pair{row.Key, row.Value}); remaining[p] > 0 {
			remaining[p]--
		} else {
			entries = append(entries, entry{
				key:   row.Key,
				value: row.Value,
				raw:   Escape(row.Key) + "=" + Escape(row.Value),
			})
		}
	}

	if authCfg.Type == model.AuthAPIKey && authCfg.In == model.APIKeyInQuery {
		rawAuth := Escape(authCfg.Key) + "=" + Escape(authCfg.Value)
		replaced := false
		filtered := entries[:0]
		for _, e := range entries {
			if e.key == authCfg.Key {
				if !replaced {
					filtered = append(filtered, entry{key: authCfg.Key, value: authCfg.Value, raw: rawAuth})
					replaced = true
				}
				continue
			}
			filtered = append(filtered, e)
		}
		if !replaced {
			filtered = append(filtered, entry{key: authCfg.Key, value: authCfg.Value, raw: rawAuth})
		}
		entries = filtered
	}

	if len(entries) == 0 {
		return "", nil
	}
	var out strings.Builder
	for i, e := range entries {
		if i > 0 {
			out.WriteByte('&')
		}
		out.WriteString(e.raw)
	}
	return out.String(), nil
}

func shouldEscape(c byte) bool {
	if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' {
		return false
	}
	switch c {
	case '-', '_', '.', '~',
		'/', ':', '@', ',', '?', '!', '$', '\'', '(', ')', '*':
		return false
	}
	return true
}

func isRawQuerySafeByte(c byte) bool {
	if c <= 0x20 || c >= 0x7f {
		return false
	}
	switch c {
	case '"', '#', '<', '>', '\\', '^', '`', '{', '|', '}':
		return false
	}
	return true
}

func sanitizeRawSegment(seg string) string {
	hexCount := 0
	for i := 0; i < len(seg); i++ {
		if !isRawQuerySafeByte(seg[i]) {
			hexCount++
		}
	}
	if hexCount == 0 {
		return seg
	}
	var out strings.Builder
	out.Grow(len(seg) + 2*hexCount)
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if isRawQuerySafeByte(c) {
			out.WriteByte(c)
		} else {
			out.WriteByte('%')
			out.WriteByte(upperhex[c>>4])
			out.WriteByte(upperhex[c&15])
		}
	}
	return out.String()
}
