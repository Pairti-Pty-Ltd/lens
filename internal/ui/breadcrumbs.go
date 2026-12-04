package ui

import (
	"path/filepath"
	"slices"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/theme"
)

// Breadcrumbs shows the current note and reveals its project ancestors in Files.
type Breadcrumbs struct {
	widget.WidgetBase
	root, path string
	theme      theme.Theme
	reveal     func(string)
	hits       []folderHit
}

type folderHit struct {
	path   string
	bounds geometry.Rect
}

func NewBreadcrumbs(t theme.Theme, reveal func(string)) *Breadcrumbs {
	b := &Breadcrumbs{theme: t, reveal: reveal}
	b.SetVisible(true)
	b.SetEnabled(true)
	return b
}

func (b *Breadcrumbs) Set(root, path string) {
	if b.path == path && b.root == root {
		return
	}
	b.root, b.path = root, path
	b.hits = nil
	b.MarkNeedsLayout()
	b.SetNeedsRedraw(true)
}
func (b *Breadcrumbs) SetTheme(t theme.Theme) { b.theme = t; b.SetNeedsRedraw(true) }
func (b *Breadcrumbs) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	h := float32(0)
	if b.path != "" {
		h = 24
	}
	return c.Constrain(geometry.Sz(c.BiggestFinite(320, 24).Width, h))
}
func (b *Breadcrumbs) Draw(_ widget.Context, c widget.Canvas) {
	b.hits = b.hits[:0]
	if b.path == "" || b.Bounds().IsEmpty() {
		return
	}
	rect := b.Bounds()
	c.PushClip(rect)
	defer c.PopClip()
	c.DrawRect(rect, rgb(b.theme.Surface))
	x := rect.Min.X + 10
	font := b.theme.UIFont
	size := b.theme.Meta
	color := rgb(b.theme.Muted)
	width := func(s string) float32 { return textWidth(c, s, size, color, false, font) }
	separator := " › "
	sep := width(separator)
	paths := []string{b.path}
	remaining := rect.Max.X - x - 8 - width(filepath.Base(b.path))
	if rel, err := filepath.Rel(b.root, b.path); b.root != "" && err == nil && filepath.IsLocal(rel) {
		for path := b.path; path != b.root; {
			parent := filepath.Dir(path)
			w := width(filepath.Base(parent)) + sep
			if w > remaining || parent == path {
				break
			}
			remaining -= w
			paths = append(paths, parent)
			path = parent
		}
	}
	slices.Reverse(paths)
	for _, path := range paths {
		label := fitMeasured(c, filepath.Base(path), rect.Max.X-x-6, size, font, color)
		w := width(label)
		r := geometry.NewRect(x, rect.Min.Y, w, rect.Height())
		if path == b.path {
			color = rgb(b.theme.Ink)
		}
		drawFace(c, label, r, size, color, false, font)
		if path != b.path {
			b.hits = append(b.hits, folderHit{path, r})
			drawFace(c, separator, geometry.NewRect(x+w, rect.Min.Y, sep, rect.Height()), size, color, false, font)
		}
		x += w + sep
	}
}
func (b *Breadcrumbs) Event(ctx widget.Context, e event.Event) bool {
	m, ok := e.(*event.MouseEvent)
	if !ok || m.MouseType != event.MousePress || m.Button != event.ButtonLeft {
		return false
	}
	for _, h := range b.hits {
		if h.bounds.Contains(m.Position) {
			b.reveal(h.path)
			invalidate(ctx)
			return true
		}
	}
	return false
}
func (b *Breadcrumbs) Children() []widget.Widget { return nil }
