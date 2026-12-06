package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/uitest"
	"os"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"strings"
	"testing"
)

func TestGridCellTypingTabCancelUndo(t *testing.T) {
	src, err := os.ReadFile("../../testdata/directory-grid.md")
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage()
	p.SetPath("directory.md")
	p.UseBuffer(edit.New(string(src)))
	p.SetBlocks(doc.Blocks(src))
	canvas := drawPage(p, 440, 1200)
	box := glyphBox(canvas, "Alder")
	if !uitest.SimulateClick(p, box.Min.X+1, box.Min.Y+4) || p.GridField() == nil {
		t.Fatal("click did not activate cell")
	}
	key := func(k event.Key, ch rune, m event.Modifiers) {
		t.Helper()
		if !p.Event(nil, event.NewKeyEvent(event.KeyPress, k, ch, m)) {
			t.Fatalf("key %v ignored", k)
		}
	}
	key(event.KeyTab, 0, 0)
	if p.grid.row != 1 || p.grid.col != 1 {
		t.Fatal("wrong tab destination")
	}
	const value = "Contact 猫 for a much longer paragraph with **emphasis** and more details."
	for _, ch := range value {
		key(event.KeyUnknown, ch, 0)
	}
	key(event.KeyEnter, 0, 0)
	key(event.KeyUnknown, 'X', 0)
	drawPage(p, 440, 1200)
	active := false
	for _, r := range p.lines {
		if r.gridRow == 1 && len(r.cellLines) == 2 && len(r.cellLines[1]) > 2 {
			active = true
		}
	}
	if !active {
		t.Fatal("edited cell did not wrap inside grid")
	}
	key(event.KeyTab, 0, event.ModShift)
	want := p.buf.Text()
	b := doc.Blocks([]byte(want))[1]
	if b.GridRows[1].Cells[0] != "Alder" || !strings.Contains(b.GridRows[1].Cells[1], "Contact 猫") || !strings.Contains(want, "[desk](desk.md)") {
		t.Fatalf("damaged grid %s", want)
	}
	key(event.KeyUnknown, 'Z', 0)
	key(event.KeyEscape, 0, 0)
	if p.buf.Text() != want {
		t.Fatal("cancel changed preceding committed cell")
	}
	if !p.buf.Undo() || p.buf.Text() != string(src) {
		t.Fatal("one undo did not restore exact Markdown")
	}
}
