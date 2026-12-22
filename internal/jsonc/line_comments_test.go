package jsonc

import (
	"strings"
	"testing"
)

func TestStripLineComments(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
	}{
		{"plain JSON", " { \"url\": \"https://example.test\" } \n", " { \"url\": \"https://example.test\" } \n"},
		{"strings and escapes", `{"a":"quote\"//text","b":"\\","//":"//"}// trailing`, `{"a":"quote\"//text","b":"\\","//":"//"}`},
		{"line endings", "// header\r\n[1,// comment\r2// comment\n]\r\n// end", "\r\n[1,\r2\n]\r\n"},
		{"token separation", "1//comment\n2", "1\n2"},
		{"block comment", "[/* comment */ 1]", "[/* comment */ 1]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripLineComments(tc.source); got != tc.want {
				t.Fatalf("StripLineComments() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIndentPreservesLineComments(t *testing.T) {
	for _, tc := range []struct{ source, want, json string }{
		{
			"// header\r\n{\r\n// field\r\n\"url\":\"https://example.test\",// inline\r\n\"n\":3.0,\"n\":4}\r\n// end",
			"// header\n{\n  // field\n  \"url\": \"https://example.test\", // inline\n  \"n\": 3.0,\n  \"n\": 4\n}\n// end",
			"{\n  \"url\": \"https://example.test\",\n  \"n\": 3.0,\n  \"n\": 4\n}",
		},
		{"[// empty\n// second\n]// end", "[ // empty\n  // second\n] // end", "[]"},
		{"{\"k\"// before colon\n:\"x y\"}", "{\n  \"k\" // before colon\n  : \"x y\"\n}", "{\n  \"k\": \"x y\"\n}"},
	} {
		got, err := Indent(tc.source)
		if err != nil || got != tc.want {
			t.Fatalf("Indent(%q) = %q, %v; want %q", tc.source, got, err, tc.want)
		}
		if again, err := Indent(got); err != nil || again != got {
			t.Fatalf("formatting again = %q, %v; want %q", again, err, got)
		}
		if plain, err := Indent(strings.TrimSpace(StripLineComments(got))); err != nil || plain != tc.json {
			t.Fatalf("formatted JSON content = %q, %v; want %q", plain, err, tc.json)
		}
	}
	for _, source := range []string{"[1, // trailing comma\n]", "1 // split\n2", "/* block */ 1"} {
		if _, err := Indent(source); err == nil {
			t.Errorf("Indent(%q) accepted invalid JSON", source)
		}
	}
}
