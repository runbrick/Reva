package format

import (
	"reflect"
	"testing"
)

func TestJSONFoldsNestedObjectsAndArrays(t *testing.T) {
	input := `{
  "bytes": 42,
  "headers": {
    "Accept-Encoding": [
      "gzip"
    ],
    "emptyObj": {},
    "emptyArr": [],
    "quoted": "{[not a fold]} \"escaped\" \\",
    "Content-Type": [
      "application/json"
    ]
  }
}`
	got := JSONFolds(input)
	if len(got) != 4 {
		t.Fatalf("len(JSONFolds) = %d, want 4: %+v", len(got), got)
	}
	wantSummary := []struct {
		header, last int
		closeChar    byte
		hasComma     bool
		items        int
	}{
		{0, 13, '}', false, 2},
		{2, 12, '}', false, 5},
		{3, 5, ']', true, 1},
		{9, 11, ']', false, 1},
	}
	for i, want := range wantSummary {
		f := got[i]
		if f.Header != want.header || f.LastLine != want.last || f.CloseChar != want.closeChar || f.HasComma != want.hasComma || f.ItemCount != want.items {
			t.Errorf("fold[%d] = %+v, want %+v", i, f, want)
		}
		if f.OpenOffset < f.LineStart || f.OpenOffset >= f.LineEnd {
			t.Errorf("fold[%d] open offset %d outside line [%d,%d)", i, f.OpenOffset, f.LineStart, f.LineEnd)
		}
		if input[f.OpenOffset] != '{' && input[f.OpenOffset] != '[' {
			t.Errorf("fold[%d] char at OpenOffset = %q", i, input[f.OpenOffset])
		}
		if f.CloseEnd <= f.LineEnd || f.CloseEnd > len(input) {
			t.Errorf("fold[%d] invalid CloseEnd %d", i, f.CloseEnd)
		}
	}
}

func TestJSONFoldsTruncatedPrefixKeepsCompleteInnerBlocks(t *testing.T) {
	input := "{\n  \"done\": [\n    1,\n    2\n  ],\n  \"partial\": {\n    \"a\": 1"
	got := JSONFolds(input)
	if len(got) != 1 {
		t.Fatalf("len(JSONFolds) = %d, want 1: %+v", len(got), got)
	}
	if got[0].Header != 1 || got[0].LastLine != 4 || got[0].CloseChar != ']' || !got[0].HasComma || got[0].ItemCount != 2 {
		t.Fatalf("unexpected fold for truncated JSON: %+v", got[0])
	}
}

func TestJSONFoldsEdgeCases(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"single line object", `{"a":1,"b":[2,3]}`},
		{"empty containers", `{}`},
		{"mismatched delimiters", "{\n  \"a\": [\n  }\n]"},
		{"unexpected closer", "}\n{"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := JSONFolds(tc.input); got != nil {
				t.Fatalf("JSONFolds(%q) = %+v, want nil", tc.input, got)
			}
		})
	}
}

func TestJSONFoldsCRLFAndUTF8Keys(t *testing.T) {
	input := "{\r\n  \"数据\": [\r\n    {\r\n      \"名称\": \"测试\"\r\n    }\r\n  ]\r\n}"
	got := JSONFolds(input)
	wantLines := [][2]int{{0, 6}, {1, 5}, {2, 4}}
	var gotLines [][2]int
	for _, f := range got {
		gotLines = append(gotLines, [2]int{f.Header, f.LastLine})
		if input[f.LineEnd-1] == '\r' || input[f.CloseEnd-1] == '\r' {
			t.Errorf("fold %+v included CR in LineEnd/CloseEnd", f)
		}
	}
	if !reflect.DeepEqual(gotLines, wantLines) {
		t.Fatalf("lines = %v, want %v", gotLines, wantLines)
	}
}
