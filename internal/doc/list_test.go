package doc

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadDirOneLevel(t *testing.T) {
	root := t.TempDir()
	notes := filepath.Join(root, "notes")
	if err := os.Mkdir(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules", "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "readme.md"), "# Hello\n")
	write(filepath.Join(notes, "keep.md"), "# Nested\n")
	write(filepath.Join(root, "node_modules", "pkg", "a.md"), "# Skip\n")
	write(filepath.Join(root, "main.go"), "package main\n")
	write(filepath.Join(root, "shot.png"), "not really")

	got, err := ReadDir(root, root, List{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("entries = %+v", got)
	}
	if !got[0].IsDir || got[0].Name != "notes" {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].IsDir || got[1].Name != "main.go" || got[1].Title != "main.go" {
		t.Fatalf("source = %+v", got[1])
	}
	if got[2].IsDir || got[2].Title != "Hello" {
		t.Fatalf("markdown = %+v", got[2])
	}
	if got[3].IsDir || got[3].Name != "shot.png" {
		t.Fatalf("image = %+v", got[3])
	}
	for _, e := range got {
		if strings.Contains(e.Rel, "keep") || strings.Contains(e.Name, "node_modules") {
			t.Fatalf("listed nested or skipped dir: %+v", e)
		}
	}
}

func TestReadDirSkipsSniffWhenCrowded(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 3; i++ {
		name := string(rune('a'+i)) + ".md"
		body := "# Real title\n"
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := readDir(root, root, List{}, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d", len(got))
	}
	for _, e := range got {
		if e.Title != e.Name {
			t.Fatalf("sniffed a crowded directory: %+v", e)
		}
	}
}

func TestReadDirFiltersDotAndIgnored(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	cmd := exec.Command("git", "init")
	cmd.Dir = root
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"notes.md", "archive"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(root, dir, "note.md"), "# Note\n")
	}
	write(filepath.Join(root, ".gitignore"), "skip.md\narchive/\n")
	write(filepath.Join(root, "visible.md"), "# Visible\n")
	write(filepath.Join(root, "skip.md"), "# Skip\n")
	write(filepath.Join(root, ".secret.md"), "# Secret\n")
	write(filepath.Join(root, ".beads", "note.md"), "# Bead\n")

	hidden, err := readDir(root, root, List{}, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	if names := entryNames(hidden); len(names) != 2 || names[0] != "notes.md" || names[1] != "visible.md" {
		t.Fatalf("hidden = %v", names)
	}
	if hidden[0].Title != "notes.md" || hidden[1].Title != "Visible" {
		t.Fatalf("titles = %+v", hidden)
	}
	dots, err := ReadDir(root, root, List{ShowDot: true})
	if err != nil {
		t.Fatal(err)
	}
	if names := entryNames(dots); !hasName(names, ".beads") || !hasName(names, ".secret.md") || hasName(names, "skip.md") || hasName(names, ".git") {
		t.Fatalf("dots = %v", names)
	}
	both, err := ReadDir(root, root, List{ShowDot: true, ShowIgnored: true})
	if err != nil {
		t.Fatal(err)
	}
	if names := entryNames(both); !hasName(names, "skip.md") || !hasName(names, ".secret.md") || hasName(names, ".git") {
		t.Fatalf("shown = %v", names)
	}
}

func TestReadDirKeepsDocumentDirectories(t *testing.T) {
	root := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "notes", "a.md"), "# Notes\n")
	write(filepath.Join(root, "reviews", "archive", "Final.PDF"), "%PDF-1.7")
	write(filepath.Join(root, "brief", "chapter", "a.typ"), "= Brief\n")
	write(filepath.Join(root, "src", "pkg", "sub", "main.go"), "package sub\n")
	write(filepath.Join(root, "web", "main.go"), "package main\n")
	write(filepath.Join(root, "web", "node_modules", "pkg", "a.md"), "# Skip\n")

	got, err := ReadDir(root, root, List{})
	if err != nil {
		t.Fatal(err)
	}
	names := entryNames(got)
	if !hasName(names, "notes") || !hasName(names, "brief") || !hasName(names, "reviews") || hasName(names, "src") || hasName(names, "web") {
		t.Fatalf("filtered = %v", names)
	}
	pdfs, err := ReadDir(filepath.Join(root, "reviews", "archive"), root, List{})
	if err != nil || !hasName(entryNames(pdfs), "Final.PDF") {
		t.Fatalf("filtered PDFs = %v, %v", pdfs, err)
	}
	chapter := filepath.Join(root, "brief", "chapter")
	inside, err := ReadDir(chapter, root, List{})
	if err != nil {
		t.Fatal(err)
	}
	if names := entryNames(inside); len(names) != 1 || names[0] != "a.typ" {
		t.Fatalf("typst = %v", names)
	}

	write(filepath.Join(root, "src", "pkg", "sub", "note.md"), "# Note\n")
	again, err := ReadDir(root, root, List{})
	if err != nil {
		t.Fatal(err)
	}
	if names := entryNames(again); !hasName(names, "src") || hasName(names, "web") {
		t.Fatalf("after a nested note = %v", names)
	}

	all, err := ReadDir(root, root, List{AllDirs: true})
	if err != nil {
		t.Fatal(err)
	}
	if names := entryNames(all); !hasName(names, "web") || !hasName(names, "src") {
		t.Fatalf("all folders = %v", names)
	}
}

func entryNames(entries []DirEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func hasName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

func TestReadDirCaps(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, err := readDir(root, root, List{AllDirs: true}, 2, 40)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || !got[2].More {
		t.Fatalf("capped = %+v", got)
	}
}

func TestFolderWithOnlyImagesIsListed(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "figures", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "figures", "deep", "plate.webp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "readme.md"), []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadDir(root, root, List{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "figures" || !got[0].IsDir {
		t.Fatalf("entries = %+v", got)
	}
}

func TestReadDirsAsksGitOnce(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	cmd := exec.Command("git", "init")
	cmd.Dir = root
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, ".gitignore"), "skip.md\narchive/\na/b/hidden.md\n")
	write(filepath.Join(root, "visible.md"), "# Visible\n")
	write(filepath.Join(root, "skip.md"), "# Skip\n")
	write(filepath.Join(root, "archive", "old.md"), "# Old\n")
	write(filepath.Join(root, "a", "skip.md"), "# Nested skip\n")
	write(filepath.Join(root, "a", "keep.md"), "# Keep\n")
	write(filepath.Join(root, "a", "b", "hidden.md"), "# Hidden\n")
	write(filepath.Join(root, "a", "b", "shown.md"), "# Shown\n")
	dirs := []string{root, filepath.Join(root, "a"), filepath.Join(root, "a", "b"), filepath.Join(root, "gone")}

	for _, list := range []List{{}, {ShowIgnored: true}, {AllDirs: true}} {
		calls := 0
		checkIgnored = func(r string, rels []string) map[string]bool {
			calls++
			return gitIgnored(r, rels)
		}
		got, errs := ReadDirs(dirs, root, list)
		checkIgnored = gitIgnored
		want := 1
		if list.ShowIgnored {
			want = 0
		}
		if calls != want {
			t.Fatalf("list %+v: git ran %d times, want %d", list, calls, want)
		}
		if _, ok := errs[filepath.Join(root, "gone")]; !ok || len(errs) != 1 {
			t.Fatalf("list %+v: errs = %v", list, errs)
		}
		for _, dir := range dirs[:3] {
			one, err := ReadDir(dir, root, list)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got[dir], one) {
				t.Fatalf("list %+v dir %s: ReadDirs = %+v, ReadDir = %+v", list, dir, got[dir], one)
			}
		}
	}
	hidden, _ := ReadDirs(dirs, root, List{})
	if names := entryNames(hidden[filepath.Join(root, "a", "b")]); len(names) != 1 || names[0] != "shown.md" {
		t.Fatalf("a/b = %v", names)
	}
}
