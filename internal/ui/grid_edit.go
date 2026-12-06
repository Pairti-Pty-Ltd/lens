package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
)

type gridEdit struct {
	reveal             bool
	drag               bool
	dragAnchor         int
	columns            []float32
	table              *doc.EditableGrid
	first, row, col    int
	start, end         int // rune range of the grid in the shared Markdown buffer
	generation, change uint64
	field              *edit.Buffer
}

// FinishGrid leaves the current cell. Every keystroke already belongs to the document.
func (p *Page) FinishGrid() {
	if p.grid == nil {
		return
	}
	p.grid = nil
	p.openLine = 0
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

func (p *Page) activeGrid() *gridEdit {
	if p.grid != nil && (p.buf == nil || p.buf.Revision() != p.grid.generation) {
		p.FinishGrid()
	}
	return p.grid
}

func (p *Page) beginGrid(first, row, col int) bool {
	if p.buf == nil {
		return false
	}
	for _, b := range p.blocks {
		if b.Line != first || len(b.GridRows) == 0 {
			continue
		}
		lines := p.buf.Lines()
		if first < 1 || first+b.Lines-1 > len(lines) {
			return false
		}
		source := strings.TrimSuffix(strings.Join(lines[first-1:first+b.Lines-1], "\n"), "\r")
		table := doc.ParseEditableGrid(source)
		if table == nil || row < 0 || row >= table.Rows() || col < 0 || col >= table.Cols() {
			return false
		}
		p.buf.Place(first-1, 0)
		start := p.buf.Cursor()
		p.buf.EndGroup()
		p.buf.Modal.Reset()
		p.buf.Select(0, 0)
		field := edit.New(table.Cell(row, col))
		p.grid = &gridEdit{table: table, first: first, row: row, col: col, start: start, end: start + utf8.RuneCountInString(source), field: field, generation: p.buf.Revision()}
		for _, ln := range p.lines {
			if ln.gridFirst == first && len(ln.cols) > 0 {
				var total float32
				for _, w := range ln.cols {
					total += w
				}
				for _, w := range ln.cols {
					p.grid.columns = append(p.grid.columns, w/total)
				}
				break
			}
		}
		p.openLine = b.GridRows[row].Line
		p.positionGrid()
		return true
	}
	return false
}

func (p *Page) positionGrid() {
	g := p.grid
	g.reveal = true
	for _, b := range p.blocks {
		if b.Line == g.first && g.row < len(b.GridRows) {
			p.openLine = b.GridRows[g.row].Line
			line := p.openLine + g.field.CaretLine()
			col := doc.GridCellColumn(p.buf.LineText(g.first), p.buf.LineText(line), g.col)
			p.buf.Place(line-1, col+g.field.CaretCol())
			break
		}
	}
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
	if p.onEdit != nil {
		p.onEdit()
	}
}

func (p *Page) changeGrid() {
	g := p.activeGrid()
	if g == nil {
		return
	}
	text := g.table.Rewrite(g.row, g.col, g.field.Text())
	g.change = p.buf.ReplaceSpan(g.start, g.end, text, g.change)
	g.generation = g.change
	g.end = g.start + utf8.RuneCountInString(text)
	p.SetBlocks(doc.Render(p.path, []byte(p.buf.Text())))
	p.positionGrid()
}

func (p *Page) openGridAt(ctx widget.Context, at geometry.Point) bool {
	if p.buf == nil {
		return false
	}
	i := p.rowAtY(at.Y - p.Bounds().Min.Y)
	if i >= len(p.lines) {
		return false
	}
	ln := p.lines[i]
	if ln.gridFirst == 0 {
		return false
	}
	dx := at.X - p.Bounds().Min.X - p.gutterWidth() - ln.inset
	dy := at.Y - p.Bounds().Min.Y - ln.top - ln.before
	if dx < 0 || dy < 0 {
		return false
	}
	for col, w := range ln.cols {
		if dx >= w {
			dx -= w
			continue
		}
		g := p.activeGrid()
		same := g != nil && g.first == ln.gridFirst && g.row == ln.gridRow && g.col == col
		if !same && !p.beginGrid(ln.gridFirst, ln.gridRow, col) {
			return false
		}
		g = p.grid
		field := g.field
		pos := 0
		lines := ln.cellLines[col]
		if len(lines) > 0 {
			row := min(len(lines)-1, max(0, int((dy-cellPadY)/(p.theme.Body*compactLead))))
			if same && len(lines[row]) > 0 {
				pc := lines[row][0]
				field.Place(pc.sourceLine-1, pc.sourceCol+p.fitCol(pc.text, max(0, dx-cellPad), pc.size, false, pc.family))
			} else {
				// Match visible runs back into the cell's Markdown, skipping styling delimiters.
				source := []rune(field.Text())
				for j := 0; j <= row; j++ {
					left := dx - cellPad
					for _, pc := range lines[j] {
						if at := strings.Index(string(source[pos:]), pc.text); at >= 0 {
							pos += utf8.RuneCountInString(string(source[pos:])[:at])
						}
						pw := p.pieceWidth(pc)
						if j == row && left < pw {
							pos += p.fitCol(pc.text, max(0, left), pc.size, pc.bold, pc.family)
							break
						}
						pos = min(len(source), pos+utf8.RuneCountInString(pc.text))
						left -= pw
					}
				}
				pos = min(pos, len(source))
				prefix := string(source[:pos])
				field.Place(strings.Count(prefix, "\n"), utf8.RuneCountInString(prefix[strings.LastIndex(prefix, "\n")+1:]))
			}
		}
		field.Select(0, 0)
		g.drag = true
		g.dragAnchor = field.Cursor()
		p.SetFocused(true)
		if ctx != nil {
			ctx.RequestFocus(p)
			ctx.Invalidate()
		}
		p.positionGrid()
		return true
	}
	return false
}

func (p *Page) gridKey(ctx widget.Context, e event.Event) bool {
	k, ok := e.(*event.KeyEvent)
	if !ok || k.KeyType == event.KeyRelease || !ownsKeyFocus(ctx, p) {
		return false
	}
	g := p.activeGrid()
	if g == nil {
		return false
	}
	f := g.field
	if k.IsSuper() || k.IsCtrl() {
		switch k.Key {
		case event.KeyS:
			p.FinishGrid()
			if p.onSave != nil {
				p.onSave()
			}
			return true
		case event.KeyA:
			f.Select(0, utf8.RuneCountInString(f.Text()))
			p.SetNeedsRedraw(true)
			return true
		case event.KeyZ:
			p.FinishGrid()
			return false
		default:
			return false
		}
	}
	before := f.Text()
	switch k.Key {
	case event.KeyTab:
		n := g.row*g.table.Cols() + g.col + 1
		if k.IsShift() {
			n -= 2
		}
		p.FinishGrid()
		if n >= 0 && n < g.table.Rows()*g.table.Cols() && p.beginGrid(g.first, n/g.table.Cols(), n%g.table.Cols()) {
			f = p.grid.field
			f.Select(0, utf8.RuneCountInString(f.Text()))
			p.anchor = Passage{Line: p.openLine}
		}
	case event.KeyEscape:
		if g.change != 0 {
			p.buf.Undo()
			p.SetBlocks(doc.Render(p.path, []byte(p.buf.Text())))
		}
		p.FinishGrid()
		if p.onEdit != nil {
			p.onEdit()
		}
	case event.KeyLeft, event.KeyRight, event.KeyUp, event.KeyDown, event.KeyHome, event.KeyEnd:
		anchor := f.Cursor()
		a, b, sel := f.Selection()
		if sel && anchor == a {
			anchor = b
		} else if sel {
			anchor = a
		}
		switch k.Key {
		case event.KeyLeft:
			f.Left()
		case event.KeyRight:
			f.Right()
		case event.KeyUp:
			f.Up()
		case event.KeyDown:
			f.Down()
		case event.KeyHome:
			f.LineStart()
		case event.KeyEnd:
			f.LineEnd(true)
		}
		f.Select(0, 0)
		if k.IsShift() {
			f.Select(anchor, f.Cursor())
		}
	case event.KeyBackspace:
		f.Backspace()
	case event.KeyDelete:
		f.Delete()
	case event.KeyEnter:
		f.DeleteSelection()
		f.Insert('\n')
	default:
		if k.Rune < 32 {
			return false
		}
		f.DeleteSelection()
		f.Insert(k.Rune)
	}
	if p.grid == g {
		if f.Text() != before {
			p.changeGrid()
		} else {
			p.positionGrid()
		}
	}
	if ctx != nil {
		ctx.Invalidate()
	}
	return true
}

// GridField exposes the active cell to the standard Edit menu and clipboard.
func (p *Page) GridField() *edit.Buffer {
	if g := p.activeGrid(); g != nil {
		return g.field
	}
	return nil
}
func (p *Page) GridFieldChanged() { p.changeGrid() }

func (p *Page) gridRows(b doc.Block, width float32) []rendered {
	g := p.activeGrid()
	var columns []float32
	if g != nil && g.first == b.Line {
		columns = g.columns
	}
	rows := p.layoutTable(b.GridRows, width, columns)
	for i := range rows {
		ln := &rows[i]
		ln.gridFirst = b.Line
		ln.gridRow = i
		if g == nil || g.first != b.Line || g.row != i || g.col >= len(ln.cols) {
			continue
		}
		var wrapped [][]piece
		for j, line := range g.field.Lines() {
			for _, chunk := range p.wrapRaw(line, max(1, ln.cols[g.col]-2*cellPad), p.theme.Body, false, p.theme.UIFont) {
				wrapped = append(wrapped, []piece{{text: chunk.text, sourceLine: j + 1, sourceCol: chunk.col, size: p.theme.Body, color: rgb(p.theme.Ink), family: p.theme.UIFont}})
			}
		}
		old := p.rowHeight(*ln)
		ln.cellLines[g.col] = wrapped
		rows[0].tableH += p.rowHeight(*ln) - old
	}
	return rows
}

func (p *Page) gridCaret(canvas widget.Canvas, g *gridEdit, pc piece, x, y, h float32) {
	f := g.field
	line := pc.sourceLine - 1
	start := 0
	for i := 0; i < line; i++ {
		start += utf8.RuneCountInString(f.LineText(i+1)) + 1
	}
	start += pc.sourceCol
	text := []rune(pc.text)
	advance := func(n int) float32 { return p.advText(string(text[:n]), pc.size, false, pc.family) }
	if a, b, ok := f.Selection(); ok {
		lo, hi := max(0, a-start), min(len(text), b-start)
		if hi > lo {
			canvas.DrawRect(geometry.NewRect(x+advance(lo), y, advance(hi)-advance(lo), h), rgba(p.theme.Selection))
		}
	}
	if f.CaretLine() != line {
		return
	}
	col := f.CaretCol() - pc.sourceCol
	if col < 0 || col > len(text) || (col == len(text) && f.CaretCol() != utf8.RuneCountInString(f.LineText(line+1))) {
		return
	}
	drawModalCaret(canvas, geometry.NewRect(x+advance(col), y+2, 1.5, h-4), rgb(p.theme.Accent), false)
}

func (p *Page) GrabsKey(k event.Key) bool { return k == event.KeyTab && p.grid != nil }

func (p *Page) dragGrid(point geometry.Point) {
	g := p.grid
	for _, ln := range p.lines {
		if ln.gridFirst != g.first || ln.gridRow != g.row {
			continue
		}
		lines := ln.cellLines[g.col]
		if len(lines) == 0 {
			return
		}
		dx := point.X - p.Bounds().Min.X - p.gutterWidth() - ln.inset - cellPad
		for _, w := range ln.cols[:g.col] {
			dx -= w
		}
		dy := point.Y - p.Bounds().Min.Y - ln.top - ln.before - cellPadY
		j := min(len(lines)-1, max(0, int(dy/(p.theme.Body*compactLead))))
		if len(lines[j]) == 0 {
			return
		}
		pc := lines[j][0]
		g.field.Place(pc.sourceLine-1, pc.sourceCol+p.fitCol(pc.text, max(0, dx), pc.size, false, pc.family))
		g.field.Select(g.dragAnchor, g.field.Cursor())
		p.positionGrid()
		return
	}
}

// Keep the insertion point in view as a cell gains wrapped lines.
func (p *Page) revealGridCaret() {
	g := p.grid
	if g == nil || !g.reveal || p.onScroll == nil {
		return
	}
	height, scroll, ok := p.windowGeom()
	if !ok {
		return
	}
	g.reveal = false
	line, col := g.field.CaretLine()+1, g.field.CaretCol()
	length := utf8.RuneCountInString(g.field.LineText(line))
	h := p.theme.Body * compactLead
	for _, row := range p.lines {
		if row.gridFirst != g.first || row.gridRow != g.row {
			continue
		}
		for i, runs := range row.cellLines[g.col] {
			if len(runs) == 0 || runs[0].sourceLine != line {
				continue
			}
			if _, ok := caretInRow(rendered{col: runs[0].sourceCol, pieces: runs}, col, length); !ok {
				continue
			}
			top := row.top + row.before + cellPadY + float32(i)*h
			if top < scroll {
				p.onScroll(top)
			} else if top+h > scroll+height {
				p.onScroll(top + h - height)
			}
			return
		}
	}
}
