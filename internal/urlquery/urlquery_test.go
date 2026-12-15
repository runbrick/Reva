package urlquery

import (
	"net/url"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestEscapePreservesQuerySafeCharsAndRoundTrips(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"index/get-data-pack-info", "index/get-data-pack-info"},
		{"2026-12-15T12:00:00Z", "2026-12-15T12:00:00Z"},
		{"user@example.com", "user@example.com"},
		{"a,b,c", "a,b,c"},
		{"hello world", "hello+world"},
		{"a & b=c+d%20#frag;semi", "a+%26+b%3Dc%2Bd%2520%23frag%3Bsemi"},
		{"中文/路径", "%E4%B8%AD%E6%96%87/%E8%B7%AF%E5%BE%84"},
	}
	for _, tt := range tests {
		got := Escape(tt.in)
		if got != tt.want {
			t.Errorf("Escape(%q) = %q, want %q", tt.in, got, tt.want)
		}
		unescaped, err := url.QueryUnescape(got)
		if err != nil || unescaped != tt.in {
			t.Errorf("QueryUnescape(%q) = %q, %v; want %q", got, unescaped, err, tt.in)
		}
		parsed, err := url.ParseQuery("k=" + got)
		if err != nil || parsed.Get("k") != tt.in {
			t.Errorf("ParseQuery(k=%s) = %v, %v; want %q", got, parsed, err, tt.in)
		}
	}
}

func TestEscapePreservingVars(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"{{term}} hello", "{{term}}+hello"},
		{"{{ctrl}}/get-data-pack-info", "{{ctrl}}/get-data-pack-info"},
		{"index/{{action}}?a=1&b=2", "index/{{action}}?a%3D1%26b%3D2"},
		{"{{unclosed/path", "%7B%7Bunclosed/path"},
	}
	for _, tt := range tests {
		if got := EscapePreservingVars(tt.in); got != tt.want {
			t.Errorf("EscapePreservingVars(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBuildPreservesOrderAndSlash(t *testing.T) {
	raw := "r=index/get-data-pack-info&project_name=F3_org&platform=red_web&biz_date=2026"
	params := []model.KV{
		{Key: "r", Value: "index/get-data-pack-info"},
		{Key: "project_name", Value: "F3_org"},
		{Key: "platform", Value: "red_web"},
		{Key: "biz_date", Value: "2026"},
	}
	got, err := Build(raw, params, model.Auth{})
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if got != raw {
		t.Fatalf("Build = %q, want %q", got, raw)
	}

	// Params-only (e.g. imported from Postman or cURL) preserves order and literal "/".
	gotParamsOnly, err := Build("", params, model.Auth{})
	if err != nil {
		t.Fatalf("Build params-only failed: %v", err)
	}
	if gotParamsOnly != raw {
		t.Fatalf("Build params-only = %q, want %q", gotParamsOnly, raw)
	}

	// Explicit %2F in the raw URL is left untouched.
	explicitEncoded := "r=index%2Fget-data-pack-info&biz_date=2026"
	gotExplicit, err := Build(explicitEncoded, nil, model.Auth{})
	if err != nil {
		t.Fatalf("Build explicit failed: %v", err)
	}
	if gotExplicit != explicitEncoded {
		t.Fatalf("Build explicit = %q, want %q", gotExplicit, explicitEncoded)
	}
}

func TestBuildSanitizesUnsafeRawBytesAndRejectsInvalidEscape(t *testing.T) {
	got, err := Build("q=hello world&name=中文", nil, model.Auth{})
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if want := "q=hello%20world&name=%E4%B8%AD%E6%96%87"; got != want {
		t.Fatalf("Build = %q, want %q", got, want)
	}
	if _, err := Build("bad=%zz", nil, model.Auth{}); err == nil {
		t.Fatal("expected error for invalid percent escape")
	}
}

func TestBuildAPIKeyQueryReplacesInPlace(t *testing.T) {
	got, err := Build("z=1&key=old&a=2&key=older", []model.KV{{Key: "key", Value: "extra"}}, model.Auth{
		Type:  model.AuthAPIKey,
		In:    model.APIKeyInQuery,
		Key:   "key",
		Value: "v/1 & 2",
	})
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if want := "z=1&key=v/1+%26+2&a=2"; got != want {
		t.Fatalf("Build = %q, want %q", got, want)
	}
}
