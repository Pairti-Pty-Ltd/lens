package main

import (
	"os"
	"path/filepath"
	"testing"

	"pairti-lense/internal/library"
)

func TestExternalOpenReturnsToDirtyDraftInNestedProject(t *testing.T) {
	s := testShell()
	parent := t.TempDir()
	project := filepath.Join(parent, "project")
	notes := filepath.Join(project, "notes")
	if err := os.MkdirAll(notes, 0755); err != nil {
		t.Fatal(err)
	}
	draft := treeNote(t, notes, "draft.md", "# Draft")
	other := treeNote(t, notes, "sibling.md", "# Sibling")
	s.lib = &library.Library{Paths: []string{parent, project}}
	s.rescan()
	s.openExternalHere(draft.Path)
	buf := s.buf
	buf.InsertText("work in progress")
	buf.Select(1, 4)
	cursor := buf.Cursor()
	s.openExternalHere(other.Path)
	if s.docPath != other.Path || len(s.docs) != 2 || s.buf == buf {
		t.Fatal("sibling did not open in a new tab")
	}
	s.expanded[notes] = false
	alias := filepath.Join(t.TempDir(), "alias.md")
	if err := os.Symlink(draft.Path, alias); err != nil {
		t.Fatal(err)
	}
	s.openExternalHere(alias)
	if s.buf != buf || !buf.Dirty() || buf.Cursor() != cursor || len(s.docs) != 2 {
		t.Fatal("external open replaced the draft or lost the cursor")
	}
	if a, b, ok := buf.Selection(); !ok || a != 1 || b != 4 {
		t.Fatalf("selection = %d,%d,%t", a, b, ok)
	}
	if s.side.Selected() != draft.Path || !s.expanded[notes] || s.chosen != project || s.projectRoot() != project || !s.armFocus {
		t.Fatal("draft was not revealed and focused in the nested project")
	}
	if !buf.Undo() || buf.Text() != "# Draft" {
		t.Fatalf("draft undo = %q", buf.Text())
	}
	buf.Redo()
	want := buf.Text()
	s.saveDoc()
	s.dropDoc(s.focusedIndex())
	s.openExternalHere(draft.Path)
	if s.buf.Text() != want {
		t.Fatalf("reopened draft = %q", s.buf.Text())
	}
}

func TestExternalOpenRevealsHiddenFileWithoutChangingProjectFilters(t *testing.T) {
	s := testShell()
	project := t.TempDir()
	hidden := filepath.Join(project, ".notes")
	if err := os.Mkdir(hidden, 0755); err != nil {
		t.Fatal(err)
	}
	draft := treeNote(t, hidden, "draft.md", "# Draft")
	s.lib = &library.Library{Paths: []string{project}}
	s.rescan()
	s.setFilter("other")
	s.openExternalHere(draft.Path)
	for _, item := range s.items() {
		if item.Path == draft.Path && s.filter == "" && !s.lib.View(project).ShowDot {
			return
		}
	}
	t.Fatal("external draft is missing from the project tree")
}
