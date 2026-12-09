package main

import (
	"os"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
)

// Typing :w after a Visual selection fills in '<,'>, as Vim does for ranges.
func TestVisualColonWriteSavesFile(t *testing.T) {
	for _, cmd := range []string{"w", "wq", "x"} {
		t.Run(cmd, func(t *testing.T) {
			s := testShell()
			s.initPane(0)
			path := openNote(t, s, "# Title\n\nbody\n")
			p := s.currentPage()
			uitest.LayoutWidget(p, 600, 400)
			p.SetBounds(geometry.NewRect(0, 0, 600, 400))
			ctx := uitest.NewMockContext()
			p.Event(ctx, uitest.Click(40, p.LineTop(3)+4))
			keys := []event.Event{
				uitest.KeyType(event.KeyA, 'A', 0), uitest.KeyType(event.KeyZ, 'Z', 0), uitest.KeyPress(event.KeyEscape, 0),
				uitest.KeyType(event.KeyV, 'v', 0), uitest.KeyType(event.KeyL, 'l', 0),
				uitest.KeyType(event.KeySemicolon, ':', 0),
			}
			for _, r := range cmd {
				keys = append(keys, uitest.KeyType(event.KeyUnknown, r, 0))
			}
			keys = append(keys, uitest.KeyPress(event.KeyEnter, 0))
			for _, k := range keys {
				p.Event(ctx, k)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "# Title\n\nbodyZ\n" || s.buf.Dirty() {
				t.Fatalf(":'<,'>%s did not write: disk=%q dirty=%v", cmd, got, s.buf.Dirty())
			}
		})
	}
}
