package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/agent"
	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
	"pairti-lense/internal/project"
	"pairti-lense/internal/session"
	"pairti-lense/internal/ui"
)

const treeRow = float32(26) // ui.Sidebar row height

const officeDir = "doc/user-manual/back-office"

// reportWorkspace is the whole window over two projects: refer-assure with
// the Office Admin, Broker and Partner reports, and pairti-lense with none.
func reportWorkspace(t *testing.T) (s *shell, root widget.Widget, refer, lense string) {
	t.Helper()
	base := t.TempDir()
	refer = filepath.Join(base, "refer-assure")
	lense = filepath.Join(base, "pairti-lense")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	book := project.Book{}
	office := book.Add()
	book.Rename(office.ID, "Office Admin")
	for _, f := range []struct{ name, text string }{
		{"index.md", "# Part A: Setting up\n"},
		{"01-sign-in-and-roles.md", "# Sign in and who does what\n\n" + signIn + "\n"},
		{"02-how-a-brokerage-joins.md", "# How a brokerage joins\n"},
	} {
		write(filepath.Join(refer, filepath.FromSlash(officeDir), f.name), f.text)
		if f.name != "02-how-a-brokerage-joins.md" {
			book.AddFile(officeDir + "/" + f.name)
		}
	}
	for _, name := range []string{"Broker", "Partner"} {
		book.Rename(book.Add().ID, name)
	}
	book.Open = office.ID
	if err := project.SaveBook(refer, book); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(lense, "doc", "editor-keymap.md"), "# Editor keymap\n")
	s = testShell()
	s.lib = &library.Library{Paths: []string{refer, lense}}
	s.rescan()
	s.initWidgets()
	root = s.build()
	s.sheet = ui.NewExportSheet(func(ui.ExportChoice) {})
	s.sheet.SetBounds(geometry.NewRect(0, 0, 1000, 800))
	place(root)
	return s, root, refer, lense
}

func place(root widget.Widget) {
	uitest.LayoutWidget(root, 1400, 900)
	root.(interface{ SetBounds(geometry.Rect) }).SetBounds(geometry.NewRect(0, 0, 1400, 900))
	uitest.DrawWidget(root)
}

// treeRowAt is the window point of the first tree row for which match holds.
func treeRowAt(t *testing.T, s *shell, match func(ui.Item) bool) (ui.Item, geometry.Point) {
	t.Helper()
	items := s.items()
	i := slices.IndexFunc(items, match)
	if i < 0 {
		t.Fatalf("no such row in %+v", items)
	}
	origin := s.side.ScreenBounds().Min
	return items[i], geometry.Pt(origin.X+60, origin.Y+float32(i)*treeRow+treeRow/2)
}

func labelled(label string) func(ui.Item) bool {
	return func(it ui.Item) bool { return it.Label == label }
}

// sideLocal turns a window point into the coordinates the sidebar gets
// from its parent, as the window does for a captured pointer.
func sideLocal(s *shell, window geometry.Point) geometry.Point {
	return window.Sub(s.side.ScreenBounds().Min).Add(s.side.Bounds().Min)
}

func filesShowing(t *testing.T, s *shell) {
	t.Helper()
	if s.reportMode || s.histMode || !s.split.Shown() || s.side.ScreenBounds().Width() <= 0 {
		t.Fatalf("the Files tree is not showing: reports %v history %v", s.reportMode, s.histMode)
	}
	if !slices.ContainsFunc(s.items(), func(it ui.Item) bool { return it.Label == "pairti-lense" && it.Dir }) {
		t.Fatal("the tree is not the Files tree")
	}
}

// AC1: the Reports folder, its icon, and no folder for a project without reports.
func TestFilesTreePinsAReportsFolderAtTheTopOfAProject(t *testing.T) {
	s, _, refer, lense := reportWorkspace(t)
	items := s.items()
	top := slices.IndexFunc(items, func(it ui.Item) bool { return it.Path == refer })
	if top < 0 || len(items) < top+6 {
		t.Fatalf("items %+v", items)
	}
	folder := items[top+1]
	if folder.Label != "Reports" || folder.Report != ui.ReportFolder || !folder.Dir || folder.Depth != 1 || !isReportPath(folder.Path) {
		t.Fatalf("first row under refer-assure %+v", folder)
	}
	var names []string
	for _, it := range items[top+2 : top+5] {
		if it.Report != ui.ReportRow || it.Dir || it.Depth != 2 || it.Note != "" {
			t.Fatalf("report row %+v", it)
		}
		names = append(names, it.Label)
	}
	if !slices.Equal(names, []string{"Office Admin", "Broker", "Partner"}) {
		t.Fatalf("reports %q", names)
	}
	if it := items[top+5]; it.Report != ui.ReportNew || it.Label != "New report" {
		t.Fatalf("new report row %+v", it)
	}
	for _, it := range items {
		if it.ProjectRoot == lense && it.Report != 0 {
			t.Fatalf("pairti-lense has no reports but shows %+v", it)
		}
	}
	// A filter keeps the folder and the rows.
	s.setFilter("keymap")
	got := s.items()
	if !slices.ContainsFunc(got, labelled("Reports")) || !slices.ContainsFunc(got, labelled("Partner")) {
		t.Fatalf("filter hid the reports: %+v", got)
	}
	s.setFilter("")
}

// AC2: clicking a report opens a read-only tab and the organiser, with Files showing.
func TestClickingAReportOpensItsTabAndTheOrganiser(t *testing.T) {
	s, root, refer, _ := reportWorkspace(t)
	_, at := treeRowAt(t, s, labelled("Office Admin"))
	if !uitest.SimulateClick(root, at.X, at.Y) {
		t.Fatal("click was not taken")
	}
	i := s.focusedIndex()
	if i < 0 || s.docs[i].report != "report-1" || s.docs[i].reportRoot != refer || s.docs[i].path != "" {
		t.Fatalf("focused tab %+v", s.docs)
	}
	if lines := readingLines(s); len(lines) < 2 || lines[0] != "Part A: Setting up" || lines[1] != "Sign in and who does what" {
		t.Fatalf("reading %q", lines)
	}
	if !s.orgSplit.Shown() || s.organiser.Rows()[0].Label != "index.md" {
		t.Fatal("organiser is hidden")
	}
	if tabTitle(s.docs[i]) != "Office Admin" || s.side.Selected() != reportRowPath(refer, "report-1") {
		t.Fatalf("tab %q selected %q", tabTitle(s.docs[i]), s.side.Selected())
	}
	place(root)
	filesShowing(t, s)
	if s.organiser.ScreenBounds().Width() <= 0 {
		t.Fatal("organiser has no room")
	}
	// Read-only: Raw is refused, and the agent sees no report tab to edit.
	s.showRaw(true)
	if s.editing || s.docPath != "" {
		t.Fatal("report tab went to Raw")
	}
	if snap := s.agentSnapshot(agent.ReadIn{}); len(snap.Tabs) != 0 {
		t.Fatalf("agent tabs %+v", snap.Tabs)
	}
}

// AC3: a note dragged from the Files tree lands in the organiser.
func TestDraggingATreeNoteOntoTheOrganiserWhileFilesShows(t *testing.T) {
	s, root, refer, _ := reportWorkspace(t)
	_, at := treeRowAt(t, s, labelled("Office Admin"))
	uitest.SimulateClick(root, at.X, at.Y)
	for _, dir := range []string{"doc", "doc/user-manual", officeDir} {
		_, open := treeRowAt(t, s, func(it ui.Item) bool { return it.Dir && it.Rel == filepath.FromSlash(dir) })
		uitest.SimulateClick(root, open.X, open.Y)
	}
	place(root)
	filesShowing(t, s)
	note := filepath.Join(refer, filepath.FromSlash(officeDir), "02-how-a-brokerage-joins.md")
	_, from := treeRowAt(t, s, func(it ui.Item) bool { return it.Path == note })
	// The drop point is the second organiser row, in window coordinates.
	org := s.organiser.ScreenBounds()
	var drop geometry.Point
	found := false
	for y := org.Min.Y; y < org.Max.Y && !found; y += 2 {
		drop = geometry.Pt(org.Min.X+40, y)
		if i, ok := s.organiser.DropIndex(drop); ok && i == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("no drop point in %v", org)
	}
	ctx := uitest.NewMockContext()
	if !root.Event(ctx, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: from, ClickCount: 1}) {
		t.Fatal("press on the note was not taken")
	}
	if len(s.docs) != 1 {
		t.Fatal("the press opened the note before the drag")
	}
	// The window sends the held pointer to the sidebar, which captured it.
	for _, kind := range []event.MouseEventType{event.MouseDrag, event.MouseRelease} {
		s.side.Event(ctx, &event.MouseEvent{MouseType: kind, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: sideLocal(s, drop)})
	}
	files := savedFiles(t, refer)
	if len(files) != 3 || files[1] != officeDir+"/02-how-a-brokerage-joins.md" {
		t.Fatalf("saved %q", files)
	}
	if lines := readingLines(s); lines[1] != "How a brokerage joins" {
		t.Fatalf("reading %q", lines)
	}
	if s.organiser.Rows()[1].Label != "02-how-a-brokerage-joins.md" || len(s.docs) != 1 {
		t.Fatalf("rows %+v docs %d", s.organiser.Rows(), len(s.docs))
	}
	filesShowing(t, s)
}

// AC4: the organiser shows exactly while the report tab is the active tab.
func TestOrganiserFollowsTheReportTab(t *testing.T) {
	s, root, refer, lense := reportWorkspace(t)
	keymap := ui.Item{Path: filepath.Join(lense, "doc", "editor-keymap.md"), Rel: "doc/editor-keymap.md", ProjectRoot: lense, ProjectName: "pairti-lense"}
	s.open(keymap)
	draft := s.buf
	draft.InsertText("draft ")
	_, at := treeRowAt(t, s, labelled("Office Admin"))
	uitest.SimulateClick(root, at.X, at.Y)
	if len(s.docs) != 2 || !s.orgSplit.Shown() {
		t.Fatalf("docs %d organiser %v", len(s.docs), s.orgSplit.Shown())
	}
	note, report := s.indexOf(keymap.Path), s.reportTab(refer, "report-1")
	s.show(note)
	if s.orgSplit.Shown() || s.viewing != "" || s.buf != draft || s.buf.Text() != "draft # Editor keymap\n" {
		t.Fatalf("normal tab: organiser %v viewing %q text %q", s.orgSplit.Shown(), s.viewing, s.buf.Text())
	}
	s.show(report)
	if !s.orgSplit.Shown() || readingLines(s)[0] != "Part A: Setting up" {
		t.Fatal("the report tab came back without the organiser")
	}
	// A note clicked in the tree opens beside the report, not over it.
	_, other := treeRowAt(t, s, func(it ui.Item) bool { return it.Path == keymap.Path })
	uitest.SimulateClick(root, other.X, other.Y)
	if len(s.docs) != 2 || s.reportTab(refer, "report-1") < 0 || s.focusedIndex() != note || s.orgSplit.Shown() {
		t.Fatal("tree click replaced the report tab")
	}
	s.show(s.reportTab(refer, "report-1"))
	s.closeDoc(s.focusedIndex())
	if s.orgSplit.Shown() || len(s.docs) != 1 || !s.docs[0].buf.Dirty() {
		t.Fatalf("after close: organiser %v docs %d", s.orgSplit.Shown(), len(s.docs))
	}
}

func menuClick(t *testing.T, s *shell, it ui.Item, action string) {
	t.Helper()
	s.showTreeMenu(it, geometry.Pt(40, 40))
	s.menu.SetBounds(geometry.NewRect(0, 0, 800, 600))
	p, ok := s.menu.Spot(action)
	if !ok || !uitest.SimulateClick(s.menu, p.X, p.Y) {
		t.Fatalf("menu for %q has no %s", it.Label, action)
	}
}

// AC5: New report from the project menu, and Rename, Delete and Export on a row.
func TestReportRowsMenuNewRenameDeleteExport(t *testing.T) {
	s, _, refer, lense := reportWorkspace(t)
	proj, _ := treeRowAt(t, s, func(it ui.Item) bool { return it.Path == lense })
	menuClick(t, s, proj, ui.MenuReportNew)
	if got := s.bookOf(lense).Reports; len(got) != 1 {
		t.Fatalf("pairti-lense reports %+v", got)
	}
	folder, _ := treeRowAt(t, s, func(it ui.Item) bool { return it.ProjectRoot == lense && it.Report == ui.ReportFolder })
	if folder.Label != "Reports" {
		t.Fatalf("folder %+v", folder)
	}
	if i := s.focusedIndex(); s.docs[i].reportRoot != lense || !s.orgSplit.Shown() {
		t.Fatal("new report did not open")
	}
	// Rename survives the writer moving to another project before typing.
	row, _ := treeRowAt(t, s, func(it ui.Item) bool { return it.ProjectRoot == lense && it.Report == ui.ReportRow })
	menuClick(t, s, row, ui.MenuReportRename)
	if !s.renameAsk.Load() || s.renameID != row.Rel || s.renameRoot != lense {
		t.Fatalf("rename asked %v id %q root %q", s.renameAsk.Load(), s.renameID, s.renameRoot)
	}
	s.open(ui.Item{Path: filepath.Join(refer, filepath.FromSlash(officeDir), "index.md"), ProjectRoot: refer, ProjectName: "refer-assure"})
	s.renameReport("Release notes")
	if b, _ := project.LoadBook(lense); b.Reports[0].Name != "Release notes" {
		t.Fatalf("lense %+v", b.Reports)
	}
	if b, _ := project.LoadBook(refer); b.Reports[0].Name != "Office Admin" {
		t.Fatalf("refer %+v", b.Reports)
	}
	if i := s.reportTab(lense, row.Rel); i < 0 || tabTitle(s.docs[i]) != "Release notes" {
		t.Fatal("tab kept the old name")
	}
	// Export opens the sheet for that report.
	broker, _ := treeRowAt(t, s, labelled("Broker"))
	menuClick(t, s, broker, ui.MenuReportExport)
	if !s.sheet.Shown() || s.reportRoot != refer || s.book.Open != broker.Rel || s.exportName != "Broker" {
		t.Fatalf("export shown %v root %q open %q name %q", s.sheet.Shown(), s.reportRoot, s.book.Open, s.exportName)
	}
	s.sheet.Hide()
	// Delete drops the report, its tab, and the empty folder. Notes stay.
	s.show(s.reportTab(lense, row.Rel))
	renamed, _ := treeRowAt(t, s, labelled("Release notes"))
	menuClick(t, s, renamed, ui.MenuReportDelete)
	if b, _ := project.LoadBook(lense); len(b.Reports) != 0 {
		t.Fatalf("lense %+v", b.Reports)
	}
	if s.reportTab(lense, row.Rel) >= 0 || s.orgSplit.Shown() {
		t.Fatal("deleted report kept its tab")
	}
	if slices.ContainsFunc(s.items(), func(it ui.Item) bool { return it.ProjectRoot == lense && it.Report != 0 }) {
		t.Fatal("empty Reports folder still shown")
	}
	if _, err := os.Stat(filepath.Join(lense, "doc", "editor-keymap.md")); err != nil {
		t.Fatal(err)
	}
}

// AC6: virtual rows are refused by file actions and drag, and are never indexed.
func TestReportRowsAreNotFiles(t *testing.T) {
	s, root, refer, _ := reportWorkspace(t)
	before, _ := os.ReadFile(filepath.Join(refer, ".pairti-reports.json"))
	folder, _ := treeRowAt(t, s, labelled("Reports"))
	row, at := treeRowAt(t, s, labelled("Broker"))
	for _, it := range []ui.Item{folder, row} {
		s.showTreeMenu(it, geometry.Pt(40, 40))
		s.menu.SetBounds(geometry.NewRect(0, 0, 800, 600))
		for _, action := range []string{ui.MenuCopyPath, ui.MenuCopyRel, ui.MenuReveal, ui.MenuOpen, ui.MenuTrash, ui.MenuDelete, ui.MenuShellHere, ui.MenuReportAdd} {
			if _, ok := s.menu.Spot(action); ok {
				t.Fatalf("%s menu offers %s", it.Label, action)
			}
		}
		s.menu.Hide()
		for _, action := range []string{ui.MenuCopyPath, ui.MenuCopyRel, ui.MenuReveal, ui.MenuOpen, ui.MenuTrash, ui.MenuDelete, ui.MenuShellHere} {
			s.line3.Set("")
			s.onTreeMenu(it, action)
			if !strings.Contains(s.line3.Get(), "not a file") {
				t.Fatalf("%s on %s: %q", action, it.Label, s.line3.Get())
			}
		}
		s.toggle(it)
		if s.expanded[it.Path] {
			t.Fatalf("%s toggled as a folder", it.Label)
		}
		if s.insertNote(it, 0) || s.reportEntry(it) != "" {
			t.Fatalf("%s entered a report", it.Label)
		}
		s.addToReport(it)
	}
	after, _ := os.ReadFile(filepath.Join(refer, ".pairti-reports.json"))
	if string(before) != string(after) {
		t.Fatalf("report list changed:\n%s", after)
	}
	// Drag-to-move: a report row does not start a drag, even with the organiser open.
	office, click := treeRowAt(t, s, labelled("Office Admin"))
	uitest.SimulateClick(root, click.X, click.Y)
	_ = office
	org := s.organiser.ScreenBounds()
	_, at = treeRowAt(t, s, labelled("Broker"))
	ctx := uitest.NewMockContext()
	root.Event(ctx, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: at, ClickCount: 1})
	for _, kind := range []event.MouseEventType{event.MouseDrag, event.MouseRelease} {
		s.side.Event(ctx, &event.MouseEvent{MouseType: kind, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: sideLocal(s, org.Center())})
	}
	saved, _ := project.LoadBook(refer)
	for _, r := range saved.Reports {
		if want := map[string]int{"report-1": 2}[r.ID]; len(r.Files) != want || slices.ContainsFunc(r.Files, isReportPath) {
			t.Fatalf("%s saved %q", r.Name, r.Files)
		}
	}
	// The press was a click: Broker is the reading now, not a dropped note.
	if s.viewing != row.Rel {
		t.Fatalf("viewing %q", s.viewing)
	}
	// The index never takes a report row, and a sync of the project finds notes only.
	idx := index.New()
	idx.Put(row.Path, refer, []byte("# Broker\n"))
	idx.Touch([]string{refer}, []string{row.Path, folder.Path})
	idx.Sync(refer)
	for _, q := range []string{"Broker", "Partner", "setting"} {
		for _, h := range idx.Search(q, 10) {
			if isReportPath(h.Path) {
				t.Fatalf("%q found report row %+v", q, h)
			}
		}
	}
	if hits := idx.Search("Partner", 10); len(hits) != 0 {
		t.Fatalf("a report name was indexed: %+v", hits)
	}
}

// The session keeps the notes and drops the report tab: a report is reopened
// from the tree, and a restore never meets a tab without a file.
func TestSessionDropsTheReportTab(t *testing.T) {
	s, root, _, lense := reportWorkspace(t)
	s.sessionPath = filepath.Join(t.TempDir(), "session.json")
	keymap := ui.Item{Path: filepath.Join(lense, "doc", "editor-keymap.md"), Rel: "doc/editor-keymap.md", ProjectRoot: lense, ProjectName: "pairti-lense"}
	s.open(keymap)
	_, at := treeRowAt(t, s, labelled("Office Admin"))
	uitest.SimulateClick(root, at.X, at.Y)
	s.saveSession()
	st, err := session.Load(s.sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Docs) != 1 || st.Docs[0].Path != keymap.Path {
		t.Fatalf("saved docs %+v", st.Docs)
	}
	for _, v := range st.Views {
		if isReportPath(v.Path) {
			t.Fatalf("view %+v", v)
		}
	}
	next := testShell()
	next.lib = s.lib
	next.rescan()
	next.restoreDocs(st)
	if len(next.docs) != 1 || next.docPath != keymap.Path || next.viewing != "" {
		t.Fatalf("restored %+v viewing %q", next.docs, next.viewing)
	}
}

// AC7: the side pane has Files and History only (the browser too, see
// TestBrowserSidePaneIsFilesAndHistory).
func TestSidePaneHasNoReportsTab(t *testing.T) {
	s, _, _, _ := reportWorkspace(t)
	var bar *ui.ModeBar
	for _, child := range s.pane.Children() {
		if m, ok := child.(*ui.ModeBar); ok && bar == nil {
			bar = m
		}
		if _, ok := child.(*ui.ReportBar); ok {
			t.Fatal("desktop side pane has the report project dropdown")
		}
	}
	if bar == nil || !slices.Equal(bar.Labels(), []string{"Files", "History"}) {
		t.Fatalf("side tabs %v", bar.Labels())
	}
	if s.reports != nil {
		t.Fatal("desktop built a ReportBar")
	}
}

// The Reports menu follows the project of the open report, the current note,
// or the project chosen in the tree.
func TestReportsMenuFollowsTheChosenProject(t *testing.T) {
	s, root, refer, lense := reportWorkspace(t)
	s.open(ui.Item{Path: filepath.Join(lense, "doc", "editor-keymap.md"), ProjectRoot: lense, ProjectName: "pairti-lense"})
	if s.reportRoot != lense || reportCommand(t, s, "Reports", "Rename Report…").enabled() {
		t.Fatalf("root %q", s.reportRoot)
	}
	_, at := treeRowAt(t, s, func(it ui.Item) bool { return it.Path == refer })
	uitest.SimulateClick(root, at.X, at.Y)
	if s.reportRoot != refer || !reportCommand(t, s, "Reports", "Rename Report…").enabled() {
		t.Fatalf("tree choice: root %q", s.reportRoot)
	}
	reportCommand(t, s, menuGroup("Reports", "Open Report", "refer-assure"), "Partner").invoke()
	if !reportCommand(t, s, menuGroup("Reports", "Open Report", "refer-assure"), "Partner").checked() || !s.orgSplit.Shown() {
		t.Fatal("menu did not open Partner")
	}
	s.show(s.indexOf(filepath.Join(lense, "doc", "editor-keymap.md")))
	if s.reportRoot != lense {
		t.Fatalf("current note: root %q", s.reportRoot)
	}
	reportCommand(t, s, "Reports", "New Report").invoke()
	if b, _ := project.LoadBook(lense); len(b.Reports) != 1 || s.reportTab(lense, b.Reports[0].ID) != s.focusedIndex() {
		t.Fatalf("New Report went to %q", s.reportRoot)
	}
}
