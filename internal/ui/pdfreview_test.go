package ui

import (
	"image"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"pairti-lense/internal/pdfreview"
)

type pdfCanvas struct {
	uitest.MockCanvas
	prepared, drawn int
}

func (c *pdfCanvas) PDFScale() float32 { return 1 }
func (c *pdfCanvas) PreparePDFPage(image.Image) func(geometry.Rect) {
	c.prepared++
	return func(geometry.Rect) { c.drawn++ }
}

type cachedSource struct{ pdfreview.Source }

func TestPDFReviewScrollReusesPreparedPage(t *testing.T) {
	p := NewPDFReview(nil)
	p.SetBounds(geometry.NewRect(0, 0, 640, 360))
	p.src = cachedSource{}
	p.doc.Pages = []pdfreview.Page{{Width: 612, Height: 792}}
	p.zoom = 1
	p.layoutPages()
	r := p.boxes[0]
	p.cache = map[pdfTile]*pdfRaster{{1, int(r.Height())}: {image: image.NewRGBA(image.Rect(0, 0, 1, 1))}}
	c := &pdfCanvas{}
	p.Draw(nil, c)
	p.scrollTo(100)
	p.Draw(nil, c)
	if c.prepared != 1 || c.drawn != 2 {
		t.Fatalf("prepared %d, drew %d", c.prepared, c.drawn)
	}
}
