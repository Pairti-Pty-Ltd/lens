// WordprocessingML sections end at sectPr. The paragraph carrying a section
// break describes the pages before it; the body sectPr describes the last run.
package report

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

// Keep byte ranges so fields, relationships, namespace prefixes and unfamiliar
// markup survive unchanged when inserting Word layout properties.
type wordNode struct {
	name             string
	attrs            []xml.Attr
	start, open, end int
	kids             []*wordNode
	text             string
}

func wordTree(src string) (*wordNode, error) {
	d := xml.NewDecoder(strings.NewReader(src))
	root := &wordNode{}
	stack := []*wordNode{root}
	for {
		start := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			return root, nil
		}
		if err != nil {
			return nil, err
		}
		parent := stack[len(stack)-1]
		switch v := tok.(type) {
		case xml.StartElement:
			n := &wordNode{name: v.Name.Local, attrs: v.Attr, start: start, open: int(d.InputOffset())}
			parent.kids = append(parent.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			parent.end = int(d.InputOffset())
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if parent.name == "t" {
				parent.text += string(v)
			}
		}
	}
}
func (n *wordNode) child(name string) *wordNode {
	if n != nil {
		for _, c := range n.kids {
			if c.name == name {
				return c
			}
		}
	}
	return nil
}
func (n *wordNode) attr(key string) string {
	if n != nil {
		for _, a := range n.attrs {
			if a.Name.Local == key {
				return a.Value
			}
		}
	}
	return ""
}
func (n *wordNode) number(key string, fallback int) int {
	v, e := strconv.Atoi(n.attr(key))
	if e != nil {
		return fallback
	}
	return v
}
func (n *wordNode) words() string {
	var s strings.Builder
	var walk func(*wordNode)
	walk = func(c *wordNode) {
		s.WriteString(c.text)
		for _, k := range c.kids {
			walk(k)
		}
		if c.name == "p" || c.name == "br" {
			s.WriteByte(' ')
		}
	}
	walk(n)
	return s.String()
}

type wordEdit struct {
	start, end int
	value      string
}

func applyWordEdits(src string, edits []wordEdit) string {
	slices.SortStableFunc(edits, func(a, b wordEdit) int {
		if a.start == b.start {
			return a.end - b.end
		}
		return a.start - b.start
	})
	var out strings.Builder
	pos := 0
	for _, e := range edits {
		out.WriteString(src[pos:e.start])
		out.WriteString(e.value)
		pos = e.end
	}
	out.WriteString(src[pos:])
	return out.String()
}

func publishWord(raw, out string) error {
	z, err := zip.OpenReader(raw)
	if err != nil {
		return err
	}
	defer z.Close()
	read := func(name string) (string, error) {
		r, e := z.Open(name)
		if e != nil {
			return "", e
		}
		defer r.Close()
		b, e := io.ReadAll(r)
		return string(b), e
	}
	const main = "word/document.xml"
	src, err := read(main)
	if err != nil {
		return err
	}
	if strings.Contains(src, "<w:tbl>") {
		styles, err := read("word/styles.xml")
		if err != nil {
			return err
		}
		src, err = layoutWord(src, styles)
		if err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(filepath.Dir(out), ".lens-word-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	w := zip.NewWriter(f)
	for _, part := range z.File {
		if part.Name == main {
			var dest io.Writer
			dest, err = w.CreateHeader(&part.FileHeader)
			if err == nil {
				_, err = io.WriteString(dest, src)
			}
		} else {
			err = w.Copy(part)
		}
		if err != nil {
			break
		}
	}
	closeZip := w.Close()
	closeFile := f.Close()
	if err != nil {
		return err
	}
	if closeZip != nil {
		return closeZip
	}
	if closeFile != nil {
		return closeFile
	}
	return os.Rename(f.Name(), out)
}

// Geometry and estimates are in twips. Word paginates the editable text on
// open. Measure advances at the reference text size using a portable face.
type wordPage struct{ w, h, side, vertical int }

func wordGeometry(section *wordNode) wordPage {
	size, margin := section.child("pgSz"), section.child("pgMar")
	return wordPage{size.number("w", 12240), size.number("h", 15840), margin.number("left", 1440) + margin.number("right", 1440) + margin.number("gutter", 0), margin.number("top", 1440) + margin.number("bottom", 1440)}
}

func wordSection(src string, s *wordNode, g wordPage, wide, continuation bool) string {
	raw := src[s.start:s.end]
	var edits []wordEdit
	if wide || (continuation && s.child("pgSz") == nil) {
		w, h, orient := g.w, g.h, "portrait"
		if wide {
			w, h, orient = g.h, g.w, "landscape"
		}
		size := fmt.Sprintf(`<w:pgSz w:w="%d" w:h="%d" w:orient="%s"/>`, w, h, orient)
		if n := s.child("pgSz"); n != nil {
			edits = append(edits, wordEdit{n.start - s.start, n.end - s.start, size})
		} else {
			pos := s.open
			for _, n := range s.kids {
				if n.name == "headerReference" || n.name == "footerReference" || n.name == "footnotePr" || n.name == "endnotePr" || n.name == "type" {
					pos = n.end
				}
			}
			if strings.HasSuffix(raw, "/>") {
				return strings.TrimSuffix(raw, "/>") + ">" + size + "</w:sectPr>"
			}
			edits = append(edits, wordEdit{pos - s.start, pos - s.start, size})
		}
	}
	if continuation {
		// First-page furniture and explicit number restarts belong to the
		// beginning of the original section, not to each layout transition.
		for _, n := range s.kids {
			switch n.name {
			case "titlePg", "type":
				edits = append(edits, wordEdit{n.start - s.start, n.end - s.start, ""})
			case "pgNumType":
				if n.attr("start") != "" {
					tag := "<w:pgNumType"
					for _, a := range n.attrs {
						if a.Name.Local != "start" {
							tag += fmt.Sprintf(` w:%s="%s"`, a.Name.Local, a.Value)
						}
					}
					edits = append(edits, wordEdit{n.start - s.start, n.end - s.start, tag + "/>"})
				}
			}
		}
	}
	return applyWordEdits(raw, edits)
}

type wordTable struct {
	rows    [][]string
	widths  []int
	natural []int
}

func inspectWordTable(n *wordNode, face font.Face) wordTable {
	var t wordTable
	width := func(s string) int { return int(font.MeasureString(face, s).Ceil()) * 20 }
	for _, tr := range n.kids {
		if tr.name != "tr" {
			continue
		}
		var row []string
		for _, tc := range tr.kids {
			if tc.name != "tc" {
				continue
			}
			span := max(1, min(63, tc.child("tcPr").child("gridSpan").number("val", 1)))
			txt := strings.TrimSpace(tc.words())
			col := len(row)
			row = append(row, txt)
			for i := 1; i < span; i++ {
				row = append(row, "")
			}
			for len(t.widths) < len(row) {
				t.widths = append(t.widths, 0)
				t.natural = append(t.natural, 0)
			}
			longest := 0
			for _, word := range strings.Fields(txt) {
				longest = max(longest, width(word))
			}
			for j := col; j < len(row); j++ {
				t.widths[j] = max(t.widths[j], (longest+216)/span)
				t.natural[j] = max(t.natural[j], (width(txt)+216)/span)
			}
		}
		if len(row) > 0 {
			t.rows = append(t.rows, row)
		}
	}
	return t
}
func totalWordWidth(a []int) int {
	v := 0
	for _, w := range a {
		v += w
	}
	return v
}
func (t wordTable) columns(available int) []int {
	cols := slices.Clone(t.widths)
	minimum, ideal := totalWordWidth(cols), totalWordWidth(t.natural)
	for i, w := range cols {
		if minimum > available {
			cols[i] = max(1, w*available/minimum)
		} else if ideal > minimum {
			cols[i] += min(available-minimum, ideal-minimum) * (t.natural[i] - w) / (ideal - minimum)
		}
	}
	return cols
}
func (t wordTable) height(face font.Face, cols []int, line int) int {
	h := 0
	for _, r := range t.rows {
		lines := 1
		for i, txt := range r {
			lines = max(lines, int(math.Ceil(float64(font.MeasureString(face, txt).Ceil()*20)/float64(max(1, cols[i]-216)))))
		}
		h += lines*line + 60
	}
	return h
}

func layoutWord(src, styles string) (string, error) {
	root, err := wordTree(src)
	if err != nil {
		return "", err
	}
	body := root.child("document").child("body")
	if body == nil {
		return "", fmt.Errorf("missing document body")
	}
	styleTree, err := wordTree(styles)
	if err != nil {
		return "", err
	}
	st := styleTree.child("styles")
	halfPoints := st.child("docDefaults").child("rPrDefault").child("rPr").child("sz").number("val", 22)
	if st != nil {
		for _, s := range st.kids {
			if s.attr("styleId") == "Normal" {
				halfPoints = s.child("rPr").child("sz").number("val", halfPoints)
			}
		}
	}
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return "", err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(max(1, halfPoints)) / 2, DPI: 72})
	if err != nil {
		return "", err
	}
	defer face.Close()
	var edits []wordEdit
	// Handle each pre-existing section independently.
	first := 0
	for i, b := range body.kids {
		s := b
		if b.name != "sectPr" {
			s = b.child("pPr").child("sectPr")
		}
		if s == nil {
			continue
		}
		blocks := body.kids[first:i]
		first = i + 1
		g := wordGeometry(s)
		width, height := g.w-g.side, g.h-g.vertical
		if width <= 0 || height <= 0 {
			continue
		}
		line := max(120, halfPoints*12)
		remaining := height
		wide := false
		continued := false
		caption := -1
		for j, n := range blocks {
			raw := src[n.start:n.end]
			// Pandoc emits an empty paragraph between adjacent tables. It
			// separates editable tables but does not start a prose section.
			if wide && n.name == "p" && len(n.kids) == 0 {
				remaining -= line
				continue
			}
			style := n.child("pPr").child("pStyle").attr("val")
			if n.name == "p" && j+1 < len(blocks) && blocks[j+1].name == "tbl" && (style == "TableCaption" || strings.HasPrefix(strings.TrimSpace(n.words()), "Table:")) {
				caption = j
				edits = append(edits, keepWordNext(n)...)
				continue
			}
			rotate := false
			var cols []int
			used := line
			if n.name == "tbl" {
				t := inspectWordTable(n, face)
				if len(t.widths) == 0 {
					edits = append(edits, fitWordPictures(src, n, gridWidths(n))...)
					continue
				}
				cols = t.columns(width)
				used = t.height(face, cols, line)
				if caption >= 0 {
					used += line + 180
				}
				landCols := t.columns(g.h - g.side)
				landHeight := t.height(face, landCols, line)
				if caption >= 0 {
					landHeight += line + 180
				}
				// Prefer fit, then keeping rows together, then avoiding a turn.
				// A table already at a page boundary gets a fresh portrait candidate.
				portraitLeft := remaining
				if wide {
					portraitLeft = height
				}
				rotate = g.w < g.h && g.w > g.vertical && (totalWordWidth(t.widths) > width || (used > portraitLeft && portraitLeft >= 2*line && landHeight <= g.w-g.vertical))
				if rotate {
					cols = landCols
					used = landHeight
				}
				final := gridWidths(n)
				if len(final) == 0 || rotate {
					final = cols
				}
				edits = append(edits, wordTableEdits(src, n, cols, rotate)...)
				edits = append(edits, fitWordPictures(src, n, final)...)
			} else {
				used = (1+int(font.MeasureString(face, n.words()).Ceil())*20/width)*line + 180
			}
			if rotate != wide {
				at := j
				if caption >= 0 {
					at = caption
				}
				if at > 0 {
					section := wordSection(src, s, g, wide, continued)
					br := `<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="1" w:lineRule="exact"/>` + section + `</w:pPr></w:p>`
					edits = append(edits, wordEdit{blocks[at].start, blocks[at].start, br})
					continued = true
				}
				wide = rotate
				remaining = height
				if wide {
					remaining = g.w - g.vertical
				}
			}
			remaining -= used
			capacity := height
			if wide {
				capacity = g.w - g.vertical
			}
			if remaining <= 0 && capacity > 0 {
				remaining = (remaining%capacity + capacity) % capacity
				if remaining == 0 {
					remaining = capacity
				}
			}
			if strings.Contains(raw, `<w:br w:type="page"`) {
				remaining = height
			}
			caption = -1
		}
		if wide || continued {
			edits = append(edits, wordEdit{s.start, s.end, wordSection(src, s, g, wide, continued)})
		}
	}
	return applyWordEdits(src, edits), nil
}

func gridWidths(t *wordNode) []int {
	var cols []int
	grid := t.child("tblGrid")
	if grid == nil {
		// A branded table is rebuilt as raw OpenXML without a tblGrid.
		return cols
	}
	for _, c := range grid.kids {
		if c.name == "gridCol" {
			if w := c.number("w", 0); w > 0 {
				cols = append(cols, w)
			}
		}
	}
	return cols
}

// fitWordPictures shrinks a picture that is wider than its cell. The extent
// is what Word paints; the grid column is the width the table was given.
// A smaller picture stays at its own size. cx and cy are English Metric Units.
func fitWordPictures(src string, table *wordNode, cols []int) []wordEdit {
	if len(cols) == 0 {
		return nil
	}
	var edits []wordEdit
	for _, row := range table.kids {
		if row.name != "tr" {
			continue
		}
		col := 0
		for _, cell := range row.kids {
			if cell.name != "tc" {
				continue
			}
			span := max(1, cell.child("tcPr").child("gridSpan").number("val", 1))
			end := col + span
			if end > len(cols) {
				end = len(cols)
			}
			width := 0
			if col < end {
				width = totalWordWidth(cols[col:end])
			}
			col += span
			room := width - cellMargin(table, cell)
			if width > 0 && room < width/2 {
				room = width / 2
			}
			if room <= 0 {
				continue
			}
			maxEMU := room * 635
			var walk func(*wordNode)
			walk = func(n *wordNode) {
				for _, k := range n.kids {
					if k.name == "extent" || k.name == "ext" {
						tag := src[k.start:k.open]
						cx, cy := numberAttr(tag, "cx"), numberAttr(tag, "cy")
						if cx > maxEMU && cy > 0 {
							scale := float64(maxEMU) / float64(cx)
							tag = replaceNumberAttr(tag, "cx", maxEMU)
							tag = replaceNumberAttr(tag, "cy", int(math.Round(float64(cy)*scale)))
							edits = append(edits, wordEdit{k.start, k.open, tag})
						}
					}
					walk(k)
				}
			}
			walk(cell)
		}
	}
	return edits
}

func cellMargin(table, cell *wordNode) int {
	left, right := 108, 108
	read := func(mar *wordNode) {
		if mar == nil {
			return
		}
		if n := mar.child("left"); n != nil {
			left = n.number("w", left)
		}
		if n := mar.child("right"); n != nil {
			right = n.number("w", right)
		}
	}
	read(table.child("tblPr").child("tblCellMar"))
	read(cell.child("tcPr").child("tcMar"))
	return left + right
}

func numberAttr(tag, name string) int {
	key := name + `="`
	i := strings.Index(tag, key)
	if i < 0 {
		return 0
	}
	n := 0
	for _, c := range tag[i+len(key):] {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func replaceNumberAttr(tag, name string, value int) string {
	key := name + `="`
	i := strings.Index(tag, key)
	if i < 0 {
		return tag
	}
	j := i + len(key)
	for j < len(tag) && tag[j] >= '0' && tag[j] <= '9' {
		j++
	}
	return tag[:i+len(key)] + strconv.Itoa(value) + tag[j:]
}

func wordTableEdits(src string, t *wordNode, cols []int, wide bool) []wordEdit {
	var edits []wordEdit
	if wide {
		var grid strings.Builder
		grid.WriteString("<w:tblGrid>")
		for _, w := range cols {
			fmt.Fprintf(&grid, `<w:gridCol w:w="%d"/>`, w)
		}
		grid.WriteString("</w:tblGrid>")
		if old := t.child("tblGrid"); old != nil {
			edits = append(edits, wordEdit{old.start, old.end, grid.String()})
		} else if pr := t.child("tblPr"); pr != nil {
			edits = append(edits, wordEdit{pr.end, pr.end, grid.String()})
		}
	}
	for _, row := range t.kids {
		if row.name != "tr" {
			continue
		}
		pr := row.child("trPr")
		if pr == nil {
			edits = append(edits, wordEdit{row.open, row.open, "<w:trPr><w:cantSplit/></w:trPr>"})
		} else if pr.child("cantSplit") == nil && !strings.HasSuffix(src[pr.start:pr.end], "/>") {
			edits = append(edits, wordEdit{pr.open, pr.open, "<w:cantSplit/>"})
		}
		if pr.child("tblHeader") != nil {
			for _, cell := range row.kids {
				for _, p := range cell.kids {
					if p.name == "p" {
						edits = append(edits, keepWordNext(p)...)
					}
				}
			}
		}
		if !wide {
			continue
		}
		col := 0
		for _, cell := range row.kids {
			if cell.name != "tc" {
				continue
			}
			p := cell.child("tcPr")
			span := max(1, p.child("gridSpan").number("val", 1))
			end := col + min(span, len(cols)-col)
			width := totalWordWidth(cols[col:end])
			col = end
			node := fmt.Sprintf(`<w:tcW w:type="dxa" w:w="%d"/>`, width)
			if old := p.child("tcW"); old != nil {
				edits = append(edits, wordEdit{old.start, old.end, node})
			} else if p == nil {
				edits = append(edits, wordEdit{cell.open, cell.open, "<w:tcPr>" + node + "</w:tcPr>"})
			} else if p.open == p.end {
				edits = append(edits, wordEdit{p.start, p.end, "<w:tcPr>" + node + "</w:tcPr>"})
			} else {
				edits = append(edits, wordEdit{p.open, p.open, node})
			}
		}
	}
	return edits
}

// A header and its first data row (and a caption and its table) should move together.
func keepWordNext(p *wordNode) []wordEdit {
	pr := p.child("pPr")
	if pr == nil {
		return []wordEdit{{p.open, p.open, "<w:pPr><w:keepNext/></w:pPr>"}}
	}
	if pr.child("keepNext") != nil {
		return nil
	}
	if pr.open == pr.end {
		return []wordEdit{{pr.start, pr.end, "<w:pPr><w:keepNext/></w:pPr>"}}
	}
	at := pr.open
	if style := pr.child("pStyle"); style != nil {
		at = style.end
	}
	return []wordEdit{{at, at, "<w:keepNext/>"}}
}
