package ui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/doc"
)

// TableSelection describes one table in one document. Rows retain their
// original Markdown line numbers throughout filtering and sorting.
type TableSelection struct {
	Key, Path string
	Headers   []string
	Rows      []doc.Block
	View      doc.TableView
	order     []int
}

func (t *TableSelection) Visible() int { return len(t.order) }
func (p *Page) ApplyTableView(t *TableSelection, v doc.TableView) {
	if p.tableViews == nil {
		p.tableViews = map[string]*TableSelection{}
	}
	t.View = v
	t.order = nil
	p.tableViews[t.Key] = t
	p.openLine = 0
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}
func (p *Page) viewTable(rows []doc.Block, width float32, occurrence int) []rendered {
	if p.OnTableColumn == nil || len(rows[0].CellColumns) == 0 {
		return p.layoutTable(rows, width)
	}
	encoded, _ := json.Marshal(rows[0].Cells)
	key := fmt.Sprintf("%s\x00%s\x00%d", p.path, encoded, occurrence)
	t := p.tableViews[key]
	if t == nil {
		t = &TableSelection{Key: key, Path: p.path, Headers: rows[0].Cells}
	}
	if _, figure := figureRow(rows); figure {
		return p.layoutTable(rows, width)
	}
	body := rows[1:]
	// Keep the active cell in its visible slot until inline editing finishes.
	editing := false
	for i := range body {
		if rows[0].Line+i+2 == p.openLine && p.openLine > 0 {
			editing = true
			break
		}
	}
	if !editing || t.order == nil || len(t.Rows) != len(body) {
		t.order = t.View.Order(body)
	}
	t.Rows = body
	sorted := make([]doc.Block, 1, len(t.order)+1)
	sorted[0] = rows[0]
	for _, i := range t.order {
		row := body[i]
		row.Line = rows[0].Line + i + 2
		sorted = append(sorted, row)
	}
	out := p.layoutTable(sorted, width)
	if len(out) > 0 && len(out[0].cols) > 0 {
		out[0].tableMenu = t
		if len(t.View.Groups)+len(t.View.Sort) > 0 {
			out[0].before += 20
			out[0].tableCount = t.summary()
		}
	}
	return out
}
func (p *Page) openTableColumn(at geometry.Point) bool {
	if height, scroll, ok := p.windowGeom(); ok {
		if header, rect := p.pinnedHeader(p.rowAtY(scroll), scroll, height); header != nil && rect.Contains(at) {
			x := rect.Min.X
			for col, w := range header.cols {
				x += w
				if at.X < x {
					p.OnTableColumn(header.tableMenu, col)
					break
				}
			}
			return true
		}
	}
	i := p.rowAtY(at.Y - p.Bounds().Min.Y)
	if i < 0 || i >= len(p.lines) {
		return false
	}
	r := p.lines[i]
	if r.tableMenu == nil {
		return false
	}
	top := p.Bounds().Min.Y + r.top + r.before
	x := p.Bounds().Min.X + p.gutterWidth() + r.inset + r.textInset()
	if r.tableCount != "" {
		width := float32(0)
		for _, w := range r.cols {
			width += w
		}
		if geometry.NewRect(x+width-58, top-20, 58, 20).Contains(at) {
			p.ApplyTableView(r.tableMenu, doc.TableView{})
			return true
		}
	}
	for col, w := range r.cols {
		if geometry.NewRect(x+w-20, top, 20, p.rowHeight(r)).Contains(at) {
			p.OnTableColumn(r.tableMenu, col)
			return true
		}
		x += w
	}
	return false
}
func (p *Page) VisibleMarkdown(t *TableSelection) (string, error) {
	if p.buf == nil || p.path != t.Path {
		return "", fmt.Errorf("table is no longer open")
	}
	lines := p.buf.Lines()
	// Locate the current header through its row in the layout, including empty tables.
	for _, r := range p.lines {
		if r.tableMenu != nil && r.tableMenu.Key == t.Key {
			if r.src < 1 || r.src >= len(lines) {
				break
			}
			result := []string{lines[r.src-1], lines[r.src]}
			for _, i := range t.order {
				line := r.src + i + 2
				if line < 1 || line > len(lines) {
					return "", fmt.Errorf("table rows changed")
				}
				result = append(result, lines[line-1])
			}
			return strings.Join(result, "\n") + "\n", nil
		}
	}
	return "", fmt.Errorf("table rows changed")
}

func (t *TableSelection) summary() string {
	header := func(col int) string {
		if col >= 0 && col < len(t.Headers) && t.Headers[col] != "" {
			return t.Headers[col]
		}
		return fmt.Sprintf("Column %d", col+1)
	}
	var groups []string
	for _, group := range t.View.Groups {
		var alternatives []string
		for _, r := range group {
			alternatives = append(alternatives, strings.TrimSpace(header(r.Column)+" "+r.Op+" "+strings.Join(r.Values, ", ")))
		}
		text := strings.Join(alternatives, " OR ")
		if len(alternatives) > 1 {
			text = "(" + text + ")"
		}
		groups = append(groups, text)
	}
	join := " AND "
	if t.View.Any {
		join = " OR "
	}
	parts := []string{fmt.Sprintf("%d of %d rows", t.Visible(), len(t.Rows))}
	if len(groups) > 0 {
		parts = append(parts, strings.Join(groups, join))
	}
	for _, sort := range t.View.Sort {
		direction := "↑"
		if sort.Desc {
			direction = "↓"
		}
		parts = append(parts, header(sort.Column)+" "+direction)
	}
	return strings.Join(parts, " · ")
}

// pinnedHeader computes the same document-space bounds for paint and input.
func (p *Page) pinnedHeader(first int, scroll, height float32) (*rendered, geometry.Rect) {
	if first >= len(p.lines) {
		return nil, geometry.Rect{}
	}
	row := p.lines[first]
	if row.cardEnd <= row.cardStart+1 {
		return nil, geometry.Rect{}
	}
	header := &p.lines[row.cardStart]
	h := p.rowHeight(*header)
	if header.tableMenu == nil || scroll <= header.top+header.before || h >= height {
		return nil, geometry.Rect{}
	}
	width := float32(0)
	for _, col := range header.cols {
		width += col
	}
	y := min(scroll, p.lines[row.cardEnd-1].bottom-h)
	x := p.Bounds().Min.X + p.gutterWidth() + header.inset + header.textInset()
	return header, geometry.NewRect(x, p.Bounds().Min.Y+y, width, h)
}
func (p *Page) drawPinnedHeader(canvas widget.Canvas, first int, top, bottom float32) {
	header, rect := p.pinnedHeader(first, top, bottom-top)
	if header == nil {
		return
	}
	canvas.PushClip(rect)
	defer canvas.PopClip()
	canvas.DrawRect(rect, mixHex(p.theme.Surface, p.theme.Ink, 0.08))
	row := *header
	row.tableCount = ""
	p.drawTableRow(canvas, rect.Min.X, rect.Min.Y, rect.Height(), row, p.Bounds().Min.Y+top, p.Bounds().Min.Y+bottom)
}
