package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"pairti-lense/internal/session"
	"pairti-lense/internal/ui"
)

func TestPaneMenuSaveAndRestore(t *testing.T) {
	src, err := os.ReadFile("../../testdata/membrane-assay.md")
	if err != nil {
		t.Fatal(err)
	}
	s := testShell()
	s.initWidgets()
	root := s.build()
	path := openNote(t, s, string(src))
	s.sessionPath = filepath.Join(t.TempDir(), "session.json")
	invoke := func(name string) { menuByTitle(t, s.menuCommands(), name).invoke() }
	invoke("Split Right")
	invoke("Split Down")
	if s.focus != 2 || !s.layout.Second.Down {
		t.Fatalf("split focus %d tree %+v", s.focus, s.layout)
	}
	uitest.LayoutWidget(root, 1000, 700)
	buf := s.buf
	for _, id := range s.layout.Leaves() {
		if s.paneAt(id).page.Buffer() != buf {
			t.Fatal("split lost shared draft")
		}
	}
	for _, step := range []struct {
		key rune
		id  int
	}{{'k', 1}, {'h', 0}, {'l', 1}, {'j', 2}, {'j', 2}} {
		s.winCmd(step.key)
		if s.focus != step.id {
			t.Fatalf("%c focused %d", step.key, s.focus)
		}
	}
	s.showRaw(true)
	buf.InsertText("Pane draft. ")
	// Move the bottom-right pane to the left edge of the tall pane.
	pair := s.pair
	from := s.paneAt(2).tabs.Parent().(interface{ Bounds() geometry.Rect }).Bounds()
	to := s.paneAt(0).tabs.Parent().(interface{ Bounds() geometry.Rect }).Bounds()
	ctx := uitest.NewMockContext()
	pair.Event(ctx, uitest.Click(from.Max.X-8, from.Min.Y+8))
	pair.Event(ctx, uitest.MouseMove(to.Min.X+6, to.Height()/2))
	pair.Event(ctx, uitest.Release(to.Min.X+6, to.Height()/2))
	if !reflect.DeepEqual(s.layout.Leaves(), []int{2, 0, 1}) {
		t.Fatalf("move: %v", s.layout.Leaves())
	}
	s.paneAt(0).scroll.Set(146)
	s.saveSession()
	saved, err := session.Load(s.sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	reopened := testShell()
	reopened.restoreDocs(saved)
	if !reflect.DeepEqual(reopened.layout, s.layout) || reopened.focus != 2 || reopened.paneAt(0).scroll.Get() != 146 || !reopened.editing {
		t.Fatalf("restored focus %d layout %+v", reopened.focus, reopened.layout)
	}
	s.onTabMenu(0, ui.TabClosePane)
	if s.focus != 0 || len(s.docs) != 1 || s.buf != buf || !buf.Dirty() {
		t.Fatal("closing split lost draft or sibling focus")
	}
	if !buf.Undo() || buf.Text() != string(src) {
		t.Fatal("shared undo history lost")
	}
	buf.InsertText("Saved from sibling. ")
	s.saveDoc()
	disk, err := os.ReadFile(path)
	if err != nil || string(disk) != buf.Text() {
		t.Fatalf("save/reopen mismatch: %v", err)
	}
	invoke("Close Pane")
	if menuByTitle(t, s.menuCommands(), "Close Pane").enabled() || s.focus != 1 {
		t.Fatal("last pane can close")
	}
}
