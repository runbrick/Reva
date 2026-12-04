package vars

import (
	"reflect"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestUnclosedBracesBeforeValidPlaceholder(t *testing.T) {
	kvs := []model.KV{{Key: "ok", Value: "YES"}}
	if got := Expand("prefix {{unclosed {{ok}} suffix", kvs); got != "prefix {{unclosed YES suffix" {
		t.Fatalf("Expand = %q", got)
	}
	if got := Unresolved("prefix {{unclosed {{missing}} suffix", kvs); !reflect.DeepEqual(got, []string{"missing"}) {
		t.Fatalf("Unresolved = %v, want [missing]", got)
	}
}
