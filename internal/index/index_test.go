package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchRanksTheNoteWithBothWords(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "other.md", "# Other\n\nAn assay in the yard.\n")
	writeNote(t, root, "grove/notes/orchard-survey-coverage.md", "# Orchard survey coverage\n\nThe cohort calls we will not repeat the assay coverage plan.\n")
	x := New()
	x.Sync(root)
	got := x.Search("assay coverage", 5)
	if len(got) != 1 || !strings.Contains(got[0].Title, "Orchard") {
		t.Fatalf("%+v", got)
	}
	if !strings.Contains(got[0].Snippet, "cohort") {
		t.Fatalf("snippet %q", got[0].Snippet)
	}
	if got[0].Rel != "grove/notes/orchard-survey-coverage.md" {
		t.Fatalf("rel %q", got[0].Rel)
	}
}

func TestSearchPrefixAndSkipsNodeModules(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "notes/coverage.md", "# Coverage\n\nWest orchard.\n")
	writeNote(t, root, "node_modules/pkg/secret.md", "# Secret\n\nzzskipnode should not be found.\n")
	x := New()
	x.Sync(root)
	if got := x.Search("cov", 5); len(got) != 1 || got[0].Title != "Coverage" {
		t.Fatalf("prefix %+v", got)
	}
	if got := x.Search("zzskipnode", 5); len(got) != 0 {
		t.Fatalf("cache was indexed %+v", got)
	}
}

func writeNote(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBacklinksResolveAndUpdate(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"a/Plan.md", "b/Plan.md"} {
		writeNote(t, root, rel, "# Plan\n")
	}
	const rel = "b/Review.md"
	const line = "Use **[[Plan#Steps|these steps]]** today."
	body := "---\ntitle: '[[Plan]]'\n---\n\nFirst paragraph\n" + line + "\n\n`[[Plan]]` and \\[[Plan]]\n\n~~~\n[[Plan]]\n~~~\n\nSee [[a/Plan]].\n"
	writeNote(t, root, rel, body)
	x := New()
	x.Sync(root)
	a, b := filepath.Join(root, "a/Plan.md"), filepath.Join(root, "b/Plan.md")
	review := filepath.Join(root, rel)
	if got := x.Backlinks(b); len(got) != 1 || got[0] != (Mention{review, rel, line, 6}) {
		t.Fatalf("local: %+v", got)
	}
	if got := x.Backlinks(a); len(got) != 1 || got[0].Line != 14 {
		t.Fatalf("explicit: %+v", got)
	}
	writeNote(t, root, rel, "No link.")
	x.Put(review, root, []byte("No link."))
	if len(x.Backlinks(a))+len(x.Backlinks(b)) != 0 {
		t.Fatal("saved removal left stale references")
	}
}

func TestBacklinksSyncRenameAndDrop(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "Review.md", "Read [[Topic]].")
	x := New()
	x.Sync(root)
	plan := filepath.Join(root, "Plan.md")
	writeNote(t, root, "Plan.md", "# Topic\n")
	x.Sync(root)
	if len(x.Backlinks(plan)) != 1 {
		t.Fatal("new target did not resolve existing reference")
	}
	renamed := filepath.Join(root, "Renamed.md")
	if err := os.Rename(plan, renamed); err != nil {
		t.Fatal(err)
	}
	x.Sync(root)
	if len(x.Backlinks(plan)) != 0 || len(x.Backlinks(renamed)) != 1 {
		t.Fatal("stale target after rename")
	}
	x.Drop(filepath.Join(root, "Review.md"))
	if len(x.Backlinks(renamed)) != 0 {
		t.Fatal("stale deleted source")
	}
}
