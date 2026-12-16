package main

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/library"
	"pairti-lense/internal/project"
	"pairti-lense/internal/ui"
)

// fakeLibrary stands in for lens-library behind the browser workspace. Its
// answers wait in a queue until flush, as a fetch answers after the input
// event that started it has returned. Nothing is read from disk: /Library
// does not exist.
type fakeLibrary struct {
	notes   map[string]string // library-relative path → text
	book    project.Book
	version int
	saves   []project.Book
	reads   [][]string
	queue   []func()
}

func (f *fakeLibrary) tag() string { return `"v` + string(rune('0'+f.version)) + `"` }

func (f *fakeLibrary) later(fn func()) { f.queue = append(f.queue, fn) }

func (f *fakeLibrary) flush() {
	for len(f.queue) > 0 {
		q := f.queue
		f.queue = nil
		for _, fn := range q {
			fn()
		}
	}
}

// changeOnServer is another writer's save: the browser's version goes stale.
func (f *fakeLibrary) changeOnServer(book project.Book) {
	f.book = cloneBook(book)
	f.version++
}

func (f *fakeLibrary) remote(s *shell) *browserFiles {
	r := &browserFiles{
		formats: []ui.ExportFormat{{ID: "default.pdf", Label: "Default (pdf)"}},
		export:  func(string, string, string) {},
	}
	r.load = func(it ui.Item, open func(ui.Item)) {
		f.later(func() {
			r.readyPath = it.Path
			r.data = []byte(f.notes[it.Rel])
			s.remoteNoteChanged(it.Path, r.data)
			open(it)
			r.readyPath, r.data = "", nil
		})
	}
	r.reports.save = func(book project.Book, version string, done func(string), failed func(string)) {
		f.later(func() {
			if version != f.tag() {
				failed("File changed on the server. Showing the saved reports.")
				return
			}
			f.book = cloneBook(book)
			f.saves = append(f.saves, cloneBook(book))
			f.version++
			done(f.tag())
		})
	}
	r.reports.load = func(done func(project.Book, string), failed func(string)) {
		f.later(func() { done(cloneBook(f.book), f.tag()) })
	}
	r.reports.read = func(paths []string, done func(map[string][]byte)) {
		f.reads = append(f.reads, slices.Clone(paths))
		f.later(func() {
			texts := map[string][]byte{}
			for _, p := range paths {
				if text, ok := f.notes[strings.TrimPrefix(p, webRoot+"/")]; ok {
					texts[p] = []byte(text)
				}
			}
			done(texts)
		})
	}
	return r
}

// browserWorkspace is the browser shell over a library whose project
// folders are alpha and beta, with one saved report listing a note of each.
func browserWorkspace(t *testing.T) (s *shell, root widget.Widget, f *fakeLibrary) {
	t.Helper()
	f = &fakeLibrary{notes: map[string]string{
		"alpha/one.md":   "# One\n",
		"alpha/three.md": "# Three\n",
		"beta/two.md":    "# Two\n",
	}}
	f.book.Rename(f.book.Add().ID, "Quarterly")
	f.book.AddFile("alpha/one.md")
	f.book.AddFile("beta/two.md")
	f.book.Rename(f.book.Add().ID, "Annual")
	f.book.Open = "report-1"
	s = testShell()
	s.lib = &library.Library{Paths: []string{webRoot}}
	s.projects = []doc.Project{{Name: path.Base(webRoot), Root: webRoot}}
	s.expanded[webRoot] = true
	s.reportRoot = webRoot
	s.remote = f.remote(s)
	s.initWidgets()
	root = s.build()
	s.sheet = ui.NewExportSheet(func(ui.ExportChoice) {})
	s.sheet.SetBounds(geometry.NewRect(0, 0, 1000, 800))
	s.useRemoteBook(cloneBook(f.book), f.tag())
	names := make([]string, 0, len(f.notes))
	for name := range f.notes {
		names = append(names, name)
	}
	s.populateBrowserTree(names)
	place(root)
	return s, root, f
}

// openBrowserReport clicks a report row in the Files tree and lets the
// notes arrive.
func openBrowserReport(t *testing.T, s *shell, root widget.Widget, f *fakeLibrary, name string) {
	t.Helper()
	_, at := treeRowAt(t, s, labelled(name))
	if !uitest.SimulateClick(root, at.X, at.Y) {
		t.Fatalf("click on %s was not taken", name)
	}
	f.flush()
	place(root)
}

func organiserLabels(s *shell) []string {
	var out []string
	for _, r := range s.organiser.Rows() {
		out = append(out, r.Label)
	}
	return out
}

// organiserRowPoint is a point inside organiser row i, in the organiser's
// own coordinates.
func organiserRowPoint(t *testing.T, s *shell, i int) geometry.Point {
	t.Helper()
	org := s.organiser.ScreenBounds()
	for y := org.Min.Y; y < org.Max.Y; y++ {
		at := geometry.Pt(org.Min.X+40, y+6)
		if got, ok := s.organiser.DropIndex(geometry.Pt(at.X, y)); ok && got == i {
			return at.Sub(s.organiser.ScreenOrigin()).Add(s.organiser.Bounds().Min)
		}
	}
	t.Fatalf("no organiser row %d in %v", i, org)
	return geometry.Point{}
}

// AC1: the browser tree has a Reports folder; a report opens as a tab with
// the joined reading, read from the library, and the organiser.
func TestBrowserTreeOpensAReportWithTheOrganiser(t *testing.T) {
	s, root, f := browserWorkspace(t)
	items := s.items()
	top := slices.IndexFunc(items, func(it ui.Item) bool { return it.Path == webRoot })
	if top < 0 || len(items) < top+5 {
		t.Fatalf("items %+v", items)
	}
	if it := items[top+1]; it.Label != "Reports" || it.Report != ui.ReportFolder {
		t.Fatalf("first row under Library %+v", it)
	}
	if items[top+2].Label != "Quarterly" || items[top+3].Label != "Annual" || items[top+4].Report != ui.ReportNew {
		t.Fatalf("report rows %+v", items[top+2:top+5])
	}
	if !slices.ContainsFunc(items, func(it ui.Item) bool { return it.Label == "alpha" && it.Dir }) {
		t.Fatal("project folders are missing from the tree")
	}
	openBrowserReport(t, s, root, f, "Quarterly")
	i := s.focusedIndex()
	if i < 0 || s.docs[i].report != "report-1" || s.docs[i].reportRoot != webRoot || s.docs[i].path != "" {
		t.Fatalf("focused tab %+v", s.docs)
	}
	if len(f.reads) != 1 || !slices.Equal(f.reads[0], []string{"/Library/alpha/one.md", "/Library/beta/two.md"}) {
		t.Fatalf("reads %q", f.reads)
	}
	if lines := readingLines(s); !slices.Equal(lines, []string{"One", "Two"}) {
		t.Fatalf("reading %q", lines)
	}
	if !s.orgSplit.Shown() || !slices.Equal(organiserLabels(s), []string{"one.md", "two.md"}) || s.organiser.ScreenBounds().Width() <= 0 {
		t.Fatalf("organiser shown %v rows %q", s.orgSplit.Shown(), organiserLabels(s))
	}
	if len(f.saves) != 0 {
		t.Fatalf("opening a report saved the book: %+v", f.saves)
	}
	// The organiser follows the tab: a note tab hides it.
	_, at := treeRowAt(t, s, labelled("alpha"))
	uitest.SimulateClick(root, at.X, at.Y)
	_, at = treeRowAt(t, s, labelled("three.md"))
	uitest.SimulateClick(root, at.X, at.Y)
	f.flush()
	if s.docPath != "/Library/alpha/three.md" || s.orgSplit.Shown() || s.buf.Text() != "# Three\n" {
		t.Fatalf("note tab: path %q organiser %v", s.docPath, s.orgSplit.Shown())
	}
	s.show(s.reportTab(webRoot, "report-1"))
	if !s.orgSplit.Shown() || readingLines(s)[0] != "One" {
		t.Fatal("the report tab came back without the organiser")
	}
}

// AC2: a drag from the tree, a drag in the organiser, its menu and its
// remove cross save the book through the library.
func TestBrowserOrganiserSavesThroughTheLibrary(t *testing.T) {
	s, root, f := browserWorkspace(t)
	openBrowserReport(t, s, root, f, "Quarterly")
	_, at := treeRowAt(t, s, labelled("alpha"))
	uitest.SimulateClick(root, at.X, at.Y)
	place(root)
	// Drag alpha/three.md from the tree onto the first organiser row.
	_, from := treeRowAt(t, s, labelled("three.md"))
	org := s.organiser.ScreenBounds()
	var drop geometry.Point
	for y := org.Min.Y; y < org.Max.Y; y++ {
		if i, ok := s.organiser.DropIndex(geometry.Pt(org.Min.X+40, y)); ok && i == 0 {
			drop = geometry.Pt(org.Min.X+40, y+4)
			break
		}
	}
	ctx := uitest.NewMockContext()
	root.Event(ctx, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: from, ClickCount: 1})
	for _, kind := range []event.MouseEventType{event.MouseDrag, event.MouseRelease} {
		s.side.Event(ctx, &event.MouseEvent{MouseType: kind, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: sideLocal(s, drop)})
	}
	f.flush()
	saved := func(want ...string) {
		t.Helper()
		if len(f.saves) == 0 {
			t.Fatalf("nothing saved, want %q", want)
		}
		last := f.saves[len(f.saves)-1]
		last.Open = "report-1"
		rep, _ := last.Current()
		if !slices.Equal(rep.Files, want) {
			t.Fatalf("saved %q, want %q", rep.Files, want)
		}
		if got := organiserLabels(s); len(got) != len(want) {
			t.Fatalf("rows %q", got)
		}
	}
	saved("alpha/three.md", "alpha/one.md", "beta/two.md")
	if lines := readingLines(s); !slices.Equal(lines, []string{"Three", "One", "Two"}) {
		t.Fatalf("reading %q", lines)
	}
	// Drag the last row to the top.
	place(root)
	o := s.organiser
	o.Event(ctx, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: organiserRowPoint(t, s, 2), ClickCount: 1})
	o.Event(ctx, &event.MouseEvent{MouseType: event.MouseDrag, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: organiserRowPoint(t, s, 0)})
	o.Event(ctx, &event.MouseEvent{MouseType: event.MouseRelease, Button: event.ButtonLeft, Position: organiserRowPoint(t, s, 0)})
	f.flush()
	saved("beta/two.md", "alpha/three.md", "alpha/one.md")
	// The right-click menu moves a row down, and is not refused as a file action.
	s.onTreeMenu(s.organiser.Rows()[0], ui.MenuReportDown)
	f.flush()
	saved("alpha/three.md", "beta/two.md", "alpha/one.md")
	// Remove the middle row with its remove cross, at the row's right end.
	cross := organiserRowPoint(t, s, 1)
	cross.X = o.Bounds().Max.X - 21
	o.Event(ctx, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: cross, ClickCount: 1})
	o.Event(ctx, &event.MouseEvent{MouseType: event.MouseRelease, Button: event.ButtonLeft, Position: cross})
	f.flush()
	saved("alpha/three.md", "alpha/one.md")
	if lines := readingLines(s); !slices.Equal(lines, []string{"Three", "One"}) {
		t.Fatalf("reading %q", lines)
	}
	// Two quick changes: the second waits for the first's version.
	s.book.MoveTo("report-1", 1, 0)
	s.reportChanged("report-1")
	s.book.MoveTo("report-1", 1, 0)
	s.reportChanged("report-1")
	f.flush()
	saved("alpha/three.md", "alpha/one.md")
	if s.line3.Get() == "File changed on the server. Showing the saved reports." {
		t.Fatal("back-to-back saves were refused")
	}
}

// AC3: a refused save keeps the report tab and the organiser, shows the
// server's message, and shows the book the server has.
func TestBrowserRefusedSaveKeepsTheReportAndShowsTheMessage(t *testing.T) {
	s, root, f := browserWorkspace(t)
	openBrowserReport(t, s, root, f, "Quarterly")
	other := cloneBook(f.book)
	other.Open = "report-1"
	other.RemoveFile("report-1", "alpha/one.md")
	f.changeOnServer(other)
	draftTabs := len(s.docs)
	s.book.MoveTo("report-1", 1, 0)
	s.reportChanged("report-1")
	if got := organiserLabels(s); !slices.Equal(got, []string{"two.md", "one.md"}) {
		t.Fatalf("before the answer: rows %q", got)
	}
	f.flush()
	if len(f.saves) != 0 {
		t.Fatalf("a stale save was taken: %+v", f.saves)
	}
	if got := s.line3.Get(); got != "File changed on the server. Showing the saved reports." {
		t.Fatalf("message %q", got)
	}
	i := s.focusedIndex()
	if len(s.docs) != draftTabs || i < 0 || s.docs[i].report != "report-1" || s.viewing != "report-1" || !s.orgSplit.Shown() {
		t.Fatalf("report tab lost: docs %+v viewing %q organiser %v", s.docs, s.viewing, s.orgSplit.Shown())
	}
	if got := organiserLabels(s); !slices.Equal(got, []string{"two.md"}) {
		t.Fatalf("rows %q, want the server's book", got)
	}
	if lines := readingLines(s); !slices.Equal(lines, []string{"Two"}) {
		t.Fatalf("reading %q", lines)
	}
	// The next change saves against the version read again.
	_, at := treeRowAt(t, s, labelled("alpha"))
	uitest.SimulateClick(root, at.X, at.Y)
	item, _ := treeRowAt(t, s, labelled("one.md"))
	if !s.insertNote(item, 0) {
		t.Fatal("drop refused")
	}
	f.flush()
	if len(f.saves) != 1 {
		t.Fatalf("saves %+v", f.saves)
	}
	if rep := f.saves[0].Reports[0]; !slices.Equal(rep.Files, []string{"alpha/one.md", "beta/two.md"}) {
		t.Fatalf("saved %q", rep.Files)
	}
}

// AC4: the browser side pane is Files and History; there is no Reports tab.
func TestBrowserSidePaneIsFilesAndHistory(t *testing.T) {
	s, _, _ := browserWorkspace(t)
	var bar *ui.ModeBar
	for _, child := range s.pane.Children() {
		if m, ok := child.(*ui.ModeBar); ok && bar == nil {
			bar = m
		}
		if _, ok := child.(*ui.ReportBar); ok {
			t.Fatal("browser side pane has the report project dropdown")
		}
	}
	if bar == nil || !slices.Equal(bar.Labels(), []string{"Files", "History"}) {
		t.Fatalf("side tabs %v", bar.Labels())
	}
	if s.browserSideAvailable(ui.SideReports) {
		t.Fatal("the Reports tab is still available")
	}
	// The Reports menu opens the report as a tab with the organiser.
	open := reportCommand(t, s, menuGroup("Reports", "Open Report", "Library"), "Annual")
	if !s.browserReportCommand(open) {
		t.Fatal("Open Report is off in the browser")
	}
	open.invoke()
	if s.viewing != "report-2" || !s.orgSplit.Shown() || s.reportMode {
		t.Fatalf("viewing %q organiser %v reports tab %v", s.viewing, s.orgSplit.Shown(), s.reportMode)
	}
}
