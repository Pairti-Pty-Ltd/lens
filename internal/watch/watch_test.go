package watch

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchSeesAWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "assay.md")
	if err := os.WriteFile(path, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := New(nil)
	defer w.Close()
	w.Documents(map[string]string{path: "one\n"})
	time.Sleep(30 * time.Millisecond)
	if err := os.WriteFile(path, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if file, ok := w.Take().Files[path]; ok {
			text := file.Text
			if text != "two\n" {
				t.Fatalf("text %q", text)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("write was not reported")
}

func TestWatchSeesANewDirectory(t *testing.T) {
	root := t.TempDir()
	runs := filepath.Join(root, "runs")
	if err := os.Mkdir(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	w := New(nil)
	defer w.Close()
	w.Tree([]string{runs})
	time.Sleep(30 * time.Millisecond)
	if err := os.Mkdir(filepath.Join(runs, "2026-11-23"), 0o755); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for dir := range w.Take().Dirs {
			if dir == runs {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("new directory was not reported")
}

func TestWatchSeesAFileInsideANewDirectory(t *testing.T) {
	root := t.TempDir()
	w := New(nil)
	defer w.Close()
	w.Tree([]string{root})
	time.Sleep(40 * time.Millisecond)
	docDir := filepath.Join(root, "doc")
	if err := os.Mkdir(docDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if !waitDir(t, w, root) {
		t.Fatal("new directory was not reported")
	}
	if err := os.WriteFile(filepath.Join(docDir, "note.md"), []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !waitDir(t, w, root) {
		t.Fatal("file inside the new directory was not reported")
	}
}

func waitDir(t *testing.T, w *Watch, want string) bool {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for dir := range w.Take().Dirs {
			if dir == want {
				return true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func TestProjectEntryNotifications(t *testing.T) {
	root := t.TempDir()
	w := &Watch{roots: map[string]bool{root: true}}
	scan := w.scanTree(nil)
	w.Take()
	mutate := func(script string) {
		t.Helper()
		cmd := exec.Command("sh", "-ec", script)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", script, err, out)
		}
		scan = w.scanTree(scan)
	}
	check := func(want map[string]EntryChange) {
		t.Helper()
		got := w.Take().Entries
		if len(got) != len(want) {
			t.Fatalf("changes %v, want %v", got, want)
		}
		for rel, change := range want {
			if got[filepath.Join(root, rel)] != change {
				t.Fatalf("%s: %v, want %v", rel, got, change)
			}
		}
	}
	mutate("mkdir folder && printf initial > folder/a.md")
	check(map[string]EntryChange{"folder": {Absent, Directory}, "folder/a.md": {Absent, Document}})
	mutate("printf updated-content > folder/a.md")
	check(map[string]EntryChange{"folder/a.md": {Document, Document}})
	mutate("mv folder renamed")
	check(map[string]EntryChange{"folder": {Directory, Absent}, "folder/a.md": {Document, Absent}, "renamed": {Absent, Directory}, "renamed/a.md": {Absent, Document}})
	mutate("rm renamed/a.md && rmdir renamed")
	check(map[string]EntryChange{"renamed": {Directory, Absent}, "renamed/a.md": {Document, Absent}})
}
