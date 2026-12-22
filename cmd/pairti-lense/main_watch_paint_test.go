package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/uitest"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/watch"
)

func TestTreeWatchLeavesCollapsedFolderUnpainted(t *testing.T) {
	root := t.TempDir()
	tmp := filepath.Join(root, "tmp")
	if err := os.Mkdir(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(root, "note.md")
	if err := os.WriteFile(note, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(tmp, "run.log")
	if err := os.WriteFile(logPath, []byte("start\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := testShell()
	s.projects = []doc.Project{{Name: "assay", Root: root}}
	s.expanded[root] = true
	s.refreshSidebar()
	s.side.SetNeedsRedraw(false)
	if _, ok := s.cache[root]; !ok {
		t.Fatal("root listing was not cached")
	}
	cached := append([]doc.DirEntry(nil), s.cache[root]...)

	ctx := uitest.NewMockContext()
	s.watch = watch.New(nil)
	defer s.watch.Close()
	s.watch.Stage(watch.Changes{
		Dirs:  map[string]bool{root: true},
		Paths: []string{logPath},
	})
	s.tick(ctx)
	if ctx.InvalidateCount != 0 {
		t.Fatalf("window invalidated %d times", ctx.InvalidateCount)
	}
	if s.side.NeedsRedraw() {
		t.Fatal("sidebar painted for a file under a collapsed folder")
	}
	if _, ok := s.cache[tmp]; ok {
		t.Fatal("collapsed folder stayed cached")
	}
	if len(s.cache[root]) != len(cached) {
		t.Fatalf("root listing was reread: %d entries, was %d", len(s.cache[root]), len(cached))
	}
	for _, it := range s.items() {
		if it.Path == logPath {
			t.Fatal("collapsed log is a visible row")
		}
	}
}

func TestTreeWatchPaintsExpandedFolderOnly(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "note.md")
	if err := os.WriteFile(note, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := testShell()
	s.projects = []doc.Project{{Name: "assay", Root: root}}
	s.expanded[root] = true
	s.refreshSidebar()
	s.side.SetNeedsRedraw(false)

	added := filepath.Join(root, "added.md")
	if err := os.WriteFile(added, []byte("# Added\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := uitest.NewMockContext()
	s.watch = watch.New(nil)
	defer s.watch.Close()
	s.watch.Stage(watch.Changes{
		Dirs:  map[string]bool{root: true},
		Paths: []string{added},
	})
	s.tick(ctx)
	if ctx.InvalidateCount != 0 {
		t.Fatalf("window invalidated %d times", ctx.InvalidateCount)
	}
	if !s.side.NeedsRedraw() {
		t.Fatal("sidebar did not paint a new file in an expanded folder")
	}
	seen := false
	for _, it := range s.items() {
		if it.Path == added {
			seen = true
		}
	}
	if !seen {
		t.Fatal("added file is not a row")
	}

	s.side.SetNeedsRedraw(false)
	s.watch.Stage(watch.Changes{
		Dirs:  map[string]bool{root: true},
		Paths: []string{added},
	})
	s.tick(ctx)
	if s.side.NeedsRedraw() {
		t.Fatal("sidebar painted again for an unchanged listing")
	}
}
