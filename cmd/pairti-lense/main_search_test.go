package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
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

// Opening a filtered row moves the keyboard to the note. Clicking Search
// again must take it back so Backspace edits the query and leaves the note.
func TestSearchFieldEditableAfterOpeningFilteredFile(t *testing.T) {
	dir := t.TempDir()
	assay := treeNote(t, dir, "assay.md", "# Assay\n")
	treeNote(t, dir, "other.md", "# Other\n")
	s := testShell()
	s.lib = &library.Library{Paths: []string{dir}}
	s.initWidgets()
	s.rescan()
	win := app.New().Window()
	win.HandleResize(1000, 700)
	win.SetRoot(ui.NewPulse(s.build(), s.tick))
	win.Frame()

	windowRect := func(w widget.Widget) geometry.Rect {
		b := w.(interface{ Bounds() geometry.Rect }).Bounds()
		origin := b.Min
		for p := w.(interface{ Parent() widget.Widget }).Parent(); p != nil; p = p.(interface{ Parent() widget.Widget }).Parent() {
			origin = origin.Add(p.(interface{ Bounds() geometry.Rect }).Bounds().Min)
		}
		return geometry.FromPointSize(origin, b.Size())
	}
	click := func(r geometry.Rect) {
		t.Helper()
		c := r.Center()
		win.HandleEvent(uitest.Click(c.X, c.Y))
		win.HandleEvent(uitest.Release(c.X, c.Y))
	}
	focusName := func() string {
		f := win.Context().FocusedWidget()
		if f == nil {
			return "none"
		}
		return fmt.Sprintf("%T", f)
	}
	fieldRect := windowRect(s.filterField)
	click(fieldRect)
	if win.Context().FocusedWidget() != s.filterField {
		t.Fatalf("search click focused %s, bounds %v", focusName(), fieldRect)
	}
	for _, r := range "assay" {
		win.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyA, r, 0))
	}
	win.Frame()
	if s.filterField.Text() != "assay" || s.filter != "assay" {
		t.Fatalf("query field %q filter %q", s.filterField.Text(), s.filter)
	}
	var row geometry.Rect
	for i, it := range s.items() {
		if it.Path == assay.Path {
			origin := windowRect(s.side).Min
			row = geometry.NewRect(origin.X+40, origin.Y+float32(i)*26, 120, 26)
		}
	}
	if row.IsEmpty() {
		t.Fatalf("filtered tree %v", s.items())
	}
	click(row)
	if s.docPath != assay.Path {
		t.Fatalf("opened %s", s.docPath)
	}
	win.Frame()
	page := s.currentPage()
	if s.filterField.Text() != "assay" || s.filter != "assay" {
		t.Fatalf("opening cleared the query: field %q filter %q", s.filterField.Text(), s.filter)
	}
	if win.Context().FocusedWidget() != page || !page.IsFocused() {
		t.Fatalf("after open focus %s page focused %v focusable %v", focusName(), page.IsFocused(), page.IsFocusable())
	}
	win.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyBackspace, 0, 0))
	if s.filterField.Text() != "assay" || s.filter != "assay" {
		t.Fatalf("note key edited the query: field %q filter %q", s.filterField.Text(), s.filter)
	}
	click(windowRect(s.filterField))
	win.Frame()
	for range len("assay") {
		win.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyBackspace, 0, 0))
	}
	if s.filterField.Text() != "" || s.filter != "" {
		t.Fatalf("after clearing field %q filter %q focus %s", s.filterField.Text(), s.filter, focusName())
	}
	var assayShown, otherShown bool
	for _, it := range s.items() {
		assayShown = assayShown || it.Path == assay.Path
		otherShown = otherShown || it.Path == filepath.Join(dir, "other.md")
	}
	if !assayShown || !otherShown {
		t.Fatalf("unfiltered tree %v", s.items())
	}
	if s.buf.Text() != "# Assay\n" {
		t.Fatalf("note changed to %q", s.buf.Text())
	}
}

// An image pane used to consume every key, so Search stayed stuck after a PNG opened.
func TestSearchFieldEditableAfterOpeningImage(t *testing.T) {
	dir := t.TempDir()
	pic := filepath.Join(dir, "plate.png")
	writePNG(t, pic, 32, 32)
	treeNote(t, dir, "assay.md", "# Assay\n")
	s := testShell()
	s.lib = &library.Library{Paths: []string{dir}}
	s.initWidgets()
	s.rescan()
	win := app.New().Window()
	win.HandleResize(1000, 700)
	win.SetRoot(ui.NewPulse(s.build(), s.tick))
	win.Frame()

	windowRect := func(w widget.Widget) geometry.Rect {
		b := w.(interface{ Bounds() geometry.Rect }).Bounds()
		origin := b.Min
		for p := w.(interface{ Parent() widget.Widget }).Parent(); p != nil; p = p.(interface{ Parent() widget.Widget }).Parent() {
			origin = origin.Add(p.(interface{ Bounds() geometry.Rect }).Bounds().Min)
		}
		return geometry.FromPointSize(origin, b.Size())
	}
	click := func(r geometry.Rect) {
		t.Helper()
		c := r.Center()
		win.HandleEvent(uitest.Click(c.X, c.Y))
		win.HandleEvent(uitest.Release(c.X, c.Y))
	}
	click(windowRect(s.filterField))
	for _, r := range "plate" {
		win.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyA, r, 0))
	}
	win.Frame()
	var row geometry.Rect
	for i, it := range s.items() {
		if it.Path == pic {
			origin := windowRect(s.side).Min
			row = geometry.NewRect(origin.X+40, origin.Y+float32(i)*26, 120, 26)
		}
	}
	if row.IsEmpty() {
		t.Fatalf("filtered tree %v", s.items())
	}
	click(row)
	if s.docPath != pic {
		t.Fatalf("opened %s", s.docPath)
	}
	win.Frame()
	img := s.activeImage()
	if img == nil || !img.Open() {
		t.Fatal("image pane did not open")
	}
	if s.filterField.Text() != "plate" || s.filter != "plate" {
		t.Fatalf("opening cleared the query: field %q filter %q", s.filterField.Text(), s.filter)
	}
	if win.Context().FocusedWidget() != img {
		t.Fatalf("after open focus %T", win.Context().FocusedWidget())
	}
	win.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyBackspace, 0, 0))
	if s.filterField.Text() != "plate" || s.filter != "plate" {
		t.Fatalf("image key edited the query: field %q filter %q", s.filterField.Text(), s.filter)
	}
	click(windowRect(s.filterField))
	win.Frame()
	for range len("plate") {
		win.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyBackspace, 0, 0))
	}
	if s.filterField.Text() != "" || s.filter != "" {
		t.Fatalf("after clearing field %q filter %q focus %T", s.filterField.Text(), s.filter, win.Context().FocusedWidget())
	}
	var picShown, noteShown bool
	for _, it := range s.items() {
		picShown = picShown || it.Path == pic
		noteShown = noteShown || it.Path == filepath.Join(dir, "assay.md")
	}
	if !picShown || !noteShown {
		t.Fatalf("unfiltered tree %v", s.items())
	}
}
