package ui

import (
	"slices"
	"sort"
	"strings"

	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
)

func (p *Page) tableRuns(spans []doc.Span, header bool) []piece {
	var runs []piece
	for _, sp := range spans {
		if sp.Image {
			if pic := p.pictureInfo(sp.Link); pic != nil {
				fw, fh := fitScaledPicture(pic.w, pic.h, float32(max(pic.w, 1)), diagramMaxH, p.imgScale())
				runs = append(runs, piece{img: pic, imgW: float32(fw), imgH: float32(fh)})
				continue
			}
			sp.Text = imageLabel(sp.Text, sp.Link)
			sp.Link = ""
		}
		pc := piece{text: sp.Text, size: p.theme.Body, family: p.theme.UIFont, color: rgb(p.theme.Ink),
			bold: header || sp.Bold, italic: sp.Italic, strike: sp.Strike, marked: sp.Marked, code: sp.Code, link: sp.Link}
		if sp.Image {
			pc.color = rgb(p.theme.Muted)
		}
		if pc.code {
			pc.family = p.inlineFamily(pc)
			pc.size *= inlineCodeScale
			pc.leftInset, pc.rightInset = inlineInset, inlineInset
		}
		if sp.Link != "" {
			pc.color = rgb(p.theme.Accent)
		}
		if len(runs) == 0 {
			if dot, rest := splitBullet(pc.text); dot {
				runs = append(runs, piece{bullet: true, size: p.theme.Body})
				pc.text = rest
			}
		}
		if pc.text != "" {
			runs = append(runs, pc)
		}
	}
	return runs
}

// Width-independent measurements for a pipe table in the current block set.
// Fitting the columns mutates scratch slices, never the retained measurements.
type tableSize struct {
	natural, minimum []float32
	runs             [][][]piece
	menu             bool
	scale            float64
	imgScale         float32
	// Only the latest fitted rows are retained.
	wrapped  []rendered
	revision uint64
}

func (p *Page) measureTable(rows []doc.Block, n int) *tableSize {
	header := rows[0]
	menu := p.OnTableColumn != nil
	var scale float64
	if p.nativeCode != nil {
		scale = p.nativeCode.scale
	}
	imgScale := p.imgScale()
	// Only retain measured Markdown tables. Grid editing and custom views
	// can change the rows without replacing the document blocks.
	cacheable := p.measure != nil && header.Line > 0 && len(header.CellColumns) > 0 && len(p.tableViews) == 0
	if cacheable {
		if size := p.tableSizes[header.Line]; size != nil && size.menu == menu && size.scale == scale && size.imgScale == imgScale {
			return size
		}
	}
	nat := make([]float32, n)
	mins := make([]float32, n)
	all := make([][][]piece, len(rows))
	for i, row := range rows {
		all[i] = make([][]piece, n)
		for c, text := range row.Cells {
			spans := []doc.Span{{Text: text}}
			if c < len(row.CellSpans) {
				spans = row.CellSpans[c]
			}
			runs := p.tableRuns(spans, row.Kind == "th")
			natural := p.piecesWidth(runs) + 2*cellPad
			if row.Kind == "th" && p.OnTableColumn != nil {
				natural += 20
				mins[c] = max(mins[c], 38)
			}
			all[i][c] = runs
			nat[c] = max(nat[c], natural)
			for _, run := range runs {
				for _, word := range strings.Fields(run.text) {
					mins[c] = max(mins[c], p.advText(word, run.size, run.bold, run.family)+2*cellPad)
				}
			}
		}
	}

	size := &tableSize{natural: nat, minimum: mins, runs: all, menu: menu, scale: scale, imgScale: imgScale}
	if cacheable {
		if p.tableSizes == nil {
			p.tableSizes = make(map[int]*tableSize)
		}
		p.tableSizes[header.Line] = size
	}
	return size
}

// Wrap each styled run at a word boundary, falling back to rune boundaries
// when a single identifier exceeds the width of the column.
func (p *Page) wrapTableRuns(runs []piece, width float32) [][]piece {
	var lines [][]piece
	var line []piece
	var used float32
	flush := func() {
		lines = append(lines, line)
		line = nil
		used = 0
	}
	for _, run := range runs {
		if run.img != nil {
			if len(line) > 0 {
				flush()
			}
			pc := run
			maxW := width
			if maxW < 1 {
				maxW = 1
			}
			fw, fh := fitScaledPicture(pc.img.w, pc.img.h, maxW, diagramMaxH, p.imgScale())
			pc.imgW, pc.imgH = float32(fw), float32(fh)
			line = append(line, pc)
			flush()
			continue
		}
		if run.bullet {
			line = append(line, run)
			used += p.pieceWidth(run)
			continue
		}
		for i, part := range strings.Split(run.text, "\n") {
			if i > 0 {
				flush()
			}
			text := []rune(part)
			for len(text) > 0 {
				if len(line) == 0 {
					for len(text) > 0 && (text[0] == ' ' || text[0] == '\t') {
						text = text[1:]
					}
				}
				if len(text) == 0 {
					break
				}
				available := width - used - run.leftInset - run.rightInset
				end := p.tablePrefix(run, text, available, len(line) == 0)
				if end < len(text) && (end == 0 || text[end] != ' ') {
					found := false
					for i, ch := range slices.Backward(text[:end]) {
						if ch == ' ' || ch == '\t' {
							end = i + 1
							found = true
							break
						}
					}
					if !found && len(line) > 0 {
						flush()
						continue
					}
				}
				end = max(1, end)
				pc := run
				pc.text = string(text[:end])
				text = text[end:]
				if len(text) > 0 {
					pc.text = strings.TrimRight(pc.text, " \t")
				}
				if pc.text != "" {
					line = append(line, pc)
					used += p.pieceWidth(pc)
				}
				if len(text) > 0 && len(line) > 0 {
					flush()
				}
			}
		}
	}
	if len(line) > 0 {
		flush()
	}
	return lines
}

func cellLineHeight(line []piece, lineH float32) float32 {
	h := lineH
	for _, pc := range line {
		if pc.imgH > h {
			h = pc.imgH
		}
	}
	return h
}

// Prefer complete words. Column sizing already measured whole runs and
// individual words, so most of these lookups reuse exact shaped advances.
func (p *Page) tablePrefix(run piece, text []rune, width float32, empty bool) int {
	if p.measure == nil {
		// Initial layout uses a uniform advance. Avoid building substrings.
		return sort.Search(len(text), func(i int) bool {
			return p.estimatedWidth(i+1, run.size, run.family) > width
		})
	}
	fits := func(n int) bool {
		return p.advText(string(text[:n]), run.size, run.bold, run.family) <= width
	}
	// The complete run was measured for column sizing. A suffix after a
	// soft wrap was not: avoid shaping all of it on every subsequent line.
	lo, hi := 0, min(len(text), 32)
	if hi == len(text) {
		key := p.widthKey(string(text), run.size, run.bold, run.family)
		if w, ok := p.widths.lookup(key); ok && w <= width {
			return hi
		}
	}
	// Tabs use the existing rune search and whitespace handling in the caller.
	if !slices.Contains(text[:hi], '\t') {
		for i, ch := range text[:hi] {
			if ch != ' ' || i == 0 {
				continue
			}
			if !fits(i) {
				if lo > 0 || !empty {
					return lo
				}
				hi = i
				break
			}
			lo = i
		}
		if hi == len(text) && (lo > 0 || !empty) {
			if fits(hi) {
				return hi
			}
			return lo
		}
	}
	// Start the exact search near the available width. A narrow column
	// often fits only a few runes, even when the remaining word is long.
	if lo == 0 && run.size > 0 {
		hi = min(hi, max(2, int(2*width/run.size)))
	}
	for hi < len(text) && fits(hi) {
		lo = hi
		hi = min(len(text), hi*2)
	}
	for lo < hi {
		mid := lo + (hi-lo+1)/2
		if fits(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// Each paragraph flows independently inside the single cell. Keep the
// document-relative run positions when moving the lines into the table card.
func (p *Page) layoutGrid(b doc.Block, width float32) []rendered {
	var lines [][]piece
	for _, para := range b.GridParagraphs {
		if len(lines) > 0 {
			lines = append(lines, nil)
		}
		rows := p.layoutFlow(para, para.Spans, width-2*cellPad, p.theme.Body, 0, rgb(p.theme.Ink), doc.IsHeading(para.Kind), widget.Color{}, p.theme.UIFont)
		if p.buf != nil {
			p.mapFlowSource(rows, para)
		}
		for _, row := range rows {
			lines = append(lines, row.pieces)
		}
	}
	row := rendered{gridCell: true, cols: []float32{width}, cellLines: [][][]piece{lines}, before: 10, num: b.Line, src: b.Line, tableEnd: true}
	row.tableH = p.rowHeight(row)
	return []rendered{row}
}
