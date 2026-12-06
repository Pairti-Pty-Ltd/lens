package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/icon"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/doc"
)

// Match the outline of icon.Filter so toggling only changes its fill.
var activeFilterIcon = icon.FromSVG("filter-active", 24, "M4 5H20L14 12V19L10 17V12Z")

// TableSelection describes one table in one document. Rows retain their
// original Markdown line numbers throughout filtering and sorting.
type TableSelection struct {
	Key, Path  string
	Headers    []string
	Rows       []doc.Block
	View       doc.TableView
	order      []int
	headerLine int
	revision   uint64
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
		return p.layoutTable(rows, width, nil)
	}
	encoded, _ := json.Marshal(rows[0].Cells)
	key := fmt.Sprintf("%s\x00%s\x00%d", p.path, encoded, occurrence)
	t := p.tableViews[key]
	if t == nil {
		t = &TableSelection{Key: key, Path: p.path, Headers: rows[0].Cells}
	}
	if _, figure := figureRow(rows); figure {
		return p.layoutTable(rows, width, nil)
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
	t.headerLine = rows[0].Line
	if p.buf != nil {
		t.revision = p.buf.Revision()
	}
	sorted := make([]doc.Block, 1, len(t.order)+1)
	sorted[0] = rows[0]
	for _, i := range t.order {
		row := body[i]
		row.Line = rows[0].Line + i + 2
		sorted = append(sorted, row)
	}
	out := p.layoutTable(sorted, width, nil)
	if len(out) > 0 && len(out[0].cols) > 0 {
		out[0].tableMenu = t
		if len(t.View.Groups)+len(t.View.Sort) > 0 {
			out[0].before += tableBarHeight(widthForColumns(out[0].cols))
			out[0].tableCount = t.summary()
		}
	}
	return out
}
func (p *Page) showColumnMenu(t *TableSelection, col int, right, top float32) {
	box := geometry.NewRect(right-18, top+cellPadY+2, 16, 16)
	p.OnTableColumn(t, col, box.Translate(screenOrigin(p).Sub(p.Bounds().Min)))
}

func (p *Page) openTableColumn(at geometry.Point) bool {
	if height, scroll, ok := p.windowGeom(); ok {
		if header, rect := p.pinnedHeader(p.rowAtY(scroll), scroll, height); header != nil && rect.Contains(at) {
			x := rect.Min.X
			for col, w := range header.cols {
				x += w
				if at.X < x {
					p.showColumnMenu(header.tableMenu, col, x, rect.Min.Y)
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
		bar := tableBar(x, top, width)
		if bar.apply.Contains(at) && p.OnApplyTable != nil {
			p.OnApplyTable(r.tableMenu, bar.apply.Translate(screenOrigin(p).Sub(p.Bounds().Min)))
			return true
		}
		if bar.clear.Contains(at) {
			p.ApplyTableView(r.tableMenu, doc.TableView{})
			return true
		}
	}
	for col, w := range r.cols {
		if geometry.NewRect(x+w-20, top, 20, p.rowHeight(r)).Contains(at) {
			p.showColumnMenu(r.tableMenu, col, x+w, top)
			return true
		}
		x += w
	}
	return false
}
func (p *Page) VisibleMarkdown(t *TableSelection) (string, error) {
	lines, err := p.tableSource(t)
	if err != nil {
		return "", err
	}
	return t.projectMarkdown(lines) + "\n", nil
}

func (p *Page) tableSource(t *TableSelection) ([]string, error) {
	if p.buf == nil || p.path != t.Path || t.revision != p.buf.Revision() {
		return nil, fmt.Errorf("table changed; reopen its view")
	}
	lines := p.buf.Lines()
	first := t.headerLine - 1
	end := first + 2 + len(t.Rows)
	if first < 0 || end > len(lines) {
		return nil, fmt.Errorf("table rows changed")
	}
	return lines[first:end], nil
}

// projectMarkdown retains the original cell markup, spacing and alignment row.
func (t *TableSelection) projectMarkdown(lines []string) string {
	visible := make([]string, 0, len(t.order)+2)
	visible = append(visible, lines[:2]...)
	for _, i := range t.order {
		visible = append(visible, lines[2+i])
	}
	// Keep line endings in their output positions, including an unterminated final row.
	for i, line := range visible {
		ending := lines[i]
		if i == len(visible)-1 {
			ending = lines[len(lines)-1]
		}
		visible[i] = strings.TrimSuffix(line, "\r")
		if strings.HasSuffix(ending, "\r") {
			visible[i] += "\r"
		}
	}
	return strings.Join(visible, "\n")
}

func (p *Page) WriteTableView(t *TableSelection) error {
	lines, err := p.tableSource(t)
	if err != nil {
		return err
	}
	old := strings.Join(lines, "\n")
	next := t.projectMarkdown(lines)
	if next != old {
		p.buf.Place(t.headerLine-1, 0)
		start := p.buf.Cursor()
		p.buf.ReplaceSpan(start, start+utf8.RuneCountInString(old), next, 0)
	}
	p.ApplyTableView(t, doc.TableView{})
	p.SetBlocks(doc.Render(p.path, []byte(p.buf.Text())))
	if p.onEdit != nil {
		p.onEdit()
	}
	return nil
}

func widthForColumns(cols []float32) float32 {
	var width float32
	for _, w := range cols {
		width += w
	}
	return width
}

func tableBarHeight(width float32) float32 {
	if width < 350 {
		return 62
	}
	return 38
}

type tableBarLayout struct{ bounds, summary, clear, apply geometry.Rect }

func tableBar(x, top, width float32) tableBarLayout {
	h := tableBarHeight(width)
	bounds := geometry.NewRect(x, top-h, width, h-3)
	left := x + 8
	right := min(bounds.Max.X-8, left+640)
	buttons := min(float32(182), max(0, right-left))
	bx := right - buttons
	summary := geometry.NewRect(left, bounds.Min.Y, max(0, bx-left-8), h-3)
	if h > 38 {
		bx = left
		summary = geometry.NewRect(left, bounds.Min.Y, max(0, right-left), 25)
	}
	y := bounds.Max.Y - 27
	clear := geometry.NewRect(bx, y, buttons*0.35, 24)
	apply := geometry.NewRect(clear.Max.X+4, y, max(0, buttons-clear.Width()-4), 24)
	return tableBarLayout{bounds, summary, clear, apply}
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
			values := strings.Join(r.Values, ", ")
			if r.Op == "Between" && len(r.Values) == 2 {
				values = r.Values[0] + " and " + r.Values[1]
			}
			alternatives = append(alternatives, strings.TrimSpace(header(r.Column)+" "+strings.ToLower(r.Op)+" "+values))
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
