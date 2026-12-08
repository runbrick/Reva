package model

import "testing"

func TestTreeInsertFindRemove(t *testing.T) {
	var items []Item
	items, _ = InsertItem(items, "", Item{Type: ItemFolder, ID: "f", Name: "F"})
	items, ok := InsertItem(items, "f", Item{Type: ItemRequest, ID: "r", Request: &Request{ID: "r"}})
	if !ok {
		t.Fatal("insert into folder failed")
	}
	if _, ok := InsertItem(items, "r", Item{ID: "x"}); ok {
		t.Fatal("insert under a request must fail")
	}
	if FindItem(items, "r") == nil {
		t.Fatal("nested item not found")
	}
	n := 0
	WalkRequests(items, func(*Request) { n++ })
	if n != 1 {
		t.Fatalf("walked %d requests", n)
	}
	items, ok = RemoveItem(items, "r")
	if !ok || FindItem(items, "r") != nil || len(items) != 1 {
		t.Fatal("remove failed")
	}
}

func TestItemPath(t *testing.T) {
	items := []Item{
		{Type: ItemRequest, ID: "r-root", Name: "RootReq", Request: &Request{ID: "r-root"}},
		{Type: ItemFolder, ID: "f1", Name: "Folder1", Items: []Item{
			{Type: ItemFolder, ID: "f2", Name: "Folder2", Items: []Item{
				{Type: ItemRequest, ID: "r-deep", Name: "DeepReq", Request: &Request{ID: "r-deep"}},
			}},
		}},
	}
	if got := ItemPath(items, ""); got != nil {
		t.Fatalf("empty id returned %v, want nil", got)
	}
	if got := ItemPath(items, "missing"); got != nil {
		t.Fatalf("missing id returned %v, want nil", got)
	}
	root := ItemPath(items, "r-root")
	if len(root) != 1 || root[0].ID != "r-root" {
		t.Fatalf("root path = %+v, want [r-root]", root)
	}
	folder := ItemPath(items, "f2")
	if len(folder) != 2 || folder[0].ID != "f1" || folder[1].ID != "f2" {
		t.Fatalf("folder path = %+v, want [f1 f2]", folder)
	}
	deep := ItemPath(items, "r-deep")
	if len(deep) != 3 || deep[0].ID != "f1" || deep[1].ID != "f2" || deep[2].ID != "r-deep" {
		t.Fatalf("deep path = %+v, want [f1 f2 r-deep]", deep)
	}
}
