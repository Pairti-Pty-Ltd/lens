package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogpu/ui/geometry"
	"pairti-lense/internal/diagram"
	"pairti-lense/internal/diagram/mermaid"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
)

func BenchmarkLens(b *testing.B) {
	dir := os.Getenv("LENS_PERF_CORPUS")
	if dir == "" {
		b.Skip("run make bench")
	}
	diagram.Reset()
	for _, name := range []string{"prose", "diagrams", "table", "images"} {
		path := filepath.Join(dir, name+".md")
		src, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		if name == "prose" {
			b.Run("raw-edit", func(b *testing.B) {
				e := NewEditor(nil, nil)
				e.SetFile(path)
				e.UseBuffer(edit.New(string(src)))
				e.sourceRows(800)
				for b.Loop() {
					e.buf.Insert('x')
					e.sourceRows(800)
					e.buf.Undo()
					e.sourceRows(800)
				}
			})
		}
		b.Run("parse/"+name, func(b *testing.B) {
			for b.Loop() {
				doc.Render(path, src)
			}
		})
		blocks := doc.Render(path, src)
		b.Run("layout/"+name, func(b *testing.B) {
			p := NewPage()
			p.SetSource(dir, blocks)
			width := float32(800)
			for b.Loop() {
				p.Layout(nil, geometry.Constraints{MaxWidth: width})
				width = 1300 - width
			}
		})
	}
	for _, ext := range []string{"png", "jpg", "svg"} {
		path := filepath.Join(dir, "survey."+ext)
		b.Run("decode/"+ext, func(b *testing.B) {
			for b.Loop() {
				if _, err := LoadImageFile(path); err != nil {
					if ext == "svg" && errors.Is(err, image.ErrFormat) {
						b.Skip("SVG decoder unavailable in this checkout")
					}
					b.Fatal(err)
				}
			}
		})
	}
	img, err := LoadImageFile(filepath.Join(dir, "survey.png"))
	if err != nil {
		b.Fatal(err)
	}
	b.Run("scale", func(b *testing.B) {
		for b.Loop() {
			scalePicture(img, 720, 480)
		}
	})
	b.Run("mermaid", func(b *testing.B) {
		for b.Loop() {
			if _, err := mermaid.New().Render(context.Background(), "flowchart LR\n A[Sample 1] --> B[Measure] --> C[Review]"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// These runs need real bitmaps. The layout/diagrams case above measures the
// same source fallback used by the browser, where Mermaid is unregistered.
func BenchmarkLensDiagramBitmap(b *testing.B) {
	dir := os.Getenv("LENS_PERF_CORPUS")
	if dir == "" {
		b.Skip("run make bench")
	}
	path := filepath.Join(dir, "diagrams.md")
	src, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	diagram.Register(mermaid.New())
	b.Cleanup(diagram.Reset)
	blocks := doc.Render(path, src)
	for _, name := range []string{"cold", "cached", "resize", "zoom"} {
		b.Run(name, func(b *testing.B) {
			p := NewPage()
			p.SetSource(dir, blocks)
			constraints := geometry.Constraints{MaxWidth: 800}
			p.Layout(nil, constraints)
			scale := float32(1)
			for b.Loop() {
				switch name {
				case "cold":
					p.SetSource(dir, blocks)
				case "resize":
					constraints.MaxWidth = 1300 - constraints.MaxWidth
				case "zoom":
					scale = 1.5 - scale
					p.SetImageScale(scale)
				}
				p.Layout(nil, constraints)
			}
		})
	}
}

// Repeated divider motion creates distinct fitted sizes of the same bitmap.
func BenchmarkLensImageCache(b *testing.B) {
	dir := os.Getenv("LENS_PERF_CORPUS")
	if dir == "" {
		b.Skip("run make bench")
	}
	for b.Loop() {
		p := NewPage()
		p.SetSource(dir, nil)
		img := p.pictureInfo("survey.png")
		if img == nil {
			b.Fatal("could not load survey.png")
		}
		for w := 400; w < 416; w++ {
			p.picturePixels(img, w, w*2/3)
		}
		var count, bytes int
		for _, pic := range p.pics {
			if pic.fit != nil {
				count++
				bytes += pictureBytes(pic.fit)
			}
		}
		if count == 0 {
			b.Fatal("missing fit")
		}
		b.ReportMetric(float64(count), "fits")
		b.ReportMetric(float64(bytes), "fit-bytes")
	}
}

// BenchmarkLensTableReflow separates a repeated layout from a divider drag.
// Warm the width cache first, as on a page that has already painted.
func BenchmarkLensTableReflow(b *testing.B) {
	dir := os.Getenv("LENS_PERF_CORPUS")
	if dir == "" {
		b.Skip("run make bench")
	}
	path := filepath.Join(dir, "table.md")
	src, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"same", "resize"} {
		b.Run(mode, func(b *testing.B) {
			p := NewPage()
			p.SetSource(dir, doc.Render(path, src))
			p.UseBuffer(edit.New(string(src)))
			p.measure = func(text string, size float32, _ bool, family string) float32 {
				return p.estimatedWidth(len([]rune(text)), size, family)
			}
			width := float32(800)
			p.Layout(nil, geometry.Constraints{MaxWidth: width})
			for b.Loop() {
				if mode == "resize" {
					width = 1300 - width
				}
				p.Layout(nil, geometry.Constraints{MaxWidth: width})
			}
		})
	}
}
