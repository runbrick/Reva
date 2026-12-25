// Package outline projects immutable collection snapshots onto navigation data.
// Values expose neither mutable model pointers nor credentials and request bodies.
package outline

import "github.com/runbrick/reva/internal/model"

type Collection struct {
	ID, Name string
	Items    Tree
}

type Tree struct{ items []model.Item }

type Node struct {
	ID, Name, ModuleID string
	Type               model.ItemType
	Method             model.Method
	HasRequest         bool
	Items              Tree
}

// From requires the caller to replace, never mutate, published model trees.
func From(c model.Collection) Collection {
	return Collection{ID: c.ID, Name: c.Name, Items: Tree{c.Items}}
}

func (t Tree) Len() int { return len(t.items) }

func (t Tree) At(i int) Node {
	item := &t.items[i]
	n := Node{ID: item.ID, Name: item.Name, ModuleID: item.ModuleID, Type: item.Type, Items: Tree{item.Items}}
	if item.Request != nil {
		n.HasRequest = true
		n.Method = item.Request.Method
	}
	return n
}
