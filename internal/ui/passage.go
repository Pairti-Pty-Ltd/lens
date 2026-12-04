package ui

import "pairti-lense/internal/edit"

// Passage identifies a source line and its vertical position in the viewport.
// The caret anchors an editing session. Scrolling past it anchors the top line.
type Passage struct {
	Line   int
	Offset float32
	Col    int // source column of the anchored visual row
}

func (p *Page) Passage() Passage {
	h, y, ok := p.windowGeom()
	if !ok {
		h = p.Bounds().Height()
	}
	if p.buf != nil {
		caret := Passage{Line: p.buf.CaretLine() + 1, Col: p.buf.CaretCol()}
		if top, height, found := p.passageRow(caret); found && top >= y && top+height <= y+h {
			caret.Offset = top - y
			return caret
		}
	}
	var top float32
	for _, row := range p.lines {
		height := row.before + p.rowHeight(row)
		if top+height > y && (row.src > 0 || row.num > 0) {
			return Passage{Line: max(row.src, row.num), Col: row.col, Offset: top - y}
		}
		top += height
	}
	return Passage{Line: p.lineAt(y)}
}

// A source line can occupy many screen rows at a narrow reading width.
func (p *Page) passageRow(anchor Passage) (top, height float32, found bool) {
	var y float32
	for _, row := range p.lines {
		h := row.before + p.rowHeight(row)
		if (row.src == anchor.Line || row.num == anchor.Line) && row.col <= anchor.Col {
			top, height, found = y, h, true
		} else if found {
			break
		}
		y += h
	}
	return
}

func (p *Page) passageY(anchor Passage) float32 {
	if top, _, ok := p.passageRow(anchor); ok {
		return top
	}
	return p.LineY(anchor.Line)
}

// ResumeFormatted renders the active block and keeps keyboard editing available.
// Resolve the scroll offset after the destination width has been laid out.
func (p *Page) ResumeFormatted(anchor Passage) {
	if p.buf != nil && p.buf.Modal.Mode != edit.ModeView {
		p.Reopen(p.buf.CaretLine() + 1)
	}
	p.anchor = anchor
	p.MarkNeedsLayout()
}

func (e *Editor) Passage() Passage {
	rows := e.visualRows()
	caret := rowAt(rows, e.buf.CaretLine(), e.buf.CaretCol())
	y := float32(caret) * e.lineH()
	if y >= e.scroll && y+e.lineH() <= e.scroll+e.Bounds().Height() {
		return Passage{Line: e.buf.CaretLine() + 1, Offset: y - e.scroll, Col: e.buf.CaretCol()}
	}
	top := min(len(rows)-1, int(e.scroll/e.lineH()))
	return Passage{Line: rows[top].line + 1, Col: rows[top].col, Offset: float32(top)*e.lineH() - e.scroll}
}

func (e *Editor) restoreRows(anchor Passage, rows []sourceRow) {
	col := anchor.Col
	if anchor.Line == e.buf.CaretLine()+1 {
		col = e.buf.CaretCol()
	}
	e.scroll = max(0, float32(rowAt(rows, anchor.Line-1, col))*e.lineH()-anchor.Offset)
}

func (e *Editor) RestorePassage(anchor Passage) {
	e.pendingPassage = anchor
	e.restoreRows(anchor, e.visualRows())
	e.clampScroll()
	e.MarkNeedsLayout()
	e.SetNeedsRedraw(true)
}
