package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/index"
	"pairti-lense/internal/ui"
)

func TestAsyncFilterDoesNotBlockOnUncachedDirs(t *testing.T) {
	s := testShell()
	root := t.TempDir()
	nest := filepath.Join(root, "sub", "deep")
	if err := os.MkdirAll(nest, 0o755); err != nil {
		t.Fatal(err)
	}
	hit := filepath.Join(nest, "note-004.md")
	if err := os.WriteFile(hit, []byte("# Hit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rootEntries, err := doc.ReadDir(root, root, doc.List{})
	if err != nil {
		t.Fatal(err)
	}
	s.projects = []doc.Project{{Name: "notes", Root: root}}
	s.cache[root] = rootEntries
	s.expanded[root] = true

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	s.readDirHook = func(dir, r string, opt doc.List) ([]doc.DirEntry, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return doc.ReadDir(dir, r, opt)
	}
	wake := make(chan struct{}, 16)
	s.wake = func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}

	// setFilter must return immediately even while ReadDir is blocked.
	done := make(chan struct{})
	go func() {
		s.setFilter("004")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("setFilter blocked on uncached directory scan")
	}

	// Wait until the background goroutine reaches ReadDir, then release it.
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("background filter scan did not start")
	}
	close(release)

	deadline := time.After(3 * time.Second)
	for {
		s.receiveFilterScan()
		var sawHit bool
		for _, it := range s.items() {
			if it.Path == hit {
				sawHit = true
				break
			}
		}
		if sawHit && s.expanded[nest] {
			break
		}
		select {
		case <-wake:
		case <-deadline:
			t.Fatalf("timed out waiting for async filter match; expanded=%v items=%+v", s.expanded, s.items())
		}
	}

	// Clearing filter restores saved expansion state.
	s.setFilter("")
	if s.expanded[nest] {
		t.Fatal("nested folder stayed expanded after clearing filter")
	}
	if !s.expanded[root] {
		t.Fatal("root folder collapsed after clearing filter")
	}
}

func TestAsyncFilterCancelOnClear(t *testing.T) {
	s := testShell()
	root := t.TempDir()
	nest := filepath.Join(root, "sub")
	if err := os.MkdirAll(nest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nest, "note-004.md"), []byte("# Hit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rootEntries, err := doc.ReadDir(root, root, doc.List{})
	if err != nil {
		t.Fatal(err)
	}
	s.projects = []doc.Project{{Name: "notes", Root: root}}
	s.cache[root] = rootEntries
	s.expanded[root] = true

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	s.readDirHook = func(dir, r string, opt doc.List) ([]doc.DirEntry, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return doc.ReadDir(dir, r, opt)
	}
	s.wake = func() {}

	s.setFilter("004")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("background filter scan did not start")
	}

	// Clear filter before the scan finishes.
	s.setFilter("")
	if s.filterScan != nil {
		t.Fatal("expected filterScan to be cancelled and cleared")
	}
	close(release)
	if s.receiveFilterScan() {
		t.Fatal("cancelled scan should not merge results")
	}
	if s.expanded[nest] {
		t.Fatal("nested folder expanded despite cancelled filter")
	}
}

func TestAsyncPaletteSearchDeliversHits(t *testing.T) {
	s := testShell()
	root := t.TempDir()
	note := filepath.Join(root, "alpha.md")
	src := "# Alpha Guide\n\nDistinctive pineapple content.\n"
	if err := os.WriteFile(note, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s.idx = index.New()
	s.idx.Put(note, root, []byte(src))
	s.palette = ui.NewPalette(nil, nil)

	wake := make(chan struct{}, 4)
	s.wake = func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}

	s.askIndex("pineapple")
	select {
	case <-wake:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async palette search")
	}
	if !s.receivePaletteHits() {
		t.Fatal("expected palette hits to be ready")
	}
	if s.receivePaletteHits() {
		t.Fatal("expected palette hits to drain once")
	}
}
