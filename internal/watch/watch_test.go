//go:build !js

// Desktop watcher tests. The js/wasm Watch is a no-op stub with nothing to drive.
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
	mutate("touch Review.PDF")
	check(map[string]EntryChange{"Review.PDF": {Absent, Document}})
	mutate("mkdir folder && printf initial > folder/a.md")
	check(map[string]EntryChange{"folder": {Absent, Directory}, "folder/a.md": {Absent, Document}})
	mutate("printf updated-content > folder/a.md")
	check(map[string]EntryChange{"folder/a.md": {Document, Document}})
	mutate("mv folder renamed")
	check(map[string]EntryChange{"folder": {Directory, Absent}, "folder/a.md": {Document, Absent}, "renamed": {Absent, Directory}, "renamed/a.md": {Absent, Document}})
	mutate("rm renamed/a.md && rmdir renamed")
	check(map[string]EntryChange{"renamed": {Directory, Absent}, "renamed/a.md": {Document, Absent}})
}

func waitForStats(t *testing.T, w *Watch, ready func(Stats) bool) Stats {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := w.Stats()
		if ready(st) {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for stats, got %+v", w.Stats())
	return Stats{}
}

func TestIdleWorkspacePerformsZeroScans(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	a := filepath.Join(rootA, "a.md")
	b := filepath.Join(rootB, "b.md")
	if err := os.WriteFile(a, []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("# B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := New(nil)
	defer w.Close()
	w.Tree([]string{rootA, rootB})
	w.Documents(map[string]string{a: "# A\n", b: "# B\n"})
	waitForStats(t, w, func(st Stats) bool {
		return st.DocReads >= 2
	})
	// Let any FSEvents from test setup file creation settle before measuring idle.
	time.Sleep(150 * time.Millisecond)
	w.Take()
	before := w.Stats()
	if before.TreeScans != 0 {
		t.Fatalf("startup performed %d full tree walks, want 0", before.TreeScans)
	}
	time.Sleep(1100 * time.Millisecond)
	after := w.Stats()
	if after.TreeScans != 0 {
		t.Fatalf("idle workspace performed %d recurring tree scans", after.TreeScans)
	}
	if after.DocReads != before.DocReads {
		t.Fatalf("idle workspace performed %d recurring doc reads (before=%d after=%d)", after.DocReads-before.DocReads, before.DocReads, after.DocReads)
	}
}

func TestSeparateProcessWritesAtomicAndBurstCoalesce(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	a := filepath.Join(rootA, "a.md")
	b := filepath.Join(rootB, "b.md")
	if err := os.WriteFile(a, []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("# B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := New(nil)
	defer w.Close()
	w.Tree([]string{rootA, rootB})
	w.Documents(map[string]string{a: "# A\n", b: "# B\n"})
	before := waitForStats(t, w, func(st Stats) bool {
		return st.DocReads >= 2
	})
	time.Sleep(150 * time.Millisecond)
	w.Take()
	before = w.Stats()

	cmd := exec.Command("sh", "-ec", `
		printf '# Atomic\n' > "$2.tmp" && mv "$2.tmp" "$2"
		i=1
		while [ "$i" -le 20 ]; do
			printf '# Burst %d\n' "$i" > "$1"
			i=$((i+1))
		done
	`, "burst", a, b)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("external burst: %v %s", err, out)
	}

	var gotA, gotB string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ch := w.Take()
		if f, ok := ch.Files[a]; ok {
			gotA = f.Text
		}
		if f, ok := ch.Files[b]; ok {
			gotB = f.Text
		}
		if gotA == "# Burst 20\n" && gotB == "# Atomic\n" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if gotA != "# Burst 20\n" || gotB != "# Atomic\n" {
		t.Fatalf("got a=%q b=%q", gotA, gotB)
	}
	after := w.Stats()
	if after.TreeScans != before.TreeScans {
		t.Fatalf("ordinary writes triggered %d full tree scans", after.TreeScans-before.TreeScans)
	}
	if reads := after.DocReads - before.DocReads; reads >= 20 {
		t.Fatalf("burst was not coalesced: %d doc reads for 20 rapid writes", reads)
	}
}

func TestMissingRootReturnsAndNestedOps(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "proj")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(root, "note.md")
	if err := os.WriteFile(note, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := New(nil)
	defer w.Close()
	w.Tree([]string{root})
	waitDir(t, w, root)
	time.Sleep(100 * time.Millisecond)
	w.Take()

	run := func(script string) {
		t.Helper()
		cmd := exec.Command("sh", "-ec", script)
		cmd.Dir = base
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", script, err, out)
		}
	}
	waitEntry := func(path string, want EntryChange) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			ch := w.Take()
			if got, ok := ch.Entries[path]; ok && got == want {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for entry %s = %+v", path, want)
	}

	run("mv proj away")
	waitEntry(root, EntryChange{Directory, Absent})
	run("mv away proj")
	waitEntry(root, EntryChange{Absent, Directory})
	run("mkdir -p proj/nested/deep && printf '# Deep\n' > proj/nested/deep/item.md")
	if !waitDir(t, w, root) {
		t.Fatal("nested file creation was not reported")
	}
	run("rm proj/nested/deep/item.md")
	if !waitDir(t, w, root) {
		t.Fatal("nested file deletion was not reported")
	}
}

func TestSimulatedDroppedEventRecovery(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "note.md")
	if err := os.WriteFile(note, []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := New(nil)
	defer w.Close()
	w.Tree([]string{root})
	w.Documents(map[string]string{note: "# One\n"})
	waitForStats(t, w, func(st Stats) bool {
		return st.DocReads >= 1
	})
	time.Sleep(150 * time.Millisecond)
	w.Take()

	// Write a new revision, then trigger dropped-event recovery.
	if err := os.WriteFile(note, []byte("# Recovered\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.SimulateDroppedEvents()

	var gotDoc bool
	var gotRescan bool
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ch := w.Take()
		if f, ok := ch.Files[note]; ok && f.Text == "# Recovered\n" {
			gotDoc = true
		}
		if ch.Rescan && ch.Dirs[root] {
			gotRescan = true
		}
		if gotDoc && gotRescan {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !gotDoc || !gotRescan {
		t.Fatalf("dropped-event recovery incomplete: doc=%v rescan=%v", gotDoc, gotRescan)
	}
	if st := w.Stats(); st.TreeScans != 0 {
		t.Fatalf("expected zero full tree walks even on dropped events, got %d", st.TreeScans)
	}
}
