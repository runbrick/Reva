package gui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/vivaui/viva/ui"
)

func TestRequestURLHostExtraction(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
	}{
		{"http://{{baseUrl}}?r=index%2Fget-data-pack-info", "{{baseUrl}}"},
		{"https://api.example.com:8443/v1/users?a=1", "api.example.com:8443"},
		{"http://user:pass@example.com/path#frag", "example.com"},
		{"example.com/path", "example.com"},
		{"   ", ""},
	} {
		if got := requestURLHost(tc.raw); got != tc.want {
			t.Errorf("requestURLHost(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestRequestDefaultHeadersHiddenByDefaultAndEditableWhenShown(t *testing.T) {
	var mu sync.Mutex
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotUA = r.Header.Get("User-Agent")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := fake.New()
	svc.Requests = request.New()
	h := newHarness(t, svc)
	h.App.S = i18n.For(i18n.Zh)
	tab := h.App.Active()
	tab.Request = model.Request{
		ID:      "req-default-headers",
		Method:  model.MethodGet,
		URL:     srv.URL + "/check",
		Headers: []model.KV{{Key: "X-Custom", Value: "abc"}},
	}
	tab.Dirty = false
	if err := h.D.Resize(1440, 900); err != nil {
		t.Fatal(err)
	}

	labels := h.App.S.Request
	h.click(labels.Headers)
	h.pump()

	// Hidden by default.
	toggle4 := fmt.Sprintf(labels.DefaultHeadersHidden, 4)
	if !h.shows(toggle4) {
		t.Fatalf("expected %q button on Headers tab; hits=%v", toggle4, h.hitLabels())
	}
	if h.shows("User-Agent") || h.shows(revaDefaultUserAgent) {
		t.Fatal("default headers should be hidden initially")
	}

	// Click to expand default headers.
	h.click(toggle4)
	h.pump()
	for _, want := range []string{labels.DefaultHeadersHide, "User-Agent", revaDefaultUserAgent, "Host", "Accept-Encoding", "Connection", labels.DefaultHeaderBadge} {
		if !h.shows(want) {
			t.Errorf("expanded default headers missing %q", want)
		}
	}

	// Edit User-Agent inline (select all and replace) and verify it overrides the wire header on send.
	h.click("User-Agent")
	if _, err := h.D.ShortcutChord(ui.Primary, 'a'); err != nil {
		t.Fatal(err)
	}
	if err := h.D.Type("CustomAgent/2.0"); err != nil {
		t.Fatal(err)
	}
	h.pump()

	if !tab.Dirty {
		t.Fatal("editing a default header should mark the tab dirty")
	}
	idx := findEnabledHeaderIndex(tab.Request.Headers, "User-Agent")
	if idx < 0 || tab.Request.Headers[idx].Value != "CustomAgent/2.0" {
		t.Fatalf("expected User-Agent override in request headers, got %+v", tab.Request.Headers)
	}
	if !h.shows(labels.DefaultHeaderEditedBadge) {
		t.Fatal("overridden default header missing modified badge")
	}

	h.click(labels.Send)
	h.waitFor("send with custom UA", func() bool { return !tab.Sending && tab.Response != nil })
	mu.Lock()
	uaAfterEdit := gotUA
	mu.Unlock()
	if uaAfterEdit != "CustomAgent/2.0" {
		t.Fatalf("server received User-Agent %q, want CustomAgent/2.0", uaAfterEdit)
	}

	// Collapse default headers: remaining hidden count drops to 3, and custom override stays visible.
	h.click(labels.DefaultHeadersHide)
	h.pump()
	toggle3 := fmt.Sprintf(labels.DefaultHeadersHidden, 3)
	if !h.shows(toggle3) {
		t.Fatalf("expected %q after overriding 1 default header", toggle3)
	}
	if h.shows("Accept-Encoding") {
		t.Fatal("unmodified default headers should hide when collapsed")
	}

	// Expand again and click Reset to restore default User-Agent.
	h.click(toggle3)
	h.pump()
	h.click(labels.DefaultHeaderReset)
	h.pump()

	if findEnabledHeaderIndex(tab.Request.Headers, "User-Agent") >= 0 {
		t.Fatalf("Reset should remove User-Agent override, got %+v", tab.Request.Headers)
	}
	h.click(labels.Send)
	h.waitFor("send after reset", func() bool { return !tab.Sending && tab.Response != nil })
	mu.Lock()
	uaAfterReset := gotUA
	mu.Unlock()
	if uaAfterReset != revaDefaultUserAgent {
		t.Fatalf("server received User-Agent %q after reset, want %q", uaAfterReset, revaDefaultUserAgent)
	}
}

func TestRequestDefaultHeadersIncludeContentTypeForJSONBody(t *testing.T) {
	h := newHarness(t)
	h.App.S = i18n.For(i18n.En)
	tab := h.App.Active()
	tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: `{"ok":true}`}
	if err := h.D.Resize(1440, 900); err != nil {
		t.Fatal(err)
	}

	labels := h.App.S.Request
	h.click(labels.Headers)
	h.pump()

	toggle5 := fmt.Sprintf(labels.DefaultHeadersHidden, 5)
	if !h.shows(toggle5) {
		t.Fatalf("expected %q for JSON body request", toggle5)
	}
	h.click(toggle5)
	h.pump()
	if !h.shows("Content-Type") || !h.shows("application/json") {
		t.Fatal("expanded default headers should include Content-Type: application/json for JSON body")
	}
}
