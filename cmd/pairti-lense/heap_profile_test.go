package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteHeapProfile(t *testing.T) {
	if err := writeHeapProfile(""); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "heap.pprof")
	if err := writeHeapProfile(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() < 64 {
		t.Fatalf("profile is %d bytes", info.Size())
	}
}
