//go:build !js

package pdfreview

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"pairti-lense/internal/report"
)

func BenchmarkLensPDFReview(b *testing.B) {
	dir := os.Getenv("LENS_PERF_CORPUS")
	if dir == "" {
		b.Skip("run make bench")
	}
	bin, err := exec.LookPath("typst")
	if err != nil {
		b.Skip(err)
	}
	src, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		b.Fatal(err)
	}
	if _, err := report.PDFRasterizer(); err != nil {
		b.Skip(err)
	}
	out := b.TempDir()
	_, err = report.CompileJob(report.Job{Root: dir, Base: dir, Src: src, Bin: bin, Template: report.LoadProfile(dir).Template, Out: filepath.Join(out, "preview.pdf")})
	if err != nil {
		b.Fatal(err)
	}
	root, err := os.OpenRoot(out)
	if err != nil {
		b.Fatal(err)
	}
	defer root.Close()
	f := File{Root: root, Path: "preview.pdf"}
	for b.Loop() {
		d, err := f.Inspect(context.Background())
		if err != nil {
			b.Fatal(err)
		}
		if _, err = f.Raster(context.Background(), d.Version, 1, 900); err != nil {
			b.Fatal(err)
		}
	}
}
