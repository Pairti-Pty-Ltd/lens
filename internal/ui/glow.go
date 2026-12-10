package ui

import (
	"time"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/edit"
)

// GlowDuration is how long lines an outside change touched stay lit.
const GlowDuration = 2500 * time.Millisecond

// glowHold keeps the glow at full strength before it fades.
const glowHold = 300 * time.Millisecond

// glowAlpha is the strongest wash, over the accent colour.
const glowAlpha = 0.30

// Glow marks the lines an outside change landed on and fades them out.
// It waits, unarmed, until a view first shows the document.
type Glow struct {
	Touches []edit.Touch
	Now     func() time.Time
	start   time.Time
	armed   bool
}

// NewGlow returns an unarmed glow over touches. now may be nil for the wall clock.
func NewGlow(touches []edit.Touch, now func() time.Time) *Glow {
	if now == nil {
		now = time.Now
	}
	return &Glow{Touches: touches, Now: now}
}

// Arm starts the fade if it has not started.
func (g *Glow) Arm() {
	if g != nil && !g.armed {
		g.armed = true
		g.start = g.Now()
	}
}

// Armed reports whether a view has shown the change.
func (g *Glow) Armed() bool { return g != nil && g.armed }

// Level is the glow strength, 1 when it lands and 0 once it has faded.
// An unarmed glow is 0.
func (g *Glow) Level() float32 {
	if g == nil || !g.armed {
		return 0
	}
	t := g.Now().Sub(g.start)
	if t < glowHold {
		return 1
	}
	if t >= GlowDuration {
		return 0
	}
	u := 1 - float32(t-glowHold)/float32(GlowDuration-glowHold)
	return u * u
}

// Active reports a glow that still needs frames.
func (g *Glow) Active() bool { return g.Level() > 0 }

// Covers reports a 0-based source line the change produced.
func (g *Glow) Covers(line int) bool {
	for _, t := range g.Touches {
		if line >= t.Line && line < t.Line+t.Count {
			return true
		}
	}
	return false
}

func glowColor(accent uint32, level, strength float32) widget.Color {
	a := uint32(glowAlpha * strength * level * 255)
	return rgba(accent<<8 | min(a, 255))
}

// drawGlowMark is a tick on the right edge for a change outside the view.
func drawGlowMark(canvas widget.Canvas, right, top, height, frac float32, col widget.Color) {
	frac = max(0, min(1, frac))
	y := top + frac*(height-6)
	canvas.DrawRect(geometry.NewRect(right-5, y, 4, 6), col)
}

// SetGlow shows g on this page. Nil clears it.
func (p *Page) SetGlow(g *Glow) {
	p.glow = g
	p.SetNeedsRedraw(true)
}

// Glow is the outside change this page shows.
func (p *Page) Glow() *Glow { return p.glow }

func (p *Page) drawGlow(canvas widget.Canvas, left, width float32, first, last int, viewTop, viewBottom float32) {
	g := p.glow
	level := g.Level()
	if level <= 0 || len(p.lines) == 0 {
		if g != nil && g.Armed() {
			p.glow = nil
		}
		return
	}
	b := p.Bounds()
	wash := glowColor(p.theme.Accent, level, 1)
	line := glowColor(p.theme.Accent, level, 3)
	for i := first; i < last; i++ {
		ln := p.lines[i]
		if ln.src > 0 && g.Covers(ln.src-1) {
			y := b.Min.Y + ln.top + ln.before
			canvas.DrawRect(geometry.NewRect(left-6, y, width+6, p.rowHeight(ln)), wash)
		}
	}
	total := p.contentH()
	for _, t := range g.Touches {
		top, found := float32(0), false
		for _, ln := range p.lines {
			if ln.src == t.Line+1 || ln.src > t.Line+1 {
				top, found = ln.top+ln.before, true
				break
			}
		}
		if !found {
			last := p.lines[len(p.lines)-1]
			top = last.bottom
		}
		if t.Count == 0 {
			canvas.DrawRect(geometry.NewRect(left-6, b.Min.Y+top-1, width+6, 2), line)
		}
		if (top < viewTop || top > viewBottom) && total > 0 {
			drawGlowMark(canvas, b.Max.X, b.Min.Y+viewTop, viewBottom-viewTop, top/total, line)
		}
	}
}

// SetGlow shows g in this editor. Nil clears it.
func (e *Editor) SetGlow(g *Glow) {
	e.glow = g
	e.SetNeedsRedraw(true)
}

// Glow is the outside change this editor shows.
func (e *Editor) Glow() *Glow { return e.glow }

func (e *Editor) drawGlow(canvas widget.Canvas, rows []sourceRow, x float32) {
	g := e.glow
	level := g.Level()
	if level <= 0 || len(rows) == 0 {
		if g != nil && g.Armed() {
			e.glow = nil
		}
		return
	}
	b := e.Bounds()
	lineH := e.lineH()
	wash := glowColor(e.theme.Accent, level, 1)
	mark := glowColor(e.theme.Accent, level, 3)
	firstRow := func(line int) int {
		for i, r := range rows {
			if r.line >= line {
				return i
			}
		}
		return len(rows)
	}
	first := max(0, int(e.scroll/lineH))
	for i := first; i < len(rows); i++ {
		y := b.Min.Y + float32(i)*lineH - e.scroll
		if y >= b.Max.Y {
			break
		}
		if g.Covers(rows[i].line) {
			canvas.DrawRect(geometry.NewRect(x-4, y, b.Max.X-x+4, lineH), wash)
		}
	}
	total := float32(len(rows)) * lineH
	for _, t := range g.Touches {
		top := float32(firstRow(t.Line)) * lineH
		if t.Count == 0 {
			canvas.DrawRect(geometry.NewRect(x-4, b.Min.Y+top-e.scroll-1, b.Max.X-x+4, 2), mark)
		}
		if (top < e.scroll || top >= e.scroll+b.Height()) && total > 0 {
			drawGlowMark(canvas, b.Max.X, b.Min.Y, b.Height(), top/total, mark)
		}
	}
}
