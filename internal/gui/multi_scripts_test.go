package gui

import (
	"strings"
	"testing"
)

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
	clicked := false
	for _, hit := range h.D.Snapshot().Hits {
		if strings.TrimSpace(hit.Label) == "" && hit.Bounds.X > 700 && hit.Bounds.Y > 250 && hit.Bounds.Y < 650 {
			if err := h.D.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			clicked = true
			break
		}
	}
	if !clicked {
		t.Fatal("no icon-only delete control found")
	}
	if len(tab.Request.PreScripts) != 1 || tab.Request.PreScripts[0].ID != firstID {
		t.Fatalf("remove script = %#v", tab.Request.PreScripts)
	}
}

func TestAddingScriptsRendersEveryScriptCard(t *testing.T) {
	h := newHarness(t)
	h.click(h.App.S.Request.Scripts)
	labels := h.App.S.Scripts
	h.click(labels.AddOperation)
	h.click(labels.AddOperation)
	if got := len(h.App.Active().Request.PreScripts); got != 3 {
		t.Fatalf("script count = %d, want 3", got)
	}
	visible := 0
	for _, label := range h.D.Snapshot().Labels {
		if label.Value == labels.ScriptBadge && label.Bounds.Y > 250 {
			visible++
		}
	}
	if visible != 3 {
		t.Fatalf("visible script cards = %d, want 3", visible)
	}
}
