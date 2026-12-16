//go:build unix

package index

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// LENS_INDEX_PROFILE=memory|disk and LENS_INDEX_ROOTS (newline-separated) run
// a before/after heap and RSS measurement. make test skips it.
func TestProfileIndex(t *testing.T) {
	mode := os.Getenv("LENS_INDEX_PROFILE")
	if mode != "memory" && mode != "disk" {
		t.Skip("set LENS_INDEX_PROFILE=memory or disk")
	}
	roots := strings.FieldsFunc(os.Getenv("LENS_INDEX_ROOTS"), func(r rune) bool {
		return r == '\n' || r == ','
	})
	if len(roots) == 0 {
		t.Fatal("LENS_INDEX_ROOTS is empty")
	}
	dir := t.TempDir()
	var x *Index
	if mode == "disk" {
		opened, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(opened.Close)
		x = opened
	} else {
		x = New()
	}
	reads := 0
	prevRead := readIndexed
	readIndexed = func(path string) ([]byte, error) {
		reads++
		return prevRead(path)
	}
	t.Cleanup(func() { readIndexed = prevRead })

	debug.FreeOSMemory()
	base := heapLine()
	var files int
	var syncDur time.Duration
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if _, err := os.Stat(root); err != nil {
			fmt.Printf("skip %s: %v\n", root, err)
			continue
		}
		start := time.Now()
		before := reads
		x.Sync(root)
		took := time.Since(start)
		syncDur += took
		n := len(markdownFiles(root, nil))
		files += n
		fmt.Printf("root %s files=%d reads=%d sync=%s %s\n", filepath.Base(root), n, reads-before, took.Round(time.Millisecond), heapLine())
	}
	queries := []string{"assay coverage", "project plan", "project", "assu"}
	var hits []Hit
	var searchDur, warmDur time.Duration
	for i, q := range queries {
		start := time.Now()
		got := x.Search(q, 8)
		took := time.Since(start)
		if i == 0 {
			hits = got
			searchDur = took
		} else if q == "project plan" {
			warmDur = took
		}
		fmt.Printf("query %q hits=%d %s\n", q, len(got), took.Round(time.Millisecond))
	}
	buildReads := reads
	runtime.GC()
	runtime.KeepAlive(x)
	live := heapLine()
	fmt.Printf("afterGC footprint:\n%s\n", processFootprint())
	debug.FreeOSMemory()
	runtime.KeepAlive(x)
	settled := heapLine()

	// Relaunch: same cache, unchanged notes must not be opened again.
	var relaunchDur time.Duration
	relaunchReads := 0
	if mode == "disk" {
		x.Close()
		reopened, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		x = reopened
		t.Cleanup(x.Close)
		reads = 0
		start := time.Now()
		for _, root := range roots {
			root = strings.TrimSpace(root)
			if root == "" {
				continue
			}
			if _, err := os.Stat(root); err != nil {
				continue
			}
			x.Sync(root)
		}
		relaunchDur = time.Since(start)
		relaunchReads = reads
		start = time.Now()
		again := x.Search("assay coverage", 8)
		fmt.Printf("relaunch sync=%s reads=%d search=%s hits=%d\n",
			relaunchDur.Round(time.Millisecond), relaunchReads, time.Since(start).Round(time.Millisecond), len(again))
		var bytes int64
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Mode().IsRegular() {
				bytes += info.Size()
				fmt.Printf("cache %s %dKB\n", filepath.Base(path), info.Size()/1024)
			}
			return nil
		})
		fmt.Printf("cacheTotal=%dMB\n", bytes/1024/1024)
	}

	reportProfile(mode, files, buildReads, syncDur, searchDur, warmDur, len(hits), base, live, settled, x)
	for _, h := range hits {
		fmt.Printf("  hit %s %s\n", h.Title, filepath.Base(h.Rel))
	}
}

func reportProfile(mode string, files, reads int, syncDur, searchDur, warmDur time.Duration, hits int, base, live, settled string, keep any) {
	runtime.KeepAlive(keep)
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	rssOut, _ := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
	foot := processFootprint()
	profile := os.Getenv("LENS_INDEX_PROFILE_PATH")
	if profile != "" {
		f, err := os.Create(profile)
		if err != nil {
			fmt.Printf("profile: %v\n", err)
		} else {
			if err := pprof.WriteHeapProfile(f); err != nil {
				fmt.Printf("profile: %v\n", err)
			}
			f.Close()
		}
	}
	fmt.Printf("mode=%s files=%d buildReads=%d sync=%s search=%s warm=%s hits=%d base=[%s] live=[%s] settled=[%s] maxrss=%dMB rssNow=%sKB profile=%s\n",
		mode, files, reads, syncDur.Round(time.Millisecond), searchDur.Round(time.Millisecond), warmDur.Round(time.Millisecond),
		hits, base, live, settled, ru.Maxrss/1024/1024, strings.TrimSpace(string(rssOut)), profile)
	fmt.Printf("footprint:\n%s\n", foot)
}

func processFootprint() []byte {
	out, _ := exec.Command("footprint", "-p", strconv.Itoa(os.Getpid())).CombinedOutput()
	return out
}

func heapLine() string {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return fmt.Sprintf("alloc=%dMB inuse=%dMB sys=%dMB released=%dMB",
		m.HeapAlloc/1024/1024, m.HeapInuse/1024/1024, m.HeapSys/1024/1024, m.HeapReleased/1024/1024)
}
