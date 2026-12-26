package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestScenarioOverridesRoundTrip(t *testing.T) {
	base := NewRequest("orders")
	base.Params = []KV{{Key: "q", Value: "default"}}
	base.Headers = []KV{{Key: "A", Value: "value"}}
	base.Auth.Type = AuthInherit
	draft := base.Clone()
	draft.Params = nil
	draft.Body = Body{Mode: BodyFormData, Form: []FormField{{Key: "sku", Value: "123"}}}
	draft.Auth = Auth{Type: AuthNone}
	c := NewScenario("anonymous", 401, base, draft)
	draft.Body.Form[0].Value = "modified"
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var saved Scenario
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Headers != nil || saved.Params == nil || saved.Auth == nil {
		t.Fatalf("overrides %s", data)
	}
	base.URL, base.Method, base.Headers[0].Value = "/v2/orders", MethodPost, "later"
	r := saved.Apply(base)
	if r.URL != base.URL || r.Method != MethodPost || r.Headers[0].Value != "later" || len(r.Params) != 0 || r.Body.Form[0].Value != "123" || r.Auth.Type != AuthNone {
		t.Fatalf("effective request %+v", r)
	}
	r.Headers[0].Value = "change"
	r.Body.Form[0].Value = "change"
	if base.Headers[0].Value != "later" || saved.Body.Form[0].Value != "123" {
		t.Fatal("aliased case or base")
	}
}

func TestExamplePreviewMasksValuesAndUnknownKeys(t *testing.T) {
	e := ExamplePreview(&Response{StatusCode: 409, Body: []byte(`{"items":[{"name":"private","id":12345}],"private-key":"token"}`)})
	if e.Status != 409 || !strings.Contains(e.Body, "items") || strings.Contains(e.Body, "private") || strings.Contains(e.Body, "12345") || strings.Contains(e.Body, "token") {
		t.Fatal(e)
	}
	for _, body := range []string{"plaintext", strings.Repeat(" ", 65536) + "{}"} {
		if ExamplePreview(&Response{Body: []byte(body)}).Body != "" {
			t.Fatal("opaque or large body stored")
		}
	}
}
