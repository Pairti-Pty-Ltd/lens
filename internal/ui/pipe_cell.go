package ui

import (
	"strings"
	"unicode/utf8"
)

// Map wrapped labels within the Goldmark cell that owns them. Coordinates in
// the document buffer count runes, including inline Markdown delimiters.
func (p *Page) mapPipeCells(ln *rendered, unchanged []bool) {
	source := []rune(p.sourceLine(ln.src))
	for cell, bounds := range ln.pipeCells {
		if unchanged != nil && unchanged[cell] {
			continue
		}
		start, end := bounds[0], bounds[1]
		if start < 0 || end > len(source) {
			continue
		}
		content := string(source[start:end])
		if p.openLine == ln.src && p.buf.CaretCol() >= start && p.buf.CaretCol() <= end {
			ln.activeCell = cell + 1
			lines := [][]piece{}
			th := p.theme
			for _, chunk := range p.wrapRaw(content, ln.cols[cell]-2*cellPad, th.Body, false, th.UIFont) {
				lines = append(lines, []piece{{text: chunk.text, sourceLine: ln.src, sourceCol: start + chunk.col, size: th.Body, family: th.UIFont, color: rgb(th.Ink)}})
			}
			ln.cellLines[cell] = lines
			continue
		}
		col := start
		for _, line := range ln.cellLines[cell] {
			for i := range line {
				pc := &line[i]
				if pos := strings.Index(content, pc.text); pos >= 0 {
					col += utf8.RuneCountInString(content[:pos])
					content = content[pos+len(pc.text):]
					pc.sourceLine, pc.sourceCol = ln.src, col
					col += utf8.RuneCountInString(pc.text)
				} else {
					pc.sourceLine, pc.sourceCol = ln.src, col
				}
			}
		}
	}
}
