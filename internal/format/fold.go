package format

import "strings"

// JSONFold describes one collapsible JSON object or array spanning multiple lines.
// Header and LastLine are zero-based logical line indexes into the source string.
// Folds returned by JSONFolds are sorted in strictly ascending Header order.
type JSONFold struct {
	Header     int
	LastLine   int
	LineStart  int
	OpenOffset int
	LineEnd    int
	CloseEnd   int
	CloseChar  byte
	HasComma   bool
	ItemCount  int
}

type jsonFoldFrame struct {
	slot        int
	openChar    byte
	headerLine  int
	items       int
	expectValue bool
}

// JSONFolds scans formatted JSON text and returns all multi-line object and
// array fold ranges in strictly ascending Header order. Single-line containers
// such as {} or [] are omitted. Malformed delimiter nesting returns nil; an
// unclosed outer container (such as a display-truncated JSON prefix) is simply
// omitted while complete inner containers remain foldable.
func JSONFolds(value string) []JSONFold {
	if value == "" {
		return nil
	}
	var candidates []JSONFold
	var stack []jsonFoldFrame
	line, lineStart := 0, 0
	inString, escaped := false, false

	for i := 0; i < len(value); i++ {
		b := value[i]
		if inString {
			if escaped {
				escaped = false
			} else if b == '\\' {
				escaped = true
			} else if b == '"' {
				inString = false
			} else if b == '\n' {
				line++
				lineStart = i + 1
			}
			continue
		}
		switch b {
		case '\n':
			line++
			lineStart = i + 1
		case ' ', '\t', '\r':
		case '"':
			if top := len(stack) - 1; top >= 0 && stack[top].expectValue {
				stack[top].items++
				stack[top].expectValue = false
			}
			inString = true
		case '{', '[':
			if top := len(stack) - 1; top >= 0 && stack[top].expectValue {
				stack[top].items++
				stack[top].expectValue = false
			}
			slot := len(candidates)
			candidates = append(candidates, JSONFold{
				Header:     line,
				LastLine:   -1,
				LineStart:  lineStart,
				OpenOffset: i,
				LineEnd:    jsonLineEnd(value, i),
				CloseChar:  jsonMatchingClose(b),
			})
			stack = append(stack, jsonFoldFrame{
				slot:        slot,
				openChar:    b,
				headerLine:  line,
				expectValue: true,
			})
		case '}', ']':
			top := len(stack) - 1
			if top < 0 || jsonMatchingClose(stack[top].openChar) != b {
				return nil
			}
			frame := stack[top]
			stack = stack[:top]
			if line > frame.headerLine {
				closeEnd := jsonLineEnd(value, i)
				hasComma := false
				for j := i + 1; j < closeEnd; j++ {
					if value[j] == ' ' || value[j] == '\t' {
						continue
					}
					hasComma = value[j] == ','
					break
				}
				candidates[frame.slot].LastLine = line
				candidates[frame.slot].CloseEnd = closeEnd
				candidates[frame.slot].HasComma = hasComma
				candidates[frame.slot].ItemCount = frame.items
			}
		case ',':
			if top := len(stack) - 1; top >= 0 {
				stack[top].expectValue = true
			}
		case ':':
		case '/':
			if i+1 < len(value) && value[i+1] == '/' {
				if n := strings.IndexByte(value[i:], '\n'); n >= 0 {
					i += n - 1
				} else {
					i = len(value)
				}
			}
		default:
			if top := len(stack) - 1; top >= 0 && stack[top].expectValue {
				stack[top].items++
				stack[top].expectValue = false
			}
		}
	}

	out := candidates[:0]
	lastHeader := -1
	for _, fold := range candidates {
		if fold.LastLine <= fold.Header || fold.Header == lastHeader {
			continue
		}
		out = append(out, fold)
		lastHeader = fold.Header
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func jsonMatchingClose(open byte) byte {
	if open == '{' {
		return '}'
	}
	return ']'
}

func jsonLineEnd(value string, from int) int {
	end := len(value)
	if nl := strings.IndexByte(value[from:], '\n'); nl >= 0 {
		end = from + nl
	}
	if end > from && value[end-1] == '\r' {
		end--
	}
	return end
}
