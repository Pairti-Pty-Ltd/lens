package index

import (
	"os"
	"testing"
)

func BenchmarkLensIndex(b *testing.B) {
	dir := os.Getenv("LENS_PERF_CORPUS")
	if dir == "" {
		b.Skip("run make bench")
	}
	b.Run("cold", func(b *testing.B) {
		for b.Loop() {
			New().Sync(dir)
		}
	})
	x := New()
	x.Sync(dir)
	b.Run("warm", func(b *testing.B) {
		for b.Loop() {
			x.Sync(dir)
		}
	})
	b.Run("search", func(b *testing.B) {
		for b.Loop() {
			if len(x.Search("observation", 5)) == 0 {
				b.Fatal("missing fixture")
			}
		}
	})
}
