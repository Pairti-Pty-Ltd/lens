package main

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// After a walk the indexer rests for indexRestRatio times as long as the walk
// took, within these bounds, so indexing a tree that never stops changing
// stays near 2% of one core.
const (
	indexRestRatio = 50
	indexRestMin   = time.Second
	indexRestMax   = time.Minute
)

// indexRun keeps one search-index walk running at a time. A walk reads every
// project tree, and a burst of file changes asks for one on each frame. Asks
// that arrive during a walk fold into a single follow-up walk over the newest
// roots, and the run rests between walks, so a tree that keeps changing costs
// a sliver of one core, not one core for each ask.
type indexRun struct {
	mu    sync.Mutex
	busy  bool
	want  bool
	roots []string
	all   bool                     // every root is due
	due   map[string]bool          // the roots that changed, when not all
	paths []string                 // files to touch, when not walking those roots
	rest  func(took time.Duration) // nil rests in proportion to the walk
}

// kick asks for a walk and returns at once. roots is every project root.
// changed names the roots whose trees changed; nil means all of them. A
// change in one project must not walk the others: one large project takes
// seconds to walk.
func (r *indexRun) running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.busy
}

func (r *indexRun) kick(roots, changed []string, walk func(roots, due, paths []string)) {
	r.ask(roots, changed, nil, walk)
}

// kickPaths asks to reread paths, not the trees that hold them.
func (r *indexRun) kickPaths(roots, paths []string, walk func(roots, due, paths []string)) {
	r.ask(roots, []string{}, paths, walk)
}

// paceIndex spreads a full walk to about a quarter of one core.
func paceIndex() func() {
	var last time.Time
	return func() {
		now := time.Now()
		if !last.IsZero() {
			if d := now.Sub(last); d > 0 && d < time.Second {
				time.Sleep(3 * d)
			}
		}
		last = time.Now()
	}
}

func (r *indexRun) ask(roots, changed, paths []string, walk func(roots, due, paths []string)) {
	r.mu.Lock()
	r.roots, r.want = roots, true
	if changed == nil {
		r.all = true
		r.paths = nil
	} else {
		if len(changed) > 0 {
			if r.due == nil {
				r.due = map[string]bool{}
			}
			for _, root := range changed {
				r.due[root] = true
			}
		}
		if len(paths) > 0 && !r.all {
			r.paths = append(r.paths, paths...)
		}
	}
	if r.busy {
		r.mu.Unlock()
		return
	}
	r.busy = true
	r.mu.Unlock()
	go func() {
		for {
			r.mu.Lock()
			if !r.want {
				r.busy = false
				r.mu.Unlock()
				return
			}
			roots := r.roots
			all := r.all
			dueMap := r.due
			paths := append([]string(nil), r.paths...)
			r.want, r.all, r.due, r.paths = false, false, nil, nil
			r.mu.Unlock()
			due := roots
			if !all {
				due = nil
				for _, root := range roots {
					if dueMap[root] {
						due = append(due, root)
					}
				}
				if len(due) > 0 {
					paths = pathsOutside(due, paths)
				}
			} else {
				paths = nil
			}
			start := time.Now()
			walk(roots, due, paths)
			took := time.Since(start)
			if r.rest != nil {
				r.rest(took)
			} else {
				time.Sleep(min(max(indexRestRatio*took, indexRestMin), indexRestMax))
			}
		}
	}()
}

func pathsOutside(roots, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	kept := paths[:0]
	for _, path := range paths {
		inside := false
		for _, root := range roots {
			if path == root || strings.HasPrefix(path, root+string(filepath.Separator)) {
				inside = true
				break
			}
		}
		if !inside {
			kept = append(kept, path)
		}
	}
	return kept
}
