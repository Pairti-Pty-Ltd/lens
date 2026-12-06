package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/icon"
	"github.com/gogpu/ui/widget"
	"strings"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/theme"
)

const (
	palW     = float32(640)
	palTitle = float32(32)
	palMeta  = float32(20)
	palGap   = float32(4)
	palPad   = float32(18)
	palQuery = float32(28)
	palShow  = 6
	palIcon  = float32(16)
)

// PaletteHit is one ranked note. Path is for opening. Rel is the short path drawn.
type PaletteHit struct {
	Title   string
	Rel     string
	Snippet string
	Path    string
	Root    string
	Checked *bool // Non-nil for a choice that toggles in place.
}

// Palette is the note query. The sidebar field still filters the tree.
// Each row leads with the document mark. The open row is the title, one path, and one snippet.
type Palette struct {
	widget.WidgetBase
	theme       theme.Theme
	on          bool
	query       string
	hits        []PaletteHit
	at          int
	onQuery     func(string)
	onOpen      func(PaletteHit)
	anchor      geometry.Rect
	choiceTitle string
	choices     []PaletteHit
	pickChoice  func(PaletteHit)
}

// NewPalette returns a hidden palette.
func NewPalette(onQuery func(string), onOpen func(PaletteHit)) *Palette {
	p := &Palette{theme: theme.Pairti(), onQuery: onQuery, onOpen: onOpen}
	p.SetVisible(true)
	p.SetEnabled(true)
	return p
}

// SetTheme replaces the semantic theme.
func (p *Palette) SetTheme(t theme.Theme) {
	p.theme = t
	p.SetNeedsRedraw(true)
}

// Show opens an empty query.
func (p *Palette) Show() {
	p.on = true
	p.query = ""
	p.hits = nil
	p.at = 0
	p.SetNeedsRedraw(true)
}

// Hide closes the palette.
func (p *Palette) Hide() {
	if !p.on {
		return
	}
	p.on = false
	p.choices = nil
	p.pickChoice = nil
	p.choiceTitle = ""
	p.SetNeedsRedraw(true)
}

// Shown reports whether the palette is open.
func (p *Palette) Shown() bool { return p.on }

// SetHits replaces the rows for the current query.
func (p *Palette) SetHits(hits []PaletteHit) {
	if p.pickChoice != nil {
		return
	}
	p.hits = hits
	if p.at >= len(hits) {
		p.at = 0
	}
	p.SetNeedsRedraw(true)
}

// Query is the text in the field.
func (p *Palette) Query() string { return p.query }

// Layout fills the window.
func (p *Palette) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	return c.BiggestFinite(800, 600)
}

// Draw paints the query once and the selected note's path and snippet.
func (p *Palette) Draw(_ widget.Context, canvas widget.Canvas) {
	if !p.on || canvas == nil {
		return
	}
	card := p.card()
	canvas.PushClip(card.Expand(5))
	defer canvas.PopClip()
	drawPopupCard(canvas, card, p.theme, 12)
	q := p.query
	col := rgb(p.theme.Ink)
	if q == "" {
		q = "Search notes"
		if p.pickChoice != nil {
			q = p.choiceTitle
		}
		col = rgb(p.theme.Muted)
	}
	qx := card.Min.X + palPad
	qw := card.Width() - palPad*2
	querySize := float32(17)
	if p.pickChoice != nil {
		querySize = 14
	}
	drawFace(canvas, q, geometry.NewRect(qx, card.Min.Y+palPad, qw, palQuery), querySize, col, false, p.theme.UIFont)
	if p.query != "" {
		caret := textWidth(canvas, p.query, querySize, rgb(p.theme.Ink), false, p.theme.UIFont)
		canvas.DrawRect(geometry.NewRect(qx+caret+1, card.Min.Y+palPad+1, 1, 18), rgb(p.theme.Accent))
	}
	ruleY := card.Min.Y + palPad + palQuery
	canvas.DrawLine(geometry.Pt(qx, ruleY), geometry.Pt(qx+qw, ruleY), rgb(p.theme.Rule), 1)
	ink := rgb(p.theme.Ink)
	muted := rgb(p.theme.Muted)

	for _, row := range p.rows(card) {
		h := p.hits[row.i]
		titleY := row.y
		iconY := row.y + (palTitle-palIcon)/2
		if row.i == p.at {
			canvas.DrawRoundRect(geometry.NewRect(card.Min.X+8, row.y, card.Width()-16, row.h), mixHex(p.theme.Surface, p.theme.Ink, 0.12), 8)
			if p.pickChoice == nil {
				titleY = row.y + 6
			}
			iconY = titleY + (palTitle-palIcon)/2
		}
		tx := qx + palIcon + 12
		size, titleHeight := float32(15), palTitle
		if p.pickChoice != nil {
			size, titleHeight = 13, row.h
			iconY = row.y + (row.h-palIcon)/2
			if h.Checked == nil {
				tx = qx
			}
		}
		tw := card.Max.X - palPad - tx
		if p.pickChoice == nil {
			p.mark(canvas, h.Path, qx, iconY)
		} else if h.Checked != nil {
			box := geometry.NewRect(qx, iconY, palIcon, palIcon)
			canvas.StrokeRoundRect(box, muted, 3, 1)
			if *h.Checked {
				a := box.Min
				canvas.DrawLine(a.Add(geometry.Pt(3, 8)), a.Add(geometry.Pt(7, 12)), ink, 2)
				canvas.DrawLine(a.Add(geometry.Pt(7, 12)), a.Add(geometry.Pt(13, 4)), ink, 2)
			}
		}
		title := fitTail(canvas, h.Title, tw, size, ink, p.theme.UIFont)
		drawFace(canvas, title, geometry.NewRect(tx, titleY, tw, titleHeight), size, ink, false, p.theme.UIFont)
		if row.i != p.at || p.pickChoice != nil {
			continue
		}
		rel := fitMiddle(canvas, h.Rel, tw, 13, muted, p.theme.UIFont)
		drawFace(canvas, rel, geometry.NewRect(tx, titleY+palTitle, tw, palMeta), 13, muted, false, p.theme.UIFont)
		snip := fitTail(canvas, h.Snippet, tw, 13, muted, p.theme.UIFont)
		if snip != "" {
			drawFace(canvas, snip, geometry.NewRect(tx, titleY+palTitle+palMeta, tw, palMeta), 13, muted, false, p.theme.UIFont)
		}
	}
}

// Event edits the query and opens the selected note.
func (p *Palette) Event(ctx widget.Context, ev event.Event) bool {
	if !p.on {
		return false
	}
	ke, ok := ev.(*event.KeyEvent)
	if ok && ke.IsPress() {
		switch ke.Key {
		case event.KeyEscape:
			p.Hide()
		case event.KeyEnter:
			p.open()
		case event.KeyDown:
			if p.at+1 < len(p.hits) {
				p.at++
			}
		case event.KeyUp:
			if p.at > 0 {
				p.at--
			}
		case event.KeyBackspace:
			r := []rune(p.query)
			if len(r) > 0 {
				p.query = string(r[:len(r)-1])
				p.at = 0
				p.updateQuery()
			}
		default:
			if ke.Rune >= 32 && !ke.IsSuper() && !ke.IsCtrl() {
				p.query += string(ke.Rune)
				p.at = 0
				p.updateQuery()
			}
		}
		p.SetNeedsRedraw(true)
		invalidate(ctx)
		return true
	}
	me, ok := ev.(*event.MouseEvent)
	if !ok || me.MouseType != event.MousePress || me.Button != event.ButtonLeft {
		return true
	}
	card := p.card()
	if !card.Contains(me.Position) {
		p.Hide()
		invalidate(ctx)
		return true
	}
	if i, ok := p.hitAt(me.Position.Y); ok {
		p.at = i
		p.open()
	}
	invalidate(ctx)
	return true
}

// Children returns nil.
func (p *Palette) Children() []widget.Widget { return nil }

func (p *Palette) open() {
	if p.at < 0 || p.at >= len(p.hits) {
		return
	}
	hit := p.hits[p.at]
	if p.pickChoice != nil && hit.Checked != nil {
		*hit.Checked = !*hit.Checked
		p.SetNeedsRedraw(true)
		return
	}
	open := p.onOpen
	if p.pickChoice != nil {
		open = p.pickChoice
	}
	p.Hide()
	if open != nil {
		open(hit)
	}
}

func (p *Palette) span() float32 {
	w := palW
	win := p.Bounds()
	if win.Width() > 48 && win.Width() < w+32 {
		w = win.Width() - 32
	}
	if w < 320 {
		w = 320
	}
	return w
}

func (p *Palette) card() geometry.Rect {
	w := p.span()
	h := palPad + palQuery + 12 + palPad
	start, end := p.window()
	for i := start; i < end; i++ {
		h += p.blockH(i)
		if i+1 < end {
			h += palGap
		}
	}
	win := p.Bounds()
	if p.pickChoice != nil {
		w = min(300, max(1, win.Width()-16))
		a := p.anchor.Translate(win.Min.Sub(screenOrigin(p)))
		x := max(win.Min.X+8, min(a.Min.X, win.Max.X-8-w))
		y := a.Max.Y + 4
		if y+h > win.Max.Y-8 && a.Min.Y-win.Min.Y > win.Max.Y-a.Max.Y {
			y = a.Min.Y - 4 - h
		}
		y = max(win.Min.Y+8, min(y, win.Max.Y-8-h))
		return geometry.NewRect(x, y, w, h)
	}
	x := win.Min.X + (win.Width()-w)/2
	y := win.Min.Y + 64
	if x < win.Min.X+16 {
		x = win.Min.X + 16
	}
	return geometry.NewRect(x, y, w, h)
}

func (p *Palette) blockH(i int) float32 {
	if p.pickChoice != nil {
		return 26
	}
	if i == p.at {
		return 6 + palTitle + palMeta + palMeta + 6
	}
	return palTitle
}

type palPlace struct {
	i    int
	y, h float32
}

func (p *Palette) rows(card geometry.Rect) []palPlace {
	start, end := p.window()
	y := card.Min.Y + palPad + palQuery + 12
	out := make([]palPlace, 0, end-start)
	for i := start; i < end; i++ {
		h := p.blockH(i)
		out = append(out, palPlace{i: i, y: y, h: h})
		y += h + palGap
	}
	return out
}

func (p *Palette) mark(canvas widget.Canvas, path string, x, y float32) {
	box := geometry.NewRect(x, y, palIcon, palIcon)
	if doc.IsTypst(path) {
		icon.Draw(canvas, iconFile, box, rgb(p.theme.Muted))
		return
	}
	icon.DrawMulti(canvas, icon.FileMD, box, icon.Palette{
		icon.KeyPrimary:  rgb(p.theme.Muted),
		icon.KeyMarkdown: rgb(p.theme.Accent),
	})
}

func (p *Palette) window() (int, int) {
	if len(p.hits) == 0 {
		return 0, 0
	}
	if p.at < 0 {
		p.at = 0
	}
	if p.at >= len(p.hits) {
		p.at = len(p.hits) - 1
	}
	limit := palShow
	if p.pickChoice != nil {
		limit = max(1, min(12, int((p.Bounds().Height()-16-palPad*2-palQuery-12+palGap)/(26+palGap))))
	}
	start := 0
	if p.at >= limit {
		start = p.at - limit + 1
	}
	end := start + limit
	if end > len(p.hits) {
		end = len(p.hits)
	}
	return start, end
}

func (p *Palette) hitAt(y float32) (int, bool) {
	for _, row := range p.rows(p.card()) {
		if y >= row.y && y < row.y+row.h {
			return row.i, true
		}
	}
	return 0, false
}

func fitTail(canvas widget.Canvas, text string, width, size float32, col widget.Color, family string) string {
	if text == "" || textWidth(canvas, text, size, col, false, family) <= width {
		return text
	}
	r := []rune(text)
	for n := len(r) - 1; n > 4; n-- {
		s := string(r[:n]) + "…"
		if textWidth(canvas, s, size, col, false, family) <= width {
			return s
		}
	}
	return "…"
}

func (p *Palette) Choose(title string, anchor geometry.Rect, choices []PaletteHit, pick func(PaletteHit)) {
	p.Show()
	p.anchor = anchor
	p.choiceTitle, p.choices, p.pickChoice = title, choices, pick
	p.updateQuery()
}
func (p *Palette) updateQuery() {
	if p.pickChoice == nil {
		if p.onQuery != nil {
			p.onQuery(p.query)
		}
		return
	}
	p.hits = nil
	query := strings.ToLower(p.query)
	for _, h := range p.choices {
		if strings.Contains(strings.ToLower(h.Title), query) {
			p.hits = append(p.hits, h)
		}
	}
}
