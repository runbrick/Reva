package gui

import "testing"

func TestMultipleScriptRowsCanAddReorderAndRemove(t *testing.T) {
	h := newHarness(t)
	tab := h.App.Active()
	h.click(h.App.S.Request.Scripts)
	labels := h.App.S.Scripts
	if len(tab.Request.PreScripts) != 1 {
		t.Fatalf("initial pre scripts = %#v", tab.Request.PreScripts)
	}
	firstID := tab.Request.PreScripts[0].ID
	h.click(labels.AddOperation)
	if len(tab.Request.PreScripts) != 2 || tab.Request.PreScripts[1].ID == firstID || !tab.Dirty {
		t.Fatalf("add script = %#v, dirty=%v", tab.Request.PreScripts, tab.Dirty)
	}
	secondID := tab.Request.PreScripts[1].ID
	h.click(labels.MoveUp)
	if tab.Request.PreScripts[0].ID != secondID || tab.Request.PreScripts[1].ID != firstID {
		t.Fatalf("move up order = %#v", tab.Request.PreScripts)
	}
	h.click(labels.RemoveScript)
	if len(tab.Request.PreScripts) != 1 || tab.Request.PreScripts[0].ID != firstID {
		t.Fatalf("remove script = %#v", tab.Request.PreScripts)
	}
}
