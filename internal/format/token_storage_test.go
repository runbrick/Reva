package format

import (
	"strings"
	"testing"
)

func TestTokenLinesHaveIndependentCapacity(t *testing.T) {
	for _, doc := range []string{"[\n" + strings.Repeat("  1,\n", 2000) + "  0\n]", "not\nvalid"} {
		lines := TokenizeJSON(doc)
		for i := 0; i+1 < len(lines); i++ {
			next := lines[i+1][0]
			lines[i] = append(lines[i], Token{Start: 99})
			if lines[i+1][0] != next {
				t.Fatal("append changed following line")
			}
		}
	}
}
