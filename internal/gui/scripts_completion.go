package gui

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

type scriptCompletion struct {
	name string
	call bool
}

func scriptCalls(names ...string) []scriptCompletion {
	calls := make([]scriptCompletion, 0, len(names))
	for _, name := range names {
		calls = append(calls, scriptCompletion{name: name, call: true})
	}
	return calls
}

var scopeCalls = scriptCalls("get", "set", "has", "unset", "replaceIn", "toObject", "clear")

var scriptMemberCompletions = map[string][]scriptCompletion{
	"pm":                     {{name: "request"}, {name: "response"}, {name: "variables"}, {name: "environment"}, {name: "sendRequest", call: true}, {name: "test", call: true}, {name: "expect", call: true}, {name: "globals"}, {name: "collectionVariables"}, {name: "iterationData"}, {name: "info"}, {name: "cookies"}, {name: "visualizer"}, {name: "vault"}, {name: "uuid", call: true}, {name: "getTimestamp", call: true}},
	"pm.info":                {{name: "eventName"}, {name: "requestName"}, {name: "requestId"}, {name: "iteration"}, {name: "iterationCount"}},
	"pm.cookies":             scriptCalls("get", "has", "toObject", "jar"),
	"pm.vault":               scriptCalls("get", "set", "unset"),
	"pm.visualizer":          scriptCalls("set", "clear"),
	"pm.test":                scriptCalls("index", "skip"),
	"pm.globals":             scopeCalls,
	"pm.collectionVariables": scopeCalls,
	"pm.iterationData":       scopeCalls,
	"pm.request.url":         {{name: "query"}, {name: "getPath", call: true}, {name: "getHost", call: true}, {name: "getQueryString", call: true}, {name: "getPathWithQuery", call: true}, {name: "toString", call: true}},
	"pm.request.url.query":   scriptCalls("get", "has", "add", "upsert", "remove", "all", "toObject", "each", "count", "idx", "find", "map", "filter", "toJSON"),
	"CryptoJS":               append(scriptCalls("MD5", "SHA1", "SHA256", "SHA512", "HmacSHA256", "HmacSHA512"), scriptCompletion{name: "AES"}, scriptCompletion{name: "enc"}),
	"JSON5":                  scriptCalls("parse", "stringify"),
	"jsonpath":               scriptCalls("query", "value", "paths", "nodes", "parent"),
	"uuid":                   scriptCalls("v1", "v4", "v5", "validate", "parse", "stringify"),
	"sm":                     {{name: "sm2"}, {name: "sm3", call: true}, {name: "sm4"}},
	"request":                {{name: "url"}, {name: "method"}, {name: "headers"}, {name: "data"}},
	"pm.request":             {{name: "url"}, {name: "method"}, {name: "headers"}, {name: "body"}, {name: "toJSON", call: true}},
	"pm.request.body":        {{name: "mode"}, {name: "raw"}, {name: "urlencoded"}, {name: "formdata"}, {name: "update", call: true}},
	"CryptoJS.enc":           {{name: "Utf8"}, {name: "Base64"}, {name: "Hex"}, {name: "Latin1"}},
	"CryptoJS.AES":           scriptCalls("encrypt", "decrypt"),
	"chai":                   scriptCalls("expect", "assert"),
	"Buffer":                 scriptCalls("from", "alloc", "concat", "isBuffer", "byteLength"),
	"sm.sm2":                 scriptCalls("generateKeyPairHex", "doEncrypt", "doDecrypt", "doSignature", "doVerifySignature"),
	"sm.sm4":                 scriptCalls("encrypt", "decrypt"),
	"postman":                scriptCalls("getEnvironmentVariable", "setEnvironmentVariable", "clearEnvironmentVariable", "getGlobalVariable", "setGlobalVariable", "clearGlobalVariable"),
	"pm.request.headers":     scriptCalls("add", "upsert", "remove", "get", "has", "all", "toObject", "each", "count", "idx", "find", "map", "filter", "toJSON"),
	"pm.variables":           scopeCalls,
	"pm.environment":         scopeCalls,
	"pm.response":            {{name: "code"}, {name: "status"}, {name: "responseTime"}, {name: "headers"}, {name: "text", call: true}, {name: "json", call: true}, {name: "to"}, {name: "responseSize"}, {name: "size", call: true}, {name: "toJSON", call: true}, {name: "captureJSON", call: true}, {name: "hasJSONField", call: true}, {name: "jsonFieldEquals", call: true}},
	"pm.response.headers":    scriptCalls("get", "has", "all", "toObject", "each", "count", "idx", "find", "map", "filter", "toJSON"),
	"pm.response.to":         {{name: "have"}, {name: "be"}, {name: "equal", call: true}},
	"pm.response.to.have":    scriptCalls("status", "header", "body", "jsonBody"),
	"console":                {{name: "log", call: true}, {name: "debug", call: true}, {name: "info", call: true}, {name: "warn", call: true}, {name: "error", call: true}},
	"moment":                 {{name: "utc", call: true}, {name: "unix", call: true}, {name: "isMoment", call: true}},
	"Math":                   {{name: "floor", call: true}, {name: "ceil", call: true}, {name: "round", call: true}, {name: "abs", call: true}, {name: "max", call: true}, {name: "min", call: true}, {name: "random", call: true}},
	"Date":                   {{name: "now", call: true}, {name: "parse", call: true}},
	"JSON":                   {{name: "parse", call: true}, {name: "stringify", call: true}},
	"Object":                 {{name: "keys", call: true}, {name: "create", call: true}},
	"Array":                  {{name: "isArray", call: true}},
}

var scriptRootCompletions = append([]scriptCompletion{
	{name: "pm"}, {name: "console"}, {name: "Math"}, {name: "Date"},
	{name: "JSON"}, {name: "Object"}, {name: "Array"}, {name: "parseInt", call: true},
	{name: "parseFloat", call: true}, {name: "var"}, {name: "function"},
	{name: "return"}, {name: "if"}, {name: "true"}, {name: "false"},
	{name: "request"}, {name: "moment", call: true}, {name: "require", call: true},
	{name: "async"}, {name: "await"},
	{name: "CryptoJS"}, {name: "JSON5"}, {name: "jsonpath"}, {name: "uuid"}, {name: "chai"}, {name: "sm"}, {name: "Buffer"}, {name: "JSEncrypt"}, {name: "X2JS"}, {name: "postman"}, {name: "x2js"}, {name: "JSONPath", call: true},
}, scriptCalls("uuidv4", "dayjs", "xml2Json", "json2Xml", "md5", "base64", "unbase64", "lower", "length", "substr", "concat", "encodeURIComponent", "decodeURIComponent", "btoa", "atob", "setTimeout", "setInterval", "setImmediate", "clearTimeout", "clearInterval", "clearImmediate")...)

func (v *scriptCodeEditor) updateCompletions(tests bool) {
	value := v.editor.String()
	selection := v.editor.Selection()
	v.completions = v.completions[:0]
	if selection.Start != selection.End {
		return
	}
	caret := v.editor.ByteOffset(v.editor.Caret())
	start := caret
	for start > 0 && (scriptWord(value[start-1]) || value[start-1] == '.') {
		start--
	}
	query := value[start:caret]
	if query != v.query || start != v.start {
		v.dismissed, v.selected = false, 0
	}
	v.query, v.start = query, start
	if v.accepted {
		v.dismissed, v.accepted = true, false
	}
	if query == "" || v.inScriptCommentOrString(value, caret) {
		return
	}
	qualifier, prefix, member := "", query, false
	if dot := strings.LastIndexByte(query, '.'); dot >= 0 {
		qualifier, prefix, member = query[:dot], query[dot+1:], true
	}
	var choices []scriptCompletion
	if member {
		choices = scriptMemberCompletions[qualifier]
		if !tests && strings.HasPrefix(qualifier, "pm.response") {
			return
		}
	} else if len(prefix) >= 2 {
		choices = scriptRootCompletions
	}
	for _, choice := range choices {
		if !tests && qualifier == "pm" && choice.name == "response" {
			continue
		}
		if strings.HasPrefix(choice.name, prefix) && choice.name != prefix && len(v.completions) < 6 {
			v.completions = append(v.completions, choice)
		} else if prefix == "" && len(v.completions) < 6 {
			v.completions = append(v.completions, choice)
		}
	}
	if v.selected >= len(v.completions) {
		v.selected = 0
	}
}

func (v *scriptCodeEditor) inScriptCommentOrString(value string, caret int) bool {
	line := strings.Count(value[:caret], "\n")
	if line >= len(v.runs) {
		return false
	}
	start := strings.LastIndexByte(value[:caret], '\n') + 1
	for _, run := range v.runs[line] {
		if run.start <= caret-start-1 && caret-start-1 < run.end && (run.kind == scriptComment || run.kind == scriptString) {
			return true
		}
	}
	return false
}

func (v *scriptCodeEditor) acceptCompletion() {
	if len(v.completions) == 0 || v.selected >= len(v.completions) {
		return
	}
	choice := v.completions[v.selected]
	caret := v.editor.ByteOffset(v.editor.Caret())
	start := caret - len(v.query)
	if dot := strings.LastIndexByte(v.query, '.'); dot >= 0 {
		start += dot + 1
	}
	insert := choice.name
	if choice.call {
		insert += "()"
	}
	v.editor.ReplaceRange(text.Range{Start: v.editor.RuneIndex(start), End: v.editor.Caret()}, insert)
	if choice.call {
		v.editor.MoveTo(v.editor.Caret()-1, false)
	}
	v.dismissed, v.accepted = true, true
}

func (v *scriptCodeEditor) drawCompletions(d *ui.DrawContext) {
	caret, ok := v.view.CaretBounds()
	if !ok {
		return
	}
	const rowHeight float32 = Space6
	width := min(Space6*12, d.Rect.Width-Space4)
	height := float32(len(v.completions))*rowHeight + Space1
	x := min(max(caret.X, d.Rect.X+Space2), d.Rect.X+d.Rect.Width-width-Space2)
	y := caret.Y + caret.Height
	if y+height > d.Rect.Y+d.Rect.Height-Space1 {
		y = caret.Y - height
	}
	y = max(d.Rect.Y+Space1, y)
	v.popup = gfx.Rect{X: x, Y: y, Width: width, Height: height}
	d.Canvas.PushLayer(1)
	defer d.Canvas.PopLayer()
	d.Canvas.RoundedBorder(v.popup, d.Theme.Metrics.RadiusControl, 1, d.Theme.Border, d.Theme.Popover)
	for i, option := range v.completions {
		row := gfx.Rect{X: x + 1, Y: y + Space1/2 + float32(i)*rowHeight, Width: width - 2, Height: rowHeight}
		color := d.Theme.Foreground
		if i == v.selected {
			d.Canvas.Fill(row, d.Theme.Accent)
			color = d.Theme.AccentForeground
		}
		label := option.name
		if option.call {
			label += "()"
		}
		d.Canvas.Label(label, row.Inset(gfx.Insets{Left: Space2}), gfx.TextStyle{Size: d.Theme.Metrics.FontSizeS, Color: color, Mono: true})
		d.Canvas.HitWithOptions(v.input.Parts().At(10+i), row, label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand})
	}
}
