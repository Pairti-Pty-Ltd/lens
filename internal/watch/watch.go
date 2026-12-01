// Package watch reconciles open documents and project directory listings with disk.
// Open files carry settled contents. Project entries carry path and type changes.
package watch

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"

	"pairti-lense/internal/doc"
)

// Changes coalesces all changes since the consumer's previous Take.
type Changes struct {
	Files   map[string]File
	Dirs    map[string]bool
	Entries map[string]EntryChange
}

// EntryChange describes a project path before and after a batch. A rename
// or move reports both paths. Equal types indicate an updated entry.
type EntryChange struct{ Before, After EntryType }

type EntryType uint8

const (
	Absent EntryType = iota
	Document
	Directory
)

type Watch struct {
	mu       sync.Mutex
	files    map[string]*fileState
	roots    map[string]bool
	newRoots map[string]bool
	changes  Changes
	wake     func()
	stop     chan struct{}
	workers  sync.WaitGroup
}

type File struct {
	Text    string
	Missing bool
}

type fileState struct {
	reported, candidate File
}

func New(wake func()) *Watch {
	w := &Watch{wake: wake, stop: make(chan struct{}), files: make(map[string]*fileState)}
	w.workers.Add(2)
	go w.run(200*time.Millisecond, w.scanFiles)
	var previous map[string]entry
	go w.run(750*time.Millisecond, func() { previous = w.scanTree(previous) })
	return w
}

func (w *Watch) run(interval time.Duration, scan func()) {
	defer w.workers.Done()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-tick.C:
			scan()
		}
	}
}

func (w *Watch) Close() {
	close(w.stop)
	w.workers.Wait()
}

// Documents subscribes to every open path, seeded with the revision Lens loaded.
// Keeping existing subscriptions preserves settled changes across focus switches.
func (w *Watch) Documents(saved map[string]string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for path := range w.files {
		if _, ok := saved[path]; !ok {
			delete(w.files, path)
			delete(w.changes.Files, path)
		}
	}
	for path, text := range saved {
		if w.files[path] == nil {
			base := File{Text: text}
			w.files[path] = &fileState{reported: base, candidate: base}
		}
	}
}

// Observed invalidates queued snapshots when Save reads or writes a newer revision.
func (w *Watch) Observed(path string, now File) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.files[path] != nil {
		w.files[path] = &fileState{reported: now, candidate: now}
		delete(w.changes.Files, path)
	}
}

func (w *Watch) Tree(roots []string) {
	next := make(map[string]bool, len(roots))
	for _, path := range roots {
		next[path] = true
	}
	w.mu.Lock()
	if w.newRoots == nil {
		w.newRoots = make(map[string]bool)
	}
	for root := range next {
		if !w.roots[root] {
			w.newRoots[root] = true
		}
	}
	w.roots = next
	w.mu.Unlock()
}

func (w *Watch) Take() Changes {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.changes
	w.changes = Changes{}
	return out
}

func (w *Watch) scanFiles() {
	w.mu.Lock()
	files := maps.Clone(w.files)
	w.mu.Unlock()
	changed := false
	for path, state := range files {
		data, err := doc.Read(path)
		if err != nil && !os.IsNotExist(err) {
			continue // Retry transient read failures on the next pass.
		}
		now := File{Text: string(data), Missing: os.IsNotExist(err)}
		w.mu.Lock()
		if w.files[path] == state {
			if now == state.candidate && now != state.reported {
				state.reported = now
				if w.changes.Files == nil {
					w.changes.Files = make(map[string]File)
				}
				w.changes.Files[path] = now
				changed = true
			}
			state.candidate = now
		}
		w.mu.Unlock()
	}
	if changed && w.wake != nil {
		w.wake()
	}
}

type entry struct {
	kind     EntryType
	size     int64
	modified time.Time
}

// scanTree includes collapsed folders: creating the first note or removing
// the last one changes which ancestors Lens displays in its filtered tree.
func (w *Watch) scanTree(previous map[string]entry) map[string]entry {
	w.mu.Lock()
	roots := w.roots
	// Reconcile newly subscribed roots even if they vanished since the UI listed them.
	dirs := w.newRoots
	w.newRoots = nil
	w.mu.Unlock()
	next := make(map[string]entry)
	if dirs == nil {
		dirs = make(map[string]bool)
	}
	entries := make(map[string]EntryChange)
	mark := func(path string, before, after EntryType) {
		entries[path] = EntryChange{Before: before, After: after}
		if before != Directory && after != Directory {
			path = filepath.Dir(path)
		}
		for dir := path; ; dir = filepath.Dir(dir) {
			dirs[dir] = true
			if roots[dir] || filepath.Dir(dir) == dir {
				break
			}
		}
	}
	for root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			select {
			case <-w.stop:
				return fs.SkipAll
			default:
			}
			if err != nil {
				if !os.IsNotExist(err) {
					// Keep unreadable entries until a successful scan can verify removal.
					for p, e := range previous {
						if p == path || filepath.IsLocal(relative(path, p)) {
							next[p] = e
						}
					}
				}
				return nil
			}
			if path != root && d.IsDir() && doc.SkipName(d.Name()) {
				return fs.SkipDir
			}
			if !d.IsDir() && !doc.IsDocument(d.Name()) && !doc.IsSource(d.Name()) {
				return nil
			}
			e := entry{kind: Directory}
			if !d.IsDir() {
				e.kind = Document
				info, err := d.Info()
				if err != nil {
					if old, ok := previous[path]; ok {
						next[path] = old
					}
					return nil
				}
				e.size, e.modified = info.Size(), info.ModTime()
			}
			next[path] = e
			if old, ok := previous[path]; !ok || old != e {
				mark(path, old.kind, e.kind)
			}
			return nil
		})
	}
	for path, old := range previous {
		if _, ok := next[path]; ok {
			continue
		}
		for root := range roots {
			if path == root || filepath.IsLocal(relative(root, path)) {
				mark(path, old.kind, Absent)
				break
			}
		}
	}
	if len(dirs) > 0 {
		w.mu.Lock()
		if w.changes.Dirs == nil {
			w.changes.Dirs = make(map[string]bool)
		}
		maps.Copy(w.changes.Dirs, dirs)
		if w.changes.Entries == nil {
			w.changes.Entries = make(map[string]EntryChange)
		}
		for path, change := range entries {
			if earlier, ok := w.changes.Entries[path]; ok {
				change.Before = earlier.Before
			}
			if change.Before == Absent && change.After == Absent {
				delete(w.changes.Entries, path)
			} else {
				w.changes.Entries[path] = change
			}
		}
		w.mu.Unlock()
		if w.wake != nil {
			w.wake()
		}
	}
	return next
}

func relative(root, path string) string {
	rel, _ := filepath.Rel(root, path)
	return rel
}
