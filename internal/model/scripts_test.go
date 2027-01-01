package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestScriptListsRoundTripAndLegacyFallback(t *testing.T) {
	legacy := NewRequest("legacy")
	legacy.PreScript = "console.log('legacy');"
	legacy.TestScript = "pm.test('legacy', function() {});"
	if got := legacy.PreScriptList(); len(got) != 1 || got[0].ID != "legacy-pre" || !got[0].Enabled || got[0].Source != legacy.PreScript {
		t.Fatalf("legacy pre list = %#v", got)
	}
	if got := legacy.TestScriptList(); len(got) != 1 || got[0].ID != "legacy-test" || got[0].Source != legacy.TestScript {
		t.Fatalf("legacy test list = %#v", got)
	}

	r := NewRequest("multi")
	r.PreScripts = []Script{{ID: "one", Name: "Setup", Enabled: true, Source: "one"}, {ID: "two", Name: "Optional", Enabled: false, Source: "two"}}
	r.TestScripts = []Script{{ID: "test", Name: "Assertions", Enabled: true, Source: "test"}}
	r.SetPreScripts(r.PreScripts)
	r.SetTestScripts(r.TestScripts)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var got Request
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.PreScripts, r.PreScripts) || !reflect.DeepEqual(got.TestScripts, r.TestScripts) || got.PreScript != "one" || got.TestScript != "test" {
		t.Fatalf("round trip = %#v", got)
	}
	got.PreScripts[0].Source = "changed"
	if r.PreScripts[0].Source != "one" {
		t.Fatal("script list shares mutable storage")
	}
}

func TestNormalizeScriptsMaterializesOnlyLegacyFields(t *testing.T) {
	r := NewRequest("request")
	r.PreScript = "before"
	r.NormalizeScripts()
	if len(r.PreScripts) != 1 || r.PreScripts[0].Source != "before" {
		t.Fatalf("normalized request = %#v", r.PreScripts)
	}
	c := Collection{ID: "collection", TestScript: "after"}
	c.NormalizeScripts()
	if len(c.TestScripts) != 1 || c.TestScripts[0].Source != "after" {
		t.Fatalf("normalized collection = %#v", c.TestScripts)
	}
}
