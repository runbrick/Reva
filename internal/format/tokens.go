package format

import (
	"encoding/json"
	"strings"

	"github.com/runbrick/reva/internal/jsonc"
)

// TokenKind is a syntax presentation category, independent of the active theme.
type TokenKind uint8

const (
	Plain TokenKind = iota
	Key
	String
	Number
	Literal
	Punctuation
	Comment
)

// Token identifies a byte range within one source line.
type Token struct {
	Start, End int
	Kind       TokenKind
}

// TokenizeJSON preserves every source byte and returns tokens per logical line.
// Invalid or incomplete JSON is deliberately plain, with no misleading colors.
// Call once when installing a response, never from a painter.
func TokenizeJSON(value string) [][]Token {
	return tokenizeJSON(value, json.Valid([]byte(jsonc.StripLineComments(value))))
}

// TokenizeJSONDraft highlights recognizable tokens even while a JSON document is incomplete.
func TokenizeJSONDraft(value string) [][]Token {
	return tokenizeJSON(value, true)
}

func tokenizeJSON(value string, highlight bool) [][]Token {
	lines := strings.Split(value, "\n")
	out := make([][]Token, len(lines))
	if !highlight {
		plain := make([]Token, len(lines))
		for i, line := range lines {
			plain[i].End = len(line)
			out[i] = plain[i : i+1 : i+1]
		}
		return out
	}
	// Share small blocks between adjacent lines. A full slice expression
	// prevents a caller appending to one line from overwriting the next.
	var block []Token
	for n, line := range lines {
		if len(line) == 0 {
			continue
		}
		if len(block) < 8 {
			block = make([]Token, min(1024, 8*(len(lines)-n)))
		}
		out[n] = block[:0]
		for i := 0; i < len(line); {
			start, kind := i, Plain
			switch line[i] {
			case ' ', '\t', '\r':
				i++
				for i < len(line) && (line[i] == ' ' || line[i] == '\t' || line[i] == '\r') {
					i++
				}
			case '"':
				kind = String
				i++
				closed := false
				for i < len(line) {
					b := line[i]
					i++
					if b == '\\' && i < len(line) {
						i++
					} else if b == '"' {
						closed = true
						break
					}
				}
				if !closed {
					out[n] = append(out[n], Token{Start: start, End: i, Kind: kind})
					continue
				}
				j := i
				for j < len(line) && (line[j] == ' ' || line[j] == '\t' || line[j] == '\r') {
					j++
				}
				// A key's colon can be on the following line in valid JSON.
				if j == len(line) || strings.HasPrefix(line[j:], "//") {
					for k := n + 1; k < len(lines); k++ {
						next := strings.TrimSpace(lines[k])
						if next != "" && !strings.HasPrefix(next, "//") {
							if next[0] == ':' {
								kind = Key
							}
							break
						}
					}
				} else if line[j] == ':' {
					kind = Key
				}
			case '{', '}', '[', ']', ':', ',':
				kind = Punctuation
				i++
			case '/':
				i++
				if i < len(line) && line[i] == '/' {
					kind = Comment
					i = len(line)
				}
			default:
				if line[start] == '-' || line[start] >= '0' && line[start] <= '9' {
					kind = Number
				}
				i++
				for i < len(line) && !strings.ContainsRune(" \t\r{}[]:,\"/", rune(line[i])) {
					i++
				}
				switch line[start:i] {
				case "true", "false", "null":
					kind = Literal
				}
			}
			out[n] = append(out[n], Token{Start: start, End: i, Kind: kind})
		}
		count := len(out[n])
		if count <= len(block) {
			block = block[count:]
		} else {
			block = nil
		}
		out[n] = out[n][:count:count]
	}
	return out
}
