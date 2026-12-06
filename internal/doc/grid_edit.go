package doc

import (
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// EditableGrid keeps the original field bytes so editing one cell preserves
// its neighbors' markup, indentation and blank lines.
type EditableGrid struct {
	widths          []string
	rows            [][][]string // row, physical line, column
	borders         []byte
	prefix, newline string
}

func ParseEditableGrid(source string) *EditableGrid {
	g := &EditableGrid{newline: "\n"}
	if strings.Contains(source, "\r\n") {
		g.newline = "\r\n"
	}
	lines := strings.Split(source, g.newline)
	first := strings.TrimLeft(lines[0], " ")
	g.prefix = lines[0][:len(lines[0])-len(first)]
	if len(first) < 3 || first[0] != '+' || first[len(first)-1] != '+' {
		return nil
	}
	g.widths = strings.Split(first[1:len(first)-1], "+")
	if len(g.widths) < 2 {
		return nil
	}
	for _, w := range g.widths {
		if len(w) == 0 || strings.Trim(w, "-") != "" {
			return nil
		}
	}
	header := strings.ReplaceAll(first, "-", "=")
	var row [][]string
	for _, line := range lines[1:] {
		if !strings.HasPrefix(line, g.prefix) {
			return nil
		}
		line = strings.TrimPrefix(line, g.prefix)
		if line == first || line == header {
			if len(row) == 0 {
				return nil
			}
			g.rows = append(g.rows, row)
			g.borders = append(g.borders, line[1])
			row = nil
			continue
		}
		cells := gridFields([]byte(line), g.widths)
		if cells == nil {
			return nil
		}
		row = append(row, cells)
	}
	if len(row) > 0 || len(g.rows) == 0 {
		return nil
	}
	return g
}
func (g *EditableGrid) Rows() int { return len(g.rows) }
func (g *EditableGrid) Cols() int { return len(g.widths) }
func (g *EditableGrid) Cell(row, col int) string {
	var lines []string
	for _, physical := range g.rows[row] {
		lines = append(lines, strings.TrimRight(strings.TrimPrefix(physical[col], " "), " "))
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// Rewrite changes one cell. Columns grow in display columns, including wide glyphs.
func (g *EditableGrid) Rewrite(row, col int, value string) string {
	values := strings.Split(value, "\n")
	width := len(g.widths[col])
	for _, v := range values {
		width = max(width, uniseg.StringWidth(v)+2)
	}
	var lines []string
	border := func(ch byte) string {
		parts := make([]string, len(g.widths))
		for j, w := range g.widths {
			n := len(w)
			if j == col {
				n = width
			}
			parts[j] = strings.Repeat(string(ch), n)
		}
		return g.prefix + "+" + strings.Join(parts, "+") + "+"
	}
	lines = append(lines, border('-'))
	for i, physical := range g.rows {
		height := len(physical)
		if i == row {
			height = len(values)
			for k, cells := range physical {
				for j, c := range cells {
					if j != col && strings.TrimSpace(c) != "" {
						height = max(height, k+1)
					}
				}
			}
		}
		for k := 0; k < height; k++ {
			fields := make([]string, len(g.widths))
			for j, w := range g.widths {
				v := ""
				n := len(w)
				if k < len(physical) {
					v = physical[k][j]
				}
				if j == col {
					n = width
					if i == row {
						v = ""
						if k < len(values) {
							v = " " + values[k]
						}
					}
				}
				fields[j] = v + strings.Repeat(" ", max(0, n-uniseg.StringWidth(v)))
			}
			lines = append(lines, g.prefix+"|"+strings.Join(fields, "|")+"|")
		}
		lines = append(lines, border(g.borders[i]))
	}
	return strings.Join(lines, g.newline)
}

// GridCellColumn returns the source rune column just after the leading cell padding.
func GridCellColumn(border, line string, col int) int {
	start := strings.Index(border, "+")
	if start < 0 {
		return 0
	}
	cols := strings.Split(strings.Trim(strings.TrimSpace(border), "+"), "+")
	fields := gridFields([]byte(strings.TrimSpace(line)), cols)
	if col >= len(fields) {
		return 0
	}
	n := utf8.RuneCountInString(border[:start]) + 1
	for i := 0; i < col; i++ {
		n += utf8.RuneCountInString(fields[i]) + 1
	}
	if strings.HasPrefix(fields[col], " ") {
		n++
	}
	return n
}
