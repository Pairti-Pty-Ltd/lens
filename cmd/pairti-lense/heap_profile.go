package main

import (
	"log"
	"os"
	"runtime"
	"runtime/pprof"
)

// writeHeapProfile forces a collection, then writes an in-use heap profile.
// An empty path does nothing. LENS_HEAP is the only caller.
func writeHeapProfile(path string) error {
	if path == "" {
		return nil
	}
	runtime.GC()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := pprof.WriteHeapProfile(f); err != nil {
		return err
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	log.Printf("heap profile %s in use %d bytes, alloc %d bytes", path, ms.HeapInuse, ms.HeapAlloc)
	return nil
}
