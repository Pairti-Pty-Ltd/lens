package report

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func BenchmarkLensReport(b *testing.B) {
	dir := os.Getenv("LENS_PERF_CORPUS")
	if dir == "" {
		b.Skip("run make bench")
	}
	src, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		b.Fatal(err)
	}
	for _, target := range []string{"template-pdf", "pdf-and-preview", "docx"} {
		b.Run(target, func(b *testing.B) {
			if target == "pdf-and-preview" {
				if _, err := PDFRasterizer(); err != nil {
					b.Skip(err)
				}
			}
			out := b.TempDir()
			for b.Loop() {
				if target == "docx" {
					bin, err := exec.LookPath("pandoc")
					if err != nil {
						b.Skip(err)
					}
					_, err = Export(ExportRequest{Root: dir, Base: dir, Dir: out, Src: src, Target: target, Name: "survey", Pandoc: bin})
					if err != nil {
						b.Fatal(err)
					}
				} else {
					bin, err := exec.LookPath("typst")
					if err != nil {
						b.Skip(err)
					}
					pdf := filepath.Join(out, "survey.pdf")
					result, err := CompileJob(Job{Root: dir, Base: dir, Src: src, Bin: bin, Template: LoadProfile(dir).Template, Out: pdf})
					if err != nil {
						b.Fatal(err)
					}
					if target == "pdf-and-preview" {
						if _, err := raster(result.PDF, out); err != nil {
							b.Fatal(err)
						}
					}
				}
			}
		})
	}
}
