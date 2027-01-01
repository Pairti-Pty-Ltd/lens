package report

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	_ "image/png"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"pairti-lense/internal/diagram/mermaid"
	"pairti-lense/internal/doc"
)

//go:embed tables.typ
var tableLayout string

// Body is Typst source for the note. The template includes it.
// Image files are not copied. writeBody does that for a compile.
func Body(src []byte) string {
	return writeBody("", "", src)
}

// writeBody is the Typst note. Local images are copied into work when base
// is the directory those relative paths start from.
func writeBody(work, base string, src []byte) string {
	return renderBody(work, base, src, false)
}

func renderBody(work, base string, src []byte, librarySnapshot bool) string {
	blocks := doc.Blocks(src)
	ids := doc.HeadingIDs(blocks)
	anchors := map[string]struct{}{}
	for _, id := range ids {
		anchors[id] = struct{}{}
	}
	t := &typer{work: work, base: base, librarySnapshot: librarySnapshot, seen: map[string]string{}, anchors: anchors}
	for i := 0; i < len(blocks); i++ {
		bl := blocks[i]
		switch {
		case bl.Kind == "front" || (bl.Kind == "comment" && len(bl.Spans) == 0):
			continue
		case startsTable(blocks, i):
			if t.tables == 0 {
				t.b.WriteString(tableLayout)
				t.b.WriteString("\n")
			}
			t.b.WriteString("#lens-tables((\n")
			for i < len(blocks) && startsTable(blocks, i) {
				caption := ""
				if blocks[i].Kind == "p" {
					caption = t.inline(blocks[i].Spans, blocks[i].Text)
					i++
				}
				if blocks[i].Kind == "grid" {
					t.writeTable(blocks[i].GridRows, caption)
					i++
				} else {
					j := i + 1
					for j < len(blocks) && blocks[j].Kind == "tr" {
						j++
					}
					t.writeTable(blocks[i:j], caption)
					i = j
				}
			}
			fmt.Fprintf(&t.b, "), following: %t)\n\n", i < len(blocks))
			i--
		case bl.Kind == "grid":
			t.b.WriteString("#table(columns: 1, [")
			for j, p := range bl.GridParagraphs {
				if j > 0 {
					t.b.WriteString("\n\n")
				}
				t.b.WriteString(t.inline(p.Spans, p.Text))
			}
			t.b.WriteString("])\n\n")
		case doc.IsHeading(bl.Kind):
			level := int(bl.Kind[1] - '0')
			t.b.WriteString(strings.Repeat("=", level))
			t.b.WriteByte(' ')
			t.b.WriteString(t.inline(bl.Spans, bl.Text))
			if id := ids[i]; id != "" {
				t.b.WriteString(" #label(\"")
				t.b.WriteString(typstStr(id))
				t.b.WriteString("\")")
			}
			t.b.WriteString("\n\n")
		case bl.Kind == "code" || bl.Kind == "html":
			if t.work != "" && strings.EqualFold(bl.Marker, "mermaid") {
				if fig := t.diagram(bl.Text); fig != "" {
					t.b.WriteString(fig)
					t.b.WriteString("\n\n")
					break
				}
			}
			if librarySnapshot {
				fmt.Fprintf(&t.b, "#raw(\"%s\", block: true, lang: \"%s\")\n\n", typstStr(bl.Text), typstStr(bl.Marker))
				break
			}
			fence := strings.Repeat("`", fenceLen(bl.Text)+1)
			t.b.WriteString(fence)
			t.b.WriteString(bl.Marker)
			t.b.WriteByte('\n')
			t.b.WriteString(bl.Text)
			if !strings.HasSuffix(bl.Text, "\n") {
				t.b.WriteByte('\n')
			}
			t.b.WriteString(fence)
			t.b.WriteString("\n\n")
		case bl.Kind == "li":
			indent := strings.Repeat("  ", bl.Depth)
			mark := "- "
			if bl.Marker != "" && bl.Marker != "·" {
				mark = bl.Marker + " "
			}
			t.b.WriteString(indent)
			t.b.WriteString(mark)
			t.b.WriteString(t.inline(bl.Spans, bl.Text))
			t.b.WriteByte('\n')
		case bl.Kind == "quote":
			t.b.WriteString("#quote[")
			t.b.WriteString(t.inline(bl.Spans, bl.Text))
			t.b.WriteString("]\n\n")
		case bl.Kind == "hr":
			t.b.WriteString("#line(length: 100%)\n\n")
		default:
			text := t.inline(bl.Spans, bl.Text)
			if text == "" {
				continue
			}
			t.b.WriteString(text)
			t.b.WriteString("\n\n")
		}
	}
	return t.b.String()
}

type typer struct {
	librarySnapshot bool
	b               strings.Builder
	work, base      string
	n               int
	diagrams        int
	tables          int
	seen            map[string]string
	anchors         map[string]struct{}
}

func (t *typer) diagram(source string) string {
	t.diagrams++
	names, ok := writeDiagram(t.work, t.diagrams, source)
	if !ok {
		t.diagrams--
		return ""
	}
	parts := make([]string, len(names))
	for i, piece := range names {
		parts[i] = unbreakableImage(piece.name, piece.width())
	}
	return strings.Join(parts, "\n")
}

func startsTable(blocks []doc.Block, i int) bool {
	b := blocks[i]
	if b.Kind == "p" && (strings.HasPrefix(b.Text, "Table:") || strings.HasPrefix(b.Text, ": ")) && i+1 < len(blocks) {
		b = blocks[i+1]
	}
	return b.Kind == "th" || len(b.GridRows) > 0
}

func (t *typer) writeTable(rows []doc.Block, caption string) {
	b := &t.b
	n := 0
	for _, r := range rows {
		if len(r.Cells) > n {
			n = len(r.Cells)
		}
	}
	if n == 0 {
		return
	}
	t.tables++
	fmt.Fprintf(b, "(id: %d, caption: [%s], header: %t, rows: (\n", t.tables, caption, rows[0].Kind == "th")
	for _, r := range rows {
		b.WriteString("(")
		for i := 0; i < n; i++ {
			cell := ""
			if i < len(r.CellSpans) {
				cell = t.inline(r.CellSpans[i], r.Cells[i])
			} else if i < len(r.Cells) {
				cell = escape(r.Cells[i])
			}
			b.WriteString("  [")
			b.WriteString(cell)
			b.WriteString("],\n")
		}
		b.WriteString("),\n")
	}
	b.WriteString(")),\n")
}

func (t *typer) inline(spans []doc.Span, plain string) string {
	if len(spans) == 0 {
		return escape(plain)
	}
	var b strings.Builder
	marked := false
	for _, sp := range spans {
		if sp.Marked != marked {
			if sp.Marked {
				b.WriteString("#highlight[")
			} else {
				b.WriteByte(']')
			}
			marked = sp.Marked
		}
		if sp.Image {
			b.WriteString(t.image(sp))
			continue
		}
		text := escape(sp.Text)
		if text == "" {
			continue
		}
		switch {
		case sp.Code:
			if t.librarySnapshot {
				text = "#raw(\"" + typstStr(sp.Text) + "\")"
			} else {
				text = "`" + strings.ReplaceAll(sp.Text, "`", "\\`") + "`"
			}
		case sp.Bold && sp.Italic:
			text = "#strong[#emph[" + text + "]]"
		case sp.Bold:
			text = "*" + text + "*"
		case sp.Italic:
			text = "_" + text + "_"
		}
		if sp.Strike {
			text = "#strike[" + text + "]"
		}
		if sp.Link != "" && !sp.Image {
			text = t.link(sp.Link, text)
		}
		b.WriteString(text)
	}
	if marked {
		b.WriteByte(']')
	}
	return b.String()
}

// link writes a Typst link. A same-document #anchor becomes a label jump
// when that heading exists. Anything else stays a URL, including an anchor
// with no heading, which must not refer to a missing label.
func (t *typer) link(dest, text string) string {
	if frag, ok := strings.CutPrefix(dest, "#"); ok {
		if dec, err := url.PathUnescape(frag); err == nil {
			frag = dec
		}
		if _, ok := t.anchors[frag]; ok {
			return "#link(label(\"" + typstStr(frag) + "\"))[" + text + "]"
		}
	}
	return "#link(\"" + typstStr(dest) + "\")[" + text + "]"
}

func (t *typer) image(sp doc.Span) string {
	abs := reportImage(t.base, sp.Link, t.librarySnapshot)
	if abs == "" || t.work == "" {
		label := strings.TrimSpace(sp.Text)
		if label == "" {
			label = sp.Link
		}
		if label == "" {
			return ""
		}
		return escape(label)
	}
	name, ok := t.seen[abs]
	if !ok {
		t.n++
		ext := strings.ToLower(filepath.Ext(abs))
		if ext == "" {
			ext = ".img"
		}
		name = fmt.Sprintf("img-%d%s", t.n, ext)
		if err := copyImage(abs, filepath.Join(t.work, name)); err != nil {
			label := strings.TrimSpace(sp.Text)
			if label == "" {
				return ""
			}
			return escape(label)
		}
		t.seen[abs] = name
	}
	return t.figure(name, abs)
}

func (t *typer) figure(name, path string) string {
	width := "100%"
	if w, h, ok := imagePixels(path); ok && w > 0 && h > 0 {
		wm := float64(w) / 96 * 25.4
		hm := float64(h) / 96 * 25.4
		scale := 1.0
		if wm > diagramColumnMM {
			scale = diagramColumnMM / wm
		}
		if hm*scale > diagramMaxHeightMM {
			scale = diagramMaxHeightMM / hm
		}
		width = fmt.Sprintf("%.1fmm", wm*scale)
	}
	return unbreakableImage(name, width)
}

// unbreakableImage keeps a picture whole: Typst moves the block to the next
// page instead of cutting it at the page edge.
func unbreakableImage(name, width string) string {
	return "#block(breakable: false)[#image(\"" + typstStr(name) + "\", width: " + width + ")]"
}

// SnapshotImagePath accepts only library-relative raster image paths. Decode
// before checking the path: the native image resolver also decodes URLs.
func SnapshotImagePath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || strings.ContainsAny(u.Path, "\\:\x00") {
		return ""
	}
	name := path.Clean(u.Path)
	if !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) {
		return ""
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return name
	default:
		return ""
	}
}

func reportImage(base, raw string, snapshot bool) string {
	if !snapshot {
		return resolveImage(base, raw)
	}
	// The server alone populates base, using regular files, with no symlinks.
	if name := SnapshotImagePath(raw); base != "" && name != "" {
		return existingFile(filepath.Join(base, filepath.FromSlash(name)))
	}
	return ""
}

func resolveImage(base, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "data:"):
		return ""
	case strings.HasPrefix(lower, "file:"):
		u, err := url.Parse(raw)
		if err != nil {
			return ""
		}
		return existingFile(u.Path)
	}
	u := raw
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	if dec, err := url.PathUnescape(u); err == nil {
		u = dec
	}
	u = filepath.FromSlash(u)
	if filepath.IsAbs(u) {
		return existingFile(u)
	}
	if base == "" {
		return ""
	}
	return existingFile(filepath.Clean(filepath.Join(base, u)))
}

func existingFile(path string) string {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return ""
	}
	return path
}

func copyImage(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func imagePixels(path string) (int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

// Paper diagrams are drawn at scale 2. 192 px is one inch on the page.
// A picture uses the text column when it is wider than that, and at most
// 230 mm of height. It is not enlarged. A diagram uses the same box: the A4
// content box in brand.typ is 251 mm, and the rest leaves room for paragraph
// spacing so the unbreakable block fits a fresh page.
//
// Height may not shrink a diagram below diagramMinScale of its natural size.
// Mermaid labels are 16 px, 12 pt at natural size, so the floor keeps them at
// 8 pt, the brand's smallest text. A diagram that would need less is cut into
// pieces instead.
const (
	diagramDPI         = 192.0
	diagramColumnMM    = 166.0
	diagramMaxHeightMM = 230.0
	diagramMinScale    = 2.0 / 3
)

// diagramPiece is one picture file of a diagram and its width on the page.
// Every piece of one diagram is placed at the same scale.
type diagramPiece struct {
	name    string
	widthMM float64
}

func (p diagramPiece) width() string { return fmt.Sprintf("%.1fmm", p.widthMM) }

// writeDiagram renders one mermaid fence into work. The pieces run top to
// bottom: diag-N.png, then diag-N-2.png and so on. Most diagrams are one piece.
func writeDiagram(work string, n int, source string) ([]diagramPiece, bool) {
	if work == "" || n < 1 {
		return nil, false
	}
	data, err := mermaid.PaperPNG(context.Background(), source)
	if err != nil || len(data) < 8 {
		return nil, false
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	scale, _ := diagramScale(img.Bounds().Dx(), img.Bounds().Dy())
	parts := splitDiagram(img)
	names := make([]diagramPiece, 0, len(parts))
	for i, part := range parts {
		name := fmt.Sprintf("diag-%d.png", n)
		if i > 0 {
			name = fmt.Sprintf("diag-%d-%d.png", n, i+1)
		}
		path := filepath.Join(work, name)
		if len(parts) == 1 {
			err = os.WriteFile(path, data, 0o644)
		} else {
			err = writePNG(path, part)
		}
		if err != nil {
			return nil, false
		}
		w := float64(part.Bounds().Dx()) / diagramDPI * 25.4 * scale
		names = append(names, diagramPiece{name, w})
	}
	return names, len(names) > 0
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(f, img)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// diagramScale is the page scale of a w by h px paper diagram, and whether
// it must be split because fitting its height would go below the floor.
func diagramScale(w, h int) (float64, bool) {
	wm := float64(w) / diagramDPI * 25.4
	hm := float64(h) / diagramDPI * 25.4
	fit := min(1, diagramColumnMM/wm)
	tall := diagramMaxHeightMM / hm
	if tall >= fit {
		return fit, false
	}
	if tall >= diagramMinScale {
		return tall, false
	}
	return min(fit, diagramMinScale), true
}

// splitDiagram cuts a diagram that is too tall for the floor into pieces
// that each fit one page at the floor scale. Each cut is in the widest blank
// band near an even share of the remaining height, so it falls between rows
// of boxes and not through one.
func splitDiagram(img image.Image) []image.Image {
	b := img.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return []image.Image{img}
	}
	scale, split := diagramScale(b.Dx(), b.Dy())
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !split || !ok {
		return []image.Image{img}
	}
	maxPx := int(diagramMaxHeightMM / 25.4 * diagramDPI / scale)
	ink := rowInk(img)
	var out []image.Image
	top := b.Min.Y
	for b.Max.Y-top > maxPx {
		rest := b.Max.Y - top
		n := (rest + maxPx - 1) / maxPx
		span := rest / n
		cut := blankCut(ink, b.Min.Y, top+span/2, top+maxPx, top+span)
		out = append(out, sub.SubImage(image.Rect(b.Min.X, top, b.Max.X, cut)))
		top = cut
	}
	return append(out, sub.SubImage(image.Rect(b.Min.X, top, b.Max.X, b.Max.Y)))
}

// rowInk counts the pixels in each row that are not paper white. A box fill
// counts as ink, so a row through a box scores high and a gap crossed only by
// edge lines scores low.
func rowInk(img image.Image) []int {
	b := img.Bounds()
	ink := make([]int, b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		n := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r < 0xF000 || g < 0xF000 || bl < 0xF000 {
				n++
			}
		}
		ink[y-b.Min.Y] = n
	}
	return ink
}

// blankCut is the cut row in [lo, hi]. Rows within a few pixels of the least
// ink form bands. Of the bands at least half as tall as the tallest, the one
// whose middle is nearest target wins, and the cut is that middle.
func blankCut(ink []int, y0, lo, hi, target int) int {
	least := -1
	for y := lo; y <= hi; y++ {
		if v := ink[y-y0]; least < 0 || v < least {
			least = v
		}
	}
	limit := least + 4
	type band struct{ from, to int }
	var bands []band
	longest := 0
	for y := lo; y <= hi; y++ {
		if ink[y-y0] > limit {
			continue
		}
		if len(bands) > 0 && bands[len(bands)-1].to == y-1 {
			bands[len(bands)-1].to = y
		} else {
			bands = append(bands, band{y, y})
		}
		longest = max(longest, bands[len(bands)-1].to-bands[len(bands)-1].from+1)
	}
	cut, best := hi, -1
	for _, bd := range bands {
		if 2*(bd.to-bd.from+1) < longest {
			continue
		}
		mid := (bd.from + bd.to) / 2
		if d := abs(mid - target); best < 0 || d < best {
			cut, best = mid, d
		}
	}
	return cut
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// stageDiagrams replaces mermaid fences with pictures beside the note Pandoc
// reads. A fence that does not render stays source, so the export continues.
func stageDiagrams(work string, src []byte) []byte {
	if work == "" {
		return src
	}
	s := string(src)
	var b strings.Builder
	n := 0
	for {
		open, end, lang, body, ok := nextFence(s)
		if !ok {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:open])
		if strings.EqualFold(lang, "mermaid") {
			n++
			if names, ok := writeDiagram(work, n, body); ok {
				for _, piece := range names {
					b.WriteString("![](")
					b.WriteString(piece.name)
					b.WriteString("){width=")
					b.WriteString(piece.width())
					b.WriteString("}\n\n")
				}
				s = s[end:]
				continue
			}
			n--
		}
		b.WriteString(s[open:end])
		s = s[end:]
	}
	return []byte(b.String())
}

// nextFence returns the first fenced block. end is the index after the
// closing line. An unclosed fence is not a fence.
func nextFence(s string) (open, end int, lang, body string, ok bool) {
	i := 0
	for i <= len(s) {
		nl := strings.IndexByte(s[i:], '\n')
		row := s[i:]
		next := len(s)
		if nl >= 0 {
			row = s[i : i+nl]
			next = i + nl + 1
		}
		indent, mark, count, info, isOpen := fenceOpen(row)
		if isOpen {
			closeAt, inner, found := fenceClose(s[next:], mark, count, indent)
			if found {
				return i, next + closeAt, info, inner, true
			}
		}
		if nl < 0 {
			break
		}
		i = next
	}
	return 0, 0, "", "", false
}

func fenceOpen(row string) (indent int, mark byte, count int, info string, ok bool) {
	row = strings.TrimRight(row, "\r")
	i := 0
	for i < len(row) && i < 3 && row[i] == ' ' {
		i++
	}
	if i >= len(row) {
		return 0, 0, 0, "", false
	}
	mark = row[i]
	if mark != '`' && mark != '~' {
		return 0, 0, 0, "", false
	}
	n := 0
	for i+n < len(row) && row[i+n] == mark {
		n++
	}
	if n < 3 {
		return 0, 0, 0, "", false
	}
	rest := strings.TrimSpace(row[i+n:])
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		rest = rest[:i]
	}
	return i, mark, n, rest, true
}

func fenceClose(s string, mark byte, count, indent int) (end int, body string, ok bool) {
	i := 0
	bodyEnd := 0
	for i <= len(s) {
		nl := strings.IndexByte(s[i:], '\n')
		row := s[i:]
		next := len(s)
		if nl >= 0 {
			row = s[i : i+nl]
			next = i + nl + 1
		}
		if fenceCloses(row, mark, count, indent) {
			return next, strings.TrimRight(s[:bodyEnd], "\n"), true
		}
		bodyEnd = next
		if nl < 0 {
			break
		}
		i = next
	}
	return 0, "", false
}

func fenceCloses(row string, mark byte, count, indent int) bool {
	row = strings.TrimRight(row, "\r")
	i := 0
	for i < len(row) && row[i] == ' ' {
		i++
	}
	if i > indent || i >= len(row) || row[i] != mark {
		return false
	}
	n := 0
	for i+n < len(row) && row[i+n] == mark {
		n++
	}
	if n < count {
		return false
	}
	return strings.TrimSpace(row[i+n:]) == ""
}

// stageMarkdownImages copies local pictures next to the note Pandoc reads
// and rewrites the links to those copies. Pandoc does not search the note's
// own folder once the markdown has been moved into a temp directory.
func stageMarkdownImages(work, base string, src []byte, snapshot bool) []byte {
	text := string(src)
	seen := map[string]string{}
	var links []string
	used := map[string]bool{}
	for _, block := range doc.Blocks(src) {
		spans := append([]doc.Span(nil), block.Spans...)
		for _, cell := range block.CellSpans {
			spans = append(spans, cell...)
		}
		for _, sp := range spans {
			if !sp.Image || sp.Link == "" || used[sp.Link] {
				continue
			}
			used[sp.Link] = true
			links = append(links, sp.Link)
		}
	}
	sort.Slice(links, func(i, j int) bool { return len(links[i]) > len(links[j]) })
	n := 0
	for _, link := range links {
		abs := reportImage(base, link, snapshot)
		if abs == "" {
			continue
		}
		name, ok := seen[abs]
		if !ok {
			n++
			ext := strings.ToLower(filepath.Ext(abs))
			if ext == "" {
				ext = ".img"
			}
			name = fmt.Sprintf("img-%d%s", n, ext)
			if err := copyImage(abs, filepath.Join(work, name)); err != nil {
				continue
			}
			seen[abs] = name
		}
		text = replaceMarkdownLink(text, link, name)
	}
	// Pandoc's Word writer discards raw HTML, so an <img> in a cell becomes
	// an empty cell. A Markdown image is embedded, and the width attribute
	// survives as an image attribute.
	text = rewriteHTMLImages(text)
	return []byte(text)
}

var htmlImgRE = regexp.MustCompile(`(?i)<img\b[^>]*>`)

var htmlAttrValueRE = regexp.MustCompile(`(?i)(?:^|[\s<])([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)

func rewriteHTMLImages(text string) string {
	return htmlImgRE.ReplaceAllStringFunc(text, func(tag string) string {
		src := htmlAttrValue(tag, "src")
		if src == "" {
			return tag
		}
		alt := strings.NewReplacer(`\`, `\\`, `]`, `\]`).Replace(htmlAttrValue(tag, "alt"))
		out := "![" + alt + "](" + src + ")"
		if width := cssLength(htmlAttrValue(tag, "width")); width != "" {
			out += "{width=" + width + "}"
		}
		return out
	})
}

func htmlAttrValue(tag, name string) string {
	for _, m := range htmlAttrValueRE.FindAllStringSubmatch(tag, -1) {
		if len(m) < 5 || !strings.EqualFold(m[1], name) {
			continue
		}
		for _, g := range m[2:] {
			if g != "" {
				return g
			}
		}
		return ""
	}
	return ""
}

func cssLength(width string) string {
	width = strings.TrimSpace(width)
	if width == "" {
		return ""
	}
	lower := strings.ToLower(width)
	for _, suffix := range []string{"px", "%", "mm", "cm", "in", "pt", "em"} {
		if strings.HasSuffix(lower, suffix) {
			return width
		}
	}
	for _, r := range width {
		if r < '0' || r > '9' {
			return width
		}
	}
	return width + "px"
}

// stampHeadingIDs gives each heading the GitHub anchor Pandoc would not
// invent on its own. Pandoc's markdown reader drops a leading number, so
// "#3-allow-..." would miss the bookmark. An existing {#id} is left alone.
func stampHeadingIDs(src []byte) []byte {
	blocks := doc.Blocks(src)
	ids := doc.HeadingIDs(blocks)
	if len(ids) == 0 {
		return src
	}
	lines := bytes.Split(src, []byte("\n"))
	for i, id := range ids {
		line := blocks[i].Line
		if id == "" || line < 1 || line > len(lines) {
			continue
		}
		row := lines[line-1]
		trimmed := bytes.TrimRight(row, "\r")
		if bytes.Contains(trimmed, []byte("{#")) {
			continue
		}
		stamped := append(append([]byte{}, trimmed...), []byte(" {#"+id+"}")...)
		lines[line-1] = append(stamped, row[len(trimmed):]...)
	}
	return bytes.Join(lines, []byte("\n"))
}

func replaceMarkdownLink(text, old, new string) string {
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(text[i:], old)
		if j < 0 {
			b.WriteString(text[i:])
			break
		}
		j += i
		prefix := text[:j]
		if strings.HasSuffix(prefix, "](") || strings.HasSuffix(prefix, "src=\"") || strings.HasSuffix(prefix, "src='") || strings.HasSuffix(prefix, "]: ") {
			b.WriteString(text[i:j])
			b.WriteString(new)
			i = j + len(old)
			continue
		}
		b.WriteString(text[i : j+len(old)])
		i = j + len(old)
	}
	return b.String()
}

func typstStr(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '#', '$', '@', '<', '>', '*', '_', '`', '[', ']':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func fenceLen(s string) int {
	n := 2
	run := 0
	for _, r := range s {
		if r == '`' {
			run++
			if run > n {
				n = run
			}
			continue
		}
		run = 0
	}
	return n
}
