package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/ui"
)

type filterScanBatch struct {
	entries map[string][]doc.DirEntry
}

type filterScan struct {
	cancel context.CancelFunc
	ch     chan filterScanBatch
}

type filterScanRoot struct {
	root string
	list doc.List
}

type paletteSearch struct {
	mu    sync.Mutex
	gen   uint64
	ready bool
	rows  []ui.PaletteHit
}

func (s *shell) readDirFn() func(dir, root string, opt doc.List) ([]doc.DirEntry, error) {
	if s.readDirHook != nil {
		return s.readDirHook
	}
	return doc.ReadDir
}

func (s *shell) openMatchesCached(q string) {
	for _, p := range s.projects {
		if p.Absent || p.Root == "" {
			continue
		}
		if s.markMatchCached(p.Root, q) {
			s.expanded[p.Root] = true
		}
	}
}

func (s *shell) markMatchCached(dir, q string) bool {
	entries, ok := s.cache[dir]
	if !ok {
		return false
	}
	hit := false
	for _, e := range entries {
		if e.More {
			continue
		}
		if e.IsDir {
			if s.markMatchCached(e.Abs, q) {
				s.expanded[e.Abs] = true
				hit = true
			}
			continue
		}
		if s.fileMatch(e, q) {
			hit = true
		}
	}
	return hit
}

func (s *shell) cancelFilterScan() {
	if s.filterScan == nil {
		return
	}
	s.filterScan.cancel()
	s.filterScan = nil
}

// startFilterScan walks uncached project subdirectories off the UI thread so
// typing in the sidebar search box never blocks the main event loop.
func (s *shell) startFilterScan() {
	if s.remote != nil || s.wake == nil || s.filterScan != nil {
		return
	}
	var roots []filterScanRoot
	for _, p := range s.projects {
		if p.Absent || p.Root == "" {
			continue
		}
		roots = append(roots, filterScanRoot{root: p.Root, list: s.listOf(p.Root)})
	}
	if len(roots) == 0 {
		return
	}
	known := make(map[string][]doc.DirEntry, len(s.cache))
	for k, v := range s.cache {
		known[k] = v
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan filterScanBatch, 8)
	s.filterScan = &filterScan{cancel: cancel, ch: ch}
	wake := s.wake
	readDir := s.readDirFn()

	go func() {
		defer close(ch)
		pending := make(map[string][]doc.DirEntry)
		lastFlush := time.Now()
		flush := func(force bool) bool {
			if len(pending) == 0 {
				return true
			}
			if !force && len(pending) < 16 && time.Since(lastFlush) < 40*time.Millisecond {
				return true
			}
			batch := filterScanBatch{entries: pending}
			pending = make(map[string][]doc.DirEntry)
			lastFlush = time.Now()
			select {
			case ch <- batch:
				if wake != nil {
					wake()
				}
				return true
			case <-ctx.Done():
				return false
			}
		}

		for _, r := range roots {
			queue := []string{r.root}
			for len(queue) > 0 {
				if ctx.Err() != nil {
					return
				}
				dir := queue[0]
				queue = queue[1:]

				entries, ok := known[dir]
				if !ok {
					var err error
					entries, err = readDir(dir, r.root, r.list)
					if ctx.Err() != nil {
						return
					}
					if err != nil {
						continue
					}
					known[dir] = entries
					pending[dir] = entries
					if !flush(false) {
						return
					}
				}
				for _, e := range entries {
					if e.More || !e.IsDir || e.Abs == "" {
						continue
					}
					queue = append(queue, e.Abs)
				}
			}
		}
		flush(true)
	}()
}

// receiveFilterScan merges completed background directory listings into s.cache
// on the UI thread and updates filtered tree matches.
func (s *shell) receiveFilterScan() bool {
	scan := s.filterScan
	if scan == nil {
		return false
	}
	merged := false
	done := false
	for {
		select {
		case batch, ok := <-scan.ch:
			if !ok {
				done = true
				goto apply
			}
			if s.cache == nil {
				s.cache = map[string][]doc.DirEntry{}
			}
			for dir, entries := range batch.entries {
				s.cache[dir] = entries
				merged = true
			}
		default:
			goto apply
		}
	}
apply:
	if done {
		s.filterScan = nil
	}
	if !merged {
		return false
	}
	if q := strings.ToLower(strings.TrimSpace(s.filter)); q != "" {
		s.openMatchesCached(q)
	}
	s.refresh()
	return true
}

func (s *shell) askIndexAsync(q string) {
	s.paletteAsync.mu.Lock()
	s.paletteAsync.gen++
	gen := s.paletteAsync.gen
	s.paletteAsync.ready = false
	s.paletteAsync.rows = nil
	s.paletteAsync.mu.Unlock()

	idx, wake := s.idx, s.wake
	go func() {
		found := idx.Search(q, 8)
		rows := make([]ui.PaletteHit, len(found))
		for i, h := range found {
			rows[i] = ui.PaletteHit{
				Title: h.Title, Rel: h.Rel, Snippet: h.Snippet,
				Path: h.Path, Root: h.Root,
			}
		}
		s.paletteAsync.mu.Lock()
		stale := s.paletteAsync.gen != gen
		if !stale {
			s.paletteAsync.rows = rows
			s.paletteAsync.ready = true
		}
		s.paletteAsync.mu.Unlock()
		if !stale && wake != nil {
			wake()
		}
	}()
}

func (s *shell) receivePaletteHits() bool {
	s.paletteAsync.mu.Lock()
	if !s.paletteAsync.ready {
		s.paletteAsync.mu.Unlock()
		return false
	}
	rows := s.paletteAsync.rows
	s.paletteAsync.rows = nil
	s.paletteAsync.ready = false
	s.paletteAsync.mu.Unlock()
	if s.palette != nil {
		s.palette.SetHits(rows)
	}
	return true
}
