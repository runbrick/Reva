package model

import (
	"encoding/json"
	"slices"
)

// Scenario replaces only edited sections. A present empty section explicitly
// clears the base. Method, path, scripts and transport always come from the base.
type Scenario struct {
	Name     string `json:"name"`
	Expected int    `json:"expected,omitempty"`
	Params   *[]KV  `json:"params,omitempty"`
	Headers  *[]KV  `json:"headers,omitempty"`
	Body     *Body  `json:"body,omitempty"`
	Auth     *Auth  `json:"auth,omitempty"`
}

type ResponseExample struct {
	Name   string `json:"name"`
	Status int    `json:"status"`
	Body   string `json:"body,omitempty"`
}

func (s Scenario) Apply(base Request) Request {
	if s.Params != nil {
		base.Params = *s.Params
	}
	if s.Headers != nil {
		base.Headers = *s.Headers
	}
	if s.Body != nil {
		base.Body = *s.Body
	}
	if s.Auth != nil {
		base.Auth = *s.Auth
	}
	return base.Clone()
}

func (s Scenario) Clone() Scenario {
	r := s.Apply(Request{})
	if s.Params != nil {
		s.Params = &r.Params
		if r.Params == nil {
			r.Params = []KV{}
		}
	}
	if s.Headers != nil {
		s.Headers = &r.Headers
		if r.Headers == nil {
			r.Headers = []KV{}
		}
	}
	if s.Body != nil {
		s.Body = &r.Body
	}
	if s.Auth != nil {
		s.Auth = &r.Auth
	}
	return s
}

func NewScenario(name string, expected int, base, draft Request) Scenario {
	s := Scenario{Name: name, Expected: expected}
	if !slices.Equal(base.Params, draft.Params) {
		s.Params = &draft.Params
	}
	if !slices.Equal(base.Headers, draft.Headers) {
		s.Headers = &draft.Headers
	}
	if !sameBody(base.Body, draft.Body) {
		s.Body = &draft.Body
	}
	if base.Auth != draft.Auth {
		s.Auth = &draft.Auth
	}
	return s.Clone()
}

func sameBody(a, b Body) bool {
	return a.Mode == b.Mode && a.Text == b.Text && a.ContentType == b.ContentType && a.FilePath == b.FilePath && slices.Equal(a.Form, b.Form) && slices.Equal(a.URLEncoded, b.URLEncoded)
}

// ExamplePreview intentionally drops metadata, opaque bodies and all JSON
// scalars. Only common schema keys survive, since keys may themselves be PII.
func ExamplePreview(r *Response) ResponseExample {
	e := ResponseExample{Status: r.StatusCode}
	var v any
	if len(r.Body) <= 64<<10 && json.Unmarshal(r.Body, &v) == nil {
		if data, err := json.Marshal(maskExample(v, 0)); err == nil && len(data) <= 64<<10 {
			e.Body = string(data)
		}
	}
	return e
}
func maskExample(v any, depth int) any {
	if depth >= 16 {
		return "***"
	}
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any)
		for k, val := range x {
			switch k {
			case "id", "name", "order", "orderId", "status", "code", "message", "error", "data", "items", "quantity", "price", "success", "created", "result", "errors", "total", "sku":
				out[k] = maskExample(val, depth+1)
			default:
				out["***"] = "***"
			}
		}
		return out
	case []any:
		for i := range x {
			x[i] = maskExample(x[i], depth+1)
		}
		return x
	}
	return "***"
}
