package ui

import (
	"runtime"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/icon"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/theme"
)

const (
	organiserPad   = float32(12)
	organiserRow   = float32(30)
	organiserTop   = float32(92) // Heading, report name and project above the rows.
	organiserGrip  = float32(16)
	organiserSlack = float32(4) // Pointer travel before a press becomes a drag.
)

// OrganiserLabel is the row text for a note: its file name, cut near 40
// characters so a long name does not crowd the controls.
func OrganiserLabel(name string) string {
	const most = 32
	r := []rune(name)
	if len(r) <= most {
		return name
	}
	return string(r[:most-1]) + "…"
}

// OrganiserReport is one report the name switch can open.
type OrganiserReport struct {
	ID, Name string
}

// Organiser is the open report's notes in order. A row is the file name, a
// drag grip, up and down arrows, and a remove control. It does not show the
// note's heading or text.
type Organiser struct {
	widget.WidgetBase
	theme    theme.Theme
	title    string
	project  string
	reportID string
	reports  []OrganiserReport
	rows     []Item
	selected int
	scroll   float32
	drop     int // Insert line, or -1.
	switchOn bool

	press    int // Row under a left press, or -1.
	pressAt  geometry.Point
	dragging bool
	captured bool

	onPick   func(int)
	onMove   func(from, to int)
	onStep   func(int, int)
	onRemove func(int)
	onSwitch func(string)
	onMenu   func(Item, geometry.Point)
}

// NewOrganiser returns an empty organiser.
func NewOrganiser() *Organiser {
	o := &Organiser{theme: theme.Pairti(), drop: -1, press: -1, selected: -1}
	o.SetVisible(true)
	o.SetEnabled(true)
	return o
}

// SetTheme replaces the semantic theme.
func (o *Organiser) SetTheme(t theme.Theme) { o.theme = t; o.SetNeedsRedraw(true) }

// OnPick runs when a row is chosen.
func (o *Organiser) OnPick(fn func(int)) { o.onPick = fn }

// OnMove runs when a row is dragged. to is the insert index before the move.
func (o *Organiser) OnMove(fn func(from, to int)) { o.onMove = fn }

// OnStep runs for the up (-1) and down (1) arrows.
func (o *Organiser) OnStep(fn func(int, int)) { o.onStep = fn }

// OnRemove runs for a row's remove control.
func (o *Organiser) OnRemove(fn func(int)) { o.onRemove = fn }

// OnSwitch runs when another report is chosen from the name.
func (o *Organiser) OnSwitch(fn func(id string)) { o.onSwitch = fn }

// OnMenu runs for a right click on a row. The point is in window coordinates.
func (o *Organiser) OnMenu(fn func(Item, geometry.Point)) { o.onMenu = fn }

// Set replaces the report name, its project, the reports the name switches
// between, and the rows.
func (o *Organiser) Set(id, title, project string, reports []OrganiserReport, rows []Item) {
	o.reportID, o.title, o.project, o.reports, o.rows = id, title, project, reports, rows
	if o.selected >= len(rows) {
		o.selected = -1
	}
	o.clampScroll()
	o.SetNeedsRedraw(true)
}

// Rows is the current rows.
func (o *Organiser) Rows() []Item { return o.rows }

// Select marks a row.
func (o *Organiser) Select(i int) { o.selected = i; o.SetNeedsRedraw(true) }

// SetDrop shows the insert line before row i. A negative i hides it.
func (o *Organiser) SetDrop(i int) {
	if i == o.drop {
		return
	}
	o.drop = i
	o.SetNeedsRedraw(true)
}

// DropIndex is the insert index for a point in window coordinates: the row
// under the pointer, or the end below the last row. ok is false outside the
// organiser.
func (o *Organiser) DropIndex(window geometry.Point) (int, bool) {
	origin := screenOrigin(o)
	b := o.Bounds()
	local := geometry.Pt(window.X-origin.X+b.Min.X, window.Y-origin.Y+b.Min.Y)
	if !o.IsVisible() || !b.Contains(local) {
		return -1, false
	}
	return o.insertAt(local.Y), true
}

func (o *Organiser) insertAt(y float32) int {
	top := o.Bounds().Min.Y + organiserTop - o.scroll
	if y < top {
		return 0
	}
	i := int((y - top) / organiserRow)
	if i >= len(o.rows) {
		return len(o.rows)
	}
	return i
}

// Layout fills the space the parent gives it.
func (o *Organiser) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	return c.BiggestFinite(240, 200)
}

// Draw paints the heading, the report name, and the rows.
func (o *Organiser) Draw(_ widget.Context, canvas widget.Canvas) {
	if !o.IsVisible() {
		return
	}
	b := o.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.PushClip(b)
	canvas.DrawRect(b, rgb(o.theme.Surface))
	muted, ink := rgb(o.theme.Muted), rgb(o.theme.Ink)
	x, w := b.Min.X+organiserPad, b.Width()-organiserPad*2
	drawFace(canvas, "ORGANISER", geometry.NewRect(x, b.Min.Y+10, w, 16), 11, muted, false, o.theme.UIFont)
	name := o.title
	if name == "" {
		name = "No report open"
	}
	chev := geometry.NewRect(b.Max.X-organiserPad-14, b.Min.Y+38, 14, 14)
	if len(o.reports) > 1 {
		icon.Draw(canvas, icon.ChevronDown, chev, muted)
	}
	name = fitRun(canvas, name, 14, ink, o.theme.UIFont, w-20)
	drawFace(canvas, name, geometry.NewRect(x, b.Min.Y+34, w-20, 22), 14, ink, true, o.theme.UIFont)
	drawFace(canvas, o.project, geometry.NewRect(x, b.Min.Y+58, w, 18), o.meta(), muted, false, o.theme.UIFont)
	if o.switchOn {
		y := b.Min.Y + organiserTop
		for _, r := range o.reports {
			col := muted
			if r.ID == o.reportID {
				col = rgb(o.theme.Accent)
			}
			label := fitRun(canvas, r.Name, o.meta(), col, o.theme.UIFont, w)
			drawFace(canvas, label, geometry.NewRect(x, y+6, w, 20), o.meta(), col, false, o.theme.UIFont)
			y += organiserRow
		}
		canvas.PopClip()
		return
	}
	canvas.PushClip(geometry.NewRect(b.Min.X, b.Min.Y+organiserTop, b.Width(), b.Height()-organiserTop))
	y := b.Min.Y + organiserTop - o.scroll
	for i, it := range o.rows {
		row := geometry.NewRect(b.Min.X+4, y, b.Width()-8, organiserRow)
		if i == o.selected {
			canvas.DrawRoundRect(row, rgba(o.theme.Selection), 4)
		}
		o.drawGrip(canvas, geometry.NewRect(x-4, y, organiserGrip, organiserRow))
		left := x - 4 + organiserGrip + 4
		right := o.control(i, 0).Min.X - 4
		col := ink
		label := it.Label
		if it.Missing {
			col = muted
			label += " (missing)"
		}
		label = fitRun(canvas, label, o.meta(), col, o.theme.UIFont, right-left)
		drawFace(canvas, label, geometry.NewRect(left, y+6, right-left, 20), o.meta(), col, false, o.theme.UIFont)
		for c, mark := range []string{"↑", "↓", "×"} {
			mc := muted
			if (c == 0 && i == 0) || (c == 1 && i == len(o.rows)-1) {
				mc = rgb(o.theme.Rule)
			}
			drawFace(canvas, mark, o.control(i, c).TranslateXY(4, 6), 13, mc, false, o.theme.UIFont)
		}
		y += organiserRow
	}
	if o.drop >= 0 && o.drop <= len(o.rows) {
		ly := b.Min.Y + organiserTop - o.scroll + float32(o.drop)*organiserRow
		canvas.DrawRect(geometry.NewRect(x, ly-1, w, 2), rgb(o.theme.Accent))
	}
	canvas.PopClip()
	canvas.PopClip()
}

func (o *Organiser) meta() float32 {
	if o.theme.Meta > 0 {
		return o.theme.Meta
	}
	return 13
}

func (o *Organiser) drawGrip(canvas widget.Canvas, r geometry.Rect) {
	col := rgb(o.theme.Rule)
	cx, cy := r.Min.X+r.Width()/2, r.Min.Y+r.Height()/2
	for dx := float32(-2); dx <= 2; dx += 4 {
		for dy := float32(-4); dy <= 4; dy += 4 {
			canvas.DrawRect(geometry.NewRect(cx+dx-1, cy+dy-1, 2, 2), col)
		}
	}
}

// control is the hit box of row i's up (0), down (1), or remove (2) control.
func (o *Organiser) control(i, which int) geometry.Rect {
	b := o.Bounds()
	y := b.Min.Y + organiserTop - o.scroll + float32(i)*organiserRow
	x := b.Max.X - organiserPad - orderW*3 + float32(which)*orderW
	return geometry.NewRect(x, y, orderW, organiserRow)
}

func (o *Organiser) rowAt(p geometry.Point) int {
	b := o.Bounds()
	if !b.Contains(p) || p.Y < b.Min.Y+organiserTop {
		return -1
	}
	return RowIndex(p.Y, b.Min.Y+organiserTop, o.scroll, organiserRow, len(o.rows))
}

// Event handles the name switch, the row controls, a press-drag to reorder,
// a click to choose a row, a right click, and the wheel.
func (o *Organiser) Event(ctx widget.Context, e event.Event) bool {
	if we, ok := e.(*event.WheelEvent); ok {
		if !o.Bounds().Contains(we.Position) {
			return false
		}
		o.scroll += WheelScroll(we.DeltaY(), runtime.GOOS == "darwin")
		o.clampScroll()
		o.SetNeedsRedraw(true)
		invalidate(ctx)
		return true
	}
	me, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	p := me.Position
	if o.captured && me.MouseType != event.MouseDrag && o.IsScreenOriginValid() {
		// Captured events arrive in window coordinates.
		p = me.Position.Sub(o.ScreenOrigin()).Add(o.Bounds().Min)
	}
	if o.press >= 0 {
		switch me.MouseType {
		case event.MouseMove, event.MouseDrag:
			if !o.dragging && (absf(p.X-o.pressAt.X) > organiserSlack || absf(p.Y-o.pressAt.Y) > organiserSlack) {
				o.dragging = true
			}
			if o.dragging {
				o.SetDrop(o.insertAt(p.Y))
				invalidate(ctx)
			}
			return true
		case event.MouseRelease:
			from := o.press
			to := o.insertAt(p.Y)
			dragged := o.dragging
			o.endPress(ctx)
			if dragged {
				if o.onMove != nil && to != from && to != from+1 {
					o.onMove(from, to)
				}
			} else {
				o.selected = from
				if o.onPick != nil {
					o.onPick(from)
				}
			}
			o.SetNeedsRedraw(true)
			invalidate(ctx)
			return true
		}
	}
	if me.MouseType != event.MousePress || !o.Bounds().Contains(p) {
		return false
	}
	b := o.Bounds()
	if me.Button == event.ButtonRight {
		if i := o.rowAt(p); i >= 0 && o.onMenu != nil && !o.switchOn {
			origin := screenOrigin(o)
			local := p.Sub(b.Min)
			o.onMenu(o.rows[i], geometry.Pt(origin.X+local.X, origin.Y+local.Y))
		}
		return true
	}
	if me.Button != event.ButtonLeft {
		return false
	}
	defer invalidate(ctx)
	defer o.SetNeedsRedraw(true)
	if p.Y >= b.Min.Y+30 && p.Y < b.Min.Y+organiserTop-12 {
		o.switchOn = !o.switchOn && len(o.reports) > 1
		return true
	}
	if o.switchOn {
		o.switchOn = false
		i := int((p.Y - b.Min.Y - organiserTop) / organiserRow)
		if p.Y >= b.Min.Y+organiserTop && i >= 0 && i < len(o.reports) && o.onSwitch != nil && o.reports[i].ID != o.reportID {
			o.onSwitch(o.reports[i].ID)
		}
		return true
	}
	i := o.rowAt(p)
	if i < 0 {
		return true
	}
	for c := 0; c < 3; c++ {
		if !o.control(i, c).Contains(p) {
			continue
		}
		switch {
		case c == 2:
			if o.onRemove != nil {
				o.onRemove(i)
			}
		case c == 0 && i > 0, c == 1 && i < len(o.rows)-1:
			if o.onStep != nil {
				o.onStep(i, 2*c-1)
			}
		}
		return true
	}
	o.press, o.pressAt, o.dragging = i, p, false
	if cap, ok := ctx.(widget.PointerCapturer); ok {
		cap.CapturePointer(o)
		o.captured = true
	}
	return true
}

func (o *Organiser) endPress(ctx widget.Context) {
	if cap, ok := ctx.(widget.PointerCapturer); ok && o.captured {
		cap.ReleasePointer(o)
	}
	o.press, o.dragging, o.captured = -1, false, false
	o.drop = -1
}

func (o *Organiser) clampScroll() {
	most := float32(len(o.rows))*organiserRow - (o.Bounds().Height() - organiserTop)
	if most < 0 {
		most = 0
	}
	o.scroll = max(0, min(o.scroll, most))
}

// Children returns nil.
func (o *Organiser) Children() []widget.Widget { return nil }

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
