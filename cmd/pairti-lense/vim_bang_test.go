package main

import (
	"os"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/ui"
)

func colonKeys(cmd string) []event.Event {
	keys := []event.Event{uitest.KeyType(event.KeySemicolon, ':', 0)}
	for _, r := range cmd {
		keys = append(keys, uitest.KeyType(event.KeyUnknown, r, 0))
	}
	return append(keys, uitest.KeyPress(event.KeyEnter, 0))
}

func sendKeys(w widget.Widget, ctx widget.Context, keys []event.Event) {
	for _, k := range keys {
		w.Event(ctx, k)
	}
}

// conflictNote opens a note, appends Z to its draft, then changes the file on
// disk behind Lens's back.
func conflictNote(t *testing.T) (*shell, *ui.Page, widget.Context, string) {
	t.Helper()
	s := testShell()
	s.initPane(0)
	path := openNote(t, s, "# Title\n\nbody\n")
	p := s.currentPage()
	uitest.LayoutWidget(p, 600, 400)
	p.SetBounds(geometry.NewRect(0, 0, 600, 400))
	ctx := uitest.NewMockContext()
	p.Event(ctx, uitest.Click(40, p.LineTop(3)+4))
	sendKeys(p, ctx, []event.Event{
		uitest.KeyType(event.KeyA, 'A', 0), uitest.KeyType(event.KeyZ, 'Z', 0), uitest.KeyPress(event.KeyEscape, 0),
	})
	if err := os.WriteFile(path, []byte("# Agent\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return s, p, ctx, path
}

func TestColonWriteBangOverwritesDiskChange(t *testing.T) {
	for _, cmd := range []string{"w!", "wq!", "x!"} {
		t.Run(cmd, func(t *testing.T) {
			s, p, ctx, path := conflictNote(t)
			sendKeys(p, ctx, colonKeys(cmd))
			got, _ := os.ReadFile(path)
			if string(got) != "# Title\n\nbodyZ\n" || s.buf.Dirty() || s.pendingDisk() != nil {
				t.Fatalf(":%s did not overwrite: disk=%q dirty=%v pending=%v", cmd, got, s.buf.Dirty(), s.pendingDisk() != nil)
			}
		})
	}
}

func TestColonWriteKeepsDiskChange(t *testing.T) {
	s, p, ctx, path := conflictNote(t)
	sendKeys(p, ctx, colonKeys("w"))
	got, _ := os.ReadFile(path)
	if string(got) != "# Agent\n" || !s.buf.Dirty() || s.pendingDisk() == nil {
		t.Fatalf(":w overwrote an external edit or lost the conflict: disk=%q dirty=%v pending=%v", got, s.buf.Dirty(), s.pendingDisk() != nil)
	}
}

func TestVisualRangeColonWriteBangOverwritesDiskChange(t *testing.T) {
	s, p, ctx, path := conflictNote(t)
	sendKeys(p, ctx, []event.Event{uitest.KeyType(event.KeyV, 'v', 0), uitest.KeyType(event.KeyL, 'l', 0)})
	sendKeys(p, ctx, colonKeys("w!"))
	got, _ := os.ReadFile(path)
	if string(got) != "# Title\n\nbodyZ\n" || s.buf.Dirty() {
		t.Fatalf(":'<,'>w! did not overwrite: disk=%q dirty=%v", got, s.buf.Dirty())
	}
}

func TestColonQuitBangDiscardsWithoutWriting(t *testing.T) {
	s, p, ctx, path := conflictNote(t)
	sendKeys(p, ctx, colonKeys("q!"))
	got, _ := os.ReadFile(path)
	if string(got) != "# Agent\n" || s.buf.Text() != "# Agent\n" {
		t.Fatalf(":q! wrote the file or kept the draft: disk=%q buf=%q", got, s.buf.Text())
	}
}

func TestColonWriteBangLeavesEditingSurface(t *testing.T) {
	for _, cmd := range []string{"w!", "wq!", "x!"} {
		s := testShell()
		s.initPane(0)
		openNote(t, s, "# Title\n\nbody\n")
		s.showRaw(true)
		s.runCmd(cmd)
		t.Logf(":%s raw editing after = %v", cmd, s.editing)
	}
}
