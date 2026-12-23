package vars

import (
	"strings"

	"github.com/runbrick/reva/internal/model"
)

type PreviewKind uint8

const (
	PreviewStatic PreviewKind = iota
	PreviewMissing
	PreviewDynamic
	PreviewCycle
	PreviewLimit
)

type PreviewReference struct {
	Name string
	Kind PreviewKind
}

// PreviewSpan delimits bytes contributed by a substitution.
type PreviewSpan struct{ Start, End int }

type PreviewExpansion struct {
	Text  string
	Spans []PreviewSpan
	Ready bool
}

// PreviewResolver follows Expand's lookup order, recording what can be
// determined without evaluating a dynamic variable. It never runs generators.
type PreviewResolver struct {
	values     map[string]string
	seen       map[PreviewReference]bool
	References []PreviewReference
}

func NewPreviewResolver(rows []model.KV) *PreviewResolver {
	p := &PreviewResolver{values: make(map[string]string), seen: make(map[PreviewReference]bool)}
	for _, row := range rows {
		if !row.Disabled {
			p.values[row.Key] = row.Value
		}
	}
	return p
}

func (p *PreviewResolver) record(name string, kind PreviewKind) {
	ref := PreviewReference{Name: name, Kind: kind}
	if !p.seen[ref] {
		p.seen[ref] = true
		p.References = append(p.References, ref)
	}
}

func (p *PreviewResolver) Inspect(s string) {
	if strings.Contains(s, "{{") {
		p.scan(s, false)
	}
}

func (p *PreviewResolver) Expand(s string) PreviewExpansion {
	if !strings.Contains(s, "{{") {
		return PreviewExpansion{Text: s, Ready: true}
	}
	return p.scan(s, true)
}

func (p *PreviewResolver) scan(s string, capture bool) PreviewExpansion {
	var out strings.Builder
	var spans []PreviewSpan
	// Bound repeated substitutions and traversal of large nested values.
	budget := 1 << 20
	var visiting [MaxExpandDepth]string
	ready := true
	var walk func(string, int)
	walk = func(s string, depth int) {
		budget -= len(s) + 1
		if budget < 0 {
			p.record("", PreviewLimit)
			ready = false
			return
		}
		for {
			start := strings.Index(s, "{{")
			if start < 0 {
				break
			}
			end := strings.Index(s[start+2:], "}}")
			if end < 0 {
				break
			}
			end += start + 2
			if inner := strings.LastIndex(s[start+2:end], "{{"); inner >= 0 {
				start += 2 + inner
			}
			name := strings.TrimSpace(s[start+2 : end])
			if capture {
				out.WriteString(s[:start])
			}
			offset := out.Len()
			value, defined := p.values[name]
			switch {
			case depth == MaxExpandDepth:
				p.record(name, PreviewLimit)
				ready = false
			case name == "":
				ready = false
			case contains(visiting[:depth], name):
				p.record(name, PreviewCycle)
				ready = false
			case defined:
				p.record(name, PreviewStatic)
				visiting[depth] = name
				walk(value, depth+1)
			case IsDynamic(name):
				p.record(name, PreviewDynamic)
				ready = false
			default:
				p.record(name, PreviewMissing)
				ready = false
			}
			if budget < 0 {
				return
			}
			if capture && depth == 0 {
				spans = append(spans, PreviewSpan{offset, out.Len()})
			}
			s = s[end+2:]
		}
		if capture {
			out.WriteString(s)
		}
	}
	walk(s, 0)
	if !ready {
		return PreviewExpansion{}
	}
	return PreviewExpansion{Text: out.String(), Spans: spans, Ready: true}
}
