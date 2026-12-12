package doc

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Footnote),
	goldmark.WithParserOptions(
		parser.WithBlockParsers(
			util.Prioritized(gridParser{}, 190),
			util.Prioritized(breakParagraph{parser.NewParagraphParser()}, 189),
			util.Prioritized(locatedRule{parser.NewThematicBreakParser()}, 199),
		),
		parser.WithInlineParsers(util.Prioritized(markParser{}, 150)),
	),
)

// Parse break-only lines as inline Markdown so the HTML block parser does
// not consume the prose that follows a standalone break.
type breakParagraph struct{ parser.BlockParser }

func (breakParagraph) Trigger() []byte { return []byte{'<'} }

var breakOnly = regexp.MustCompile(`(?i)^(?:<br[ \t]*/?>[ \t]*)+$`)

func (b breakParagraph) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := r.PeekLine()
	if !breakOnly.Match(bytes.TrimSpace(line)) {
		return nil, parser.NoChildren
	}
	return b.BlockParser.Open(parent, r, pc)
}

// Goldmark discards the marker after recognizing a rule. Capture its source
// line so the formatted editor can navigate there and space the surrounding blocks.
type locatedRule struct{ parser.BlockParser }

func (r locatedRule) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.Position()
	n, state := r.BlockParser.Open(parent, reader, pc)
	if n != nil {
		n.SetAttributeString("sourceLine", line+1)
	}
	return n, state
}

// Blocks parses Markdown into the blocks the viewer draws.
// GitHub-flavoured Markdown is included: tables, task lists, and strike-through.
func Blocks(src []byte) []Block {
	reader := text.NewReader(src)
	node := markdown.Parser().Parse(reader)
	// Source coordinates for large notes are queried once per block and again
	// for table cells and footnotes. Index the original Goldmark byte offsets
	// once per parse. Nested parses have their own document and source.
	if len(src) >= 32<<10 {
		var newlines []int
		for i, c := range src {
			if c == '\n' {
				newlines = append(newlines, i)
			}
		}
		node.SetAttributeString("lensNewlines", newlines)
	}
	blocks := renderChildren(node, src, 0)
	body, n, ok := frontMatter(src)
	if !ok {
		return blocks
	}
	kept := make([]Block, 0, len(blocks)+1)
	kept = append(kept, Block{Kind: "front", Text: body, Line: 1, Lines: n})
	// Skip blocks consumed by the front matter while retaining later
	// generated content, which may have no source line.
	past := false
	for _, b := range blocks {
		if b.Line > n {
			past = true
			kept = append(kept, b)
			continue
		}
		if b.Line > 0 || !past {
			continue
		}
		kept = append(kept, b)
	}
	return kept
}

func renderChildren(n ast.Node, src []byte, depth int) []Block {
	var out []Block
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		out = append(out, renderNode(c, src, depth)...)
	}
	return out
}

func renderNode(n ast.Node, src []byte, depth int) []Block {
	switch n := n.(type) {
	case *ast.Heading:
		spans := inlineSpans(n, src)
		return []Block{block(fmt.Sprintf("h%d", n.Level), spans, depth, "", n, src)}
	case *ast.Paragraph, *ast.TextBlock:
		spans := inlineSpans(n, src)
		return []Block{block("p", spans, depth, "", n, src)}
	case *ast.List:
		return renderList(n, src, depth)
	case *ast.Blockquote:
		return renderQuote(n, src, depth)
	case *ast.FencedCodeBlock:
		return []Block{codeBlock("code", n, rawLines(n.Lines(), src), strings.TrimSpace(string(n.Language(src))), depth, src)}
	case *ast.CodeBlock:
		return []Block{codeBlock("code", n, rawLines(n.Lines(), src), "", depth, src)}
	case *ast.ThematicBreak:
		source, _ := n.AttributeString("sourceLine")
		line, _ := source.(int)
		return []Block{{Kind: "hr", Line: line, Lines: 1}}
	case *ast.HTMLBlock:
		body := rawLines(n.Lines(), src)
		if n.HTMLBlockType == ast.HTMLBlockType2 {
			b := placed(Block{Kind: "comment", Depth: depth}, n, src)
			last := body
			if n.HasClosure() {
				b.Lines++
				last = string(n.ClosureLine.Value(src))
			}
			// Goldmark includes text after the closing delimiter in the HTML
			// block. Keep that text visible and publishable.
			_, tail, closed := strings.Cut(last, "-->")
			if closed && strings.TrimSpace(tail) != "" {
				tailSrc := []byte(strings.TrimSpace(tail))
				node := markdown.Parser().Parse(text.NewReader(tailSrc))
				b.Spans = inlineSpans(node, tailSrc)
				b.Text = plainSpans(b.Spans)
			}
			return []Block{b}
		}
		if alt, srcURL, ok := imageFromHTML(body); ok {
			return []Block{block("p", []Span{{Text: alt, Link: srcURL, Image: true}}, depth, "", n, src)}
		}
		return []Block{codeBlock("html", n, body, "", depth, src)}
	case *gridCell:
		return []Block{renderGrid(n)}
	case *east.Table:
		return renderTable(n, src)
	case *east.FootnoteList:
		out := []Block{{Kind: "hr"}}
		return append(out, renderChildren(n, src, depth)...)
	case *east.Footnote:
		return renderFootnote(n, src)
	default:
		return renderChildren(n, src, depth)
	}
}

func renderFootnote(n *east.Footnote, src []byte) []Block {
	inner := renderChildren(n, src, 0)
	label := strconv.Itoa(n.Index)
	if n.Index < 1 {
		label = string(n.Ref)
	}
	if len(inner) == 0 {
		return []Block{block("fn", nil, 0, label, n, src)}
	}
	for i := range inner {
		inner[i].Kind = "fn"
		if i == 0 {
			inner[i].Marker = label
		} else {
			inner[i].Marker = ""
		}
	}
	return inner
}

func renderQuote(n *ast.Blockquote, src []byte, depth int) []Block {
	inner := renderChildren(n, src, depth)
	if len(inner) == 0 {
		return nil
	}
	if kind, ok := takeAlert(&inner[0]); ok {
		if strings.TrimSpace(inner[0].Text) == "" {
			inner = inner[1:]
		}
		if len(inner) == 0 {
			return []Block{{Kind: "alert", Marker: kind}}
		}
		lead := true
		for i := range inner {
			if inner[i].Kind != "p" && !IsHeading(inner[i].Kind) {
				continue
			}
			inner[i].Kind = "alert"
			if lead {
				inner[i].Marker = kind
				lead = false
			}
		}
		return inner
	}
	quoteLine := max(1, inner[0].Line)
	for i := range inner {
		inner[i].QuoteLine = quoteLine
		if inner[i].Kind == "p" || IsHeading(inner[i].Kind) {
			inner[i].Kind = "quote"
		}
	}
	return inner
}

func takeAlert(b *Block) (string, bool) {
	kind, rest, ok := cutAlert(b.Text)
	if !ok {
		return "", false
	}
	b.Text = rest
	b.Spans = trimAlertSpans(b.Spans)
	return kind, true
}

func cutAlert(s string) (kind, rest string, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(strings.ToUpper(s), "[!") {
		return "", "", false
	}
	end := strings.Index(s, "]")
	if end < 0 {
		return "", "", false
	}
	tag := strings.ToUpper(s[:end+1])
	switch tag {
	case "[!NOTE]", "[!TIP]", "[!IMPORTANT]", "[!WARNING]", "[!CAUTION]":
		return strings.ToLower(tag[2 : len(tag)-1]), strings.TrimSpace(s[end+1:]), true
	default:
		return "", "", false
	}
}

func trimAlertSpans(spans []Span) []Span {
	if len(spans) == 0 {
		return spans
	}
	if _, rest, ok := cutAlert(spans[0].Text); ok {
		if strings.TrimSpace(rest) == "" {
			spans = append([]Span(nil), spans[1:]...)
		} else {
			spans[0].Text = strings.TrimSpace(rest)
		}
	}
	for len(spans) > 0 && strings.TrimSpace(spans[0].Text) == "" {
		spans = spans[1:]
	}
	return spans
}

func renderList(n *ast.List, src []byte, depth int) []Block {
	num := n.Start
	if num < 1 {
		num = 1
	}
	var out []Block
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		item, ok := c.(*ast.ListItem)
		if !ok {
			continue
		}
		marker := "·"
		if n.IsOrdered() {
			marker = fmt.Sprintf("%d.", num)
			num++
		}
		first := true
		for ch := item.FirstChild(); ch != nil; ch = ch.NextSibling() {
			switch ch := ch.(type) {
			case *ast.List:
				out = append(out, renderList(ch, src, depth+1)...)
			case *ast.Paragraph, *ast.TextBlock:
				if box := taskBox(ch); box != nil {
					if box.IsChecked {
						marker = "[x]"
					} else {
						marker = "[ ]"
					}
				}
				spans := inlineSpans(ch, src)
				b := block("li", spans, depth, marker, ch, src)
				if !first {
					b.Marker = ""
				}
				out = append(out, b)
				first = false
			default:
				out = append(out, renderNode(ch, src, depth)...)
			}
		}
	}
	return out
}

func taskBox(n ast.Node) *east.TaskCheckBox {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if box, ok := c.(*east.TaskCheckBox); ok {
			return box
		}
	}
	return nil
}

func renderTable(n *east.Table, src []byte) []Block {
	var out []Block
	first := 0
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if first == 0 {
			if line, _ := sourceLine(c, src); line > 0 {
				first = line
				if len(out) > 0 {
					// An empty header has no text segment. Count back over the delimiter too.
					first -= len(out) + 1
				}
			}
		}
		switch c.(type) {
		case *east.TableHeader:
			out = append(out, tableRowBlock("th", c, src))
		case *east.TableRow:
			out = append(out, tableRowBlock("tr", c, src))
		}
	}
	if len(out) > 0 && first > 0 {
		out[0].Line = first
		out[0].Lines = len(out) + 1 // header, delimiter, then body rows
	}
	return out
}

func tableRowBlock(kind string, n ast.Node, src []byte) Block {
	row := Block{Kind: kind}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		bounds := [2]int{-1, -1}
		if c.Lines().Len() > 0 {
			seg := c.Lines().At(0)
			start := bytes.LastIndexByte(src[:seg.Start], '\n') + 1
			col := utf8.RuneCount(src[start:seg.Start])
			bounds = [2]int{col, col + utf8.RuneCount(src[seg.Start:seg.Stop])}
		}
		row.CellColumns = append(row.CellColumns, bounds)
		spans := inlineSpans(c, src)
		row.CellSpans = append(row.CellSpans, spans)
		row.Cells = append(row.Cells, strings.TrimSpace(plainSpans(spans)))
		link := ""
		for _, sp := range spans {
			if strings.HasPrefix(sp.Link, "wiki:") {
				link = sp.Link
				break
			}
		}
		row.CellLinks = append(row.CellLinks, link)
	}
	row.Text = strings.Join(row.Cells, " | ")
	return row
}

func block(kind string, spans []Span, depth int, marker string, n ast.Node, src []byte) Block {
	return placed(Block{
		Kind: kind, Text: strings.TrimSpace(plainSpans(spans)), Spans: spans, Depth: depth, Marker: marker,
	}, n, src)
}

func codeBlock(kind string, n ast.Node, body, marker string, depth int, src []byte) Block {
	b := placed(Block{Kind: kind, Text: body, Marker: marker, Depth: depth}, n, src)
	if b.Lines < 1 && body != "" {
		b.Lines = strings.Count(body, "\n") + 1
	}
	return b
}

func placed(b Block, n ast.Node, src []byte) Block {
	b.Line, b.Lines = sourceLine(n, src)
	if b.Line > 0 && b.Lines < 1 {
		b.Lines = 1
	}
	return b
}

func lineAtOffset(n ast.Node, src []byte, offset int) int {
	if len(src) >= 32<<10 && n.Parent() != nil {
		if root := n.OwnerDocument(); root != nil {
			if v, ok := root.AttributeString("lensNewlines"); ok {
				i, _ := slices.BinarySearch(v.([]int), offset)
				return i + 1
			}
		}
	}
	return bytes.Count(src[:offset], []byte("\n")) + 1
}

// sourceLine is the 1-based line of the node's first source segment,
// and how many source lines it covers. Table rows keep their text on
// inline segments, not on Lines(), so those are walked.
func sourceLine(n ast.Node, src []byte) (line, nlines int) {
	if n == nil {
		return 0, 0
	}
	if n.Lines() != nil && n.Lines().Len() > 0 {
		lines := n.Lines()
		start := lines.At(0).Start
		if start < 0 {
			start = 0
		}
		if start > len(src) {
			start = len(src)
		}
		return lineAtOffset(n, src, start), lines.Len()
	}
	start, stop := -1, -1
	walkText(n, &start, &stop)
	if start < 0 {
		return 0, 0
	}
	if start > len(src) {
		start = len(src)
	}
	if stop < start {
		stop = start
	}
	if stop > len(src) {
		stop = len(src)
	}
	line = lineAtOffset(n, src, start)
	end := lineAtOffset(n, src, stop)
	nlines = end - line + 1
	if nlines < 1 {
		nlines = 1
	}
	return line, nlines
}

func walkText(n ast.Node, start, stop *int) {
	if n == nil {
		return
	}
	if t, ok := n.(*ast.Text); ok {
		if *start < 0 || t.Segment.Start < *start {
			*start = t.Segment.Start
		}
		if t.Segment.Stop > *stop {
			*stop = t.Segment.Stop
		}
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		walkText(c, start, stop)
	}
}

// CountWords is the number of words in the rendered text. Table cells are
// counted one by one, so the separators drawn between them are not words.
func CountWords(blocks []Block) int {
	n := 0
	for _, b := range blocks {
		n += blockWords(b)
	}
	return n
}

func blockWords(b Block) int {
	n := 0
	switch {
	case len(b.GridRows) > 0:
		for _, row := range b.GridRows {
			n += blockWords(row)
		}
	case len(b.Cells) > 0:
		for _, cell := range b.Cells {
			n += len(strings.Fields(cell))
		}
	default:
		n = len(strings.Fields(b.Text))
	}
	return n
}

func plainSpans(spans []Span) string {
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}

func inlineSpans(n ast.Node, src []byte) []Span {
	var out []Span
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		out = append(out, spanNode(c, src)...)
	}
	return linkWiki(mergeSpans(out))
}

// linkWiki runs after adjacent text is joined. Goldmark splits the opening
// bracket of [[target]] into its own text node, so the pair is only visible here.
func linkWiki(spans []Span) []Span {
	var out []Span
	changed := false
	for _, sp := range spans {
		if sp.Code || sp.Image || sp.Link != "" || !strings.Contains(sp.Text, "[[") {
			out = append(out, sp)
			continue
		}
		changed = true
		for _, part := range splitWiki(sp.Text) {
			part.Marked = sp.Marked
			part.Bold = sp.Bold || part.Bold
			part.Italic = sp.Italic || part.Italic
			part.Strike = sp.Strike || part.Strike
			if part.Link == "" && strings.Contains(strings.ToLower(part.Text), "doc:") {
				for _, d := range splitDocURIs(part.Text) {
					d.Marked = part.Marked
					d.Bold = part.Bold
					d.Italic = part.Italic
					d.Strike = part.Strike
					out = append(out, d)
				}
				continue
			}
			out = append(out, part)
		}
	}
	if !changed {
		return spans
	}
	return out
}

func spanNode(n ast.Node, src []byte) []Span {
	switch n := n.(type) {
	case *ast.Text:
		seg := n.Segment
		t := string((&seg).Value(src))
		t = strings.TrimRight(t, "\n")
		if t == "" {
			if n.HardLineBreak() {
				return []Span{{Text: "\n"}}
			}
			if n.SoftLineBreak() {
				return []Span{{Text: " "}}
			}
			return nil
		}
		spans := splitDocURIs(t)
		if n.HardLineBreak() {
			spans[len(spans)-1].Text += "\n"
		} else if n.SoftLineBreak() {
			spans[len(spans)-1].Text += " "
		}
		return spans
	case *ast.String:
		return []Span{{Text: string(n.Value)}}
	case *ast.CodeSpan:
		return []Span{{Text: string(n.Text(src)), Code: true}}
	case *markedText:
		inner := inlineSpans(n, src)
		for i := range inner {
			inner[i].Marked = true
		}
		return inner
	case *ast.Emphasis:
		inner := inlineSpans(n, src)
		for i := range inner {
			if n.Level >= 2 {
				inner[i].Bold = true
			} else {
				inner[i].Italic = true
			}
		}
		return inner
	case *east.Strikethrough:
		inner := inlineSpans(n, src)
		for i := range inner {
			inner[i].Strike = true
		}
		return inner
	case *ast.Link:
		inner := inlineSpans(n, src)
		return withLink(inner, string(n.Destination))
	case *ast.AutoLink:
		label := string(n.Label(src))
		url := string(n.URL(src))
		if label == "" {
			label = url
		}
		return withLink([]Span{{Text: label}}, url)
	case *ast.Image:
		alt := strings.TrimSpace(plainSpans(inlineSpans(n, src)))
		return []Span{{Text: alt, Link: string(n.Destination), Image: true}}
	case *ast.RawHTML:
		raw := rawSegments(n.Segments, src)
		if strings.HasPrefix(raw, "<!--") {
			return nil
		}
		if inlineBreakRE.MatchString(raw) {
			return []Span{{Text: "\n"}}
		}
		if alt, srcURL, ok := imageFromHTML(raw); ok {
			return []Span{{Text: alt, Link: srcURL, Image: true}}
		}
		return []Span{{Text: raw, Code: true}}
	case *east.TaskCheckBox:
		return nil
	case *east.FootnoteLink:
		label := strconv.Itoa(n.Index)
		link := ""
		if line := footnoteLine(n, src); line > 0 {
			link = "#line:" + strconv.Itoa(line)
		}
		return []Span{{Text: label, Link: link, Note: true}}
	case *east.FootnoteBacklink:
		return nil
	default:
		return inlineSpans(n, src)
	}
}

func footnoteLine(link *east.FootnoteLink, src []byte) int {
	root := ast.Node(link)
	for root.Parent() != nil {
		root = root.Parent()
	}
	var line int
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		fn, ok := n.(*east.Footnote)
		if !entering || !ok || fn.Index != link.Index {
			return ast.WalkContinue, nil
		}
		line, _ = sourceLine(fn, src)
		return ast.WalkStop, nil
	})
	return line
}

// Goldmark has already validated the inline tag and its attributes.
var inlineBreakRE = regexp.MustCompile(`(?i)^<br[\s/>]`)

var htmlAttrRE = regexp.MustCompile(`(?i)(?:^|[\s<])([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)

// imageFromHTML reads a fragment that is a single img tag.
func imageFromHTML(s string) (alt, src string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.Count(s, "<") != 1 || !strings.HasSuffix(s, ">") {
		return "", "", false
	}
	head := s
	if len(head) > 5 {
		head = head[:5]
	}
	if !strings.HasPrefix(strings.ToLower(head), "<img") {
		return "", "", false
	}
	src = htmlAttr(s, "src")
	if src == "" {
		return "", "", false
	}
	return htmlAttr(s, "alt"), src, true
}

func htmlAttr(tag, name string) string {
	for _, m := range htmlAttrRE.FindAllStringSubmatch(tag, -1) {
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

func withLink(spans []Span, url string) []Span {
	url = strings.TrimSpace(url)
	if len(spans) == 0 {
		if url == "" {
			return nil
		}
		return []Span{{Text: url, Link: url}}
	}
	for i := range spans {
		spans[i].Link = url
	}
	return spans
}

func mergeSpans(spans []Span) []Span {
	var out []Span
	for _, sp := range spans {
		if sp.Text == "" && !sp.Image {
			continue
		}
		if len(out) == 0 {
			out = append(out, sp)
			continue
		}
		prev := &out[len(out)-1]
		if prev.Marked == sp.Marked && prev.Bold == sp.Bold && prev.Italic == sp.Italic && prev.Code == sp.Code && prev.Strike == sp.Strike && prev.Link == sp.Link && prev.Note == sp.Note {
			prev.Text += sp.Text
			continue
		}
		out = append(out, sp)
	}
	return out
}

func rawLines(lines *text.Segments, src []byte) string {
	if lines == nil {
		return ""
	}
	var b strings.Builder
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		b.Write((&seg).Value(src))
	}
	return strings.TrimRight(b.String(), "\n")
}

func rawSegments(lines *text.Segments, src []byte) string {
	return rawLines(lines, src)
}

type gridRow struct {
	cells  []strings.Builder
	first  int // first content line, one-based
	header bool
}

type gridCell struct {
	ast.BaseBlock
	rows         []gridRow
	first, count int
}

var gridKind = ast.NewNodeKind("PandocGrid")

func (*gridCell) Kind() ast.NodeKind           { return gridKind }
func (n *gridCell) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

type gridParser struct{}

func (gridParser) Trigger() []byte                                             { return []byte{'+'} }
func (gridParser) CanInterruptParagraph() bool                                 { return true }
func (gridParser) CanAcceptIndentedLine() bool                                 { return false }
func (gridParser) Close(ast.Node, text.Reader, parser.Context)                 {}
func (gridParser) Continue(ast.Node, text.Reader, parser.Context) parser.State { return parser.Close }

func (gridParser) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := r.PeekLine()
	top := bytes.TrimSpace(line)
	if len(top) < 5 || top[0] != '+' || top[len(top)-1] != '+' {
		return nil, parser.NoChildren
	}
	columns := strings.Split(string(top[1:len(top)-1]), "+")
	for _, col := range columns {
		if len(col) == 0 || strings.Trim(col, "-") != "" {
			return nil, parser.NoChildren
		}
	}
	header := bytes.ReplaceAll(top, []byte("-"), []byte("="))
	first, pos := r.Position()
	grid := &gridCell{first: first + 1}
	r.AdvanceLine()
	for {
		start, _ := r.Position()
		row := gridRow{first: start + 1, cells: make([]strings.Builder, len(columns))}
		for {
			line, _ = r.PeekLine()
			cells := gridFields(bytes.TrimSpace(line), columns)
			if cells == nil {
				break
			}
			for i, cell := range cells {
				row.cells[i].WriteString(strings.TrimSpace(cell))
				row.cells[i].WriteByte('\n')
			}
			r.AdvanceLine()
		}
		last, borderPos := r.Position()
		border := bytes.TrimSpace(line)
		row.header = bytes.Equal(border, header)
		if last == start || (!row.header && !bytes.Equal(border, top)) {
			break
		}
		grid.rows = append(grid.rows, row)
		grid.count = last - first + 1
		// Adjacent single-cell cards end at their equals border.
		if len(columns) == 1 && row.header {
			return grid, parser.NoChildren
		}
		r.AdvanceLine()
		next, _ := r.PeekLine()
		if gridFields(bytes.TrimSpace(next), columns) == nil {
			r.SetPosition(last, borderPos)
			return grid, parser.NoChildren
		}
	}
	r.SetPosition(first, pos)
	return nil, parser.NoChildren
}

// Only pipes on opening-border columns delimit cells. A label can contain
// literal pipes or multibyte characters.
func gridFields(line []byte, columns []string) []string {
	if len(line) < 2 || line[0] != '|' || line[len(line)-1] != '|' {
		return nil
	}
	if len(columns) == 1 {
		return []string{string(line[1 : len(line)-1])}
	}
	rest := string(line[1:])
	cells := make([]string, 0, len(columns))
	for _, col := range columns {
		width := 0
		end := 0
		for end < len(rest) && !(width == len(col) && rest[end] == '|') {
			cluster, _, w, _ := uniseg.FirstGraphemeClusterInString(rest[end:], -1)
			width += w
			if width > len(col) {
				return nil
			}
			end += len(cluster)
		}
		if end == len(rest) {
			return nil
		}
		cells = append(cells, rest[:end])
		rest = rest[end+1:]
	}
	if rest != "" {
		return nil
	}
	return cells
}

func renderGrid(n *gridCell) Block {
	grid := Block{Kind: "grid", Line: n.first, Lines: n.count}
	var rows []string
	for _, raw := range n.rows {
		row := Block{Kind: "tr", Line: raw.first}
		if raw.header {
			row.Kind = "th"
		}
		for i := range raw.cells {
			body := []byte(raw.cells[i].String())
			root := markdown.Parser().Parse(text.NewReader(body))
			paragraphs := renderChildren(root, body, 0)
			var spans []Span
			for j := range paragraphs {
				p := &paragraphs[j]
				p.Line += raw.first - 1
				if j > 0 {
					spans = append(spans, Span{Text: "\n\n"})
				}
				spans = append(spans, p.Spans...)
				if len(p.Spans) == 0 {
					spans = append(spans, Span{Text: p.Text})
				}
			}
			if len(n.rows) == 1 && len(raw.cells) == 1 {
				grid.GridParagraphs = paragraphs
				grid.Text = plainSpans(spans)
				return grid
			}
			row.CellSpans = append(row.CellSpans, spans)
			row.Cells = append(row.Cells, plainSpans(spans))
		}
		grid.GridRows = append(grid.GridRows, row)
		rows = append(rows, strings.Join(row.Cells, " | "))
	}
	grid.Text = strings.Join(rows, "\n")
	return grid
}

// Let Goldmark parse the contents of a marked span normally, including links
// and emphasis. Only claim brackets whose matching close has the mark class.
type markedText struct {
	ast.BaseInline
	close, suffix int
	bottom        *parser.Delimiter
	outer         *markedText
}

var markKind = ast.NewNodeKind("PandocMark")
var openMark = parser.NewContextKey()
var lastMark = parser.NewContextKey()

func (*markedText) Kind() ast.NodeKind           { return markKind }
func (n *markedText) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

type markParser struct{}

func (markParser) Trigger() []byte { return []byte{'[', ']'} }
func (markParser) Parse(parent ast.Node, r text.Reader, pc parser.Context) ast.Node {
	line, pos := r.PeekLine()
	open, _ := pc.Get(openMark).(*markedText)
	if line[0] == ']' {
		if open == nil || open.close != pos.Start || open.Parent() != parent {
			return nil
		}
		parser.ProcessDelimiters(open.bottom, pc)
		for child := open.NextSibling(); child != nil; child = open.NextSibling() {
			open.AppendChild(open, child)
		}
		parent.RemoveChild(parent, open)
		pc.Set(openMark, open.outer)
		r.Advance(1 + open.suffix)
		return open
	}
	// Ordinary Markdown should not scan ahead for every opening bracket.
	last := pc.ComputeIfAbsent(lastMark, func() any { return bytes.LastIndex(r.Source(), []byte(".mark")) }).(int)
	if pos.Start >= last {
		return nil
	}
	l, start := r.Position()
	r.Advance(1)
	_, ok := r.FindClosure('[', ']', text.FindClosureOptions{Nesting: true, CodeSpan: true, Newline: true, Advance: true})
	if !ok {
		return nil
	}
	suffix, end := r.PeekLine()
	if len(suffix) == 0 || suffix[0] != '{' {
		return nil
	}
	stop := bytes.IndexByte(suffix, '}')
	if stop < 0 || !slices.Contains(strings.Fields(string(suffix[1:stop])), ".mark") {
		return nil
	}
	mark := &markedText{close: end.Start - 1, suffix: stop + 1, bottom: pc.LastDelimiter(), outer: open}
	pc.Set(openMark, mark)
	r.SetPosition(l, start)
	r.Advance(1)
	return mark
}
