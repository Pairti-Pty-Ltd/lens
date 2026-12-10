package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/uitest"

	"pairti-lense/internal/library"
	"pairti-lense/internal/session"
	"pairti-lense/internal/ui"
	"pairti-lense/internal/watch"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time      { return c.t }
func (c *fakeClock) add(d time.Duration) { c.t = c.t.Add(d) }
func newFakeClock() *fakeClock           { return &fakeClock{t: time.Unix(1_800_000_000, 0)} }
func lines(n int, word string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(word + " " + strings.Repeat("x", i%7) + "\n")
	}
	return b.String()
}

// restored opens docs through the session restore, as Lens does at launch.
func restored(t *testing.T, root string, docs []session.Doc, split int) *shell {
	t.Helper()
	s := testShell()
	s.lib = &library.Library{Paths: []string{root}}
	s.rescan()
	s.boot = session.State{Active: 0, Split: split, Docs: docs}
	s.initWidgets()
	return s
}

// builtShell has the whole window, tab bars included.
func builtShell() *shell {
	s := testShell()
	s.paneAt(1).page = ui.NewPage()
	s.paneAt(1).editor = ui.NewEditor(nil, nil)
	s.scroll = state.NewSignal(float32(0))
	s.paneAt(1).scroll = state.NewSignal(float32(0))
	s.words = state.NewSignal("")
	s.chars = state.NewSignal("")
	s.caret = state.NewSignal("")
	s.foot = state.NewSignal("")
	s.build()
	return s
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLiveMergeReloadsACleanNoteAsOneUndoStep(t *testing.T) {
	s := testShell()
	clock := newFakeClock()
	s.now = clock.now
	path := openNote(t, s, "# Title\n\none\ntwo\n")
	write(t, path, "# Title\n\none\nTWO\n")
	if !s.receiveFile(path, watch.File{Text: "# Title\n\none\nTWO\n"}) {
		t.Fatal("change ignored")
	}
	if s.buf.Text() != "# Title\n\none\nTWO\n" || s.buf.Dirty() || s.pendingDisk() != nil {
		t.Fatalf("text %q dirty %v", s.buf.Text(), s.buf.Dirty())
	}
	if s.line3.Get() != "Updated from disk · 1 line" {
		t.Fatalf("line3 %q", s.line3.Get())
	}
	if s.page.Buffer() != s.buf || s.editor.Buffer() != s.buf {
		t.Fatal("views lost the buffer")
	}
	if !s.buf.Undo() || s.buf.Text() != "# Title\n\none\ntwo\n" {
		t.Fatalf("undo %q", s.buf.Text())
	}
}

func TestLiveMergeKeepsTheWritersDraftAndCaret(t *testing.T) {
	s := testShell()
	s.now = newFakeClock().now
	path := openNote(t, s, "# Title\n\nalpha\nbeta\ngamma\n")
	s.buf.Place(4, 5) // end of "gamma"
	s.buf.InsertText(" mine")
	theirs := "# New title\n\nalpha\nbeta\ngamma\nagent line\n"
	write(t, path, theirs)
	s.receiveFile(path, watch.File{Text: theirs})
	want := "# New title\n\nalpha\nbeta\ngamma mine\nagent line\n"
	if s.buf.Text() != want || !s.buf.Dirty() || s.buf.Saved() != theirs || s.pendingDisk() != nil {
		t.Fatalf("text %q dirty %v saved %q", s.buf.Text(), s.buf.Dirty(), s.buf.Saved())
	}
	if s.buf.CaretLine() != 4 || s.buf.CaretCol() != len("gamma mine") {
		t.Fatalf("caret %d:%d", s.buf.CaretLine(), s.buf.CaretCol())
	}
	if len(s.act.Choices()) != 0 {
		t.Fatalf("choices %v", s.act.Choices())
	}
	s.pick("Save")
	got, _ := os.ReadFile(path)
	if string(got) != want || s.buf.Dirty() {
		t.Fatalf("saved %q dirty %v", got, s.buf.Dirty())
	}
}

func TestLiveMergeOverlapFallsBackToChangedOnDisk(t *testing.T) {
	s := testShell()
	path := openNote(t, s, "a\nb\nc\n")
	s.buf.Place(1, 1)
	s.buf.InsertText("!")
	draft := s.buf.Text()
	write(t, path, "a\nB\nc\n")
	s.receiveFile(path, watch.File{Text: "a\nB\nc\n"})
	if s.buf.Text() != draft || s.line3.Get() != "Changed on disk" || len(s.act.Choices()) != 3 {
		t.Fatalf("text %q line %q choices %v", s.buf.Text(), s.line3.Get(), s.act.Choices())
	}
	if s.docs[0].glow != nil {
		t.Fatal("a conflict should not glow")
	}
}

// Save used to refuse whenever the file had changed since the last load.
// A change elsewhere in the file now merges and the result is written.
func TestSaveMergesAnOutsideChangeThatTheWatcherHasNotDelivered(t *testing.T) {
	s := testShell()
	path := openNote(t, s, "one\ntwo\n")
	s.buf.Place(1, 3)
	s.buf.InsertText("!")
	write(t, path, "zero\none\ntwo\n")
	s.pick("Save")
	got, _ := os.ReadFile(path)
	if string(got) != "zero\none\ntwo!\n" || s.buf.Dirty() || len(s.act.Choices()) != 0 {
		t.Fatalf("disk %q dirty %v choices %v", got, s.buf.Dirty(), s.act.Choices())
	}
}

func TestGlowFadesOnAnInjectedClock(t *testing.T) {
	s := testShell()
	clock := newFakeClock()
	s.now = clock.now
	path := openNote(t, s, "a\nb\nc\nd\n")
	s.receiveFile(path, watch.File{Text: "a\nB\nc\n"})
	g := s.docs[0].glow
	if g == nil || !g.Armed() || s.page.Glow() != g || s.editor.Glow() != g {
		t.Fatal("visible change did not glow in both views")
	}
	if len(g.Touches) != 2 || !g.Covers(1) || g.Covers(0) || g.Touches[1].Count != 0 || g.Touches[1].Line != 3 {
		t.Fatalf("touches %+v", g.Touches)
	}
	if g.Level() != 1 {
		t.Fatalf("landing level %v", g.Level())
	}
	clock.add(1400 * time.Millisecond)
	if l := g.Level(); l <= 0.1 || l >= 0.9 {
		t.Fatalf("mid level %v", l)
	}
	if !s.pumpGlows(nil) || s.docs[0].glow == nil {
		t.Fatal("fading glow stopped early")
	}
	clock.add(ui.GlowDuration)
	if g.Level() != 0 || !s.pumpGlows(nil) || s.docs[0].glow != nil {
		t.Fatal("faded glow was kept")
	}
	if s.pumpGlows(nil) {
		t.Fatal("no glow should ask for frames")
	}
	uitest.LayoutWidget(s.page, 480, 400)
	s.page.SetBounds(geometry.NewRect(0, 0, 480, 400))
	uitest.DrawWidget(s.page)
	if s.page.Glow() != nil {
		t.Fatal("page kept a faded glow")
	}
}

func TestBackgroundTabShowsADotThenGlowsWhenShown(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.md")
	bg := filepath.Join(root, "bg.md")
	write(t, a, "# A\n")
	write(t, bg, "# Bg\n\nbody\n")
	s := builtShell()
	clock := newFakeClock()
	s.now = clock.now
	s.open(ui.Item{Path: a, Rel: "a.md", ProjectRoot: root, ProjectName: "notes"})
	s.open(ui.Item{Path: bg, Rel: "bg.md", ProjectRoot: root, ProjectName: "notes"})
	s.showPane(0, 0)
	s.receiveFile(bg, watch.File{Text: "# Bg\n\nbody\nadded\n"})
	tabs := s.tabs.Items()
	if len(tabs) != 2 || tabs[0].Updated || !tabs[1].Updated {
		t.Fatalf("tabs %+v", tabs)
	}
	g := s.docs[1].glow
	if g == nil || g.Armed() || g.Level() != 0 {
		t.Fatal("hidden change started fading")
	}
	clock.add(10 * time.Second)
	s.showPane(0, 1)
	if !g.Armed() || g.Level() != 1 || s.page.Glow() != g {
		t.Fatal("glow did not play when the tab was shown")
	}
	if s.tabs.Items()[1].Updated {
		t.Fatal("dot stayed after the tab was viewed")
	}
	s.showPane(0, 0)
	if s.page.Glow() != nil {
		t.Fatal("glow followed the pane to another document")
	}
}

func TestSplitPanesBothGetTheChange(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.md")
	write(t, a, lines(40, "line"))
	s := restored(t, root, []session.Doc{{Path: a}}, 0)
	s.now = newFakeClock().now
	s.paneAt(1).page = ui.NewPage()
	s.paneAt(1).editor = ui.NewEditor(nil, nil)
	s.paneAt(1).frame = ui.NewFrame(s.paneAt(1).page, s.paneAt(1).editor)
	s.divide(0, false)
	other := s.focus
	s.activatePane(0)
	theirs := strings.Replace(lines(40, "line"), "line xx\n", "AGENT\n", 1)
	s.receiveFile(a, watch.File{Text: theirs})
	for _, id := range []int{0, other} {
		p := s.paneAt(id)
		if p.page.Buffer().Text() != theirs || p.page.Glow() == nil {
			t.Fatalf("pane %d: text ok %v glow %v", id, p.page.Buffer().Text() == theirs, p.page.Glow() != nil)
		}
	}
}

func liveWatch(t *testing.T, s *shell) func(time.Duration) {
	t.Helper()
	wake := make(chan struct{}, 1)
	s.watch = watch.New(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	t.Cleanup(s.watch.Close)
	s.syncWatch()
	ctx := uitest.NewMockContext()
	settle := func(d time.Duration) {
		end := time.Now().Add(d)
		for time.Now().Before(end) {
			select {
			case <-wake:
			case <-time.After(20 * time.Millisecond):
			}
			s.tick(ctx)
		}
	}
	settle(300 * time.Millisecond)
	return settle
}

func run(t *testing.T, dir, script string) {
	t.Helper()
	cmd := exec.Command("sh", "-ec", script)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v %s", script, err, out)
	}
}

// An agent writing through a temp file and rename lands in a draft that
// has edits elsewhere, in Raw and Formatted alike.
func TestWatcherLiveMergesAtomicWritesIntoADraft(t *testing.T) {
	for _, raw := range []bool{false, true} {
		root := t.TempDir()
		path := filepath.Join(root, "note.md")
		write(t, path, "# Note\n\nfirst\nsecond\n")
		s := restored(t, root, []session.Doc{{Path: path, Raw: raw}}, 0)
		settle := liveWatch(t, s)
		s.buf.Place(3, 6)
		s.buf.InsertText(" draft")
		run(t, root, "printf '# Note\\n\\nfirst agent\\nsecond\\n' > .n && mv .n note.md")
		settle(800 * time.Millisecond)
		want := "# Note\n\nfirst agent\nsecond draft\n"
		if s.buf.Text() != want || s.editor.Buffer().Text() != want || s.page.Buffer().Text() != want {
			t.Fatalf("raw %v: %q", raw, s.buf.Text())
		}
		if !strings.HasPrefix(s.line3.Get(), "Updated from disk") {
			t.Fatalf("raw %v line3 %q", raw, s.line3.Get())
		}
	}
}

func TestWatcherReloadsSymlinkedNotesAndReplacedFolders(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target.md")
	write(t, target, "# Initial\n")
	proj := filepath.Join(base, "proj")
	os.MkdirAll(filepath.Join(proj, "sub"), 0o755)
	link := filepath.Join(proj, "linked.md")
	os.Symlink(target, link)
	inner := filepath.Join(proj, "sub", "note.md")
	write(t, inner, "# Inner\n")
	s := restored(t, proj, []session.Doc{{Path: link}, {Path: inner}}, 0)
	settle := liveWatch(t, s)
	run(t, base, "printf '# Through the link\\n' > .t && mv .t target.md")
	run(t, proj, "mkdir new && printf '# Swapped\\n' > new/note.md && mv sub old && mv new sub")
	settle(800 * time.Millisecond)
	run(t, proj, "printf '# After swap\\n' > sub/note.md")
	settle(800 * time.Millisecond)
	if got := s.docs[0].buf.Text(); got != "# Through the link\n" {
		t.Fatalf("symlinked note %q", got)
	}
	if got := s.docs[1].buf.Text(); got != "# After swap\n" {
		t.Fatalf("note in replaced folder %q", got)
	}
}
