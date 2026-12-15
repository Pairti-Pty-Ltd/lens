package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A burst of asks must not start a walk each. Lens once ran one full tree
// walk per file-change frame and held ten cores while a build wrote files.
func TestIndexRunFoldsABurstIntoOneFollowUpWalk(t *testing.T) {
	var running, peak, walks atomic.Int32
	var mu sync.Mutex
	var last []string
	release := make(chan struct{})
	started := make(chan struct{}, 64)
	r := &indexRun{rest: func(time.Duration) {}}
	walk := func(roots, _, _ []string) {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		walks.Add(1)
		mu.Lock()
		last = roots
		mu.Unlock()
		started <- struct{}{}
		<-release
		running.Add(-1)
	}
	r.kick([]string{"first"}, nil, walk)
	<-started
	for range 50 {
		r.kick([]string{"stale"}, nil, walk)
	}
	r.kick([]string{"newest"}, nil, walk)
	release <- struct{}{}
	<-started
	release <- struct{}{}
	deadline := time.Now().Add(5 * time.Second)
	for {
		r.mu.Lock()
		busy := r.busy
		r.mu.Unlock()
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("index run did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	if got := walks.Load(); got != 2 {
		t.Fatalf("52 asks ran %d walks, want 2", got)
	}
	if got := peak.Load(); got != 1 {
		t.Fatalf("%d walks ran at once, want 1", got)
	}
	mu.Lock()
	got := last
	mu.Unlock()
	if len(got) != 1 || got[0] != "newest" {
		t.Fatalf("follow-up walked %v, want the newest roots", got)
	}
	// An ask after the run went idle starts a new walk.
	r.kick([]string{"later"}, nil, walk)
	<-started
	release <- struct{}{}
}

// A change in one project must not walk the others.
func TestIndexRunWalksOnlyTheRootsThatChanged(t *testing.T) {
	type call struct{ roots, due []string }
	calls := make(chan call, 4)
	hold := make(chan struct{})
	r := &indexRun{rest: func(time.Duration) {}}
	walk := func(roots, due, _ []string) {
		calls <- call{roots, due}
		<-hold
	}
	all := []string{"a", "b", "c"}
	r.kick(all, nil, walk)
	if got := <-calls; len(got.due) != 3 {
		t.Fatalf("first walk read %v, want every root", got.due)
	}
	r.kick(all, []string{"b"}, walk)
	r.kick(all, []string{"c"}, walk)
	r.kick(all, []string{"gone"}, walk)
	hold <- struct{}{}
	got := <-calls
	if len(got.due) != 2 || got.due[0] != "b" || got.due[1] != "c" {
		t.Fatalf("follow-up read %v, want [b c]", got.due)
	}
	if len(got.roots) != 3 {
		t.Fatalf("follow-up kept %v, want every root", got.roots)
	}
	r.kick(all, []string{"a"}, walk)
	r.kick(all, nil, walk)
	hold <- struct{}{}
	if got := <-calls; len(got.due) != 3 {
		t.Fatalf("an ask for all read %v, want every root", got.due)
	}
	hold <- struct{}{}
}

// A named file is reread on its own. The other project trees stay unread.
// Method and measured results: doc/idle-index.md.
func TestIndexRunTouchesNamedPaths(t *testing.T) {
	type call struct{ due, paths []string }
	calls := make(chan call, 4)
	hold := make(chan struct{})
	r := &indexRun{rest: func(time.Duration) {}}
	walk := func(_, due, paths []string) {
		calls <- call{due, paths}
		<-hold
	}
	roots := []string{"/proj/a", "/proj/b"}
	r.kickPaths(roots, []string{"/proj/a/notes/one.md"}, walk)
	got := <-calls
	if len(got.due) != 0 || len(got.paths) != 1 || got.paths[0] != "/proj/a/notes/one.md" {
		t.Fatalf("path ask = %+v", got)
	}
	r.kickPaths(roots, []string{"/proj/b/two.md"}, walk)
	hold <- struct{}{}
	got = <-calls
	if len(got.due) != 0 || len(got.paths) != 1 || got.paths[0] != "/proj/b/two.md" {
		t.Fatalf("follow-up = %+v", got)
	}
	r.kick(roots, nil, walk)
	hold <- struct{}{}
	got = <-calls
	if len(got.due) != 2 || got.paths != nil {
		t.Fatalf("full ask = %+v", got)
	}
	hold <- struct{}{}
}
