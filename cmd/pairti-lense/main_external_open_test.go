package main

import (
	"os"
	"path/filepath"
	"testing"

	"pairti-lense/internal/library"
	"pairti-lense/internal/ui"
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

func TestExternalFolderOpenPreservesLibraryTree(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(*shell, string)
	}{
		{"Finder", (*shell).openExternalHere},
		{"OpenPath", (*shell).openPath},
		{"OpenProjectFolder", (*shell).openProjectFolder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testShell()
			closed, open, added := t.TempDir(), t.TempDir(), t.TempDir()
			for _, root := range []string{closed, open, added} {
				dir := filepath.Join(root, "notes")
				if err := os.Mkdir(dir, 0755); err != nil {
					t.Fatal(err)
				}
				treeNote(t, dir, "draft.md", "# Draft")
			}
			s.lib = &library.Library{Paths: []string{closed, open}}
			s.rescan()
			s.expanded[closed] = false
			s.expanded[filepath.Join(open, "notes")] = true
			tc.open(s, added)
			if s.expanded[closed] || !s.expanded[open] || !s.expanded[filepath.Join(open, "notes")] || !s.expanded[added] || s.expanded[filepath.Join(added, "notes")] {
				t.Fatalf("tree after adding folder: %v", s.expanded)
			}
			var child, grandchild bool
			for _, row := range s.items() {
				if row.ProjectRoot == added {
					child = child || row.Path == filepath.Join(added, "notes")
					grandchild = grandchild || row.Path == filepath.Join(added, "notes", "draft.md")
				}
			}
			if !child || grandchild {
				t.Fatal("new project must show exactly one level")
			}
			s.expanded[added] = false
			tc.open(s, added)
			if len(s.projects) != 3 || s.expanded[added] {
				t.Fatal("repeat open changed tree")
			}
			s.setFilter("draft")
			newRoot := t.TempDir()
			tc.open(s, newRoot)
			if s.filter != "draft" {
				t.Fatal("lost active filter")
			}
			s.setFilter("")
			if s.expanded[added] || s.expanded[closed] || !s.expanded[newRoot] || !s.expanded[filepath.Join(open, "notes")] {
				t.Fatalf("tree after clearing filter: %v", s.expanded)
			}
		})
	}
}

func TestLibraryChangesPreserveTree(t *testing.T) {
	s := testShell()
	closed, open, gone := t.TempDir(), t.TempDir(), t.TempDir()
	notes := filepath.Join(open, "notes")
	for _, root := range []string{closed, open, gone} {
		if err := os.Mkdir(filepath.Join(root, "notes"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	kept := treeNote(t, notes, "kept.md", "# Kept")
	other := treeNote(t, notes, "other.md", "# Other")
	dropped := treeNote(t, filepath.Join(gone, "notes"), "dropped.md", "# Dropped")
	s.lib = &library.Library{Paths: []string{closed, open, gone}}
	s.rescan()
	s.open(kept)
	s.open(other)
	s.open(dropped)
	s.paneAt(1).page = ui.NewPage()
	s.paneAt(1).editor = ui.NewEditor(nil, nil)
	s.paneAt(1).frame = ui.NewFrame(s.paneAt(1).page, s.paneAt(1).editor)
	s.splitDoc(1)
	s.expanded[closed] = false
	s.expanded[notes] = true
	check := func(step string) {
		t.Helper()
		if s.expanded[closed] || !s.expanded[open] || !s.expanded[notes] {
			t.Fatalf("tree after %s: %v", step, s.expanded)
		}
	}
	s.chosen = gone
	s.removeChosen()
	check("removing a project")
	if len(s.projects) != 2 || len(s.docs) != 2 {
		t.Fatalf("projects = %v, tabs = %d", s.projects, len(s.docs))
	}
	if s.layoutTree().First == nil || s.docPath != other.Path {
		t.Fatalf("removing a project reset the panes: focus %q", s.docPath)
	}
	s.newDocIn(notes)
	check("adding a note")
	found := false
	for _, row := range s.items() {
		found = found || row.Path == filepath.Join(notes, "untitled.md")
	}
	if !found {
		t.Fatal("new note is missing from the tree")
	}
	s.expanded[open] = false
	s.applyFocus()
	if s.expanded[open] {
		t.Fatal("refocusing the active note reopened its collapsed project")
	}
}
