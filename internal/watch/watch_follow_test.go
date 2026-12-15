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

func waitText(t *testing.T, w *Watch, path, want string) {
	t.Helper()
	got := ""
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if f, ok := w.Take().Files[path]; ok {
			got = f.Text
			if got == want {
				return
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("%s: got %q, want %q", filepath.Base(path), got, want)
}

func sh(t *testing.T, dir, script string) {
	t.Helper()
	cmd := exec.Command("sh", "-ec", script)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v %s", script, err, out)
	}
}

func settled(t *testing.T, w *Watch, reads int64) {
	t.Helper()
	waitForStats(t, w, func(st Stats) bool { return st.DocReads >= reads })
	time.Sleep(150 * time.Millisecond)
	w.Take()
}

func TestWatchFollowsASymlinkedDocument(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "elsewhere", "target.md")
	os.Mkdir(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("# Initial\n"), 0o644)
	proj := filepath.Join(base, "proj")
	os.Mkdir(proj, 0o755)
	link := filepath.Join(proj, "linked.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	w := New(nil)
	defer w.Close()
	w.Tree([]string{proj})
	w.Documents(map[string]string{link: "# Initial\n"})
	settled(t, w, 1)
	sh(t, base, "printf '# In place\\n' > elsewhere/target.md")
	waitText(t, w, link, "# In place\n")
	sh(t, base, "printf '# Atomic\\n' > elsewhere/.t && mv elsewhere/.t elsewhere/target.md")
	waitText(t, w, link, "# Atomic\n")
	// Pointing the link somewhere else follows the new target.
	other := filepath.Join(base, "other.md")
	os.WriteFile(other, []byte("# Other\n"), 0o644)
	sh(t, proj, "ln -sfn ../other.md .l && mv .l linked.md")
	waitText(t, w, link, "# Other\n")
	sh(t, base, "printf '# Other 2\\n' > other.md")
	waitText(t, w, link, "# Other 2\n")
}

func TestWatchSurvivesAReplacedFolder(t *testing.T) {
	for _, c := range []struct{ name, root, doc, swap string }{
		{"subfolder", ".", "sub/note.md", "mkdir new && printf '# Swapped\\n' > new/note.md && mv sub old && mv new sub"},
		{"project root", "proj", "proj/note.md", "mkdir new && printf '# Swapped\\n' > new/note.md && mv proj old && mv new proj"},
	} {
		t.Run(c.name, func(t *testing.T) {
			base := t.TempDir()
			path := filepath.Join(base, c.doc)
			os.MkdirAll(filepath.Dir(path), 0o755)
			os.WriteFile(path, []byte("# Initial\n"), 0o644)
			w := New(nil)
			defer w.Close()
			w.Tree([]string{filepath.Join(base, c.root)})
			w.Documents(map[string]string{path: "# Initial\n"})
			settled(t, w, 1)
			sh(t, base, c.swap)
			waitText(t, w, path, "# Swapped\n")
			dir := filepath.Dir(c.doc)
			sh(t, base, "printf '# Later\\n' > "+c.doc)
			waitText(t, w, path, "# Later\n")
			sh(t, base, "printf '# Atomic\\n' > "+dir+"/.x && mv "+dir+"/.x "+c.doc)
			waitText(t, w, path, "# Atomic\n")
		})
	}
}
