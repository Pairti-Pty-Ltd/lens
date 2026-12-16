package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/uitest"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/project"
	"pairti-lense/internal/ui"
)

const signIn = "Open Refer Assure and complete your organisation sign-in."

// officeManual mirrors Refer Assure's office-admin report.
func officeManual(t *testing.T) (*shell, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "doc", "user-manual", "back-office")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := []struct{ name, text string }{
		{"index.md", "# Part A: Setting up\n"},
		{"01-sign-in-and-roles.md", "# Sign in and who does what\n\n" + signIn + "\n"},
		{"02-how-a-brokerage-joins.md", "# How a brokerage joins\n"},
		{"03-the-brokerages-page.md", "# The brokerages page\n"},
		{"04-pause-resume-retire-reinstate.md", "# Pause, resume, retire, reinstate\n"},
	}
	s := testShell()
	s.projects = []doc.Project{{Name: "refer-assure", Root: root}}
	s.reportPick = root
	s.reportRoot = root
	made := s.book.Add()
	s.book.Rename(made.ID, "Refer Assure - Office Admin Manual")
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.text), 0o644); err != nil {
			t.Fatal(err)
		}
		s.book.AddFile("doc/user-manual/back-office/" + f.name)
	}
	if err := project.SaveBook(root, s.book); err != nil {
		t.Fatal(err)
	}
	s.rail = ui.NewRail(s.jump, s.follow)
	s.organiserColumn(primitives.Box())
	return s, root
}

func readingLines(s *shell) []string {
	var out []string
	for _, line := range strings.Split(s.buf.Text(), "\n") {
		if line = strings.TrimSpace(strings.TrimLeft(line, "#")); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func savedFiles(t *testing.T, root string) []string {
	t.Helper()
	book, err := project.LoadBook(root)
	if err != nil {
		t.Fatal(err)
	}
	rep, _ := book.Current()
	return rep.Files
}

func TestOfficeReportShowsOrganiserAndReading(t *testing.T) {
	s, _ := officeManual(t)
	s.openReport("report-1")
	if !s.orgSplit.Shown() {
		t.Fatal("organiser is hidden")
	}
	uitest.LayoutWidget(s.orgSplit, 1200, 800)
	if s.organiser.Bounds().Width() <= 0 || s.organiser.Bounds().Max.X > s.orgSplit.Children()[1].(interface{ Bounds() geometry.Rect }).Bounds().Min.X {
		t.Fatalf("organiser %v is not left of the reading", s.organiser.Bounds())
	}
	lines := readingLines(s)
	if len(lines) < 3 || lines[0] != "Part A: Setting up" || lines[1] != "Sign in and who does what" || lines[2] != signIn {
		t.Fatalf("reading %q", lines)
	}
	rows := s.organiser.Rows()
	if len(rows) != 5 {
		t.Fatalf("rows %+v", rows)
	}
	for _, it := range rows {
		if strings.Contains(it.Label, signIn) || strings.Contains(it.Label, "Sign in and who") || strings.Contains(it.Label, "/") {
			t.Fatalf("row %q repeats the note", it.Label)
		}
	}
	if rows[1].Label != "01-sign-in-and-roles.md" {
		t.Fatalf("row %q", rows[1].Label)
	}
	long := "04-pause-resume-retire-reinstate.md"
	if rows[4].Label == long || !strings.HasSuffix(rows[4].Label, "…") {
		t.Fatalf("long row %q", rows[4].Label)
	}
	heads := s.rail.Outline()
	if len(heads) != 5 || heads[0].Text != "Part A: Setting up" || heads[1].Text != "Sign in and who does what" {
		t.Fatalf("contents %+v", heads)
	}
	// The Files tree lists the report by name only, under its Reports folder.
	s.expanded[s.reportRoot] = true
	for _, it := range s.items() {
		if it.Note != "" || it.Report == ui.ReportRow && it.Label != "Refer Assure - Office Admin Manual" {
			t.Fatalf("page row %+v in the Files tree", it)
		}
	}
	// Choosing a row scrolls the reading and leaves the report open.
	s.showReportNote(1)
	if s.viewing != "report-1" || s.docPath != "" {
		t.Fatalf("row opened the source: viewing %q doc %q", s.viewing, s.docPath)
	}
}

func TestDragFromTreeInsertsAtRowAndRefusesARepeat(t *testing.T) {
	s, root := officeManual(t)
	s.book.RemoveFile("report-1", "doc/user-manual/back-office/02-how-a-brokerage-joins.md")
	s.openReport("report-1")
	note := filepath.Join(root, "doc", "user-manual", "back-office", "02-how-a-brokerage-joins.md")
	it := ui.Item{Path: note, Rel: "doc/user-manual/back-office/02-how-a-brokerage-joins.md", ProjectRoot: root}
	if !s.insertNote(it, 1) {
		t.Fatal("drop refused")
	}
	if s.insertNote(it, 3) {
		t.Fatal("second drop duplicated the note")
	}
	files := savedFiles(t, root)
	if len(files) != 5 || filepath.Base(files[1]) != "02-how-a-brokerage-joins.md" {
		t.Fatalf("saved %q", files)
	}
	if lines := readingLines(s); lines[1] != "How a brokerage joins" {
		t.Fatalf("reading %q", lines)
	}
	// Below the last row appends. A note from another project is stored with
	// its root and the path inside it.
	other := t.TempDir()
	keymap := filepath.Join(other, "doc", "editor-keymap.md")
	os.MkdirAll(filepath.Dir(keymap), 0o755)
	if err := os.WriteFile(keymap, []byte("# Editor keymap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.projects = append(s.projects, doc.Project{Name: "pairti-lense", Root: other})
	foreign := ui.Item{Path: keymap, Rel: "doc/editor-keymap.md", ProjectRoot: other}
	if !s.insertNote(foreign, len(s.organiser.Rows())) || s.insertNote(foreign, 0) {
		t.Fatal("foreign drop")
	}
	files = savedFiles(t, root)
	if files[5] != project.ForeignEntry(other, "doc/editor-keymap.md") {
		t.Fatalf("saved %q", files)
	}
	if lines := readingLines(s); lines[len(lines)-1] != "Editor keymap" {
		t.Fatalf("reading %q", lines)
	}
	if rows := s.organiser.Rows(); rows[5].Label != "editor-keymap.md" {
		t.Fatalf("rows %+v", rows)
	}
	// Right-click Add to report still appends, and refuses a repeat.
	s.book.RemoveFile("report-1", files[0])
	s.addToReport(ui.Item{Path: filepath.Join(root, "doc", "user-manual", "back-office", "index.md"), ProjectRoot: root})
	s.addToReport(ui.Item{Path: filepath.Join(root, "doc", "user-manual", "back-office", "index.md"), ProjectRoot: root})
	if files = savedFiles(t, root); len(files) != 6 || files[5] != "doc/user-manual/back-office/index.md" {
		t.Fatalf("saved %q", files)
	}
}

func TestReorderUpdatesSavedListReadingAndContents(t *testing.T) {
	s, root := officeManual(t)
	s.openReport("report-1")
	// Drag 02-how-a-brokerage-joins.md above 01-sign-in-and-roles.md.
	if !s.book.MoveTo("report-1", 2, 1) {
		t.Fatal("move")
	}
	s.reportChanged("report-1")
	want := []string{"index.md", "02-how-a-brokerage-joins.md", "01-sign-in-and-roles.md", "03-the-brokerages-page.md", "04-pause-resume-retire-reinstate.md"}
	var got []string
	for _, f := range savedFiles(t, root) {
		got = append(got, filepath.Base(f))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("saved %q", got)
	}
	if lines := readingLines(s); lines[1] != "How a brokerage joins" || lines[2] != "Sign in and who does what" {
		t.Fatalf("reading %q", lines)
	}
	if heads := s.rail.Outline(); heads[1].Text != "How a brokerage joins" {
		t.Fatalf("contents %+v", heads)
	}
	if s.organiser.Rows()[1].Label != "02-how-a-brokerage-joins.md" {
		t.Fatalf("rows %+v", s.organiser.Rows())
	}
}

func TestOrganiserMenuMoveAndRemoveSaveTheBook(t *testing.T) {
	s, root := officeManual(t)
	s.openReport("report-1")
	rep, _ := s.book.Current()
	s.book.Move(rep.ID, rep.Files[1], 1) // down one slot
	s.reportChanged(rep.ID)
	files := savedFiles(t, root)
	if filepath.Base(files[1]) != "02-how-a-brokerage-joins.md" || filepath.Base(files[2]) != "01-sign-in-and-roles.md" {
		t.Fatalf("down %q", files)
	}
	s.onTreeMenu(s.organiser.Rows()[2], ui.MenuReportUp)
	if files = savedFiles(t, root); filepath.Base(files[1]) != "01-sign-in-and-roles.md" {
		t.Fatalf("up %q", files)
	}
	s.onTreeMenu(s.organiser.Rows()[1], ui.MenuReportDrop)
	files = savedFiles(t, root)
	if len(files) != 4 || slices.Contains(files, "doc/user-manual/back-office/01-sign-in-and-roles.md") {
		t.Fatalf("remove %q", files)
	}
	if strings.Contains(s.buf.Text(), signIn) {
		t.Fatal("removed note is still in the reading")
	}
}

func TestMissingNoteStaysListed(t *testing.T) {
	s, root := officeManual(t)
	gone := filepath.Join(root, "doc", "user-manual", "back-office", "03-the-brokerages-page.md")
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	s.openReport("report-1")
	rows := s.organiser.Rows()
	if len(rows) != 5 || !rows[3].Missing || rows[2].Missing {
		t.Fatalf("rows %+v", rows)
	}
	if !strings.Contains(s.buf.Text(), project.MissingLine("doc/user-manual/back-office/03-the-brokerages-page.md")) {
		t.Fatalf("reading %q", s.buf.Text())
	}
	if len(savedFiles(t, root)) != 5 {
		t.Fatal("missing file was dropped from the book")
	}
}

func TestReportExportFollowsSavedOrder(t *testing.T) {
	s, root := officeManual(t)
	s.book.MoveTo("report-1", 4, 0)
	s.saveReports()
	rep, _ := s.book.Current()
	src, name, _, err := exportBody(root, "", nil, ui.ExportChoice{Project: true, Files: rep.Files})
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	if name != filepath.Base(root) || !strings.HasPrefix(text, "# Pause, resume") || strings.Index(text, "Part A") > strings.Index(text, "Sign in") {
		t.Fatalf("export %q", text)
	}
}
