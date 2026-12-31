// Package ui draws a Markdown file as text on a GoGPU scroll surface.
package ui

import (
	"context"
	"errors"
	"image"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/icon"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/diagram"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/theme"
)

const (
	readNum     = float32(40) // source line, right aligned
	readTag     = float32(28) // h1, h2, …
	readGutter  = readNum + readTag
	quotePad    = float32(10)
	diagramMaxH = float32(2400)
	// Formatted paragraphs and lists use more leading than tables and source rows.
	proseLead   = float32(1.5)
	compactLead = float32(1.3)
	// interAscent is Inter Regular's (ascent - (ascent+descent)/2) / em.
	// DrawStyledText centers the em box in the rect, so a smaller face in
	// the same rect sits above the row's baseline by this fraction of the
	// size difference.
	interAscent = float32(0.9688 - 1.210/2)
)

// Page is the rendered Markdown. The first heading is the document title,
// so the caller does not paint that title again above the page.
type Page struct {
	glow          *Glow // outside change fading out
	grid          *gridEdit
	OnApplyTable  func(*TableSelection, geometry.Rect)
	OnTableColumn func(*TableSelection, int, geometry.Rect)
	tableViews    map[string]*TableSelection
	tableSizes    map[int]*tableSize
	anchor        Passage
	readingWidth  theme.ReadingWidth
	widget.WidgetBase
	wrapWidth       float32
	lineNumbers     bool
	blocks          []doc.Block
	fenceColors     map[fenceSource][][]doc.Span
	lines           []rendered
	theme           theme.Theme
	imageScale      float32
	dir             string
	path            string
	pics            map[string]*cachedPic
	picBytes        int
	picClock        int
	remoteLeft      int
	diagramWorker   *DiagramWorker
	waitingDiagrams bool
	diagrams        map[string]diagramHit
	hits            []linkHit
	// measure is the width of a run in the face that draws it. Layout before
	// the first draw uses a stand-in. A short stand-in lets the line run
	// under the scrollbar.
	nativeCode *pageTextCache
	widths     *runWidths
	offsets    *offsetCache
	positions  widget.TextCaretPositioner
	measure    func(text string, size float32, bold bool, family string) float32
	follow     func(string)
	buf        *edit.Buffer
	openLine   int

	onEdit          func()
	onSave          func()
	onCmd           func(string)
	onWin           func(rune)
	dragging        bool
	dragAnchor      int
	expandedComment int
	frontExpanded   bool
	onScroll        func(float32)
}

type linkHit struct {
	url  string
	rect geometry.Rect
}

type diagramHit struct {
	job    *diagramJob
	fitted image.Image
	img    image.Image
	err    error
}

type piece struct {
	sourceLine, sourceCol              int // position of a formatted text run before its markup is revealed
	text                               string
	size                               float32
	bold, italic, strike, code, marked bool
	bullet, box, checked               bool
	depth                              int
	leftInset, rightInset              float32
	pad                                float32 // blank advance, for a hanging indent
	baseline                           bool    // a smaller run that sits on the row's baseline
	color                              widget.Color
	family                             string
	img                                *cachedPic
	imgW, imgH                         float32
	link                               string
}

type rendered struct {
	tableMenu                *TableSelection
	tableCount               string
	prose                    bool
	top, bottom              float32
	quoteStart, quoteEnd     int
	cardStart, cardEnd       int
	comment, commentExpanded bool
	inset                    float32 // horizontal inset from the full content column
	shift                    float32 // x of the first piece from the text column; negative for a hanging marker
	pieces                   []piece
	cells                    []string
	cellLinks                []string
	cellLines                [][][]piece // column, visual line, styled run
	cols                     []float32   // shared table column widths
	wrap                     [][]string  // cell text wrapped to cols
	figure                   bool
	tableH                   float32
	headerless               bool
	pipeCells                [][2]int
	activeCell               int // one-based column showing source
	gridFirst, gridRow       int
	gridCell                 bool
	tableEnd                 bool
	rule                     bool
	gap                      bool
	quoteLine                int
	num                      int
	src                      int // source line this row belongs to, even when the number is not drawn
	col                      int // rune offset of this row in that source line
	gutter                   string
	lang                     string
	before                   float32
	fill                     widget.Color
	yaml                     int // 1 badge, 2 body line, 3 closing fence
	img                      image.Image
	imgW                     float32
	imgH                     float32
}

func (ln rendered) textInset() float32 {
	if ln.quoteLine != 0 {
		return quotePad
	}
	if ln.yaml >= 2 {
		return 12
	}
	return 0
}

// NewPage returns an empty page.
func NewPage() *Page {
	loadSourceFont()
	p := &Page{theme: theme.Pairti(), imageScale: 1}
	p.SetVisible(true)
	p.SetEnabled(true)
	return p
}

// SetImageScale scales all rendered images and diagrams proportionally.
func (p *Page) SetImageScale(scale float32) {
	if scale <= 0 {
		scale = 1
	}
	if p.imageScale == scale {
		return
	}
	p.imageScale = scale
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

func (p *Page) imgScale() float32 {
	if p.imageScale <= 0 {
		return 1
	}
	return p.imageScale
}

// SetLineNumbers shows source coordinates and heading tags together.
func (p *Page) SetLineNumbers(on bool) {
	if p.lineNumbers == on {
		return
	}
	p.lineNumbers = on
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

func (p *Page) gutterWidth() float32 {
	if p.lineNumbers {
		return readGutter
	}
	return 16 // leaves room for the quote bar
}

// SetTheme replaces the semantic theme.
func (p *Page) SetTheme(t theme.Theme) {
	if p.theme != t {
		p.tableSizes = nil
	}
	p.theme = t
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

// SetBlocks replaces the rendered document and asks for layout.
// Relative images resolve only after SetSource.
func (p *Page) SetBlocks(blocks []doc.Block) {
	p.blocks = blocks
	p.tableSizes = nil
	p.fenceColors = nil
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

// SetFollow is called with the destination when a link is clicked.
func (p *Page) SetWindow(fn func(rune)) { p.onWin = fn }

func (p *Page) SetFollow(fn func(string)) { p.follow = fn }

// SetInline wires preview editing. onEdit runs when the open line changes.
// onSave runs for Cmd-S or Ctrl-S. onCmd runs a finished : command.
func (p *Page) SetInline(onEdit, onSave func(), onCmd func(string)) {
	p.onEdit = onEdit
	p.onSave = onSave
	p.onCmd = onCmd
}

// OnScroll receives the vertical offset requested by page navigation.
// The scroll view owns the thumb. The page only reports the offset.
func (p *Page) OnScroll(fn func(float32)) { p.onScroll = fn }

// ModeName is View, Edit, or Command while a line is open.
func (p *Page) ModeName() string {
	if p.grid != nil {
		return "Edit cell"
	}
	if p.buf == nil {
		return ""
	}
	return p.buf.Modal.Name()
}

// Command is the text after the colon.
func (p *Page) Command() string {
	if p.buf == nil {
		return ""
	}
	return p.buf.Modal.Cmd
}

// CommandOn reports whether the : line is open.
func (p *Page) CommandOn() bool { return p.openLine > 0 && p.buf.Modal.Mode == edit.ModeCommand }

// Close leaves the open line and returns to the reading view.
func (p *Page) Close() {
	p.FinishGrid()
	p.openLine = 0
	p.anchor = Passage{}
	if p.buf != nil {
		p.buf.EndGroup()
		p.buf.Modal.Reset()
	}
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

// UseBuffer is the document the preview edits. A different buffer closes the open line.
func (p *Page) UseBuffer(b *edit.Buffer) {
	if p.buf != b {
		p.tableSizes = nil
		p.FinishGrid()
		p.dragging = false
		p.anchor = Passage{}
		p.expandedComment = 0
		p.frontExpanded = false
		p.openLine = 0
	}
	p.buf = b
}

// Buffer is the text being edited in the preview, or nil.
func (p *Page) Buffer() *edit.Buffer { return p.buf }

// Open reports whether a source line is showing its Markdown.
func (p *Page) Open() bool { return p.openLine > 0 }

// OpenLine is the 1-based source line showing Markdown, or 0.
func (p *Page) OpenLine() int { return p.openLine }

// Reopen shows line as Markdown again after a save.
func (p *Page) Reopen(line int) {
	if p.buf == nil || line <= 0 {
		p.openLine = 0
		return
	}
	n := len(p.buf.Lines())
	if line > n {
		line = n
	}
	p.openLine = line
	if line > 1 && p.kindAt(line) == "front" {
		p.frontExpanded = true
	}
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

// IsFocusable reports that an open document can take the caret.
func (p *Page) IsFocusable() bool {
	return p.buf != nil && p.IsVisible() && p.IsEnabled()
}

// SetPath is the open file. An edit highlights source again from this path.
func (p *Page) SetPath(path string) {
	if p.path != path {
		p.widths = nil
		p.expandedComment = 0
		p.frontExpanded = false
		if p.onScroll != nil {
			p.onScroll(0)
		}
	}
	p.path = path
}

// SetSource is the open document: dir is the file's directory, used to
// resolve inline images. It drops the decode cache so a replaced file is read.
func (p *Page) SetSource(dir string, blocks []doc.Block) {
	if p.buf == nil {
		p.frontExpanded = false
	}
	p.expandedComment = 0
	p.dir = dir
	if p.path == "" {
		p.widths = nil
	}
	if p.nativeCode != nil {
		p.nativeCode.runs = nil
	}
	p.pics = nil
	p.picBytes, p.picClock = 0, 0
	p.diagrams = nil
	p.remoteLeft = maxRemote
	p.openLine = 0
	p.anchor = Passage{}
	p.SetBlocks(blocks)
}

// Layout wraps the blocks to the available width.
func (p *Page) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	width := constraints.MaxWidth
	if width <= 0 || width >= geometry.Infinity {
		width = 880
	}
	content := width - p.gutterWidth()
	content = max(1, content)
	p.wrapWidth = content
	p.lines = p.layoutBlocks(content)
	if p.anchor.Line > 0 {
		if p.onScroll != nil {
			offset := max(0, p.passageY(p.anchor)-p.anchor.Offset)
			if height, _, ok := p.windowGeom(); ok {
				offset = min(offset, max(0, p.contentH()-height))
			}
			p.onScroll(offset)
		}
		// The first draw supplies the font measurements used for final wrapping.
		if p.measure != nil {
			p.anchor = Passage{}
		}
	}
	p.revealGridCaret()
	h := p.contentH()
	if h < 1 {
		h = 1
	}
	return constraints.Constrain(geometry.Sz(content+p.gutterWidth(), h))
}

func (p *Page) rowHeight(ln rendered) float32 {
	if ln.gap {
		return p.theme.Meta * 1.25
	}
	if ln.rule {
		return 16
	}
	if ln.img != nil {
		h := ln.imgH + 8
		if h < 1 {
			h = 1
		}
		return h
	}
	if ln.yaml == 1 {
		h := p.theme.Meta * 1.6
		if h < 22 {
			h = 22
		}
		return h
	}
	if ln.yaml > 1 {
		return p.theme.Body * 1.35
	}
	size := p.theme.Body
	for _, pc := range ln.pieces {
		if pc.size > size {
			size = pc.size
		}
	}
	if ln.cols != nil {
		n := 1
		for _, lines := range ln.wrap {
			if len(lines) > n {
				n = len(lines)
			}
		}
		if ln.figure {
			return 8 + 28 + 4 + float32(n)*p.theme.Meta*p.theme.Line + 8
		}
		lineH := p.theme.Body * compactLead
		tallest := lineH
		for _, lines := range ln.cellLines {
			var h float32
			if len(lines) == 0 {
				h = lineH
			}
			for _, line := range lines {
				h += cellLineHeight(line, lineH)
			}
			if h > tallest {
				tallest = h
			}
		}
		if wrapH := float32(n) * lineH; wrapH > tallest {
			tallest = wrapH
		}
		return tallest + 2*cellPadY
	}
	mul := compactLead
	if ln.prose {
		mul = proseLead
	}
	if ln.fill.A > 0 {
		mul = 1.35
	}
	h := size * mul
	for _, pc := range ln.pieces {
		if pc.imgH > h {
			h = pc.imgH
		}
	}
	return h
}

// Draw paints the wrapped lines.
func (p *Page) Draw(_ widget.Context, canvas widget.Canvas) {
	if !p.IsVisible() {
		return
	}
	b := p.Bounds()
	p.hits = p.hits[:0]
	canvas.PushClip(b)
	defer canvas.PopClip()
	left := b.Min.X + p.gutterWidth()
	width := b.Width() - p.gutterWidth()
	if width < 1 {
		width = 1
	}
	rule := rgb(p.theme.Rule)
	scale := codeCanvasScale(canvas)
	if (p.nativeCode != nil && p.nativeCode.scale != scale) || (p.nativeCode == nil && scale > 0) {
		p.measure = nil
		p.nativeCode = nil
		p.offsets = nil
		if scale > 0 {
			p.nativeCode = &pageTextCache{scale: scale}
		}
	}
	if cp, ok := canvas.(widget.TextCaretPositioner); ok {
		p.positions = cp
	}
	needsWrap := p.measure == nil || p.wrapWidth != width
	if p.measure == nil {
		p.measure = func(text string, size float32, bold bool, family string) float32 {
			if p.nativeCode != nil && p.isCodeFamily(family) {
				return p.nativeCode.run(text, pageFace{family, size, bold, false}).width
			}
			// Desktop scenes draw shaped glyphs. The last caret offset is their
			// advance; MeasureStyledText sums independently rounded glyph widths.
			// CaretOffsets uses the default Inter face for the requested weight.
			// Keep the whole offset list so the caret can index it later.
			if p.positions != nil && (family == "Inter" || family == "") {
				offsets := p.positions.CaretOffsets(text, size, bold)
				p.rememberOffsets(text, size, bold, family, offsets)
				if len(offsets) > 0 {
					return offsets[len(offsets)-1]
				}
			}
			return textWidth(canvas, text, size, rgb(p.theme.Ink), bold, family)
		}
	}
	if needsWrap {
		p.wrapWidth = width
		p.lines = p.layoutBlocks(width)
		p.MarkNeedsLayout()
	}
	first, last := 0, len(p.lines)
	viewTop, viewBottom := float32(0), p.contentH()
	if height, scroll, ok := p.windowGeom(); ok {
		viewTop, viewBottom = scroll, scroll+height
		first = p.rowAtY(viewTop)
		last = sort.Search(last, func(i int) bool { return p.lines[i].top >= viewBottom })
	}
	for i := first; i < last; i++ {
		ln := p.lines[i]
		y := b.Min.Y + ln.top + ln.before
		h := p.rowHeight(ln)
		x0, width := left+ln.inset, width-2*ln.inset
		if ln.quoteLine != 0 {
			if i == first || i == ln.quoteStart {
				start := p.lines[ln.quoteStart]
				top := b.Min.Y + start.top + start.before
				bottom := b.Min.Y + p.lines[ln.quoteEnd].bottom
				canvas.DrawRect(geometry.NewRect(x0, top, width, bottom-top), mixHex(p.theme.Canvas, p.theme.Ink, 0.07))
				canvas.DrawLine(geometry.Pt(x0+1, top), geometry.Pt(x0+1, bottom), rgb(p.theme.Accent), 2)
			}
			width = max(1, width-2*quotePad)
		}
		x0 += ln.textInset()
		if p.lineNumbers && ln.num > 0 {
			p.drawNum(canvas, ln.num, b.Min.X+ln.inset, y, h, p.lineSize(ln))
		}
		if ln.gap {
			continue
		}
		if ln.rule {
			canvas.DrawLine(geometry.Pt(x0, y+8), geometry.Pt(x0+width, y+8), rule, 1)
			continue
		}
		if ln.cardEnd > 0 && (i == first || i == ln.cardStart) {
			start := p.lines[ln.cardStart]
			top := b.Min.Y + start.top + start.before
			if start.tableH > 0 {
				p.drawTableCard(canvas, left+start.inset+start.textInset(), top, p.rowHeight(start), start)
			} else {
				canvas.DrawRoundRect(geometry.NewRect(x0-ln.textInset(), top, width, b.Min.Y+p.lines[ln.cardEnd-1].bottom-top), rgb(p.theme.Surface), 6)
			}
		}
		if ln.cols != nil {
			if ln.figure {
				p.drawFigure(canvas, x0, y, ln)
			} else {
				p.drawTableRow(canvas, x0, y, h, ln, b.Min.Y+viewTop, b.Min.Y+viewBottom)
			}
			continue
		}
		if ln.yaml == 1 || ln.comment {
			label, expanded := "Document details", p.frontExpanded
			if ln.comment {
				label, expanded = "Comment", ln.commentExpanded
			}
			p.drawDisclosure(canvas, x0, y, h, label, expanded)
			continue
		}
		if ln.fill.A > 0 {
			canvas.DrawRect(geometry.NewRect(x0, y, width, h), ln.fill)
		}
		if p.lineNumbers && ln.gutter != "" {
			gy := y + baselineShift(p.lineSize(ln), p.theme.Meta)
			drawFace(canvas, ln.gutter, geometry.NewRect(b.Min.X+ln.inset+readNum, gy, readTag, h), p.theme.Meta, rgb(p.theme.Muted), false, p.theme.UIFont)
		}
		x0 += p.rowShift(ln)
		x := x0
		if p.buf != nil {
			if lo, hi, selected := p.buf.Modal.VisualColumns(ln.src - 1); selected {
				length := 0
				for _, pc := range ln.pieces {
					length += len([]rune(pc.text))
				}
				left := max(0, lo-ln.col)
				right := min(length-1, hi-ln.col) + 1
				if right > left || length == 0 {
					start := p.prefixWidth(ln, left)
					end := p.prefixWidth(ln, right)
					canvas.DrawRect(geometry.NewRect(x+start, y, max(3, end-start), h), rgba(p.theme.Selection))
				}
			}
		}
		var end float32
		for _, pc := range ln.pieces {
			adv := p.pieceWidth(pc)
			if pc.img != nil {
				dy := (h - pc.imgH) / 2
				if dy < 0 {
					dy = 0
				}
				if pixels := p.picturePixels(pc.img, int(pc.imgW), int(pc.imgH)); pixels != nil {
					canvas.DrawImage(pixels, geometry.Pt(x, y+dy))
				}
			} else if pc.bullet {
				p.drawBullet(canvas, pc, x, y+h/2)
			} else if pc.box {
				box := geometry.NewRect(x+1, y+pc.size*0.28, 11, 11)
				canvas.StrokeRect(box, pc.color, 1)
				if pc.checked {
					canvas.DrawLine(geometry.Pt(x+3, y+pc.size*0.55), geometry.Pt(x+6, y+pc.size*0.75), rgb(p.theme.Accent), 1.5)
					canvas.DrawLine(geometry.Pt(x+6, y+pc.size*0.75), geometry.Pt(x+11, y+pc.size*0.32), rgb(p.theme.Accent), 1.5)
				}
			} else if pc.text != "" {
				if pc.code {
					canvas.DrawRect(geometry.NewRect(x, y+2, adv, pc.size+2), p.inlineCodeFill())
				}
				rect := geometry.NewRect(x+pc.leftInset, y, adv-pc.leftInset-pc.rightInset+1, h)
				if pc.baseline {
					rect = rect.Translate(geometry.Pt(0, baselineShift(p.lineSize(ln), pc.size)))
				}
				p.drawPiece(canvas, pc, rect)
				if pc.link != "" {
					p.hits = append(p.hits, linkHit{url: pc.link, rect: geometry.NewRect(x, y, adv, h)})
				}
				if pc.strike {
					mid := y + h/2
					canvas.DrawLine(geometry.Pt(x, mid), geometry.Pt(x+adv, mid), pc.color, 1)
				}
			}
			x += adv
			end = x
		}
		if ln.img != nil {
			canvas.DrawImage(ln.img, geometry.Pt(x, y+4))
		}
		if p.buf != nil && p.openLine > 0 && (ln.src == p.openLine || ln.num == p.openLine) {
			p.drawCaret(canvas, ln, x0, y, h)
		}
		if ln.lang != "" {
			lw := textWidth(canvas, ln.lang, p.theme.Meta, rgb(p.theme.Muted), false, p.theme.UIFont)
			if end+12+lw < x0+width {
				ly := y + baselineShift(p.lineSize(ln), p.theme.Meta)
				drawFace(canvas, ln.lang, geometry.NewRect(x0+width-lw, ly, lw+1, h), p.theme.Meta, rgb(p.theme.Muted), false, p.theme.UIFont)
			}
		}
	}
	p.drawPinnedHeader(canvas, first, viewTop, viewBottom)
	p.drawGlow(canvas, left, width, first, last, viewTop, viewBottom)
}

func (p *Page) drawDisclosure(canvas widget.Canvas, x, y, h float32, label string, expanded bool) {
	color := rgb(p.theme.Muted)
	xMid, yMid := x+5, y+h/2
	if expanded {
		canvas.DrawLine(geometry.Pt(xMid-4, yMid-2), geometry.Pt(xMid, yMid+2), color, 1.5)
		canvas.DrawLine(geometry.Pt(xMid, yMid+2), geometry.Pt(xMid+4, yMid-2), color, 1.5)
	} else {
		canvas.DrawLine(geometry.Pt(xMid-2, yMid-4), geometry.Pt(xMid+2, yMid), color, 1.5)
		canvas.DrawLine(geometry.Pt(xMid+2, yMid), geometry.Pt(xMid-2, yMid+4), color, 1.5)
	}
	w := textWidth(canvas, label, p.theme.Meta, color, false, p.theme.UIFont)
	drawFace(canvas, label, geometry.NewRect(x+16, y, w+2, h), p.theme.Meta, color, false, p.theme.UIFont)
}

func (p *Page) drawNum(canvas widget.Canvas, n int, x, y, rowH, lineSize float32) {
	s := strconv.Itoa(n)
	w := textWidth(canvas, s, p.theme.Meta, rgb(p.theme.Muted), false, p.theme.UIFont)
	y += baselineShift(lineSize, p.theme.Meta)
	drawFace(canvas, s, geometry.NewRect(x+readNum-w-8, y, w+2, rowH), p.theme.Meta, rgb(p.theme.Muted), false, p.theme.UIFont)
}

// baselineShift moves a smaller face down so its baseline matches lineSize
// when both are drawn in a rect of the same height.
func baselineShift(lineSize, faceSize float32) float32 {
	if lineSize <= faceSize {
		return 0
	}
	return interAscent * (lineSize - faceSize)
}

func (p *Page) lineSize(ln rendered) float32 {
	size := p.theme.Body
	for _, pc := range ln.pieces {
		if pc.size > size {
			size = pc.size
		}
	}
	return size
}

func (p *Page) drawPiece(canvas widget.Canvas, pc piece, rect geometry.Rect) {
	if pc.marked {
		background := rect
		background.Max.X-- // text bounds include one extra pixel for the glyph edge
		canvas.DrawRect(background, mixHex(p.theme.Surface, p.theme.Number, 0.42))
	}
	if pc.link != "" && strings.TrimSpace(pc.text) != "" {
		y := min(rect.Max.Y-1, rect.Center().Y+pc.size*0.43)
		canvas.DrawLine(geometry.Pt(rect.Min.X, y), geometry.Pt(rect.Max.X-1, y), pc.color, 1)
	}
	if p.nativeCode != nil && p.isCodeFamily(pc.family) {
		p.nativeCode.run(pc.text, pageFace{pc.family, pc.size, pc.bold, pc.italic}).draw(canvas, pc.text, rect, pc.color)
		return
	}
	if pc.italic {
		if styled, ok := canvas.(widget.StyledTextDrawer); ok {
			styled.DrawStyledText(pc.text, rect, widget.TextStyle{
				FontFamily: pc.family, FontSize: pc.size, Bold: pc.bold, Italic: true, Color: pc.color,
			})
			return
		}
	}
	drawFace(canvas, pc.text, rect, pc.size, pc.color, pc.bold, pc.family)
}

func (p *Page) drawTableCard(canvas widget.Canvas, x0, y, h float32, ln rendered) {
	var width float32
	for _, c := range ln.cols {
		width += c
	}
	card := geometry.NewRect(x0, y, width, ln.tableH)
	canvas.DrawRoundRect(card, rgb(p.theme.Surface), 8)
	canvas.StrokeRoundRect(card, rgb(p.theme.Rule), 8, 1)
	if ln.headerless {
		return
	}
	canvas.PushClip(geometry.NewRect(x0, y, width, h))
	canvas.DrawRoundRect(card, mixHex(p.theme.Surface, p.theme.Ink, 0.08), 8)
	canvas.PopClip()
}

func (p *Page) drawTableRow(canvas widget.Canvas, x0, y, h float32, ln rendered, viewTop, viewBottom float32) {
	rule := rgb(p.theme.Rule)
	var sum float32
	for _, c := range ln.cols {
		sum += c
	}
	if ln.tableCount != "" {
		bar := tableBar(x0, y, sum)
		canvas.DrawRoundRect(bar.bounds, rgb(p.theme.Surface), 6)
		ink := rgb(p.theme.Muted)
		drawFace(canvas, fitTail(canvas, ln.tableCount, bar.summary.Width(), 12, ink, p.theme.UIFont), bar.summary, 12, ink, false, p.theme.UIFont)
		canvas.DrawRoundRect(bar.apply, mixHex(p.theme.Surface, p.theme.Accent, 0.18), 5)
		drawCenter(canvas, "Clear view", bar.clear, 12, ink, false, p.theme.UIFont)
		drawCenter(canvas, "Apply to Markdown", bar.apply, 12, rgb(p.theme.Accent), true, p.theme.UIFont)
	}
	if !ln.tableEnd {
		canvas.DrawLine(geometry.Pt(x0, y+h), geometry.Pt(x0+sum, y+h), rule, 1)
	}
	x := x0
	lineH := p.theme.Body * compactLead
	for i, col := range ln.cols {
		canvas.PushClip(geometry.NewRect(x, y, col, h))
		lines := ln.cellLines[i]
		g := p.grid
		active := g != nil && ln.gridFirst == g.first && ln.gridRow == g.row && i == g.col
		if active {
			canvas.DrawLine(geometry.Pt(x, y+h-1), geometry.Pt(x+col, y+h-1), rgb(p.theme.Accent), 2)
		}
		var yOff float32
		for _, runs := range lines {
			lh := cellLineHeight(runs, lineH)
			top := y + cellPadY + yOff
			bottom := top + lh
			yOff += lh
			if bottom < viewTop || top > viewBottom {
				continue
			}
			left := x + cellPad
			if active && len(runs) > 0 {
				p.gridCaret(canvas, g, runs[0], left, top, lh)
			}
			for _, pc := range runs {
				w := p.pieceWidth(pc)
				if pc.img != nil {
					if pixels := p.picturePixels(pc.img, int(pc.imgW), int(pc.imgH)); pixels != nil {
						dy := (lh - pc.imgH) / 2
						if dy < 0 {
							dy = 0
						}
						canvas.DrawImage(pixels, geometry.Pt(left, top+dy))
					}
				} else if pc.bullet {
					p.drawBullet(canvas, pc, left, top+lh/2)
				} else {
					rect := geometry.NewRect(left, top, w+1, lh)
					if pc.code {
						canvas.DrawRect(rect, p.inlineCodeFill())
						rect.Min.X += pc.leftInset
						rect.Max.X -= pc.rightInset
					}
					p.drawPiece(canvas, pc, rect)
					if pc.strike {
						canvas.DrawLine(geometry.Pt(left, top+lh/2), geometry.Pt(left+w, top+lh/2), pc.color, 1)
					}
					if pc.link != "" {
						p.hits = append(p.hits, linkHit{url: pc.link, rect: rect})
					}
				}
				left += w
			}
			if ln.activeCell == i+1 && len(runs) > 0 {
				row := rendered{pieces: runs, col: runs[0].sourceCol}
				p.drawCaretTo(canvas, row, x+cellPad, top, lh, ln.pipeCells[i][1])
			}
		}
		canvas.PopClip()
		if ln.tableMenu != nil {
			mark := icon.Filter
			if ln.tableMenu.View.FiltersColumn(i) {
				mark = activeFilterIcon
			}
			icon.Draw(canvas, mark, geometry.NewRect(x+col-18, y+cellPadY+2, 16, 16), rgb(p.theme.Accent))
		}
		// Keep wiki cells clickable in the whitespace surrounding their text.
		if i < len(ln.cellLinks) && ln.cellLinks[i] != "" {
			p.hits = append(p.hits, linkHit{url: ln.cellLinks[i], rect: geometry.NewRect(x, y, col, h)})
		}
		x += col
	}
}

func (p *Page) drawFigure(canvas widget.Canvas, x0, y float32, ln rendered) {
	numC := rgb(p.theme.Number)
	muted := rgb(p.theme.Muted)
	x := x0
	for i, col := range ln.cols {
		num := ""
		if i < len(ln.cells) {
			num = ln.cells[i]
		}
		nw := textWidth(canvas, num, 28, numC, true, p.theme.UIFont)
		nx := x + (col-nw)/2
		if nx < x {
			nx = x
		}
		drawFace(canvas, num, geometry.NewRect(nx, y+8, nw+2, 28), 28, numC, true, p.theme.UIFont)
		var lines []string
		if i < len(ln.wrap) {
			lines = ln.wrap[i]
		}
		lineH := p.theme.Meta * p.theme.Line
		for li, text := range lines {
			if text == "" {
				continue
			}
			tw := textWidth(canvas, text, p.theme.Meta, muted, false, p.theme.UIFont)
			tx := x + (col-tw)/2
			if tx < x {
				tx = x
			}
			drawFace(canvas, text, geometry.NewRect(tx, y+8+28+4+float32(li)*lineH, tw+2, lineH), p.theme.Meta, muted, false, p.theme.UIFont)
		}
		x += col
	}
}

func splitBullet(s string) (bool, string) {
	for _, m := range []string{"• ", "● ", "* "} {
		if strings.HasPrefix(s, m) {
			return true, strings.TrimPrefix(s, m)
		}
	}
	return false, s
}

// Event edits the source line under the pointer, or opens a link.
// The scroll view owns scrolling.
func (p *Page) Event(ctx widget.Context, e event.Event) bool {
	if p.gridKey(ctx, e) || p.editKey(ctx, e) {
		return true
	}
	me, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	if p.grid != nil && p.grid.drag && (me.MouseType == event.MouseDrag || me.MouseType == event.MouseMove && me.Buttons.IsLeftPressed()) {
		p.dragGrid(me.Position)
		return true
	}
	if p.grid != nil && (me.MouseType == event.MouseRelease || me.MouseType == event.MouseMove && !me.Buttons.IsLeftPressed()) {
		p.grid.drag = false
	}
	if me.MouseType == event.MouseMove && !me.Buttons.IsLeftPressed() {
		p.dragging = false
		return false
	}
	if me.MouseType == event.MouseRelease && me.Button == event.ButtonLeft && p.dragging {
		p.dragging = false
		return true
	}
	if (me.MouseType == event.MouseMove || me.MouseType == event.MouseDrag) && p.dragging && p.buf != nil {
		line, col := p.pointSource(me.Position)
		if line <= 0 {
			return false
		}
		p.buf.Place(line-1, col)
		p.buf.Modal.Drag(p.buf, p.dragAnchor, p.buf.Cursor())
		p.openLine = p.buf.CaretLine() + 1
		p.MarkNeedsLayout()
		p.SetNeedsRedraw(true)
		if p.onEdit != nil {
			p.onEdit()
		}
		return true
	}
	if me.MouseType != event.MousePress || me.Button != event.ButtonLeft {
		return false
	}
	if p.openTableColumn(me.Position) {
		return true
	}
	if i := p.rowAtY(me.Position.Y - p.Bounds().Min.Y); i < len(p.lines) && p.lines[i].comment && p.buf != nil {
		ln := p.lines[i]
		left := p.Bounds().Min.X + p.gutterWidth() + ln.inset + ln.textInset()
		top := p.Bounds().Min.Y + ln.top + ln.before
		if geometry.NewRect(left, top, 16+p.advText("Comment", p.theme.Meta, false, p.theme.UIFont)+4, p.rowHeight(ln)).Contains(me.Position) {
			p.toggleComment(ln)
			p.SetFocused(true)
			if ctx != nil {
				ctx.RequestFocus(p)
			}
			return true
		}
	}
	if len(p.lines) > 0 && p.lines[0].yaml == 1 {
		top := p.Bounds().Min.Y + p.lines[0].before
		ln := p.lines[0]
		left := p.Bounds().Min.X + p.gutterWidth() + ln.inset
		if geometry.NewRect(left, top, p.Bounds().Max.X-ln.inset-left, p.rowHeight(ln)).Contains(me.Position) {
			p.toggleDetails()
			return true
		}
	}
	if p.openLine == 0 {
		for _, h := range p.hits {
			if h.rect.Contains(me.Position) {
				if p.follow != nil {
					p.follow(h.url)
				}
				return true
			}
		}
	}
	if p.openGridAt(ctx, me.Position) {
		return true
	}
	p.FinishGrid()
	if p.openAt(ctx, me.Position) {
		p.dragging = true
		p.dragAnchor = p.buf.Cursor()
		return true
	}
	return false
}

func (p *Page) toggleDetails() {
	p.frontExpanded = !p.frontExpanded
	if !p.frontExpanded && p.buf != nil && p.openLine > 0 && p.kindAt(p.openLine) == "front" {
		p.buf.EndGroup()
		p.buf.Place(0, 0)
		p.openLine = 1
		p.buf.Modal.Reset()
		if p.onEdit != nil {
			p.onEdit()
		}
	}
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

// Children returns nil. The page draws its own lines.
func (p *Page) Children() []widget.Widget { return nil }

func (p *Page) layoutBlocks(width float32) []rendered {
	p.waitingDiagrams = false
	th := p.theme
	var lines []rendered
	last := 0
	prose := p.proseWidth(width)
	tableOrdinal := 0
	for i := 0; i < len(p.blocks); i++ {
		b := p.blocks[i]
		inner := prose
		if b.QuoteLine != 0 {
			inner = max(1, prose-2*quotePad)
		}
		gaps := p.placeBlock(b, last, inner)
		if i > 0 && p.blocks[i-1].QuoteLine == b.QuoteLine {
			for j := range gaps {
				gaps[j].quoteLine = b.QuoteLine
			}
		}
		lines = append(lines, gaps...)
		last = advanceLine(last, b)
		var rows []rendered
		if b.Kind == "th" || b.Kind == "tr" {
			j := i + 1
			for j < len(p.blocks) && p.blocks[j].Kind == "tr" && p.blocks[j].QuoteLine == b.QuoteLine {
				j++
			}
			last = advanceLine(last, p.blocks[j-1])
			if p.covers(b.Line, last) && (p.buf == nil || p.buf.Modal.Mode == edit.ModeVisual || p.buf.Modal.Mode == edit.ModeVisualLine) {
				rows = p.layoutRawSpan(b.Line, last, "p", inner)
			} else {
				rows = p.viewTable(p.blocks[i:j], inner, tableOrdinal)
			}
			tableOrdinal++
			i = j - 1
		} else {
			rows = p.layoutOne(b, inner, th)
		}
		for j := range rows {
			rows[j].prose = b.Kind == "p" || b.Kind == "li" || b.Kind == "quote"
			rows[j].quoteLine = b.QuoteLine
			if b.Kind == "code" && i > 0 && p.blocks[i-1].Kind == "code" {
				rows[j].before = 0
			}
		}
		lines = append(lines, rows...)
	}
	// Markdown omits trailing blank lines, including the new line created by o.
	if p.buf != nil && p.openLine > last {
		lines = append(lines, p.placeBlock(doc.Block{Line: p.openLine + 1}, last, prose)...)
	}
	if prose < width {
		for i := range lines {
			lines[i].inset = (width - prose) / 2
		}
	}
	p.indexRows(lines)
	return lines
}

func advanceLine(last int, b doc.Block) int {
	if b.Line <= 0 {
		return last
	}
	end := b.Line + b.Lines - 1
	if end < b.Line {
		end = b.Line
	}
	if end > last {
		return end
	}
	return last
}

func (p *Page) placeBlock(b doc.Block, last int, width float32) []rendered {
	if b.Line <= last+1 {
		return nil
	}
	var lines []rendered
	for n := last + 1; n < b.Line; n++ {
		if p.covers(n, n) {
			lines = append(lines, p.rawRows(n, "p", false, width)...)
			continue
		}
		lines = append(lines, rendered{num: n, gap: true, src: n})
	}
	return lines
}

const cellPad = float32(8)
const cellPadY = float32(3)

func (p *Page) layoutTable(rows []doc.Block, width float32, locked []float32) []rendered {
	n := 0
	for _, r := range rows {
		if len(r.Cells) > n {
			n = len(r.Cells)
		}
	}
	if n == 0 || width < 1 {
		return nil
	}
	if fig, ok := figureRow(rows); ok && !p.covers(rows[0].Line, rows[0].Line+rows[0].Lines-1) {
		return p.layoutFigure(fig, rows[1], width)
	}
	size := p.measureTable(rows, n)
	all := size.runs
	nat, mins := slices.Clone(size.natural), slices.Clone(size.minimum)
	share := width / float32(n)
	for c := range mins {
		mins[c] = min(share, max(mins[c], p.theme.Body*2+2*cellPad))
		nat[c] = max(nat[c], mins[c])
		if nat[c] <= share {
			mins[c] = nat[c]
		}
	}
	cols := fitColumns(nat, mins, width)
	if len(locked) == n {
		for j, ratio := range locked {
			cols[j] = width * ratio
		}
	}
	hideHeader := p.OnTableColumn == nil && len(rows) > 1 && rows[0].Kind == "th" && len(rows[0].CellColumns) > 0 && strings.TrimSpace(strings.Join(rows[0].Cells, "")) == "" && !p.covers(rows[0].Line, rows[0].Line+1)
	// Only ordinary, inactive pipe tables have a stable row-to-source map.
	// The caller stamps positions and menu state on the outer row structs.
	reuse := size == p.tableSizes[rows[0].Line] && p.openLine == 0 && !hideHeader && locked == nil
	var revision uint64
	if p.buf != nil {
		revision = p.buf.Revision()
	}
	var unchanged []bool
	if reuse && size.revision == revision && len(size.wrapped) == len(rows) {
		previous := size.wrapped[0].cols
		if slices.Equal(previous, cols) {
			return slices.Clone(size.wrapped)
		}
		unchanged = make([]bool, n)
		for i, w := range cols {
			unchanged[i] = w == previous[i]
		}
	}
	out := make([]rendered, 0, len(rows))
	for i, r := range rows {
		if hideHeader && i == 0 {
			continue
		}
		lines := make([][][]piece, n)
		for c, runs := range all[i] {
			if unchanged != nil && unchanged[c] {
				lines[c] = size.wrapped[i].cellLines[c]
				continue
			}
			space := cols[c] - 2*cellPad
			if i == 0 && r.Kind == "th" && p.OnTableColumn != nil {
				space -= 20
			}
			lines[c] = p.wrapTableRuns(runs, max(float32(1), space))
		}
		ln := rendered{cols: cols, cellLines: lines, cellLinks: r.CellLinks, src: r.Line}
		if i > 0 && r.Line == 0 && rows[0].Line > 0 {
			ln.src = rows[0].Line + i + 1
		}
		if len(r.CellColumns) > 0 && p.buf != nil {
			ln.pipeCells = r.CellColumns
			p.mapPipeCells(&ln, unchanged)
			if p.openLine == ln.src && ln.activeCell == 0 {
				// The caret is on a pipe or padding outside the cell contents.
				out = append(out, p.layoutRawSpan(ln.src, ln.src, "p", p.proseWidth(width))...)
				continue
			}
		}
		if len(out) == 0 {
			ln.headerless = hideHeader
			ln.before = 10
			ln.num = ln.src
		}
		if i == len(rows)-1 {
			ln.tableEnd = true
		}
		out = append(out, ln)
		if i == 0 && len(r.CellColumns) > 0 && p.openLine == r.Line+1 {
			out = append(out, p.layoutRawSpan(p.openLine, p.openLine, "p", p.proseWidth(width))...)
		}
	}
	var total float32
	for i := range out {
		total += p.rowHeight(out[i])
		if i > 0 {
			total += out[i].before
		}
	}
	if len(out) > 0 && len(out[0].cols) > 0 {
		out[len(out)-1].tableEnd = true
		out[0].tableH = total
	}
	if reuse {
		size.wrapped = slices.Clone(out)
		size.revision = revision
	}
	return out
}

func figureRow(rows []doc.Block) (doc.Block, bool) {
	if len(rows) != 2 || rows[0].Kind != "th" || rows[1].Line != 0 || len(rows[0].Cells) < 2 {
		return doc.Block{}, false
	}
	for _, c := range rows[0].Cells {
		if !numericCell(c) {
			return doc.Block{}, false
		}
	}
	return rows[0], true
}

func numericCell(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 3 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (p *Page) layoutFigure(head, body doc.Block, width float32) []rendered {
	n := len(head.Cells)
	cols := make([]float32, n)
	each := width / float32(n)
	for i := range cols {
		cols[i] = each
	}
	char := p.theme.Meta * 0.5
	wrap := make([][]string, n)
	for c := 0; c < n; c++ {
		text := ""
		if c < len(body.Cells) {
			text = body.Cells[c]
		}
		wrap[c] = wrapCell(text, each-8, char)
	}
	return []rendered{{
		cols: cols, wrap: wrap, cells: head.Cells, figure: true,
		before: 12, num: head.Line, src: head.Line,
	}}
}

func fitColumns(nat, mins []float32, width float32) []float32 {
	cols := append([]float32(nil), nat...)
	sum := float32(0)
	flex := float32(0)
	for i, c := range cols {
		sum += c
		if c > mins[i] {
			flex += c - mins[i]
		}
	}
	if sum <= width {
		cols[len(cols)-1] += width - sum
		return cols
	}
	need := sum - width
	if flex > 0 && need < flex {
		for i := range cols {
			if cols[i] <= mins[i] {
				continue
			}
			cols[i] -= need * (cols[i] - mins[i]) / flex
		}
		return cols
	}
	cols = append([]float32(nil), mins...)
	sum = 0
	for _, c := range cols {
		sum += c
	}
	if sum > width && sum > 0 {
		scale := width / sum
		for i := range cols {
			cols[i] *= scale
		}
	} else if sum < width {
		cols[len(cols)-1] += width - sum
	}
	return cols
}

func wrapCell(text string, inner, char float32) []string {
	max := int(inner / char)
	if max < 1 {
		max = 1
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return []string{""}
	}
	var lines []string
	var cur []string
	used := 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		lines = append(lines, strings.Join(cur, " "))
		cur = nil
		used = 0
	}
	for _, word := range fields {
		for len([]rune(word)) > max {
			if used > 0 {
				flush()
			}
			r := []rune(word)
			lines = append(lines, string(r[:max]))
			word = string(r[max:])
		}
		if word == "" {
			continue
		}
		n := len([]rune(word))
		if used > 0 && used+1+n > max {
			flush()
		}
		if used > 0 {
			used += 1 + n
		} else {
			used = n
		}
		cur = append(cur, word)
	}
	flush()
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func (p *Page) layoutOne(b doc.Block, width float32, th theme.Theme) []rendered {
	if b.Kind == "comment" {
		active := p.covers(b.Line, b.Line+b.Lines-1)
		expanded := p.expandedComment == b.Line || (active && p.buf != nil && (p.openLine > b.Line || p.buf.Modal.Mode != edit.ModeView))
		rows := []rendered{{comment: true, commentExpanded: expanded, src: b.Line, num: b.Line, before: 4}}
		if expanded && p.buf != nil {
			rows = append(rows, p.layoutRaw(b, width)...)
		} else if len(b.Spans) > 0 {
			tail := doc.Block{Kind: "p", Text: b.Text, Spans: b.Spans, Line: b.Line + b.Lines - 1, Lines: 1}
			lines := p.layoutFlow(tail, tail.Spans, width, th.Body, 4, soften(th), false, widget.Color{}, th.UIFont)
			if p.buf != nil {
				p.mapFlowSource(lines, tail)
			}
			rows = append(rows, lines...)
		}
		return rows
	}
	if b.Kind == "front" {
		return p.layoutFront(b, th, width)
	}
	if p.grid != nil && p.grid.first == b.Line && len(b.GridRows) > 0 {
		return p.gridRows(b, width)
	}
	literal := p.literalParagraph(b)
	if p.covers(b.Line, b.Line+b.Lines-1) {
		if !literal {
			return p.layoutRaw(b, width)
		}
		// Goldmark trims paragraph edges. Keep each typed space measurable
		// for the caret while retaining the surrounding prose typography.
		if text := p.sourceLine(b.Line); text != b.Text || strings.ContainsAny(text, "\t") || strings.Contains(text, "  ") {
			chunks := p.wrapRaw(text, width, th.Body, false, th.UIFont)
			rows := make([]rendered, len(chunks))
			for i, chunk := range chunks {
				rows[i] = rendered{src: b.Line, col: chunk.col, pieces: []piece{{text: chunk.text, size: th.Body, family: th.UIFont, color: soften(th)}}}
			}
			rows[0].num, rows[0].before = b.Line, 4
			return rows
		}
	}

	if len(b.GridRows) > 0 {
		return p.gridRows(b, width)
	}
	if b.Kind == "grid" {
		return p.layoutGrid(b, width)
	}
	ink := rgb(th.Ink)
	muted := rgb(th.Muted)
	accent := rgb(th.Accent)
	codeFill := rgb(th.CodeFill)
	size := th.Body
	before := float32(8)
	color := ink
	forceBold := false
	fill := widget.Color{}
	face := th.UIFont
	switch b.Kind {
	case "h1":
		size, forceBold, before = th.H1, true, 4
	case "h2":
		size, forceBold, before = th.H2, true, 12
	case "h3", "h4", "h5", "h6":
		size, forceBold, before = th.H3, true, 8
	case "p":
		color = soften(th)
		before = 4
	case "alert":
		before = 2
	case "code", "html":
		size, before, color, fill, face = th.Code, 8, muted, codeFill, th.CodeFont
	case "hr":
		return []rendered{{rule: true, before: 8, num: b.Line}}
	case "li", "quote", "fn":
		before = 2
		if b.Kind == "fn" {
			color = soften(th)
		}
	}
	spans := b.Spans
	if len(spans) == 0 && b.Text != "" {
		spans = []doc.Span{{Text: b.Text, Bold: forceBold}}
	}
	for i := range spans {
		if forceBold {
			spans[i].Bold = true
		}
	}
	if b.Kind != "code" && b.Kind != "html" {
		rows := p.layoutFlow(b, spans, width, size, before, color, forceBold, fill, face)
		if p.buf != nil && b.Line > 0 {
			p.mapFlowSource(rows, b)
		}
		return rows
	}
	diagramNote := ""
	if b.Kind == "code" {
		img, note, ok := p.diagramOf(b, width)
		if ok && img != nil {
			return []rendered{{img: img, imgW: float32(img.Bounds().Dx()), imgH: float32(img.Bounds().Dy()), before: before, num: b.Line}}
		}
		diagramNote = note
	}
	wrapped := p.codeRows(b)
	if len(wrapped) == 0 {
		wrapped = [][]doc.Span{{{Text: ""}}}
	}
	indent := strings.Repeat("  ", b.Depth)
	var out []rendered
	for i, row := range wrapped {
		var pieces []piece
		if indent != "" {
			pieces = append(pieces, piece{text: indent, size: size, color: muted, family: face})
		}
		if b.Kind == "li" && i == 0 {
			pieces = append(pieces, markerPiece(b.Marker, b.Depth, size, muted, face))
		} else if b.Kind == "li" {
			pieces = append(pieces, piece{text: "   ", size: size, color: muted, family: face})
		}
		for _, sp := range row {
			c := color
			fam := face
			bold := sp.Bold || forceBold
			if sp.Code {
				c = muted
				fam = th.CodeFont
			}
			if sp.Tone != "" {
				c = toneColor(th, sp.Tone)
				bold = bold || sp.Tone == "keyword"
			}
			if sp.Link != "" {
				c = accent
			}
			pieces = append(pieces, piece{
				text: sp.Text, size: size, bold: bold,
				italic: sp.Italic, strike: sp.Strike, marked: sp.Marked, code: sp.Code,
				color: c, family: fam,
			})
		}
		visual := wrapCode(pieces, width, size)
		for v, rowPieces := range visual {
			ln := rendered{pieces: rowPieces, fill: fill}
			if b.Kind == "code" || b.Kind == "html" {
				if b.Line > 0 {
					ln.src = b.Line + i
					if v == 0 {
						ln.num = ln.src
					}
				}
				if i == 0 && v == 0 {
					ln.lang = b.Marker
				}
			} else if i == 0 && v == 0 && b.Line > 0 {
				ln.num = b.Line
			}
			if i == 0 && v == 0 && doc.IsHeading(b.Kind) {
				ln.gutter = b.Kind
			}
			if i == 0 && v == 0 {
				ln.before = before
			}
			out = append(out, ln)
		}
	}
	if diagramNote != "" {
		noteLn := rendered{
			pieces: []piece{{text: diagramNote, size: th.Meta, color: muted, family: th.UIFont}},
			before: before,
		}
		if len(out) > 0 {
			out[0].before = 2
		}
		out = append([]rendered{noteLn}, out...)
	}
	return out
}

func (p *Page) layoutFront(b doc.Block, th theme.Theme, width float32) []rendered {
	out := []rendered{{yaml: 1, before: 2}}
	if !p.frontExpanded {
		out[0].num, out[0].src = b.Line, b.Line
		return out
	}
	if p.buf != nil && p.covers(b.Line, b.Line+b.Lines-1) && (p.openLine != b.Line || p.buf.Modal.Mode != edit.ModeView) {
		return append(out, p.layoutRaw(b, width)...)
	}
	out[0].num, out[0].src = b.Line, b.Line
	if b.Text == "" {
		return out
	}
	lines := strings.Split(b.Text, "\n")
	inner := max(1, width-24)
	labelWidth := float32(0)
	for _, line := range lines {
		key, _, ok := propertyParts(line)
		if ok {
			labelWidth = max(labelWidth, p.advText(key, th.Body, false, th.UIFont))
		}
	}
	column := min(inner*0.36, labelWidth+th.Body)
	for i, line := range lines {
		key, value, ok := propertyParts(line)
		n := b.Line + 1 + i
		start := len(out)
		var label []piece
		offset := column
		if ok {
			label = []piece{{text: key, size: th.Body, color: rgb(th.Accent), family: th.UIFont}}
			if p.piecesWidth(label)+th.Body > column+0.01 || inner < 14*th.Body {
				for _, row := range p.wrapTableRuns(label, inner) {
					out = append(out, rendered{yaml: 2, src: n, pieces: row})
				}
				label = nil
				offset = 0
			}
		}
		var runs []piece
		for _, sp := range doc.Linkify(value) {
			pc := piece{text: sp.Text, size: th.Body, color: rgb(th.Muted), family: th.UIFont, link: sp.Link}
			if sp.Link != "" {
				pc.color = rgb(th.Accent)
			}
			runs = append(runs, pc)
		}
		rows := [][]piece{runs}
		if p.piecesWidth(runs) > inner-offset {
			rows = p.wrapTableRuns(runs, inner-offset)
			if len(rows) == 0 {
				rows = [][]piece{nil}
			}
		}
		for _, row := range rows {
			pieces := label
			if gap := offset - p.piecesWidth(label); gap > 0 {
				pieces = append(pieces, piece{pad: gap})
			}
			pieces = append(pieces, row...)
			out = append(out, rendered{yaml: 2, src: n, pieces: pieces})
			label = nil
		}
		out[start].num = n
		if p.buf != nil {
			p.mapFlowSource(out[start:], doc.Block{Line: n, Lines: 1})
		}
	}
	return out
}

// Only top-level plain mapping entries become labels. Keep nested YAML as source text.
func propertyParts(line string) (key, value string, ok bool) {
	key, value, ok = strings.Cut(line, ":")
	if !ok || key == "" || strings.ContainsAny(key[:1], " \t-#") || (value != "" && value[0] != ' ' && value[0] != '\t') {
		return "", line, false
	}
	return key + ":", strings.TrimLeft(value, " \t"), true
}

// CopyDiagramCache reuses immutable bitmaps when splitting the same draft.
func (p *Page) CopyDiagramCache(source *Page) {
	if source != nil && p.buf != nil && p.buf == source.buf {
		p.diagrams = maps.Clone(source.diagrams)
	}
}

func (p *Page) diagramOf(b doc.Block, width float32) (image.Image, string, bool) {
	if !diagram.Known(b.Marker) || strings.TrimSpace(b.Text) == "" {
		return nil, "", false
	}
	key := strings.ToLower(strings.TrimSpace(b.Marker)) + "\n" + b.Text
	if p.diagrams == nil {
		p.diagrams = map[string]diagramHit{}
	}
	hit, ok := p.diagrams[key]
	if !ok && p.diagramWorker != nil {
		hit.job = p.diagramWorker.submit(b.Marker, b.Text)
		if hit.job == nil {
			p.waitingDiagrams = true
			return nil, "", true
		}
		p.diagrams[key] = hit
	} else if !ok {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		hit.img, hit.err = diagram.Render(ctx, b.Marker, b.Text)
		cancel()
		p.diagrams[key] = hit
	}
	if hit.job != nil {
		select {
		case <-hit.job.ready:
			hit.img, hit.err = hit.job.img, hit.job.err
			hit.job = nil
			p.diagrams[key] = hit
		default:
			p.waitingDiagrams = true
			return nil, "", true
		}
	}
	if hit.err != nil || hit.img == nil {
		return nil, diagramNote(hit.err), true
	}
	// The page never draws more than diagramMaxH, and image scale stops at
	// 200%. Keep a source only large enough for that. The fitted copy is
	// separate and small.
	if next := boundDiagram(hit.img); next != hit.img {
		hit.img = next
		hit.fitted = nil
		p.diagrams[key] = hit
	}
	bounds := hit.img.Bounds()
	w, h := fitScaledPicture(bounds.Dx(), bounds.Dy(), max(48, width), diagramMaxH, p.imgScale())
	if w == bounds.Dx() && h == bounds.Dy() {
		return hit.img, "", true
	}
	if hit.fitted == nil || hit.fitted.Bounds().Dx() != w || hit.fitted.Bounds().Dy() != h {
		hit.fitted = scalePicture(hit.img, w, h)
		p.diagrams[key] = hit
	}
	return hit.fitted, "", true
}

// boundDiagram drops a raster the page cannot show. Width matches the picture
// edge cap. Height is twice diagramMaxH, the tallest 200% image-scale fit.
func boundDiagram(img image.Image) image.Image {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	maxW, maxH := maxImageEdge, int(diagramMaxH*2)
	if w <= maxW && h <= maxH {
		return img
	}
	if w > maxW {
		h = max(1, h*maxW/w)
		w = maxW
	}
	if h > maxH {
		w = max(1, w*maxH/h)
		h = maxH
	}
	return scalePicture(img, w, h)
}

// Highlighted fence text is independent of pane width and font size.
type fenceSource struct{ lang, text string }

func (p *Page) codeRows(b doc.Block) [][]doc.Span {
	if b.Kind == "code" && b.Marker != "" && !diagram.Known(b.Marker) {
		key := fenceSource{b.Marker, b.Text}
		if rows, ok := p.fenceColors[key]; ok {
			return rows
		}
		if rows := doc.TokenLines("", b.Marker, b.Text); len(rows) > 0 {
			if p.fenceColors == nil {
				p.fenceColors = make(map[fenceSource][][]doc.Span)
			}
			p.fenceColors[key] = rows
			return rows
		}
	}
	if len(b.Spans) > 0 && !strings.Contains(b.Text, "\n") {
		return [][]doc.Span{b.Spans}
	}
	parts := strings.Split(b.Text, "\n")
	if len(parts) == 0 {
		return [][]doc.Span{{{Text: ""}}}
	}
	rows := make([][]doc.Span, len(parts))
	for i, line := range parts {
		rows[i] = []doc.Span{{Text: line}}
	}
	return rows
}

// wrapCode breaks a source line on the column. It does not reflow words.
func wrapCode(pieces []piece, width, size float32) [][]piece {
	if size < 1 {
		size = 1
	}
	adv := size * 0.6
	if width < adv {
		width = adv
	}
	var rows [][]piece
	var cur []piece
	var used float32
	flush := func() {
		if len(cur) == 0 {
			return
		}
		rows = append(rows, cur)
		cur = nil
		used = 0
	}
	for _, pc := range pieces {
		runes := []rune(pc.text)
		if len(runes) == 0 {
			continue
		}
		for len(runes) > 0 {
			room := int((width - used) / adv)
			if room < 1 {
				if len(cur) > 0 {
					flush()
					continue
				}
				room = 1
			}
			if room > len(runes) {
				room = len(runes)
			}
			next := pc
			next.text = string(runes[:room])
			cur = append(cur, next)
			used += float32(room) * adv
			runes = runes[room:]
		}
	}
	if len(cur) == 0 {
		return [][]piece{nil}
	}
	flush()
	return rows
}

func toneColor(th theme.Theme, tone string) widget.Color {
	switch tone {
	case "comment":
		return rgb(th.Muted)
	case "keyword":
		return rgb(th.Accent)
	case "string":
		return rgb(th.String)
	case "num":
		return rgb(th.Number)
	case "punct":
		return rgb(th.Muted)
	case "heading":
		return rgb(th.Accent)
	case "strong", "emph":
		return rgb(th.Ink)
	default:
		return rgb(th.Ink)
	}
}

func diagramNote(err error) string {
	var missing *diagram.NotInstalledError
	if errors.As(err, &missing) {
		return missing.Error()
	}
	return "diagram failed"
}

func (p *Page) layoutFlow(b doc.Block, spans []doc.Span, width, size, before float32, color widget.Color, forceBold bool, fill widget.Color, face string) []rendered {
	muted := rgb(p.theme.Muted)
	accent := rgb(p.theme.Accent)
	head := p.linePrefix(b, size, muted, face)
	hang := p.piecesWidth(head)
	textW := width - hang
	if textW < 48 {
		textW = 48
	}
	var out []rendered
	var cur []piece
	var curW float32
	flush := func() {
		if len(cur) == 0 {
			return
		}
		ln := rendered{pieces: cur}
		if hang > 0 {
			if len(out) == 0 {
				ln.pieces = append(append([]piece{}, head...), cur...)
			} else {
				ln.pieces = append([]piece{{pad: hang}}, cur...)
			}
		}
		out = append(out, ln)
		cur = nil
		curW = 0
	}
	add := func(pc piece) {
		adv := p.pieceWidth(pc)
		if adv > textW && pc.text != "" {
			flush()
			chunks := p.wrapRaw(pc.text, textW-pc.leftInset-pc.rightInset, pc.size, pc.bold, pc.family)
			for i, chunk := range chunks {
				if len(cur) > 0 {
					flush()
				}
				part := pc
				part.text = chunk.text
				if i > 0 {
					part.leftInset = 0
				}
				if i+1 < len(chunks) {
					part.rightInset = 0
				}
				cur = append(cur, part)
				curW = p.pieceWidth(part)
			}
			return
		}
		if len(cur) > 0 && curW+adv > textW {
			flush()
		}
		cur = append(cur, pc)
		curW += adv
	}
	// A word can cross style boundaries, as in (`identifier`). Wrap the
	// whole word when possible and paint each run with its own font.
	var word []piece
	var gap []piece
	emitWord := func() {
		if len(word) == 0 {
			return
		}
		if len(cur) > 0 && curW+p.piecesWidth(gap)+p.piecesWidth(word) > textW {
			flush()
		}
		if len(cur) > 0 {
			for _, pc := range gap {
				add(pc)
			}
		}
		for _, pc := range word {
			add(pc)
		}
		word = word[:0]
		gap = gap[:0]
	}
	for _, sp := range spans {
		pc := piece{size: size, color: color, family: face, bold: sp.Bold || forceBold,
			italic: sp.Italic, strike: sp.Strike, marked: sp.Marked, code: sp.Code, link: sp.Link}
		if sp.Code {
			pc.color, pc.family = rgb(p.theme.Ink), p.inlineFamily(pc)
			pc.size *= inlineCodeScale
		}
		if sp.Link != "" {
			pc.color = accent
		}
		if sp.Note {
			pc.size *= 0.65
		}
		if sp.Image {
			if pic := p.pictureInfo(sp.Link); pic != nil {
				fw, fh := fitScaledPicture(pic.w, pic.h, textW, diagramMaxH, p.imgScale())
				word = append(word, piece{img: pic, imgW: float32(fw), imgH: float32(fh)})
				continue
			}
			sp.Text = imageLabel(sp.Text, sp.Link)
			pc.color, pc.link = muted, ""
		}
		for i, part := range strings.Split(sp.Text, "\n") {
			if i > 0 {
				emitWord()
				if len(cur) == 0 {
					cur = append(cur, piece{size: size})
				}
				flush()
				gap = gap[:0]
			}
			for len(part) > 0 {
				pc.leftInset, pc.rightInset = 0, 0
				if pc.code && len(part) == len(sp.Text) {
					pc.leftInset = inlineInset
				}
				n := len(part) - len(strings.TrimLeft(part, " \t"))
				if n > 0 {
					emitWord()
					pc.text = part[:n]
					if pc.code && n == len(part) {
						pc.rightInset = inlineInset
					}
					gap = append(gap, pc)
				} else {
					n = strings.IndexAny(part, " \t")
					if n < 0 {
						n = len(part)
					}
					pc.text = part[:n]
					if pc.code && n == len(part) {
						pc.rightInset = inlineInset
					}
					word = append(word, pc)
				}
				part = part[n:]
			}
		}
	}
	emitWord()
	flush()
	if len(out) == 0 {
		return nil
	}
	for i := range out {
		out[i].fill = fill
	}
	if b.Line > 0 {
		out[0].num = b.Line
	}
	if doc.IsHeading(b.Kind) {
		out[0].gutter = b.Kind
	}
	out[0].before = before
	for i := range out {
		if out[i].src == 0 {
			out[i].src = b.Line
		}
	}
	return out
}

// linePrefix is the marker drawn on the first line of a block. Wrapped
// lines keep a blank of the same width, so the text stacks under the text
// and not under the number.
func (p *Page) linePrefix(b doc.Block, size float32, muted widget.Color, face string) []piece {
	var pre []piece
	if b.Depth > 0 && b.Kind == "li" {
		pre = append(pre, piece{pad: float32(b.Depth) * size * 1.4})
	} else if b.Depth > 0 {
		pre = append(pre, piece{text: strings.Repeat("  ", b.Depth), size: size, color: muted, family: face})
	}
	switch b.Kind {
	case "li", "fn":
		pre = append(pre, markerPiece(b.Marker, b.Depth, size, muted, face))
	case "alert":
		if b.Marker != "" {
			pre = append(pre, piece{text: alertMark(b.Marker) + " ", size: size, color: alertColor(p.theme, b.Marker), family: face})
		} else {
			pre = append(pre, piece{text: "    ", size: size, color: muted, family: face})
		}
	}
	return pre
}

func (p *Page) piecesWidth(pcs []piece) float32 {
	var w float32
	for _, pc := range pcs {
		w += p.pieceWidth(pc)
	}
	return w
}

func (p *Page) pieceWidth(pc piece) float32 {
	if pc.pad > 0 {
		return pc.pad
	}
	if pc.img != nil {
		return pc.imgW
	}
	if pc.bullet || pc.box {
		return 16
	}
	if pc.text == "" {
		return 0
	}
	if p.nativeCode != nil && p.isCodeFamily(pc.family) {
		return pc.leftInset + p.nativeCode.run(pc.text, pageFace{pc.family, pc.size, pc.bold, pc.italic}).width + pc.rightInset
	}
	return pc.leftInset + p.advText(pc.text, pc.size, pc.bold, pc.family) + pc.rightInset
}

// Split panes run on the same UI thread. Share only immutable text metrics,
// never row positions, active cells or the canvas used to measure a miss.
func (p *Page) ShareTextWidths(source *Page) {
	if source != nil && p.buf != nil && p.buf == source.buf {
		if source.widths == nil {
			source.widths = &runWidths{}
		}
		p.widths = source.widths
	}
}

type runWidthKey struct {
	text, family string
	scale        float64
	size         float32
	bold         bool
}

// A narrow pane can need 25,000 distinct table measurements. Keep one
// previous generation for other pane widths. Hits do not consume new slots.
const widthGeneration = 32 << 10

type runWidths struct {
	current, previous map[runWidthKey]float32
}

func (p *Page) widthKey(text string, size float32, bold bool, family string) runWidthKey {
	key := runWidthKey{text: text, family: family, size: size, bold: bold}
	if p.nativeCode != nil {
		key.scale = p.nativeCode.scale
	}
	return key
}

func (c *runWidths) lookup(key runWidthKey) (float32, bool) {
	if c == nil {
		return 0, false
	}
	if w, ok := c.current[key]; ok {
		return w, true
	}
	w, ok := c.previous[key]
	return w, ok
}

// Offsets kept from the layout measure. The caret indexes this list instead
// of shaping the piece again. Long runs are not kept.
const offsetCacheCap = 512

type offsetKey struct {
	text, family string
	scale        float64
	size         float32
	bold         bool
}

type offsetCache struct {
	m map[offsetKey][]float32
}

func (p *Page) offsetKey(text string, size float32, bold bool, family string) offsetKey {
	key := offsetKey{text: text, family: family, size: size, bold: bold}
	if p.nativeCode != nil {
		key.scale = p.nativeCode.scale
	}
	return key
}

func (p *Page) rememberOffsets(text string, size float32, bold bool, family string, offsets []float32) {
	if len(text) > 256 || len(offsets) == 0 {
		return
	}
	if p.offsets == nil {
		p.offsets = &offsetCache{}
	}
	if p.offsets.m == nil || len(p.offsets.m) >= offsetCacheCap {
		p.offsets.m = make(map[offsetKey][]float32)
	}
	key := p.offsetKey(text, size, bold, family)
	key.text = strings.Clone(text)
	p.offsets.m[key] = offsets
}

func (p *Page) cachedOffsets(text string, size float32, bold bool, family string) ([]float32, bool) {
	if p.offsets == nil {
		return nil, false
	}
	offsets, ok := p.offsets.m[p.offsetKey(text, size, bold, family)]
	return offsets, ok
}

// boundaries is the caret position before each rune, plus one past the end.
// Code reads the shaped run layout already cached. Prose reads the offsets
// stored when the line was measured.
func (p *Page) boundaries(text string, size float32, bold bool, family string) []float32 {
	if text == "" {
		return []float32{0}
	}
	if p.nativeCode != nil && p.isCodeFamily(family) {
		return p.nativeCode.run(text, pageFace{family, size, bold, false}).boundaries(utf8.RuneCountInString(text))
	}
	if offsets, ok := p.cachedOffsets(text, size, bold, family); ok {
		return offsets
	}
	if p.positions != nil && (family == "Inter" || family == "") {
		offsets := p.positions.CaretOffsets(text, size, bold)
		p.rememberOffsets(text, size, bold, family, offsets)
		return offsets
	}
	return nil
}

func (p *Page) boundaryAt(pc piece, n int) float32 {
	if n <= 0 || pc.text == "" {
		return 0
	}
	if p.nativeCode != nil && p.isCodeFamily(pc.family) {
		return p.nativeCode.run(pc.text, pageFace{pc.family, pc.size, pc.bold, pc.italic}).boundary(n)
	}
	if marks := p.boundaries(pc.text, pc.size, pc.bold, pc.family); n < len(marks) {
		return marks[n]
	}
	rs := []rune(pc.text)
	if n > len(rs) {
		n = len(rs)
	}
	return p.advText(string(rs[:n]), pc.size, pc.bold, pc.family)
}

func (p *Page) advText(text string, size float32, bold bool, family string) float32 {
	if p.measure != nil {
		if len(text) > 256 {
			return p.measure(text, size, bold, family)
		}
		key := p.widthKey(text, size, bold, family)
		if w, ok := p.widths.lookup(key); ok {
			return w
		}
		if p.widths == nil {
			p.widths = &runWidths{}
		}
		cache := p.widths
		w := p.measure(text, size, bold, family)
		if cache.current == nil || len(cache.current) >= widthGeneration {
			cache.previous, cache.current = cache.current, make(map[runWidthKey]float32)
		}
		// A cached word should not retain the entire old paragraph after an edit.
		key.text = strings.Clone(text)
		cache.current[key] = w
		return w
	}
	return p.estimatedWidth(len([]rune(text)), size, family)
}

func (p *Page) estimatedWidth(n int, size float32, family string) float32 {
	// Courier runs wider than Inter. A half-em stand-in puts the end of a
	// code chip under the scrollbar.
	em := float32(0.5)
	if family != "" && family == p.theme.CodeFont {
		em = 0.62
	}
	return float32(n) * size * em
}

func (p *Page) isCodeFamily(family string) bool {
	return family != "" && (family == p.theme.CodeFont || strings.HasPrefix(family, "Go Mono"))
}

const inlineInset float32 = 3
const inlineCodeScale = 0.94

func (p *Page) inlineCodeFill() widget.Color {
	return mixHex(p.theme.Canvas, p.theme.CodeFill, 0.65)
}

func (p *Page) inlineFamily(pc piece) string {
	if p.theme.CodeFont == theme.Pairti().CodeFont {
		return sourceFamily("", pc.bold, pc.italic)
	}
	return p.theme.CodeFont
}

func (p *Page) drawBullet(canvas widget.Canvas, pc piece, x, y float32) {
	r := max(2, pc.size*0.15)
	center := geometry.Pt(x+5, y)
	blue := rgb(p.theme.Accent)
	switch pc.depth % 3 {
	case 0:
		canvas.DrawCircle(center, r, blue)
	case 1:
		canvas.StrokeCircle(center, r, blue, 1.3)
	case 2:
		canvas.DrawRect(geometry.NewRect(center.X-r, y-r, 2*r, 2*r), blue)
	}
}

func markerPiece(marker string, depth int, size float32, color widget.Color, face string) piece {
	switch marker {
	case "", "·":
		return piece{bullet: true, depth: depth, size: size, color: color}
	case "[x]":
		return piece{box: true, checked: true, size: size, color: color}
	case "[ ]":
		return piece{box: true, size: size, color: color}
	default:
		return piece{text: marker + "  ", size: size, color: color, family: face}
	}
}

func wrapSpans(spans []doc.Span, maxChars int) [][]doc.Span {
	var lines [][]doc.Span
	var cur []doc.Span
	used := 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		lines = append(lines, cur)
		cur = nil
		used = 0
	}
	for _, sp := range spans {
		if sp.Image {
			continue
		}
		parts := strings.Split(sp.Text, "\n")
		for i, part := range parts {
			if i > 0 {
				flush()
			}
			for _, word := range strings.Fields(part) {
				n := len([]rune(word))
				if used > 0 && used+1+n > maxChars {
					flush()
				}
				if used > 0 {
					cur = append(cur, doc.Span{Text: " "})
					used++
				}
				cur = append(cur, doc.Span{
					Text: word, Bold: sp.Bold, Italic: sp.Italic,
					Code: sp.Code, Strike: sp.Strike, Link: sp.Link, Image: sp.Image,
				})
				used += n
			}
		}
	}
	flush()
	if len(lines) == 0 {
		return [][]doc.Span{{{Text: ""}}}
	}
	return lines
}
