package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportStartsEmptyAndKeepsOnlyAddedFiles(t *testing.T) {
	root := t.TempDir()
	kept := filepath.Join(root, "wiki", "topics")
	if err := os.MkdirAll(kept, 0o755); err != nil {
		t.Fatal(err)
	}
	note := "wiki/topics/orchard-survey-and-sampling-plan.md"
	other := filepath.Join(root, "parent.md")
	if err := os.WriteFile(filepath.Join(root, note), []byte("# Compliance\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("# Parent\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	book := Book{}
	book.Add()
	if !book.AddFile(note) {
		t.Fatal("add")
	}
	if book.AddFile(note) {
		t.Fatal("added twice")
	}
	if err := SaveBook(root, book); err != nil {
		t.Fatal(err)
	}
	got, err := LoadBook(root)
	if err != nil {
		t.Fatal(err)
	}
	rep, ok := got.Current()
	if !ok || len(rep.Files) != 1 || rep.Files[0] != note {
		t.Fatalf("%+v", rep)
	}
	for _, f := range rep.Files {
		if f == "parent.md" {
			t.Fatal("parent file was included")
		}
	}
}

func TestRelativeBookRoundTripsUnchanged(t *testing.T) {
	root := t.TempDir()
	saved := `{
  "open": "report-1",
  "reports": [
    {
      "id": "report-1",
      "name": "Refer Assure - Office Admin Manual",
      "files": [
        "doc/user-manual/back-office/index.md",
        "doc/user-manual/back-office/01-sign-in-and-roles.md",
        "doc/user-manual/back-office/02-how-a-brokerage-joins.md"
      ]
    }
  ]
}
`
	path := filepath.Join(root, reportsName)
	if err := os.WriteFile(path, []byte(saved), 0o644); err != nil {
		t.Fatal(err)
	}
	book, err := LoadBook(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveBook(root, book); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != saved {
		t.Fatalf("rewritten:\n%s", got)
	}
}

func TestForeignNoteIsStoredAndLoaded(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "keymap.md"), []byte("# Keymap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.md"), []byte("# Index\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	book := Book{}
	book.Add()
	book.AddFile("index.md")
	foreign := ForeignEntry(other, "keymap.md")
	if !book.InsertFile(foreign, 0) || book.InsertFile(foreign, 1) {
		t.Fatal("foreign insert or repeat")
	}
	book.AddFile("gone.md")
	if err := SaveBook(root, book); err != nil {
		t.Fatal(err)
	}
	got, err := LoadBook(root)
	if err != nil {
		t.Fatal(err)
	}
	rep, _ := got.Current()
	if len(rep.Files) != 3 || rep.Files[0] != foreign || rep.Files[1] != "index.md" || rep.Files[2] != "gone.md" {
		t.Fatalf("files %q", rep.Files)
	}
	if r, rel := SplitEntry(rep.Files[0]); r != filepath.Clean(other) || rel != "keymap.md" {
		t.Fatalf("split %q %q", r, rel)
	}
	if r, rel := SplitEntry("index.md"); r != "" || rel != "index.md" {
		t.Fatalf("relative split %q %q", r, rel)
	}
	src, err := Join(root, rep.Files)
	if err != nil || string(src) != "# Keymap\n\n\n# Index\n" {
		t.Fatalf("join %q %v", src, err)
	}
	reading, starts := Reading(root, rep.Files)
	if !strings.Contains(string(reading), MissingLine("gone.md")) || len(starts) != 3 || starts[0] != 1 || starts[1] != 4 {
		t.Fatalf("reading %q starts %v", reading, starts)
	}
	lines := strings.Split(string(reading), "\n")
	if lines[starts[2]-1] != MissingLine("gone.md") {
		t.Fatalf("missing start %v in %q", starts, reading)
	}
}

func TestMoveToAndInsertFile(t *testing.T) {
	book := Book{}
	r := book.Add()
	for _, f := range []string{"a.md", "b.md", "c.md"} {
		book.AddFile(f)
	}
	book.InsertFile("x.md", 1)
	book.MoveTo(r.ID, 3, 0) // c before a
	book.MoveTo(r.ID, 1, 4) // a to the end
	rep, _ := book.Current()
	if strings.Join(rep.Files, ",") != "c.md,x.md,b.md,a.md" {
		t.Fatalf("%q", rep.Files)
	}
}
