package execution_test

import (
	"context"
	"testing"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/model"
)

func TestStripJSONCommentsBeforePreScriptIsConfigurable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		strip bool
		want  string
	}{
		{name: "preserve by default", want: `{"ok":true} // note`},
		{name: "strip when enabled", strip: true, want: `{"ok":true} `},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := model.NewRequest("json-comments")
			req.URL = "https://example.test/"
			req.Body = model.Body{Mode: model.BodyJSON, Text: `{"ok":true} // note`}
			req.PreScript = `pm.request.headers.upsert({key:"X-Body", value:pm.request.body.raw});`
			var sent model.Request
			p := newPlan(t, execution.Input{Request: req, Settings: model.Settings{StripJSONComments: tc.strip}})
			r := p.Run(context.Background(), requestFunc(func(_ context.Context, got model.Request, _ []model.KV) (model.Response, error) {
				sent = got
				return model.Response{StatusCode: 200}, nil
			}))
			if r.Failed() {
				t.Fatalf("execution failed: %+v", r)
			}
			if got := headerValue(sent.Headers, "X-Body"); got != tc.want {
				t.Fatalf("script body = %q, want %q", got, tc.want)
			}
		})
	}
}
