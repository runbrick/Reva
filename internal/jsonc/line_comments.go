// Package jsonc handles JSON documents with optional // line comments.
package jsonc

import (
	"bytes"
	"encoding/json"
	"iter"
	"strings"
)

// StripLineComments removes comments outside strings while preserving line
// endings and token boundaries. It leaves JSON validation to the caller.
func StripLineComments(source string) string {
	var out strings.Builder
	last := 0
	for start, end := range lineComments(source) {
		out.WriteString(source[last:start])
		last = end
	}
	if last == 0 {
		return source
	}
	out.WriteString(source[last:])
	return out.String()
}

func lineComments(source string) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		if !strings.Contains(source, "//") {
			return
		}
		inString := false
		for i := 0; i < len(source); i++ {
			if inString {
				switch source[i] {
				case '\\':
					i++
				case '"':
					inString = false
				}
				continue
			}
			switch source[i] {
			case '"':
				inString = true
			case '/':
				if i+1 < len(source) && source[i+1] == '/' {
					end := len(source)
					if n := strings.IndexAny(source[i:], "\r\n"); n >= 0 {
						end = i + n
					}
					if !yield(i, end) {
						return
					}
					i = end - 1
				}
			}
		}
	}
}

// Indent indents JSON by two spaces and retains // comments in source order.
func Indent(source string) (string, error) {
	var out bytes.Buffer
	stripped := StripLineComments(source)
	commented := stripped != source
	if commented {
		stripped = strings.TrimRight(stripped, " \t\r\n")
	}
	if err := json.Indent(&out, []byte(stripped), "", "  "); err != nil {
		return "", err
	}
	pretty := out.String()
	if !commented {
		return pretty, nil
	}
	return restoreComments(source, pretty), nil
}

// json.Indent preserves all non-whitespace bytes in order, so each comment
// can be restored between the same tokens without decoding the document.
func restoreComments(source, pretty string) string {
	var out strings.Builder
	last, pos, written := 0, 0, 0
	afterComment := false
	writePretty := func(end int) {
		if end == written {
			return
		}
		part := pretty[written:end]
		if afterComment {
			gap := len(part) - len(strings.TrimLeft(part, " \t\r\n"))
			if !strings.Contains(part[:gap], "\n") {
				out.WriteByte('\n')
				out.WriteString(lineIndent(pretty, written))
				part = part[gap:]
			}
		}
		out.WriteString(part)
		written = end
	}
	for start, end := range lineComments(source) {
		between := source[last:start]
		for i := 0; i < len(between); i++ {
			if isSpace(between[i]) {
				continue
			}
			for isSpace(pretty[pos]) {
				pos++
			}
			pos++
		}
		writePretty(pos)
		line := between[strings.LastIndexAny(between, "\r\n")+1:]
		if strings.TrimSpace(line) != "" {
			out.WriteByte(' ')
		} else {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			indent := ""
			if pos > 0 {
				indent = lineIndent(pretty, pos)
				switch pretty[pos-1] {
				case '{', '[':
					indent += "  "
				}
			}
			out.WriteString(indent)
		}
		out.WriteString(source[start:end])
		last = end
		afterComment = true
	}
	writePretty(len(pretty))
	return out.String()
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

func lineIndent(source string, pos int) string {
	line := source[strings.LastIndexByte(source[:pos], '\n')+1:]
	return line[:len(line)-len(strings.TrimLeft(line, " "))]
}
