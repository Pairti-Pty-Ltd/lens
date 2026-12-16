//go:build !js

package index

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirIsTheUserCache(t *testing.T) {
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cache, "pairti-lense", "index")
	if got != want {
		t.Fatalf("dir %s", got)
	}
}

func TestNewDoesNotOpenACacheFile(t *testing.T) {
	if New().disk != nil {
		t.Fatal("memory index has a cache file")
	}
}

func TestDiskFilePerProject(t *testing.T) {
	dir := t.TempDir()
	a := t.TempDir()
	b := t.TempDir()
	writeNote(t, a, "keep.md", "# Keep\n\nassay coverage stays.\n")
	writeNote(t, b, "other.md", "# Other\n\norchard coverage stays.\n")
	x := openDisk(t, dir)
	x.Sync(a)
	x.Sync(b)
	fileA, fileB := cacheFile(dir, a), cacheFile(dir, b)
	if fileA == fileB {
		t.Fatal("projects share a database file")
	}
	for _, root := range []string{a, b} {
		if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasSuffix(path, ".sqlite") {
				t.Fatalf("database inside the project: %s", path)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(fileA); err != nil {
		t.Fatal(err)
	}
	x.Keep([]string{b})
	si := x.disk.(*sqliteIndex)
	if _, open := si.dbs[indexRoot(a)]; open {
		t.Fatal("closed project kept its connection")
	}
	if _, err := os.Stat(fileA); err != nil {
		t.Fatal("closing a project removed its file")
	}
	if got := x.Search("assay", 5); len(got) != 0 {
		t.Fatalf("closed project still searched: %+v", got)
	}
	if got := x.Search("orchard", 5); len(got) != 1 || got[0].Title != "Other" {
		t.Fatalf("open project: %+v", got)
	}
}

func TestDiskRelaunchSkipsAnUnchangedNote(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	writeNote(t, root, "keep.md", "# Keep\n\nassay coverage stays.\n")
	writeNote(t, root, "edit.md", "# Edit\n\nfirst draft.\n")
	keep := filepath.Join(root, "keep.md")
	edit := filepath.Join(root, "edit.md")
	x := openDisk(t, dir)
	x.Sync(root)
	x.Close()

	writeNote(t, root, "edit.md", "# Edit\n\nsecond word zebra.\n")
	reads := map[string]int{}
	prev := readIndexed
	readIndexed = func(path string) ([]byte, error) {
		reads[path]++
		return os.ReadFile(path)
	}
	t.Cleanup(func() { readIndexed = prev })

	y := openDisk(t, dir)
	y.Sync(root)
	if reads[keep] != 0 {
		t.Fatalf("unchanged note was opened %d times", reads[keep])
	}
	if reads[edit] == 0 {
		t.Fatal("changed note was not opened")
	}
	if got := y.Search("assay", 5); len(got) != 1 || !strings.Contains(got[0].Snippet, "coverage") {
		t.Fatalf("unchanged %+v", got)
	}
	if got := y.Search("zebra", 5); len(got) != 1 || got[0].Title != "Edit" {
		t.Fatalf("changed %+v", got)
	}
}

func TestDiskSaveUpdatesOneNote(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	other := t.TempDir()
	writeNote(t, root, "keep.md", "# Keep\n\nassay coverage stays.\n")
	writeNote(t, root, "edit.md", "# Edit\n\nfirst draft.\n")
	writeNote(t, other, "far.md", "# Far\n\norchard coverage stays.\n")
	x := openDisk(t, dir)
	x.Sync(root)
	x.Sync(other)
	keep := filepath.Join(root, "keep.md")
	edit := filepath.Join(root, "edit.md")
	far := filepath.Join(other, "far.md")
	beforeKeep := termText(t, x, root, keep)
	beforeFar := termText(t, x, other, far)

	reads := map[string]int{}
	prev := readIndexed
	readIndexed = func(path string) ([]byte, error) {
		reads[path]++
		return os.ReadFile(path)
	}
	t.Cleanup(func() { readIndexed = prev })

	body := "# Edit\n\nsecond word zebra.\n"
	writeNote(t, root, "edit.md", body)
	x.Put(edit, root, []byte(body))
	if len(reads) != 0 {
		t.Fatalf("save reread notes: %v", reads)
	}
	if termText(t, x, root, keep) != beforeKeep {
		t.Fatal("save rewrote the other note in the project")
	}
	if termText(t, x, other, far) != beforeFar {
		t.Fatal("save rewrote a note in another project")
	}
	if got := x.Search("assay", 5); len(got) != 1 || !strings.Contains(got[0].Snippet, "coverage") {
		t.Fatalf("kept %+v", got)
	}
	if got := x.Search("zebra", 5); len(got) != 1 || got[0].Title != "Edit" {
		t.Fatalf("saved %+v", got)
	}
	if got := x.Search("orchard", 5); len(got) != 1 || got[0].Title != "Far" {
		t.Fatalf("other project %+v", got)
	}
}

func TestDiskBacklinksSurviveRelaunch(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	writeNote(t, root, "Plan.md", "# Plan\n")
	const rel = "Review.md"
	const line = "See [[Plan]]."
	writeNote(t, root, rel, "# Review\n\nFirst paragraph.\n"+line+"\n")
	plan := filepath.Join(root, "Plan.md")
	review := filepath.Join(root, rel)
	x := openDisk(t, dir)
	x.Sync(root)
	x.Close()

	reads := map[string]int{}
	prev := readIndexed
	readIndexed = func(path string) ([]byte, error) {
		reads[path]++
		return os.ReadFile(path)
	}
	t.Cleanup(func() { readIndexed = prev })
	y := openDisk(t, dir)
	y.Sync(root)
	if reads[plan] != 0 || reads[review] != 0 {
		t.Fatalf("relaunch opened notes: %v", reads)
	}
	got := y.Backlinks(plan)
	if len(got) != 1 || got[0] != (Mention{review, rel, line, 4}) {
		t.Fatalf("%+v", got)
	}
}

func TestDiskRebuildsOneBrokenFile(t *testing.T) {
	dir := t.TempDir()
	a := t.TempDir()
	b := t.TempDir()
	writeNote(t, a, "keep.md", "# Keep\n\nassay coverage stays.\n")
	writeNote(t, b, "other.md", "# Other\n\norchard coverage stays.\n")
	x := openDisk(t, dir)
	x.Sync(a)
	x.Sync(b)
	x.Close()
	fileA, fileB := cacheFile(dir, a), cacheFile(dir, b)
	good, err := os.ReadFile(fileB)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("missing", func(t *testing.T) {
		if err := os.Remove(fileA); err != nil {
			t.Fatal(err)
		}
		rebuilt := openDisk(t, dir)
		rebuilt.Sync(a)
		rebuilt.Close()
		if got := mustSearch(t, dir, a, "assay"); len(got) != 1 {
			t.Fatalf("%+v", got)
		}
		assertSameFile(t, fileB, good)
	})

	t.Run("garbage", func(t *testing.T) {
		if err := os.WriteFile(fileA, []byte("not a database"), 0o600); err != nil {
			t.Fatal(err)
		}
		rebuilt := openDisk(t, dir)
		rebuilt.Sync(a)
		rebuilt.Close()
		if got := mustSearch(t, dir, a, "assay"); len(got) != 1 || got[0].Title != "Keep" {
			t.Fatalf("%+v", got)
		}
		assertSameFile(t, fileB, good)
	})

	t.Run("wrong schema", func(t *testing.T) {
		db, err := sql.Open("sqlite", sqliteDSN(fileA))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE meta SET value = '99' WHERE key = 'schema'`); err != nil {
			db.Close()
			t.Fatal(err)
		}
		db.Close()
		rebuilt := openDisk(t, dir)
		rebuilt.Sync(a)
		rebuilt.Close()
		if got := mustSearch(t, dir, a, "assay"); len(got) != 1 {
			t.Fatalf("%+v", got)
		}
		assertSameFile(t, fileB, good)
	})

	t.Run("unreadable", func(t *testing.T) {
		if err := os.Chmod(fileA, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(fileA, 0o600) })
		if f, err := os.Open(fileA); err == nil {
			f.Close()
			t.Skip("file mode did not make the database unreadable")
		}
		rebuilt := openDisk(t, dir)
		rebuilt.Sync(a)
		rebuilt.Close()
		if got := mustSearch(t, dir, a, "assay"); len(got) != 1 {
			t.Fatalf("%+v", got)
		}
		assertSameFile(t, fileB, good)
	})
}

func TestDiskSearchCapsMergedHits(t *testing.T) {
	dir := t.TempDir()
	a := t.TempDir()
	b := t.TempDir()
	for i := 0; i < 6; i++ {
		name := "n" + string(rune('a'+i)) + ".md"
		writeNote(t, a, name, "# Note "+name+"\n\nassay coverage in the first project.\n")
		writeNote(t, b, name, "# Far "+name+"\n\nassay coverage in the second project.\n")
	}
	x := openDisk(t, dir)
	x.Sync(a)
	x.Sync(b)
	got := x.Search("assay coverage", 8)
	if len(got) != 8 {
		t.Fatalf("hits %d", len(got))
	}
	roots := map[string]int{}
	for _, hit := range got {
		if hit.Title == "" || hit.Rel == "" || hit.Snippet == "" {
			t.Fatalf("empty field %+v", hit)
		}
		if strings.Contains(hit.Rel, string(filepath.Separator)) && filepath.IsAbs(hit.Rel) {
			t.Fatalf("absolute rel %s", hit.Rel)
		}
		if !strings.Contains(hit.Snippet, "assay coverage") {
			t.Fatalf("snippet %q", hit.Snippet)
		}
		roots[hit.Root]++
	}
	if roots[indexRoot(a)] == 0 || roots[indexRoot(b)] == 0 {
		t.Fatalf("roots %+v", roots)
	}
}

func TestDiskMatchesMemory(t *testing.T) {
	root := t.TempDir()
	writeNote(t, root, "other.md", "# Other\n\nAn assay in the yard.\n")
	writeNote(t, root, "grove/notes/orchard-survey-coverage.md", "# Orchard survey coverage\n\nThe cohort calls we will not repeat the assay coverage plan.\n")
	writeNote(t, root, "notes/coverage.md", "# Coverage\n\nWest orchard.\n")
	writeNote(t, root, "node_modules/pkg/secret.md", "# Secret\n\nzzskipnode should not be found.\n")
	writeNote(t, root, "Review.md", "Read [[Topic]].")
	mem := New()
	mem.Sync(root)
	disk := openDisk(t, t.TempDir())
	disk.Sync(root)
	for _, q := range []string{"assay coverage", "cov", "zzskipnode", "zebra"} {
		sameHits(t, mem.Search(q, 5), disk.Search(q, 5))
	}
	body := "# Edit\n\nsecond word zebra.\n"
	writeNote(t, root, "edit.md", body)
	edit := filepath.Join(root, "edit.md")
	mem.Put(edit, root, []byte(body))
	disk.Put(edit, root, []byte(body))
	sameHits(t, mem.Search("zebra", 5), disk.Search("zebra", 5))
	sameHits(t, mem.Search("assay", 5), disk.Search("assay", 5))

	plan := filepath.Join(root, "Plan.md")
	writeNote(t, root, "Plan.md", "# Topic\n")
	mem.Sync(root)
	disk.Sync(root)
	sameMentions(t, mem.Backlinks(plan), disk.Backlinks(plan))
	renamed := filepath.Join(root, "Renamed.md")
	if err := os.Rename(plan, renamed); err != nil {
		t.Fatal(err)
	}
	mem.Sync(root)
	disk.Sync(root)
	sameMentions(t, mem.Backlinks(plan), disk.Backlinks(plan))
	sameMentions(t, mem.Backlinks(renamed), disk.Backlinks(renamed))
	mem.Drop(filepath.Join(root, "Review.md"))
	disk.Drop(filepath.Join(root, "Review.md"))
	sameMentions(t, mem.Backlinks(renamed), disk.Backlinks(renamed))

	writeNote(t, root, "edit.md", "# Edit\n\nthird word quarry.\n")
	mem.Touch([]string{root}, []string{edit})
	disk.Touch([]string{root}, []string{edit})
	sameHits(t, mem.Search("quarry", 5), disk.Search("quarry", 5))
	sameHits(t, mem.Search("assay", 5), disk.Search("assay", 5))
}

func openDisk(t *testing.T, dir string) *Index {
	t.Helper()
	x, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	return x
}

func termText(t *testing.T, x *Index, root, path string) string {
	t.Helper()
	si := x.disk.(*sqliteIndex)
	db := si.dbs[indexRoot(root)]
	if db == nil {
		t.Fatal("missing project database")
	}
	rows, err := db.db.Query(`SELECT w.term, t.tf FROM terms t JOIN notes n ON n.id = t.doc JOIN words w ON w.id = t.word WHERE n.path = ? ORDER BY w.term`, filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var term string
		var tf int
		if err := rows.Scan(&term, &tf); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s:%d,", term, tf)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func mustSearch(t *testing.T, dir, root, query string) []Hit {
	t.Helper()
	x := openDisk(t, dir)
	x.Sync(root)
	return x.Search(query, 5)
}

func assertSameFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("other project file changed (%x vs %x)", sha256.Sum256(got), sha256.Sum256(want))
	}
}

func sameHits(t *testing.T, a, b []Hit) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%+v vs %+v", a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("%+v vs %+v", a[i], b[i])
		}
	}
}

func sameMentions(t *testing.T, a, b []Mention) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%+v vs %+v", a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("%+v vs %+v", a[i], b[i])
		}
	}
}
