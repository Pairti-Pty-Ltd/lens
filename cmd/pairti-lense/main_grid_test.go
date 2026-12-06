package main

import (
	"os"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
)

func TestGridCellSaveDetectsExternalEdit(t *testing.T) {
	src, err := os.ReadFile("../../testdata/directory-grid.md")
	if err != nil {
		t.Fatal(err)
	}
	s := testShell()
	path := openNote(t, s, string(src))
	p := s.currentPage()
	uitest.LayoutWidget(p, 640, 900)
	p.SetBounds(geometry.NewRect(0, 0, 640, 900))
	c := uitest.DrawWidget(p)
	for _, run := range c.StyledTexts {
		if run.Text == "Alder" {
			uitest.SimulateClick(p, run.Bounds.Min.X+3, run.Bounds.Min.Y+3)
			break
		}
	}
	if p.GridField() == nil {
		t.Fatal("cell unavailable")
	}
	p.Event(nil, event.NewKeyEvent(event.KeyPress, event.KeyUnknown, 'X', 0))
	draft := s.buf.Text()
	if draft == string(src) {
		t.Fatal("missing shared draft")
	}
	const external = "# Independently revised\n"
	if err := os.WriteFile(path, []byte(external), 0600); err != nil {
		t.Fatal(err)
	}
	s.saveDoc()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != external || s.buf.Text() != draft || s.pendingDisk() == nil {
		t.Fatal("cell save overwrote an intervening edit or lost the draft")
	}
}
