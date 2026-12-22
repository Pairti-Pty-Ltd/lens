//go:build !js

// Package watch reconciles open documents and project directory listings with disk.
// Open files carry settled contents. Project entries carry path and type changes.
package watch

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ironpark/fswatch"

	"pairti-lense/internal/doc"
)

// Changes coalesces all changes since the consumer's previous Take.
type Changes struct {
	Files   map[string]File
	Dirs    map[string]bool
	Entries map[string]EntryChange
	Paths   []string
	Rescan  bool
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

// Stats reports cumulative watcher activity for diagnostics and tests.
type Stats struct {
	DocReads    int64
	TreeScans   int64
	DocBatches  int64
	TreeBatches int64
}

type File struct {
	Text    string
	Missing bool
}

type fileState struct {
	reported File
}

type Watch struct {
	mu                sync.Mutex
	files             map[string]*fileState
	cleanToFile       map[string]string
	targets           map[string]string      // open path -> resolved symlink target, when different
	folders           map[string]os.FileInfo // open path -> its folder when subscribed
	rewatchDocs       bool
	pendingDocs       map[string]bool
	docsChanged       bool
	reconcileAllDocs  bool
	roots             map[string]bool
	newRoots          map[string]bool
	reconcileAllTrees bool
	changes           Changes
	wake              func()

	ctx            context.Context
	cancel         context.CancelFunc
	stop           chan struct{}
	workers        sync.WaitGroup
	docWatcher     *fswatch.Watcher
	missingWatcher *fswatch.Watcher
	treeWatcher    *fswatch.Tree
	docBatchCh     chan fswatch.Batch
	missingBatchCh chan fswatch.Batch
	treeBatchCh    chan fswatch.TreeBatch
	docSyncCh      chan struct{}
	treeSyncCh     chan struct{}
	treeErrCh      chan error
	dropCh         chan struct{}

	docReads    atomic.Int64
	treeScans   atomic.Int64
	docBatches  atomic.Int64
	treeBatches atomic.Int64
}

func New(wake func()) *Watch {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Watch{
		files:          make(map[string]*fileState),
		cleanToFile:    make(map[string]string),
		targets:        make(map[string]string),
		folders:        make(map[string]os.FileInfo),
		pendingDocs:    make(map[string]bool),
		roots:          make(map[string]bool),
		newRoots:       make(map[string]bool),
		wake:           wake,
		ctx:            ctx,
		cancel:         cancel,
		stop:           make(chan struct{}),
		docWatcher:     fswatch.New(fswatch.Options{Recursive: false, Rescan: -1, Settle: 25 * time.Millisecond, Steady: 50 * time.Millisecond}),
		missingWatcher: fswatch.New(fswatch.Options{Recursive: false, Rescan: -1, Settle: 25 * time.Millisecond, Steady: 25 * time.Millisecond}),
		treeWatcher:    fswatch.NewTree(fswatch.TreeOptions{Settle: 100 * time.Millisecond, Ignore: fswatch.IgnoreFunc(ignoreTreePath)}),
		docBatchCh:     make(chan fswatch.Batch, 16),
		missingBatchCh: make(chan fswatch.Batch, 16),
		treeBatchCh:    make(chan fswatch.TreeBatch, 16),
		docSyncCh:      make(chan struct{}, 1),
		treeSyncCh:     make(chan struct{}, 1),
		treeErrCh:      make(chan error, 1),
		dropCh:         make(chan struct{}, 1),
	}
	w.workers.Add(4)
	go func() {
		defer w.workers.Done()
		w.docWatcher.Run(ctx, w.docBatchCh)
	}()
	go func() {
		defer w.workers.Done()
		w.missingWatcher.Run(ctx, w.missingBatchCh)
	}()
	go func() {
		defer w.workers.Done()
		w.docLoop()
	}()
	go func() {
		defer w.workers.Done()
		w.treeLoop()
	}()
	return w
}

func ignoreTreePath(path string, _ bool) bool {
	return doc.SkipName(filepath.Base(path))
}

func (w *Watch) Close() {
	w.cancel()
	close(w.stop)
	w.workers.Wait()
}

// Stats returns cumulative read, scan, and notification batch counts.
func (w *Watch) Stats() Stats {
	return Stats{
		DocReads:    w.docReads.Load(),
		TreeScans:   w.treeScans.Load(),
		DocBatches:  w.docBatches.Load(),
		TreeBatches: w.treeBatches.Load(),
	}
}

// Reconcile triggers a full reconciliation of all subscribed documents and project roots.
// Use after system wake or suspected dropped notifications.
func (w *Watch) Reconcile() {
	w.mu.Lock()
	w.reconcileAllDocs = true
	w.reconcileAllTrees = true
	w.mu.Unlock()
	w.signalDocSync()
	w.signalTreeSync()
}

// SimulateDroppedEvents injects a dropped-event notification so recovery paths can be tested.
func (w *Watch) SimulateDroppedEvents() {
	select {
	case w.dropCh <- struct{}{}:
	default:
	}
}

// Documents subscribes to every open path, seeded with the revision Lens loaded.
// Keeping existing subscriptions preserves settled changes across focus switches.
func (w *Watch) Documents(saved map[string]string) {
	w.mu.Lock()
	changed := false
	for path := range w.files {
		if _, ok := saved[path]; !ok {
			delete(w.files, path)
			delete(w.cleanToFile, filepath.Clean(path))
			w.forgetTargetLocked(path)
			delete(w.folders, path)
			delete(w.changes.Files, path)
			delete(w.pendingDocs, path)
			changed = true
		}
	}
	for path, text := range saved {
		if w.files[path] == nil {
			w.files[path] = &fileState{reported: File{Text: text}}
			w.cleanToFile[filepath.Clean(path)] = path
			w.noteTargetLocked(path)
			w.pendingDocs[path] = true
			changed = true
		}
	}
	if changed {
		w.docsChanged = true
	}
	w.mu.Unlock()
	if changed {
		w.signalDocSync()
	}
}

// Observed invalidates queued snapshots when Save reads or writes a newer revision.
func (w *Watch) Observed(path string, now File) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.files[path] != nil {
		w.files[path] = &fileState{reported: now}
		delete(w.changes.Files, path)
	}
}

func (w *Watch) Tree(roots []string) {
	next := make(map[string]bool, len(roots))
	for _, path := range roots {
		if path != "" {
			next[filepath.Clean(path)] = true
		}
	}
	w.mu.Lock()
	if maps.Equal(w.roots, next) {
		w.mu.Unlock()
		return
	}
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
	w.signalTreeSync()
}

func (w *Watch) Take() Changes {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.changes
	w.changes = Changes{}
	return out
}

// Stage replaces the batch the next Take returns. Tests deliver one batch
// without a filesystem event.
func (w *Watch) Stage(c Changes) {
	w.mu.Lock()
	w.changes = c
	w.mu.Unlock()
}

func (w *Watch) signalDocSync() {
	select {
	case w.docSyncCh <- struct{}{}:
	default:
	}
}

func (w *Watch) signalTreeSync() {
	select {
	case w.treeSyncCh <- struct{}{}:
	default:
	}
}

func (w *Watch) docLoop() {
	retries := make(map[string]int)
	var retryTimer *time.Timer
	var retryC <-chan time.Time
	defer func() {
		if retryTimer != nil {
			retryTimer.Stop()
		}
	}()
	armRetry := func() {
		if len(retries) == 0 {
			return
		}
		if retryTimer == nil {
			retryTimer = time.NewTimer(50 * time.Millisecond)
		} else {
			retryTimer.Reset(50 * time.Millisecond)
		}
		retryC = retryTimer.C
	}

	select {
	case <-w.docWatcher.Ready():
	case <-w.ctx.Done():
		return
	}

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-w.docSyncCh:
			w.mu.Lock()
			changed := w.docsChanged
			w.docsChanged = false
			rewatch := w.rewatchDocs
			w.rewatchDocs = false
			all := w.reconcileAllDocs
			w.reconcileAllDocs = false
			pending := w.pendingDocs
			w.pendingDocs = make(map[string]bool)
			allPaths := make([]string, 0, len(w.files))
			for p := range w.files {
				allPaths = append(allPaths, p)
			}
			watched := slices.Clone(allPaths)
			for _, target := range w.targets {
				watched = append(watched, target)
			}
			w.mu.Unlock()

			// Subscribe before initial reconciliation so startup edits are observed.
			if rewatch {
				// A folder holding an open document was replaced. Drop the
				// watches that followed the old folder and take new ones.
				w.docWatcher.Set(nil)
			}
			if changed || rewatch {
				slices.Sort(watched)
				w.docWatcher.Set(watched)
			}
			var targets []string
			if all {
				targets = allPaths
			} else if len(pending) > 0 {
				targets = make([]string, 0, len(pending))
				for p := range pending {
					targets = append(targets, p)
				}
			}
			if len(targets) > 0 {
				w.reconcileDocs(targets, retries)
				armRetry()
			}
		case batch := <-w.docBatchCh:
			w.docBatches.Add(1)
			targets := make([]string, 0, len(batch.Changes))
			w.mu.Lock()
			for _, ev := range batch.Changes {
				if key, ok := w.cleanToFile[ev.Path]; ok {
					targets = append(targets, key)
				}
			}
			w.mu.Unlock()
			if len(targets) > 0 {
				w.reconcileDocs(targets, retries)
				armRetry()
			}
		case <-retryC:
			retryC = nil
			if len(retries) == 0 {
				continue
			}
			targets := make([]string, 0, len(retries))
			for p := range retries {
				targets = append(targets, p)
			}
			w.reconcileDocs(targets, retries)
			armRetry()
		}
	}
}

func (w *Watch) reconcileDocs(paths []string, retries map[string]int) {
	changed := false
	for _, path := range paths {
		w.mu.Lock()
		state := w.files[path]
		w.mu.Unlock()
		if state == nil {
			delete(retries, path)
			continue
		}
		w.docReads.Add(1)
		data, err := doc.Read(path)
		if err != nil && !os.IsNotExist(err) {
			if retries != nil && retries[path] < 5 {
				retries[path]++
			} else {
				delete(retries, path)
			}
			continue
		}
		delete(retries, path)
		now := File{Text: string(data), Missing: os.IsNotExist(err)}
		w.mu.Lock()
		if w.files[path] == state && now != state.reported {
			state.reported = now
			if w.changes.Files == nil {
				w.changes.Files = make(map[string]File)
			}
			w.changes.Files[path] = now
			changed = true
		}
		w.mu.Unlock()
	}
	if changed && w.wake != nil {
		w.wake()
	}
}

// noteTargetLocked remembers where a symlinked document points, so a write
// to the target is seen, and the folder the document sits in, so a replaced
// folder is noticed. w.mu is held.
func (w *Watch) noteTargetLocked(path string) {
	w.forgetTargetLocked(path)
	if real, err := filepath.EvalSymlinks(path); err == nil && filepath.Clean(real) != filepath.Clean(path) {
		w.targets[path] = filepath.Clean(real)
		w.cleanToFile[filepath.Clean(real)] = path
	}
	if fi, err := os.Stat(filepath.Dir(path)); err == nil {
		w.folders[path] = fi
	}
}

func (w *Watch) forgetTargetLocked(path string) {
	if old, ok := w.targets[path]; ok {
		if w.cleanToFile[old] == path {
			delete(w.cleanToFile, old)
		}
		delete(w.targets, path)
	}
}

// checkFolders looks at open documents under directories whose entries
// changed. When a document's folder is a different folder now, or its
// symlink points elsewhere, the document watch is renewed and the document
// read again. It reports whether any folder was replaced.
func (w *Watch) checkFolders(dirs []string) bool {
	w.mu.Lock()
	replaced := false
	for path := range w.files {
		under := false
		for _, dir := range dirs {
			if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
				under = true
				break
			}
		}
		if !under {
			continue
		}
		oldTarget, oldFolder := w.targets[path], w.folders[path]
		w.noteTargetLocked(path)
		now := w.folders[path]
		folderMoved := oldFolder != nil && (now == nil || !os.SameFile(oldFolder, now))
		if folderMoved || w.targets[path] != oldTarget {
			w.rewatchDocs = true
			w.pendingDocs[path] = true
			replaced = replaced || folderMoved
		}
	}
	signal := w.rewatchDocs
	w.mu.Unlock()
	if signal {
		w.signalDocSync()
	}
	return replaced
}

func (w *Watch) treeLoop() {
	var (
		rootExists   = make(map[string]bool)
		lastExisting []string
		lastMissing  []string
		treeCancel   context.CancelFunc
		treeDone     chan struct{}
	)
	stopTreeRun := func() {
		if treeCancel != nil {
			treeCancel()
			<-treeDone
			treeCancel = nil
			treeDone = nil
		}
	}
	defer stopTreeRun()

	select {
	case <-w.missingWatcher.Ready():
	case <-w.ctx.Done():
		return
	}

	syncWatches := func(roots map[string]bool) (existing, missing []string) {
		for r := range roots {
			if fi, err := os.Stat(r); err == nil && fi.IsDir() {
				existing = append(existing, r)
			} else {
				missing = append(missing, r)
			}
		}
		slices.Sort(existing)
		slices.Sort(missing)
		if !slices.Equal(existing, lastExisting) {
			stopTreeRun()
			lastExisting = existing
			if len(existing) > 0 {
				w.treeWatcher.Set(existing)
				tctx, tcancel := context.WithCancel(w.ctx)
				done := make(chan struct{})
				treeCancel = tcancel
				treeDone = done
				go func() {
					defer close(done)
					if err := w.treeWatcher.Run(tctx, w.treeBatchCh); err != nil && tctx.Err() == nil {
						select {
						case w.treeErrCh <- err:
						default:
						}
					}
				}()
				// Wait for OS watches to be installed before initial reconciliation.
				select {
				case <-w.treeWatcher.Ready():
				case <-done:
				case <-w.ctx.Done():
				}
			}
		}
		if !slices.Equal(missing, lastMissing) {
			lastMissing = missing
			w.missingWatcher.Set(missing)
		}
		return existing, missing
	}

	checkRoots := func(roots, targets, forceDirs map[string]bool, rescan bool) {
		dirs := make(map[string]bool, len(forceDirs))
		for d := range forceDirs {
			dirs[d] = true
		}
		entries := make(map[string]EntryChange)
		for r := range rootExists {
			if !roots[r] {
				delete(rootExists, r)
			}
		}
		for root := range targets {
			if !roots[root] {
				continue
			}
			fi, err := os.Stat(root)
			now := err == nil && fi.IsDir()
			was, known := rootExists[root]
			rootExists[root] = now
			if rescan || !known || was != now {
				dirs[root] = true
			}
			if known && was != now {
				if now {
					entries[root] = EntryChange{Before: Absent, After: Directory}
				} else {
					entries[root] = EntryChange{Before: Directory, After: Absent}
				}
			}
		}
		if len(dirs) > 0 || rescan {
			w.recordTreeChanges(dirs, entries, nil, rescan)
		}
	}

	snapshotRoots := func() map[string]bool {
		w.mu.Lock()
		roots := maps.Clone(w.roots)
		w.mu.Unlock()
		return roots
	}

	handleDropped := func() {
		roots := snapshotRoots()
		syncWatches(roots)
		checkRoots(roots, roots, roots, true)
		w.mu.Lock()
		w.reconcileAllDocs = true
		w.mu.Unlock()
		w.signalDocSync()
	}

	for {
		select {
		case <-w.ctx.Done():
			return

		case <-w.treeSyncCh:
			w.mu.Lock()
			roots := maps.Clone(w.roots)
			newRoots := w.newRoots
			w.newRoots = make(map[string]bool)
			all := w.reconcileAllTrees
			w.reconcileAllTrees = false
			w.mu.Unlock()

			// Subscribe before initial reconciliation.
			syncWatches(roots)
			if all {
				checkRoots(roots, roots, roots, true)
			} else if len(newRoots) > 0 {
				checkRoots(roots, newRoots, newRoots, false)
			}

		case batch := <-w.treeBatchCh:
			w.treeBatches.Add(1)
			if batch.Lost {
				handleDropped()
				continue
			}
			roots := snapshotRoots()
			dirs := make(map[string]bool, len(batch.Dirs))
			recheck := false
			for _, dir := range batch.Dirs {
				if roots[dir] {
					dirs[dir] = true
					if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
						recheck = true
					}
				}
			}
			if recheck {
				syncWatches(roots)
				checkRoots(roots, dirs, dirs, false)
			} else if len(dirs) > 0 || len(batch.Paths) > 0 {
				w.recordTreeChanges(dirs, nil, batch.Paths, false)
			}
			if w.checkFolders(batch.Dirs) {
				// The project root itself may be the replaced folder.
				lastExisting = nil
				syncWatches(roots)
			}

		case batch := <-w.missingBatchCh:
			roots := snapshotRoots()
			targets := make(map[string]bool, len(batch.Changes))
			reappeared := false
			for _, ev := range batch.Changes {
				if roots[ev.Path] {
					targets[ev.Path] = true
					if ev.Op != fswatch.Remove {
						reappeared = true
					}
				}
			}
			if len(targets) > 0 {
				syncWatches(roots)
				checkRoots(roots, targets, targets, false)
				if reappeared {
					w.mu.Lock()
					w.reconcileAllDocs = true
					w.mu.Unlock()
					w.signalDocSync()
				}
			}

		case <-w.dropCh:
			w.treeBatches.Add(1)
			handleDropped()

		case <-w.treeErrCh:
			roots := snapshotRoots()
			prev := len(lastExisting)
			existing, _ := syncWatches(roots)
			if len(existing) < prev {
				checkRoots(roots, roots, roots, false)
			}
		}
	}
}

type entry struct {
	kind     EntryType
	size     int64
	modified time.Time
}

// scanTree performs a full walk of every subscribed root and returns the updated snapshot.
func (w *Watch) scanTree(previous map[string]entry) map[string]entry {
	w.mu.Lock()
	roots := maps.Clone(w.roots)
	newRoots := w.newRoots
	w.newRoots = nil
	w.mu.Unlock()
	next := make(map[string]entry)
	dirs := make(map[string]bool, len(newRoots))
	for d := range newRoots {
		dirs[d] = true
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
		w.treeScans.Add(1)
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			select {
			case <-w.stop:
				return fs.SkipAll
			default:
			}
			if err != nil {
				if !os.IsNotExist(err) {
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
		w.recordTreeChanges(dirs, entries, nil, false)
	}
	return next
}

func (w *Watch) recordTreeChanges(dirs map[string]bool, entries map[string]EntryChange, paths []string, rescan bool) {
	w.mu.Lock()
	if rescan {
		w.changes.Rescan = true
		w.changes.Paths = nil
	} else if len(paths) > 0 {
		w.changes.Paths = append(w.changes.Paths, paths...)
	}
	if w.changes.Dirs == nil {
		w.changes.Dirs = make(map[string]bool)
	}
	maps.Copy(w.changes.Dirs, dirs)
	if len(entries) > 0 {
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
	}
	w.mu.Unlock()
	if w.wake != nil {
		w.wake()
	}
}

func relative(root, path string) string {
	rel, _ := filepath.Rel(root, path)
	return rel
}
