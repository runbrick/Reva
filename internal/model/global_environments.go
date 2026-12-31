package model

import (
	"cmp"
	"slices"
)

// MigratedCollectionID names the collection created to hold former global
// environments when there is no other collection. It is fixed so that every
// synchronized device creates the same one.
const MigratedCollectionID = "migrated-environments"

// MoveGlobalEnvironments copies former global environments into each collection
// that showed them, keeping their IDs so module URLs and run presets still
// resolve. activeID is the former application-wide selection, adopted by
// collections that never chose their own. fallbackName names the collection
// created when cols is empty. The input collections are not modified.
func MoveGlobalEnvironments(cols []Collection, envs []Environment, activeID, fallbackName string) []Collection {
	out := slices.Clone(cols)
	if len(envs) == 0 {
		return out
	}
	envs = slices.Clone(envs)
	slices.SortFunc(envs, func(a, b Environment) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	if len(out) == 0 {
		out = []Collection{{Version: SchemaVersion, ID: MigratedCollectionID, Name: fallbackName}}
	}
	for i := range out {
		scope := out[i].EnvironmentScope.Clone()
		unchosen := scope == nil
		if unchosen {
			scope = &CollectionEnvironmentScope{}
		}
		for _, env := range envs {
			if scope.VisibleIDs != nil && !slices.Contains(scope.VisibleIDs, env.ID) {
				continue
			}
			if _, ok := scope.FindLocal(env.ID); ok {
				continue
			}
			env.Variables = slices.Clone(env.Variables)
			scope.Local = append(scope.Local, env)
		}
		if unchosen {
			if _, ok := scope.FindLocal(activeID); ok {
				scope.ActiveID = activeID
			}
		} else if _, ok := scope.FindLocal(scope.ActiveID); !ok {
			scope.ActiveID = ""
		}
		// "Shows no global environments" marks the collection as migrated, so a
		// retry after a partial failure cannot add the hidden ones.
		scope.VisibleIDs = []string{}
		out[i].EnvironmentScope = scope
	}
	return out
}

// MoveGlobalVariables copies former global variables into every collection.
// Globals had the lowest precedence, so a collection's own enabled value wins.
// fallbackName names the collection created when cols is empty. The input
// collections are not modified.
func MoveGlobalVariables(cols []Collection, globals []KV, fallbackName string) []Collection {
	out := slices.Clone(cols)
	if len(globals) == 0 {
		return out
	}
	if len(out) == 0 {
		out = []Collection{{Version: SchemaVersion, ID: MigratedCollectionID, Name: fallbackName}}
	}
	for i := range out {
		enabled, present := map[string]bool{}, map[string]bool{}
		for _, row := range out[i].Variables {
			present[row.Key] = true
			enabled[row.Key] = enabled[row.Key] || !row.Disabled
		}
		rows := slices.Clone(out[i].Variables)
		for _, row := range globals {
			if row.Key == "" || enabled[row.Key] || row.Disabled && present[row.Key] {
				continue
			}
			rows = append(rows, row)
		}
		out[i].Variables = rows
	}
	return out
}
