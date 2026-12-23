package vars

import (
	"slices"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestPreviewResolverLeavesDynamicValuesForSend(t *testing.T) {
	resolver := NewPreviewResolver([]model.KV{
		{Key: "host", Value: "fallback.example"},
		{Key: "host", Value: "disabled.example", Disabled: true},
		{Key: "base", Value: "https://{{host}}"},
		{Key: "self", Value: "{{self}}"},
		{Key: "deferred", Value: "{{$uuid}}"},
		{Key: "$timestamp", Value: "manual"},
	})
	got := resolver.Expand("{{base}}/orders/{{$timestamp}}")
	if !got.Ready || got.Text != "https://fallback.example/orders/manual" || len(got.Spans) != 2 ||
		got.Text[got.Spans[0].Start:got.Spans[0].End] != "https://fallback.example" ||
		got.Text[got.Spans[1].Start:got.Spans[1].End] != "manual" {
		t.Fatalf("static expansion = %+v", got)
	}
	if got := resolver.Expand("{{self}}/{{deferred}}/{{absent}}"); got.Ready || got.Text != "" {
		t.Fatalf("unexpected partially resolved display text: %+v", got)
	}
	for _, ref := range []PreviewReference{
		{Name: "$timestamp", Kind: PreviewStatic},
		{Name: "$uuid", Kind: PreviewDynamic},
		{Name: "self", Kind: PreviewCycle},
		{Name: "absent", Kind: PreviewMissing},
	} {
		if !slices.Contains(resolver.References, ref) {
			t.Fatalf("missing reference %+v in %+v", ref, resolver.References)
		}
	}
}
