package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"

	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
)

func TestLinkedMentionsRailJumpAndSave(t *testing.T) {
	s := testShell()
	root := t.TempDir()
	plan := filepath.Join(root, "Plan.md")
	review := filepath.Join(root, "Review.md")
	for path, body := range map[string]string{plan: "# Plan\n", review: "# Review\n\nFirst paragraph.\nSee [[Plan]].\n"} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s.lib = &library.Library{Paths: []string{root}}
	s.idx = index.New()
	s.idx.Sync(root)
	s.initWidgets()
	s.build()
	s.openPath(plan)
	r := s.rail
	r.SetBounds(geometry.NewRect(0, 0, 300, 500))
	uitest.SimulateClick(r, 72, 16)
	uitest.LayoutWidget(r, 300, 500)
	r.SetBounds(geometry.NewRect(0, 0, 300, 500))
	canvas := uitest.DrawWidget(r)
	for _, label := range []string{"Linked mentions", "Review.md · 4", "See [[Plan]]."} {
		found := false
		for _, op := range canvas.StyledTexts {
			if op.Text == label {
				found = true
			}
		}
		if !found {
			t.Fatalf("rail did not paint %q", label)
		}
	}
	uitest.SimulateClick(r, 40, 96)
	if s.docPath != review || s.buf.CaretLine() != 3 {
		t.Fatalf("jumped to %s line %d", s.docPath, s.buf.CaretLine()+1)
	}
	s.buf.GoLine(4)
	s.buf.Select(0, len([]rune(s.buf.Text())))
	s.buf.DeleteSelection()
	s.buf.InsertText("Revised.")
	s.saveDoc()
	s.openPath(plan)
	if len(s.idx.Backlinks(plan)) != 0 {
		t.Fatal("removed link still displayed")
	}
}
