package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/session"
	"pairti-lense/internal/theme"
)

// Pair lays out editor panes in a binary tree. Every child widget is placed
// in this surface's coordinates, so moving a leaf preserves its viewport.
type Pair struct {
	widget.WidgetBase
	Tree           *session.Pane
	panes          map[int]widget.Widget
	boxes          map[*session.Pane]geometry.Rect
	bars           map[*session.Pane]geometry.Rect
	theme          theme.Theme
	resize         *session.Pane
	moving, target *session.Pane
	captured       bool
	down, before   bool
	preview        geometry.Rect
	OnChange       func()
	OnFocus        func(int)
}

func NewPair(a, b widget.Widget) *Pair {
	p := &Pair{Tree: &session.Pane{}, panes: map[int]widget.Widget{}, theme: theme.Pairti()}
	p.SetVisible(true)
	p.SetEnabled(true)
	p.Attach(0, a)
	p.Attach(1, b)
	return p
}

func (p *Pair) Attach(id int, w widget.Widget) {
	p.panes[id] = w
	if s, ok := w.(interface{ SetParent(widget.Widget) }); ok {
		s.SetParent(p)
	}
}

func (p *Pair) Forget(id int) { delete(p.panes, id) }

func (p *Pair) Changed() { p.MarkNeedsLayout(); p.SetNeedsRedraw(true) }

func (p *Pair) SetTheme(t theme.Theme) { p.theme = t; p.SetNeedsRedraw(true) }

func (p *Pair) Split() bool { return p.Tree.First != nil }

func (p *Pair) SetSplit(on bool) {
	if on == p.Split() {
		return
	}
	if on {
		p.Tree.Divide(1, false, false)
	} else {
		p.Tree = &session.Pane{}
	}
	p.Changed()
}

func (p *Pair) Layout(ctx widget.Context, c geometry.Constraints) geometry.Size {
	size := c.BiggestFinite(800, 600)
	p.boxes = map[*session.Pane]geometry.Rect{}
	p.bars = map[*session.Pane]geometry.Rect{}
	p.layout(ctx, p.Tree, geometry.NewRect(0, 0, size.Width, size.Height))
	return size
}

func (p *Pair) layout(ctx widget.Context, n *session.Pane, r geometry.Rect) {
	p.boxes[n] = r
	if n.First == nil {
		place(ctx, p.panes[n.ID], r)
		return
	}
	a, b, bar := r, r, r
	if n.Down {
		gap := min(splitDivider, r.Height())
		a.Max.Y = r.Min.Y + (r.Height()-gap)*n.Fraction
		b.Min.Y = a.Max.Y + gap
		bar.Min.Y = a.Max.Y
		bar.Max.Y = b.Min.Y
	} else {
		gap := min(splitDivider, r.Width())
		a.Max.X = r.Min.X + (r.Width()-gap)*n.Fraction
		b.Min.X = a.Max.X + gap
		bar.Min.X = a.Max.X
		bar.Max.X = b.Min.X
	}
	p.bars[n] = bar
	p.layout(ctx, n.First, a)
	p.layout(ctx, n.Second, b)
}

func (p *Pair) Draw(ctx widget.Context, c widget.Canvas) {
	c.PushTransform(p.Bounds().Min)
	defer c.PopTransform()
	for _, id := range p.Tree.Leaves() {
		w := p.panes[id]
		if w == nil {
			continue
		}
		r := p.boxes[p.Tree.Find(id)]
		c.PushClip(r)
		widget.StampScreenOrigin(w, c)
		widget.DrawChild(w, ctx, c)
		if p.Split() {
			g := grip(r)
			c.DrawRect(g, rgb(p.theme.Surface))
			drawFace(c, "⠿", g, p.theme.Meta, rgb(p.theme.Muted), false, p.theme.UIFont)
		}
		c.PopClip()
	}
	for n, b := range p.bars {
		if n.Down {
			y := (b.Min.Y + b.Max.Y) / 2
			c.DrawLine(geometry.Pt(b.Min.X, y), geometry.Pt(b.Max.X, y), rgb(p.theme.Rule), 1)
		} else {
			x := (b.Min.X + b.Max.X) / 2
			c.DrawLine(geometry.Pt(x, b.Min.Y), geometry.Pt(x, b.Max.Y), rgb(p.theme.Rule), 1)
		}
	}
	if p.target != nil {
		c.StrokeRoundRect(p.preview, rgb(p.theme.Accent), 2, 3)
	}
}

func grip(r geometry.Rect) geometry.Rect {
	return geometry.NewRect(max(r.Min.X, r.Max.X-20), r.Min.Y, min(20, r.Width()), min(tabH, r.Height()))
}

func (p *Pair) leaf(pt geometry.Point) *session.Pane {
	for n, b := range p.boxes {
		if n.First == nil && b.Contains(pt) {
			return n
		}
	}
	return nil
}

func (p *Pair) dropTarget(pt geometry.Point) {
	p.target = nil
	n := p.leaf(pt)
	if n == nil || n == p.moving {
		return
	}
	r := p.boxes[n]
	if r.IsEmpty() {
		return
	}
	x, y := (pt.X-r.Min.X)/r.Width(), (pt.Y-r.Min.Y)/r.Height()
	dx, dy := min(x, 1-x), min(y, 1-y)
	if min(dx, dy) > .28 {
		return
	}
	p.target = n
	p.down = dy < dx
	if p.down {
		p.before = y < .5
		if p.before {
			r.Max.Y -= r.Height() / 2
		} else {
			r.Min.Y += r.Height() / 2
		}
	} else {
		p.before = x < .5
		if p.before {
			r.Max.X -= r.Width() / 2
		} else {
			r.Min.X += r.Width() / 2
		}
	}
	p.preview = r
}

func (p *Pair) finish(ctx widget.Context) {
	if cap, ok := ctx.(widget.PointerCapturer); ok && p.captured {
		cap.ReleasePointer(p)
	}
	p.captured = false
	p.moving = nil
	p.target = nil
	p.resize = nil
	p.Changed()
	invalidate(ctx)
}

func (p *Pair) Event(ctx widget.Context, e event.Event) bool {
	if k, ok := e.(*event.KeyEvent); ok {
		if p.moving != nil && k.Key == event.KeyEscape {
			p.finish(ctx)
			return true
		}
		for _, w := range p.Children() {
			if w.Event(ctx, e) {
				return true
			}
		}
		return false
	}
	if wheel, ok := e.(*event.WheelEvent); ok {
		cp := *wheel
		cp.Position = wheel.Position.Sub(p.Bounds().Min)
		return p.dispatch(ctx, &cp, cp.Position)
	}
	m, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	pt := m.Position.Sub(p.Bounds().Min)
	if p.captured && p.IsScreenOriginValid() && m.MouseType != event.MouseDrag {
		pt = m.Position.Sub(p.ScreenOrigin())
	}
	if p.resize != nil || p.moving != nil {
		if m.MouseType == event.MouseRelease {
			if p.moving != nil {
				p.dropTarget(pt)
				if p.target != nil {
					id, target := p.moving.ID, p.target.ID
					p.Tree.Remove(id)
					p.Tree.Find(target).Divide(id, p.down, p.before)
					if p.OnFocus != nil {
						p.OnFocus(id)
					}
				}
			}
			p.finish(ctx)
			if p.OnChange != nil {
				p.OnChange()
			}
			return true
		}
		if m.MouseType == event.MouseMove || m.MouseType == event.MouseDrag {
			// The browser bridge may omit button flags on captured moves.
			// Capture ends on release (including the window's synthetic release).
			if n := p.resize; n != nil {
				r := p.boxes[n]
				pos, total := pt.X-r.Min.X, r.Width()
				if n.Down {
					pos, total = pt.Y-r.Min.Y, r.Height()
				}
				usable := max(1, total-splitDivider)
				limit := min(float32(80)/usable, 0.45)
				n.Fraction = max(limit, min(1-limit, (pos-splitDivider/2)/usable))
				p.Changed()
			} else {
				p.dropTarget(pt)
				p.SetNeedsRedraw(true)
			}
			invalidate(ctx)
			return true
		}
	}
	press := m.MouseType == event.MousePress && m.Button == event.ButtonLeft
	for n, b := range p.bars {
		if b.Contains(pt) {
			if ctx != nil {
				if n.Down {
					ctx.SetCursor(widget.CursorResizeNS)
				} else {
					offerResize(ctx)
				}
			}
			if press {
				p.resize = n
			}
			break
		}
	}
	if n := p.leaf(pt); n != nil && p.Split() {
		r := p.boxes[n]
		if press && pt.Y >= r.Min.Y+tabH && p.OnFocus != nil {
			p.OnFocus(n.ID)
		}
		if grip(r).Contains(pt) && m.MouseType == event.MouseMove {
			offerTip(ctx, p.theme, "Drag to move pane", grip(r).Translate(screenOrigin(p)))
			return true
		}
		if press && pt.Y < r.Min.Y+tabH {
			if !grip(r).Contains(pt) {
				cp := *m
				cp.Position = pt
				if p.dispatch(ctx, &cp, pt) {
					return true
				}
			}
			p.moving = n
		}
	}
	if p.resize != nil || p.moving != nil {
		if cap, ok := ctx.(widget.PointerCapturer); ok {
			cap.CapturePointer(p)
			p.captured = true
		}
		return true
	}
	cp := *m
	cp.Position = pt
	return p.dispatch(ctx, &cp, pt)
}

func (p *Pair) dispatch(ctx widget.Context, e event.Event, pt geometry.Point) bool {
	if n := p.leaf(pt); n != nil {
		if w := p.panes[n.ID]; w != nil {
			return w.Event(ctx, e)
		}
	}
	return false
}

func (p *Pair) Children() []widget.Widget {
	var out []widget.Widget
	for _, id := range p.Tree.Leaves() {
		if w := p.panes[id]; w != nil {
			out = append(out, w)
		}
	}
	return out
}

// Neighbor prefers the closest pane across the requested edge, then the one
// with the largest shared edge. Tree order breaks ties between equal halves.
func (p *Pair) Neighbor(id int, dir rune) int {
	src := p.boxes[p.Tree.Find(id)]
	best := id
	distance := float32(geometry.Infinity)
	overlap := float32(0)
	for _, other := range p.Tree.Leaves() {
		if other == id {
			continue
		}
		r := p.boxes[p.Tree.Find(other)]
		var gap, span float32
		switch dir {
		case 'l', 'h':
			gap = r.Min.X - src.Max.X
			if dir == 'h' {
				gap = src.Min.X - r.Max.X
			}
			span = min(src.Max.Y, r.Max.Y) - max(src.Min.Y, r.Min.Y)
		case 'j', 'k':
			gap = r.Min.Y - src.Max.Y
			if dir == 'k' {
				gap = src.Min.Y - r.Max.Y
			}
			span = min(src.Max.X, r.Max.X) - max(src.Min.X, r.Min.X)
		default:
			return id
		}
		if gap >= 0 && span > 0 && (gap < distance || gap == distance && span > overlap) {
			best, distance, overlap = other, gap, span
		}
	}
	return best
}
