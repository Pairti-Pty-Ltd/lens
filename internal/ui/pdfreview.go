package ui

import (
	"bytes"
	"context"
	"fmt"
	"github.com/gogpu/gg/scene"
	"image"
	"image/draw"
	"image/png"
	"math"
	"runtime"
	"sort"
	"strings"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/pdfreview"
	"pairti-lense/internal/theme"
)

const pdfBar = float32(48)

type pdfTile struct{ page, size int }
type pdfRaster struct {
	image   image.Image
	texture *scene.Image
	paint   func(geometry.Rect)
}
type pdfSurface interface {
	PreparePDFPage(image.Image) func(geometry.Rect)
	PDFScale() float32
}

// rasterScale is the device pixels per logical pixel, so a raster is cut to
// the size it will be shown at.
func rasterScale(c widget.Canvas) float32 {
	if surface, ok := c.(pdfSurface); ok {
		return surface.PDFScale()
	}
	return 1
}

// paintAt draws the raster into r. A canvas that can keep pixels resident
// uploads them once and drops the CPU copy.
func (img *pdfRaster) paintAt(c widget.Canvas, r geometry.Rect) {
	surface, accelerated := c.(pdfSurface)
	if accelerated && img.paint == nil {
		img.paint = surface.PreparePDFPage(img.image)
		img.image = nil
	}
	if img.paint != nil {
		img.paint(r)
	} else if native, ok := c.(interface {
		Scene() *scene.Scene
		TransformOffset() geometry.Point
	}); ok {
		if img.texture == nil {
			bounds := img.image.Bounds()
			rgba, ok := img.image.(*image.RGBA)
			if !ok {
				rgba = image.NewRGBA(bounds)
				draw.Draw(rgba, bounds, img.image, bounds.Min, draw.Src)
			}
			img.texture = &scene.Image{Width: bounds.Dx(), Height: bounds.Dy(), Data: rgba.Pix}
		}
		at := r.Min.Add(native.TransformOffset())
		native.Scene().DrawImage(img.texture, scene.NewAffine(r.Width()/float32(img.texture.Width), 0, at.X, 0, r.Height()/float32(img.texture.Height), at.Y))
	} else {
		c.DrawImage(img.image, r.Min)
	}
}

type PDFReview struct {
	OnActivate, OnNavigation func()
	widget.WidgetBase
	src            pdfreview.Source
	ctx            context.Context
	cancel         context.CancelFunc
	release        func()
	wake           func()
	pending        chan func()
	title, status  string
	theme          theme.Theme
	doc            pdfreview.Document
	pan, scroll    float32
	zoom           float32
	fitWidth       bool
	cache          map[pdfTile]*pdfRaster
	jobs           map[pdfTile]context.CancelFunc
	failed         map[pdfTile]bool
	boxes          []geometry.Rect
	width          float32
	adding, saving bool
	prompt         func(func(string))
}

func NewPDFReview(wake func()) *PDFReview {
	p := &PDFReview{wake: wake, pending: make(chan func(), 12)}
	p.SetVisible(true)
	p.SetEnabled(true)
	return p
}
func (p *PDFReview) Open() bool        { return p.src != nil }
func (p *PDFReview) IsFocusable() bool { return p.Open() }
func (p *PDFReview) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	return c.BiggestFinite(800, 600)
}
func (p *PDFReview) Children() []widget.Widget { return nil }
func (p *PDFReview) Close() {
	if p.cancel != nil {
		p.cancel()
		p.release()
	}
	p.cancel = nil
	p.src = nil
	p.doc = pdfreview.Document{}
	p.cache = nil
	p.boxes = nil
	p.SetNeedsRedraw(true)
}
func (p *PDFReview) Show(name string, src pdfreview.Source, release func(), t theme.Theme, prompt func(func(string))) {
	p.Close()
	p.src = src
	p.release = release
	p.ctx, p.cancel = context.WithCancel(context.Background())
	p.title = name
	p.status = "Opening…"
	p.theme = t
	p.prompt = prompt
	p.pan, p.scroll = 0, 0
	p.zoom = 1
	p.width = 0
	p.adding = false
	p.saving = false
	p.cache = map[pdfTile]*pdfRaster{}
	p.jobs = map[pdfTile]context.CancelFunc{}
	p.failed = map[pdfTile]bool{}
	ctx := p.ctx
	go func() {
		doc, e := src.Inspect(ctx)
		p.post(ctx, func() {
			if e != nil {
				p.status = e.Error()
				return
			}
			p.doc = doc
			if p.OnNavigation != nil {
				p.OnNavigation()
			}
			p.status = ""
		})
	}()
}
func (p *PDFReview) post(ctx context.Context, fn func()) {
	select {
	case <-ctx.Done():
		return
	case p.pending <- func() {
		if p.ctx == ctx && p.Open() {
			fn()
			p.SetNeedsRedraw(true)
		}
	}:
	}
	if p.wake != nil {
		p.wake()
	}
}
func (p *PDFReview) Pump() {
	for {
		select {
		case fn := <-p.pending:
			fn()
		default:
			return
		}
	}
}

func (p *PDFReview) layoutPages() {
	w := p.Bounds().Width()
	if w == p.width && len(p.boxes) == len(p.doc.Pages) {
		return
	}
	p.width = w
	p.boxes = nil
	y := float32(0)
	pw := max(1, w*p.zoom)
	for _, page := range p.doc.Pages {
		ph := pw * float32(page.Height/page.Width)
		p.boxes = append(p.boxes, geometry.NewRect((w-pw)/2, y, pw, ph))
		y += ph + 12
	}
	p.scrollTo(p.scroll)
}

// SetZoom keeps the top visible passage on the same page as its size changes.
func (p *PDFReview) SetZoom(scale float32, fit bool) {
	if fit {
		scale = 1
	}
	if p.zoom == scale && p.fitWidth == fit {
		return
	}
	i := p.first()
	var offset, gap float32
	if i < len(p.boxes) {
		delta := p.scroll - p.boxes[i].Min.Y
		gap = min(0, delta)
		offset = max(0, delta) / max(1, p.boxes[i].Height())
	}
	p.zoom, p.fitWidth = scale, fit
	p.width = -1
	p.pan = 0
	p.layoutPages()
	if i < len(p.boxes) {
		p.scrollTo(p.boxes[i].Min.Y + gap + offset*p.boxes[i].Height())
	}
	p.SetNeedsRedraw(true)
}

func (p *PDFReview) scrollTo(y float32) {
	limit := float32(0)
	if n := len(p.boxes); n > 0 {
		limit = max(0, p.boxes[n-1].Max.Y-p.Bounds().Height()+pdfBar)
	}
	p.scroll = max(0, min(limit, y))
}
func (p *PDFReview) first() int {
	return sort.Search(len(p.boxes), func(i int) bool { return p.boxes[i].Max.Y > p.scroll })
}
func (p *PDFReview) load(k pdfTile) {
	if p.jobs[k] != nil || p.failed[k] || len(p.jobs) >= 3 {
		return
	}
	session := p.ctx
	ctx, cancel := context.WithCancel(session)
	p.jobs[k] = cancel
	src, v := p.src, p.doc.Version
	go func() {
		data, e := src.Raster(ctx, v, k.page, k.size)
		var img image.Image
		if e == nil {
			img, e = png.Decode(bytes.NewReader(data))
		}
		p.post(session, func() {
			delete(p.jobs, k)
			if ctx.Err() != nil {
				return
			}
			cancel()
			if e != nil {
				p.status = e.Error()
				p.failed[k] = true
				return
			}
			p.cache[k] = &pdfRaster{image: img}
		})
	}()
}

func (p *PDFReview) Draw(_ widget.Context, c widget.Canvas) {
	if !p.Open() {
		return
	}
	p.layoutPages()
	b := p.Bounds()
	c.PushClip(b)
	defer c.PopClip()
	w, h := b.Width(), b.Height()
	c.DrawRect(b, rgb(p.theme.CodeFill))
	first := p.first()
	last := sort.Search(len(p.boxes), func(i int) bool { return p.boxes[i].Min.Y >= p.scroll+h-pdfBar })
	scale := rasterScale(c)
	keyFor := func(i int) pdfTile {
		r := p.boxes[i]
		return pdfTile{i + 1, max(80, min(2048, int(max(r.Width(), r.Height())*scale)))}
	}
	for k := range p.cache {
		if k.page < first-1 || k.page > last+2 || k != keyFor(k.page-1) {
			delete(p.cache, k)
		}
	}
	for k, cancel := range p.jobs {
		if k.page < first-1 || k.page > last+2 {
			cancel()
		}
	}
	c.PushClip(geometry.NewRect(0, pdfBar, w, h-pdfBar))
	for i := first; i < len(p.boxes); i++ {
		r := p.boxes[i].Translate(geometry.Pt(-p.pan, pdfBar-p.scroll))
		if r.Min.Y >= h {
			break
		}
		k := keyFor(i)
		if img := p.cache[k]; img != nil {
			img.paintAt(c, r)
		} else {
			c.DrawRect(r, widget.ColorWhite)
			p.load(k)
		}
	}
	c.PopClip()
	c.DrawRect(geometry.NewRect(0, 0, w, pdfBar), rgb(p.theme.Surface))
	for _, btn := range p.buttons() {
		c.DrawText(btn.text, btn.box, 14, rgb(p.theme.Ink), false, widget.TextAlignCenter)
	}
	label := p.title
	if len(p.boxes) > 0 {
		label += fmt.Sprintf("   %d / %d", first+1, len(p.boxes))
	}
	c.DrawText(label, geometry.NewRect(12, 0, max(0, w-204), pdfBar), 14, rgb(p.theme.Ink), true, widget.TextAlignLeft)
	if p.status != "" {
		c.DrawRect(geometry.NewRect(0, h-36, w, 36), rgb(p.theme.Surface))
		c.DrawText(p.status, geometry.NewRect(12, h-36, w-24, 36), 14, rgb(p.theme.Ink), false, widget.TextAlignLeft)
	}
}

type pdfButton struct {
	text string
	box  geometry.Rect
}

func (p *PDFReview) buttons() []pdfButton {
	w := p.Bounds().Width()
	var out []pdfButton
	for _, v := range []struct {
		label string
		width float32
	}{{"Add note", 80}, {"Next", 54}, {"Prev", 54}} {
		w -= v.width
		out = append(out, pdfButton{v.label, geometry.NewRect(w, 0, v.width, pdfBar)})
	}
	return out
}
func (p *PDFReview) action(label string) {
	i := p.first()
	switch label {
	case "Prev", "Next":
		if len(p.boxes) > 0 {
			if label == "Prev" {
				i--
			} else {
				i++
			}
			p.scrollTo(p.boxes[min(len(p.boxes)-1, max(0, i))].Min.Y)
		}
	case "Add note":
		if !p.saving && len(p.boxes) > 0 {
			p.adding = !p.adding
			p.status = ""
			if p.adding {
				p.status = "Click a point on the page for your comment."
			}
		}
	}
}
func (p *PDFReview) Event(ctx widget.Context, e event.Event) bool {
	if !p.Open() {
		return false
	}
	switch v := e.(type) {
	case *event.WheelEvent:
		p.scrollTo(p.scroll + WheelScroll(v.DeltaY(), runtime.GOOS == "darwin"))
		if i := p.first(); i < len(p.boxes) {
			edge := max(0, -p.boxes[i].Min.X)
			p.pan = min(edge, max(-edge, p.pan+WheelScroll(v.Delta.X, runtime.GOOS == "darwin")))
		}
	case *event.KeyEvent:
		if !ownsKeyFocus(ctx, p) {
			return false
		}
		if v.IsPress() {
			switch v.Key {
			case event.KeyEscape:
				p.adding = false
				p.status = ""
			case event.KeyPageDown:
				p.scrollTo(p.scroll + p.Bounds().Height() - pdfBar)
			case event.KeyPageUp:
				p.scrollTo(p.scroll - p.Bounds().Height() + pdfBar)
			}
		}
	case *event.MouseEvent:
		if v.MouseType != event.MousePress || v.Button != event.ButtonLeft {
			return true
		}
		if p.OnActivate != nil {
			p.OnActivate()
		}
		for _, b := range p.buttons() {
			if b.box.Contains(v.Position) {
				p.action(b.text)
				invalidate(ctx)
				return true
			}
		}
		pt := v.Position.Add(geometry.Pt(p.pan, p.scroll-pdfBar))
		i := sort.Search(len(p.boxes), func(i int) bool { return p.boxes[i].Max.Y >= pt.Y })
		if i < len(p.boxes) && p.boxes[i].Contains(pt) && v.Position.Y >= pdfBar {
			r := p.boxes[i]
			x, y := (pt.X-r.Min.X)/r.Width(), (pt.Y-r.Min.Y)/r.Height()
			if p.adding {
				p.adding = false
				p.status = ""
				session := p.ctx
				p.prompt(func(text string) {
					if p.Open() && p.ctx == session && strings.TrimSpace(text) != "" {
						p.save(pdfreview.Note{Page: i + 1, X: float64(x), Y: float64(y), Text: text})
					}
				})
			} else {
				for _, n := range p.doc.Pages[i].Notes {
					if math.Abs(n.X-float64(x))*float64(r.Width()) < 26 && math.Abs(n.Y-float64(y))*float64(r.Height()) < 26 {
						p.status = n.Text
						break
					}
				}
			}
		}
	}
	p.SetNeedsRedraw(true)
	invalidate(ctx)
	return true
}
func (p *PDFReview) save(n pdfreview.Note) {
	ctx, src, v := p.ctx, p.src, p.doc.Version
	p.saving = true
	p.status = "Saving…"
	go func() {
		e := src.Add(ctx, v, n)
		var d pdfreview.Document
		if e == nil {
			d, e = src.Inspect(ctx)
		}
		p.post(ctx, func() {
			p.saving = false
			if e != nil {
				p.status = e.Error()
				return
			}
			p.doc = d
			p.status = "Comment saved"
			for k := range p.cache {
				if k.page == n.Page {
					delete(p.cache, k)
				}
			}
			for k, cancel := range p.jobs {
				if k.page == n.Page {
					cancel()
				}
			}
		})
	}()
}

func (p *PDFReview) SetTheme(t theme.Theme) {
	p.theme = t
	p.SetNeedsRedraw(true)
}

func (p *PDFReview) Saving() bool { return p.saving }
func (p *PDFReview) Jump(page int) {
	p.layoutPages()
	if page > 0 && page <= len(p.boxes) {
		p.scrollTo(p.boxes[page-1].Min.Y)
		p.SetNeedsRedraw(true)
	}
}
func (p *PDFReview) Navigation() ([]Heading, []Ref) {
	var h []Heading
	for _, b := range p.doc.Outline {
		h = append(h, Heading{Number: fmt.Sprint(b.Page), Line: b.Page, Text: b.Title, Level: b.Level})
	}
	if len(h) == 0 {
		for i := range p.doc.Pages {
			h = append(h, Heading{Text: fmt.Sprintf("Page %d", i+1), Line: i + 1, Level: 1})
		}
	}
	var refs []Ref
	for _, l := range p.doc.Links {
		label := l.URL
		if label == "" {
			label = fmt.Sprintf("Page %d", l.Target)
		}
		refs = append(refs, Ref{Label: fmt.Sprintf("p%d · %s", l.Page, label), URL: l.URL, Line: l.Target})
	}
	return h, refs
}
