package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gogpu/ui/geometry"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
)

func TestTableDrawsInlineImage(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "broker-delegation", "referrals-after.png"), 40, 20)
	src := "| Before | After |\n| --- | --- |\n| plain | <img src=\"broker-delegation/referrals-after.png\" alt=\"Referrals list after delegation\" width=\"320\" /> |\n"
	p := NewPage()
	p.SetSource(dir, doc.Blocks([]byte(src)))
	canvas := drawPage(p, 640, 400)
	if len(canvas.Images) != 1 {
		t.Fatalf("images = %d", len(canvas.Images))
	}
	b := canvas.Images[0].Image.Bounds()
	if b.Dx() != 40 || b.Dy() != 20 {
		t.Fatalf("drawn %dx%d", b.Dx(), b.Dy())
	}
	for _, tx := range glyphs(canvas) {
		if strings.Contains(tx.text, "Referrals list after") || strings.Contains(tx.text, "<img") || strings.Contains(tx.text, "referrals-after") {
			t.Fatalf("label drawn: %q", tx.text)
		}
	}
	for _, hit := range p.hits {
		if strings.Contains(hit.url, "referrals-after") {
			t.Fatal("image is a link")
		}
	}
}

func TestTableImageCellShowsSourceWhileEditing(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "broker-delegation", "referrals-after.png"), 40, 20)
	src := "| Before | After |\n| --- | --- |\n| plain | <img src=\"broker-delegation/referrals-after.png\" alt=\"Referrals list after delegation\" width=\"320\" /> |\n"
	p := NewPage()
	p.SetSource(dir, doc.Blocks([]byte(src)))
	p.UseBuffer(edit.New(src))
	p.openLine = 3
	col := strings.Index(strings.Split(src, "\n")[2], "<img") + 2
	p.buf.Place(2, col)
	canvas := drawPage(p, 640, 400)
	if len(canvas.Images) != 0 {
		t.Fatalf("editing cell still drew %d images", len(canvas.Images))
	}
	var raw strings.Builder
	for _, tx := range glyphs(canvas) {
		raw.WriteString(tx.text)
	}
	if !strings.Contains(raw.String(), "referrals-after.png") {
		t.Fatalf("source = %q", raw.String())
	}
}

func TestTableImageWithoutFileShowsAlt(t *testing.T) {
	src := "| A |\n| --- |\n| <img src=\"missing.png\" alt=\"Referrals list after delegation\" /> |\n"
	p := NewPage()
	p.SetSource(t.TempDir(), doc.Blocks([]byte(src)))
	rows := p.layoutBlocks(560)
	if len(rows) < 2 {
		t.Fatal("missing body")
	}
	var text, link string
	for _, lines := range rows[1].cellLines {
		for _, line := range lines {
			for _, pc := range line {
				text += pc.text
				link = pc.link
				if pc.img != nil {
					t.Fatal("missing file still has a picture")
				}
			}
		}
	}
	if text != "Referrals list after delegation" || link != "" {
		t.Fatalf("text %q link %q", text, link)
	}
}

func TestFormattedTableKeepsStyledLabelsAndSourceRows(t *testing.T) {
	src := "| Label | Meaning |\n| --- | --- |\n| **Roadmap opportunity** | An *early* idea with " + strings.Repeat("more detail ", 20) + "|\n\nAfter."
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte(src)))
	rows := p.layoutBlocks(560)
	if len(rows) < 2 || len(rows[1].cellLines) != 2 {
		t.Fatalf("missing table body")
	}
	label := rows[1].cellLines[0]
	if len(label) != 1 || len(label[0]) != 1 || label[0][0].text != "Roadmap opportunity" || !label[0][0].bold {
		t.Fatalf("label wrapped or lost bold: %+v", label)
	}
	var italic bool
	for _, line := range rows[1].cellLines[1] {
		for _, run := range line {
			italic = italic || (run.text == "early" && run.italic)
		}
	}
	if !italic || rows[1].src != 3 {
		t.Fatalf("italic %v body source %d", italic, rows[1].src)
	}
	for _, row := range rows {
		if row.gap && row.src <= 3 {
			t.Fatalf("phantom blank at %d", row.src)
		}
	}

	p.buf = edit.New(src)
	p.openLine = 3
	p.buf.Place(2, 4)
	rows = p.layoutBlocks(560)
	var active strings.Builder
	for _, line := range rows[1].cellLines[0] {
		for _, run := range line {
			active.WriteString(run.text)
		}
	}
	if rows[1].activeCell != 1 || active.String() != "**Roadmap opportunity**" || len(rows[0].cols) != 2 {
		t.Fatalf("active label lost source or grid: %+v", rows[1])
	}
}

func TestTableWrapKeepsLongUnicodeWords(t *testing.T) {
	p := NewPage()
	text := strings.Repeat("日本語", 12)
	runs := p.tableRuns([]doc.Span{{Text: text, Bold: true}}, false)
	lines := p.wrapTableRuns(runs, p.pieceWidth(runs[0])/9)
	var got strings.Builder
	for _, line := range lines {
		for _, run := range line {
			if !run.bold {
				t.Fatal("lost bold after wrapping")
			}
			got.WriteString(run.text)
		}
	}
	if len(lines) < 2 || got.String() != text {
		t.Fatalf("wrapped into %d lines: %q", len(lines), got.String())
	}
}

func TestPandocGridResizeAndReveal(t *testing.T) {
	src, err := os.ReadFile("../../testdata/orchard-grid.md")
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage()
	p.SetBlocks(doc.Blocks(src))
	p.UseBuffer(edit.New(string(src)))
	for _, width := range []float32{640, 210} {
		c := drawPage(p, width, 1200)
		if len(c.StrokeRoundRects) != 2 {
			t.Fatalf("width %v: %d cards", width, len(c.StrokeRoundRects))
		}
		for _, word := range []string{"North", "South", "•", "gate", "map", "Field", "date"} {
			if !hasGlyph(glyphs(c), word) {
				t.Fatalf("missing %s at %v: %+v", word, width, glyphs(c))
			}
		}
		for _, g := range glyphs(c) {
			if strings.ContainsAny(g.text, "|{}+") || ((g.text == "North" || g.text == "South") && !g.bold) {
				t.Fatalf("unexpected glyph %+v", g)
			}
		}
		if glyphY(c, "•")-glyphY(c, "North") < 2*p.theme.Body*compactLead-1 {
			t.Fatal("missing paragraph gap")
		}
		mark := mixHex(p.theme.Surface, p.theme.Number, 0.42)
		for _, word := range []string{"field", "note", "Follow", "shed", "date", ","} {
			box := glyphBox(c, word)
			point := geometry.Pt(box.Min.X+1, box.Min.Y+1)
			covered := false
			for _, r := range c.Rects {
				if r.Color == mark && r.Bounds.Contains(point) {
					covered = true
					break
				}
			}
			if covered != (word != ",") {
				t.Fatalf("width %v glyph %q highlight %v", width, word, covered)
			}
		}
		if width == 210 && glyphY(c, "shed") <= glyphY(c, "Follow") {
			t.Fatal("marked passage did not wrap")
		}
		for _, hit := range p.hits {
			if hit.rect.Max.X > width {
				t.Fatalf("clipped link: %+v", hit)
			}
		}
		if len(p.hits) != 2 {
			t.Fatalf("links: %+v", p.hits)
		}
	}
	box := glyphBox(drawPage(p, 210, 1200), "date")
	if !p.openAt(nil, geometry.Pt(box.Min.X+1, box.Min.Y+1)) || p.openLine != 16 {
		t.Fatalf("source line %d", p.openLine)
	}
	drawPage(p, 210, 1200)
	if p.Buffer().Text() != string(src) {
		t.Fatal("revealing source changed Markdown")
	}
}

func TestPandocDirectoryGrid(t *testing.T) {
	src, err := os.ReadFile("../../testdata/directory-grid.md")
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage()
	p.SetBlocks(doc.Blocks(src))
	p.UseBuffer(edit.New(string(src)))
	for _, width := range []float32{720, 250} {
		c := drawPage(p, width, 1200)
		if len(c.StrokeRoundRects) != 1 {
			t.Fatalf("width %v: got %d tables", width, len(c.StrokeRoundRects))
		}
		if len(p.hits) != 2 || p.hits[0].url != "guide.md" || p.hits[1].url != "desk.md" {
			t.Fatalf("links at %v: %+v", width, p.hits)
		}
		alder, birch := glyphY(c, "Alder"), glyphY(c, "Birch")
		if alder < 0 || p.hits[0].rect.Min.Y <= alder || p.hits[0].rect.Max.Y > birch || p.hits[1].rect.Min.Y < birch || glyphY(c, "Directory") <= birch {
			t.Fatalf("row placement at %v: %+v", width, glyphs(c))
		}
		for _, hit := range p.hits {
			if hit.rect.Min.X <= glyphBox(c, "Alder").Max.X || hit.rect.Max.X > width {
				t.Fatalf("link outside its column: %+v", hit)
			}
		}
		for _, g := range glyphs(c) {
			if strings.ContainsAny(g.text, "|+=") {
				t.Fatalf("border drawn: %+v", g)
			}
		}
	}
	if p.Buffer().Text() != string(src) {
		t.Fatal("formatted view changed the source")
	}
}

func TestFormattedTableHTMLBreaks(t *testing.T) {
	src := "| Field | Entry |\n| --- | --- |\n| Summary | First<br><br>**Second**<BR />Third<br/>`<br>` |\n| Next | Last |\n"
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte(src)))
	p.UseBuffer(edit.New(src))
	c := drawPage(p, 640, 600)
	first, second, third := glyphY(c, "First"), glyphY(c, "Second"), glyphY(c, "Third")
	literal, last := glyphY(c, "<br>"), glyphY(c, "Last")
	if first < 0 || third <= second || second-first < 1.9*(third-second) || literal <= third || last <= literal {
		t.Fatalf("unexpected table line positions: %v", glyphs(c))
	}
	if p.Buffer().Text() != src {
		t.Fatal("formatted table changed the Markdown source")
	}
}

func TestTableViewEditingUsesOriginalRow(t *testing.T) {
	src := "| Item | Score |\n| --- | --- |\n| First | 10 |\n| Second | 2 |\n"
	p := NewPage()
	p.buf = edit.New(src)
	p.OnTableColumn = func(*TableSelection, int, geometry.Rect) {}
	p.SetBlocks(doc.Blocks([]byte(src)))
	render := func() []rendered { p.lines = p.layoutBlocks(500); return p.lines }
	rows := render()
	table := rows[0].tableMenu
	v := doc.TableView{Groups: [][]doc.TableRule{{{Column: 1, Op: "<", Values: []string{"5"}}}}, Sort: []doc.TableSort{{Column: 1, Numeric: true}}}
	p.ApplyTableView(table, v)
	rows = render()
	if len(rows) < 2 || rows[1].src != 4 || p.buf.Dirty() {
		t.Fatal("wrong source row or dirtied buffer")
	}
	p.openLine = 4
	p.buf.Place(3, 2)
	// Simulate a cell change that puts the current row outside the predicate.
	changed := strings.Replace(src, "Second | 2", "Second | 20", 1)
	p.SetBlocks(doc.Blocks([]byte(changed)))
	rows = render()
	if len(rows) < 2 || rows[1].src != 4 {
		t.Fatal("edited row disappeared early")
	}
	p.openLine = 0
	rows = render()
	if rows[0].tableMenu.Visible() != 0 {
		t.Fatal("finished edit did not reapply filter")
	}
}

func TestWriteTableViewPreservesMarkdownAndUndoesTogether(t *testing.T) {
	const original = "Before é\n\n| Item | Price |\n| :--- | ---: |\n| **Oak** | 10 |\n| Ash | 2 |\n| Elm | 5 |\n\nAfter"
	p := NewPage()
	p.path = "note.md"
	p.buf = edit.New(original)
	p.OnTableColumn = func(*TableSelection, int, geometry.Rect) {}
	p.SetBlocks(doc.Blocks([]byte(original)))
	header := func() *TableSelection {
		p.lines = p.layoutBlocks(520)
		for _, r := range p.lines {
			if r.tableMenu != nil {
				return r.tableMenu
			}
		}
		t.Fatal("table not found")
		return nil
	}
	table := header()
	p.ApplyTableView(table, doc.TableView{Groups: [][]doc.TableRule{{{Column: 1, Op: "≥", Values: []string{"5"}}}}, Sort: []doc.TableSort{{Column: 1, Numeric: true}}})
	table = header()
	if err := p.WriteTableView(table); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(original, "| **Oak** | 10 |\n| Ash | 2 |\n| Elm | 5 |", "| Elm | 5 |\n| **Oak** | 10 |", 1)
	if p.buf.Text() != want || !p.buf.Undo() || p.buf.Text() != original {
		t.Fatal("apply or undo changed the wrong Markdown")
	}
}

func TestTableWrapReusesMeasuredWords(t *testing.T) {
	p := NewPage()
	var measured []string
	p.measure = func(text string, _ float32, _ bool, _ string) float32 {
		measured = append(measured, text)
		return float32(len([]rune(text)))
	}
	runs := p.tableRuns([]doc.Span{{Text: "North Sydney", Bold: true}, {Text: " East"}}, false)
	for _, run := range runs {
		p.pieceWidth(run)
		for _, word := range strings.Fields(run.text) {
			p.advText(word, run.size, run.bold, run.family)
		}
	}
	measured = nil
	lines := p.wrapTableRuns(runs, 6)
	if len(lines) != 3 || lines[0][0].text != "North" || lines[1][0].text != "Sydney" || lines[2][0].text != "East" {
		t.Fatalf("unexpected lines: %+v", lines)
	}
	if len(measured) > 0 {
		t.Fatalf("remeasured prefixes: %q", measured)
	}
}

func TestTableSplitWidths(t *testing.T) {
	const src = "| City | Country |\n|---|---|\n| Newcastle | Australia |\n"
	buf := edit.New(src)
	var calls int
	page := func() *Page {
		p := NewPage()
		p.SetPath("cities.md")
		p.UseBuffer(buf)
		p.SetSource("", doc.Blocks([]byte(src)))
		p.measure = func(text string, _ float32, _ bool, _ string) float32 { calls++; return float32(len(text)) * 8 }
		return p
	}
	first, second := page(), page()
	first.layoutBlocks(500)
	if calls == 0 {
		t.Fatal("first layout did not measure text")
	}
	second.ShareTextWidths(first)
	calls = 0
	second.layoutBlocks(500)
	second.SetSource("", doc.Blocks([]byte(src)))
	second.layoutBlocks(500)
	if calls != 0 {
		t.Fatalf("split and reload repeated %d measurements", calls)
	}
	second.nativeCode = &pageTextCache{scale: 2}
	second.layoutBlocks(500)
	if calls == 0 {
		t.Fatal("reused widths at another device scale")
	}
	second.SetPath("another.md")
	if second.widths != nil || first.widths == nil {
		t.Fatal("switching files should detach only the changed pane")
	}
}

func TestTableWidthCacheRotation(t *testing.T) {
	p := NewPage()
	calls := 0
	p.measure = func(text string, _ float32, _ bool, _ string) float32 { calls++; return float32(len(text)) }
	for i := 0; i <= widthGeneration; i++ {
		p.advText(strconv.Itoa(i), 14, false, "Inter")
	}
	calls = 0
	for i := 0; i <= widthGeneration; i++ {
		p.advText(strconv.Itoa(i), 14, false, "Inter")
	}
	if calls != 0 || len(p.widths.current) != 1 {
		t.Fatalf("warm pass measured %d strings and retained %d new widths", calls, len(p.widths.current))
	}
}

func TestTableNarrowIdentifierProbes(t *testing.T) {
	p := NewPage()
	var longest int
	p.measure = func(s string, _ float32, _ bool, _ string) float32 {
		longest = max(longest, len(s))
		return float32(len(s)) * 8
	}
	text := strings.Repeat("x", 96)
	run := piece{text: text, size: 16}
	lines := p.wrapTableRuns([]piece{run}, 17)
	if len(lines) != 48 || longest > 4 {
		t.Fatalf("got %d lines, longest probe %d", len(lines), longest)
	}
	for _, line := range lines {
		if len(line) != 1 || line[0].text != "xx" {
			t.Fatalf("incorrect wrap %v", line)
		}
	}
}

func TestTableResizeReusesNaturalWidths(t *testing.T) {
	const src = "| City | Country |\n|---|---|\n| Newcastle | Australia |\n"
	p := NewPage()
	p.measure = func(text string, _ float32, _ bool, _ string) float32 { return float32(len(text)) * 8 }
	p.SetBlocks(doc.Blocks([]byte(src)))
	wide := p.layoutBlocks(600)
	saved := p.tableSizes[1]
	narrow := p.layoutBlocks(120)
	if saved == nil || p.tableSizes[1] != saved || narrow[0].cols[1] >= wide[0].cols[1] {
		t.Fatal("resize must reuse natural widths but fit new columns")
	}
	p.tableSizes = nil
	if !reflect.DeepEqual(narrow, p.layoutBlocks(120)) {
		t.Fatal("warm and cold layouts differ")
	}
	th := p.theme
	th.Body++
	p.SetTheme(th)
	if p.tableSizes != nil {
		t.Fatal("stale measurements after zoom")
	}
	p.layoutBlocks(120)
	p.SetBlocks(doc.Blocks([]byte(strings.Replace(src, "Newcastle", "Sydney", 1))))
	if p.tableSizes != nil {
		t.Fatal("stale measurements after edit")
	}
}

func TestTableUnchangedColumnsKeepSourcePositions(t *testing.T) {
	const src = "| City | Country |\n|---|---|\n| **Oak** | Australia |\n"
	p := NewPage()
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	p.measure = func(text string, _ float32, _ bool, _ string) float32 { return float32(len(text)) * 8 }
	first := p.layoutBlocks(600)
	again := p.layoutBlocks(600)
	resized := p.layoutBlocks(500)
	cell := func(rows []rendered, c int) *piece { return &rows[1].cellLines[c][0][0] }
	if cell(first, 0) != cell(again, 0) || cell(first, 0) != cell(resized, 0) || cell(first, 1) == cell(resized, 1) {
		t.Fatal("expected reuse only at unchanged column widths")
	}
	if cell(resized, 0).sourceLine != 3 || cell(resized, 0).sourceCol != 4 {
		t.Fatalf("lost Markdown coordinates: %+v", cell(resized, 0))
	}
	p.buf.Place(2, 4)
	p.openLine = 3
	active := p.layoutBlocks(500)
	var raw strings.Builder
	for _, line := range active[1].cellLines[0] {
		for _, run := range line {
			raw.WriteString(run.text)
		}
	}
	if active[1].activeCell != 1 || raw.String() != "**Oak**" {
		t.Fatal("active cell reused formatted content")
	}
	p.openLine = 0
	p.buf.Insert('x')
	changed := p.layoutBlocks(500)
	if cell(changed, 0) == cell(resized, 0) {
		t.Fatal("reused positions from an earlier revision")
	}
}
