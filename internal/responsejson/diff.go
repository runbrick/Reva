package responsejson

import (
	"encoding/json"
	"strconv"
	"strings"
)

const MaxDiffRows = 200

type ChangeKind int

const (
	Added ChangeKind = iota
	Removed
	Modified
)

type Change struct {
	Kind          ChangeKind
	Pointer       string
	Before, After string
}

type Diff struct {
	Counts [3]int
	Rows   []Change
}

func (d Diff) Total() int { return d.Counts[Added] + d.Counts[Removed] + d.Counts[Modified] }

// CompareBodies reports parser limits separately from malformed or ambiguous JSON.
func CompareBodies(before, after []byte) (diff Diff, beforeErr, afterErr error) {
	left, beforeErr := parseDocument(before)
	right, afterErr := parseDocument(after)
	if beforeErr == nil && afterErr == nil {
		diff.walk("", left.root, right.root)
	}
	return diff, beforeErr, afterErr
}

func IsDocumentLimit(err error) bool { return err == errDocumentLimit }

func (d *Diff) walk(path string, before, after *Value) {
	switch {
	case before == nil:
		d.record(Added, path, before, after)
	case after == nil:
		d.record(Removed, path, before, after)
	case before.kind != after.kind:
		d.record(Modified, path, before, after)
	case before.kind == Object:
		for _, key := range keys(before.object, after.object) {
			d.walk(path+"/"+encodeSegment.Replace(key), before.object[key], after.object[key])
		}
	case before.kind == Array:
		for i := range max(len(before.array), len(after.array)) {
			d.walk(path+"/"+strconv.Itoa(i), arrayValue(before.array, i), arrayValue(after.array, i))
		}
	case !equalScalar(before, after):
		d.record(Modified, path, before, after)
	}
}

func arrayValue(values []*Value, index int) *Value {
	if index < len(values) {
		return values[index]
	}
	return nil
}

func (d *Diff) record(kind ChangeKind, path string, before, after *Value) {
	d.Counts[kind]++
	if len(d.Rows) < MaxDiffRows {
		d.Rows = append(d.Rows, Change{kind, path, diffPreview(before), diffPreview(after)})
	}
}

func diffPreview(value *Value) string {
	if value == nil {
		return ""
	}
	if value.kind != Object && value.kind != Array {
		return value.Summary()
	}
	data, _ := json.Marshal(value.jsonValue())
	const limit = 80
	count := 0
	for offset := range string(data) {
		if count == limit {
			return string(data[:offset]) + "…"
		}
		count++
	}
	return string(data)
}

func (v *Value) jsonValue() any {
	switch v.kind {
	case Object:
		object := make(map[string]any, len(v.object))
		for key, value := range v.object {
			object[key] = value.jsonValue()
		}
		return object
	case Array:
		array := make([]any, len(v.array))
		for i, value := range v.array {
			array[i] = value.jsonValue()
		}
		return array
	case String:
		return v.text
	default:
		return json.RawMessage(v.text)
	}
}

// Locate returns the byte span of a value in the displayed JSON. The pointer
// comes from a validated document, while the display text may be indented.
func Locate(body, pointer string) (start, end int, ok bool) {
	parts, ok := pointerSegments(pointer)
	if !ok {
		return 0, 0, false
	}
	return locateValue(json.NewDecoder(strings.NewReader(body)), body, parts)
}

func locateValue(decoder *json.Decoder, body string, parts []string) (int, int, bool) {
	decoder.UseNumber()
	if len(parts) == 0 {
		start := int(decoder.InputOffset())
		start += len(body[start:]) - len(strings.TrimLeft(body[start:], " \t\r\n:,"))
		// Highlight the start of containers, or the whole scalar.
		token, err := decoder.Token()
		if err != nil {
			return 0, 0, false
		}
		if _, container := token.(json.Delim); container {
			return start, start + 1, true
		}
		return start, int(decoder.InputOffset()), true
	}
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') && token != json.Delim('[') {
		return 0, 0, false
	}
	var skip json.RawMessage
	for i := 0; decoder.More(); i++ {
		key := strconv.Itoa(i)
		if token == json.Delim('{') {
			name, err := decoder.Token()
			if err != nil {
				break
			}
			key = name.(string)
		}
		if key == parts[0] {
			return locateValue(decoder, body, parts[1:])
		}
		if err := decoder.Decode(&skip); err != nil {
			break
		}
	}
	return 0, 0, false
}
