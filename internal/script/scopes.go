package script

import (
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/dop251/goja"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
)

// Scopes belongs to one send and is shared by its sequential script stages.
type Scopes struct {
	Collection, Environment, Iteration, Local []model.KV
	IterationOverrides                        bool
	Visualization                             string
	vault                                     map[string]string
	shared                                    bool // legacy single-slice RunPre and RunTests callers
}

// Values returns the variable snapshot for request expansion, excluding globals.
func (s *Scopes) Values() []model.KV {
	if s.shared {
		return s.Environment
	}
	if s.IterationOverrides {
		return slices.Concat(s.Collection, s.Environment, s.Iteration, s.Local)
	}
	return slices.Concat(s.Collection, s.Iteration, s.Environment, s.Local)
}

func (r *runner) effectiveVars() []model.KV {
	if r.scopes.shared {
		return slices.Concat(r.globals, r.scopes.Iteration, r.scopes.Environment)
	}
	return slices.Concat(r.globals, r.scopes.Values())
}

func (r *runner) scope(name string) *[]model.KV {
	switch name {
	case "globals":
		return &r.globals
	case "iterationData":
		return &r.scopes.Iteration
	case "collectionVariables":
		return &r.scopes.Collection
	case "variables":
		if !r.scopes.shared {
			return &r.scopes.Local
		}
	}
	return &r.scopes.Environment
}

func (r *runner) scopeValues(name string) []model.KV {
	if name == "variables" {
		return r.effectiveVars()
	}
	return *r.scope(name)
}

func (r *runner) scopeGet(name, key string) goja.Value {
	if value, ok := vars.Lookup(r.scopeValues(name), key); ok {
		return r.vm.ToValue(value)
	}
	return goja.Undefined()
}

func (r *runner) scopeSet(name, key, value string, unset bool) {
	target := r.scope(name)
	if unset {
		r.unsetKV(target, key)
	} else {
		r.setKV(target, key, value)
	}
	m := VarMutation{Key: key, Value: value, Unset: unset}
	switch name {
	case "environment":
		r.recordMutation(&r.envMutations, m)
	case "globals":
		r.recordMutation(&r.globalMutations, m)
	case "collectionVariables":
		if !r.scopes.shared {
			r.recordMutation(&r.collectionMutations, m)
		}
	}
}

// The native client never executes HTML, scripts, or external resources.
var (
	hiddenBlocks = regexp.MustCompile("(?is)<script\\b[^>]*>.*?</script\\s*>|<style\\b[^>]*>.*?</style\\s*>")
	lineBreaks   = regexp.MustCompile("(?i)<(?:br\\s*/?|/(?:p|div|tr|li|h[1-6]|section|pre))>")
	cells        = regexp.MustCompile("(?i)</t[dh]>")
	markup       = regexp.MustCompile("<[a-zA-Z/!][^>]*>")
)

func (s *Scopes) visualize(value string) {
	value = hiddenBlocks.ReplaceAllString(value, "")
	value = lineBreaks.ReplaceAllString(value, "\n")
	value = cells.ReplaceAllString(value, "  ")
	s.Visualization = strings.TrimSpace(html.UnescapeString(markup.ReplaceAllString(value, "")))
}
