package responsejson

import (
	"reflect"
	"strings"
	"testing"
)

func TestCompareBodies(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		want                []Change
	}{
		{"numeric spelling and key order", `{"id":"42","count":2}`, `{"count":2.0,"id":"42"}`, nil},
		{"order update", `{"id":"42","count":2}`, `{"id":"42","count":3,"note":null}`, []Change{{Modified, "/count", "2", "3"}, {Added, "/note", "", "null"}}},
		{"deleted null", `{"note":null}`, `{}`, []Change{{Removed, "/note", "null", ""}}},
		{"array positions", `{"items":[1,2]}`, `{"items":[2,1]}`, []Change{{Modified, "/items/0", "1", "2"}, {Modified, "/items/1", "2", "1"}}},
		{"single row per subtree", `{"type":[1],"removed":{"a":42}}`, `{"type":false,"added":[{},{}]}`, []Change{{Added, "/added", "", "[{},{}]"}, {Removed, "/removed", `{"a":42}`, ""}, {Modified, "/type", "[1]", "false"}}},
		{"root type change", `[]`, `{}`, []Change{{Modified, "", "[]", "{}"}}},
		{"escape pointer", `{"a~/":[7]}`, `{"a~/":[7,8]}`, []Change{{Added, "/a~0~1/1", "", "8"}}},
		{"integer precision", `9007199254740993`, `9007199254740992`, []Change{{Modified, "", "9007199254740993", "9007199254740992"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diff, before, after := CompareBodies([]byte(tc.before), []byte(tc.after))
			if before != nil || after != nil || diff.Total() != len(tc.want) || !reflect.DeepEqual(diff.Rows, tc.want) {
				t.Fatalf("diff = %+v, errors = %v / %v, want %v", diff, before, after, tc.want)
			}
		})
	}
}

func TestCompareBodiesBounds(t *testing.T) {
	exact := []byte("[" + strings.Repeat(" ", maxBody-3) + "0]")
	over := append(append([]byte(nil), exact...), ' ')
	if diff, left, right := CompareBodies(exact, exact); left != nil || right != nil || diff.Total() != 0 {
		t.Fatalf("512 KiB: %+v, %v / %v", diff, left, right)
	}
	if diff, left, right := CompareBodies(over, []byte(`{"x":1,"x":2}`)); !IsDocumentLimit(left) || right != ErrInvalid || diff.Total() != 0 {
		t.Fatalf("oversized and ambiguous: %+v, %v / %v", diff, left, right)
	}
	many := []byte("[" + strings.Repeat("1,", MaxDiffRows) + "1]")
	diff, left, right := CompareBodies([]byte("[]"), many)
	if left != nil || right != nil || diff.Counts[Added] != MaxDiffRows+1 || len(diff.Rows) != MaxDiffRows {
		t.Fatalf("diff row cap: counts %v, rows %d, errors %v / %v", diff.Counts, len(diff.Rows), left, right)
	}
}

func TestLocateDiffValue(t *testing.T) {
	const body = "{\n  \"other\": [0, 1],\n  \"a~/\": [false, {\"你好\": \"值\"}]\n}"
	for pointer, want := range map[string]string{"": "{", "/a~0~1/1/你好": `"值"`, "/other/1": "1", "/a~0~1/1": "{"} {
		start, end, ok := Locate(body, pointer)
		if !ok || body[start:end] != want {
			t.Fatalf("Locate(%q) = %d:%d, %t, want %q", pointer, start, end, ok, want)
		}
	}
	if _, _, ok := Locate(body, "/a~0~1/01"); ok {
		t.Fatal("noncanonical array index matched")
	}
}
