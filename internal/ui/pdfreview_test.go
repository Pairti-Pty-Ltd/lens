package ui

import (
	"image"
	"testing"

	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/event"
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

func TestPDFReviewLeavesKeysUnlessFocused(t *testing.T) {
	p := NewPDFReview(nil)
	p.src = cachedSource{}
	ctx := uitest.NewMockContext()
	ctx.RequestFocus(textfield.New())
	p.SetFocused(true)
	key := event.NewKeyEvent(event.KeyPress, event.KeyBackspace, 0, 0)
	if p.Event(ctx, key) {
		t.Fatal("review consumed a key while Search was focused")
	}
	ctx.RequestFocus(p)
	if !p.Event(ctx, event.NewKeyEvent(event.KeyPress, event.KeyPageDown, 0, 0)) {
		t.Fatal("focused review dropped Page Down")
	}
}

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

func TestPDFReviewSidebarNavigation(t *testing.T) {
	p := NewPDFReview(nil)
	p.doc.Pages = make([]pdfreview.Page, 3)
	headings, _ := p.Navigation()
	if len(headings) != 3 || headings[2].Text != "Page 3" || headings[2].Line != 3 {
		t.Fatalf("page fallback: %+v", headings)
	}
	p.doc.Outline = []pdfreview.Bookmark{{Title: "Results", Page: 3, Level: 2}}
	p.doc.Links = []pdfreview.Link{{Page: 1, Target: 3}, {Page: 2, URL: "https://example.org"}}
	headings, refs := p.Navigation()
	if len(headings) != 1 || headings[0].Text != "Results" || headings[0].Level != 2 || headings[0].Line != 3 {
		t.Fatalf("bookmarks: %+v", headings)
	}
	if len(refs) != 2 || refs[0].Line != 3 || refs[0].Label != "p1 · Page 3" || refs[1].URL != "https://example.org" {
		t.Fatalf("links: %+v", refs)
	}
}

func TestPDFReviewWorkspaceZoom(t *testing.T) {
	p := NewPDFReview(nil)
	p.SetBounds(geometry.NewRect(0, 0, 1200, 600))
	page := pdfreview.Page{Width: 600, Height: 800}
	p.doc.Pages = []pdfreview.Page{page, page, page}
	p.SetZoom(1, false)
	if p.boxes[0] != geometry.NewRect(0, 0, 1200, 1600) {
		t.Fatalf("first page %v", p.boxes[0])
	}
	p.scrollTo(p.boxes[1].Min.Y + p.boxes[1].Height()/2)
	p.SetZoom(1.25, false)
	if p.boxes[1].Width() != 1500 || p.first() != 1 || p.scroll != p.boxes[1].Min.Y+p.boxes[1].Height()/2 {
		t.Fatalf("zoomed page %v, scroll %v", p.boxes[1], p.scroll)
	}
	p.Jump(2)
	p.SetZoom(0, true)
	if p.first() != 1 || p.boxes[1].Width() != 1200 {
		t.Fatalf("fit width: %v", p.boxes[1])
	}
}
