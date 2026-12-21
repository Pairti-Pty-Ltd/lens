package ui

import (
	"context"
	"fmt"
	"image"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/gg/scene"
	_ "github.com/gogpu/ui/app" // Register the desktop scene recorder.
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/diagram"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/theme"
)

func TestHeadingIDFindsTheGitHubAnchor(t *testing.T) {
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("See [Decision 3 — Undo](#3-allow-one-click-undo-of-the-latest-change).\n\n### 3. Allow one-click undo of the latest change\n")))
	if p.HeadingID("3-allow-one-click-undo-of-the-latest-change") < 1 {
		t.Fatal("anchor missed")
	}
	if p.HeadingID("allow-one-click-undo-of-the-latest-change") != 0 {
		t.Fatal("pandoc's stripped id matched")
	}
}

func TestPageUsesTheOfferedWidth(t *testing.T) {
	src := strings.Repeat("alpha ", 80)
	wide := NewPage()
	wide.SetBlocks(doc.Blocks([]byte(src)))
	wide.Layout(nil, geometry.Constraints{MaxWidth: 1200, MaxHeight: geometry.Infinity})
	narrow := NewPage()
	narrow.SetBlocks(doc.Blocks([]byte(src)))
	narrow.Layout(nil, geometry.Constraints{MaxWidth: 360, MaxHeight: geometry.Infinity})
	if len(wide.lines) == 0 || len(wide.lines) >= len(narrow.lines) {
		t.Fatalf("wide lines %d narrow lines %d", len(wide.lines), len(narrow.lines))
	}
}

func TestDocumentScrollContentIsTheWholeNote(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, "line %d of the assay note\n\n", i)
	}
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte(b.String())))
	sv := scrollview.New(p, scrollview.DirectionOpt(scrollview.Vertical))
	uitest.LayoutWidget(sv, 900, 400)
	h := sv.ContentSize().Height
	if h <= 400 {
		t.Fatalf("content height %v, viewport 400", h)
	}
	if 400/h > 0.5 {
		t.Fatalf("thumb would cover most of the track, content %v", h)
	}
}

func TestPageLongTitleIsTheHeadingOnce(t *testing.T) {
	src, err := os.ReadFile("../../testdata/membrane-assay.md")
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage()
	p.SetLineNumbers(true)
	p.SetBlocks(doc.Blocks(src))
	uitest.LayoutWidget(p, 860, 2400)
	p.SetBounds(geometry.NewRect(0, 0, 860, 2400))
	rows := glyphs(uitest.DrawWidget(p))
	title := "Write-up"
	nTitle, nH1 := 0, 0
	for _, tx := range rows {
		if strings.Contains(tx.text, title) {
			nTitle++
		}
		if tx.text == "h1" {
			nH1++
		}
		if strings.Contains(tx.text, ":") && len(tx.text) < 12 {
			t.Fatalf("coordinate drawn as text: %q", tx.text)
		}
	}
	if nTitle != 1 || nH1 != 1 {
		t.Fatalf("title %d h1 %d", nTitle, nH1)
	}
}

type fakeDiagram struct {
	n   int
	img image.Image
	err error
}

func (f *fakeDiagram) Languages() []string { return []string{"mermaid"} }

func (f *fakeDiagram) Render(context.Context, string) (image.Image, error) {
	f.n++
	return f.img, f.err
}

func TestPageMermaidFenceBecomesThePicture(t *testing.T) {
	diagram.Reset()
	t.Cleanup(diagram.Reset)
	img := image.NewNRGBA(image.Rect(0, 0, 12, 9))
	fake := &fakeDiagram{img: img}
	diagram.Register(fake)
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("```mermaid\ngraph TD\nA-->B\n```\n\nAfter.\n")))
	canvas := drawPage(p, 640, 400)
	if len(canvas.Images) != 1 || canvas.Images[0].Image.Bounds().Dx() != 12 {
		t.Fatalf("images %d", len(canvas.Images))
	}
	for _, tx := range glyphs(canvas) {
		if strings.Contains(tx.text, "graph") || strings.Contains(tx.text, "A-->B") {
			t.Fatalf("source drawn under the diagram: %q", tx.text)
		}
	}
	if !hasGlyph(glyphs(canvas), "After.") {
		t.Fatal("paragraph after the diagram is missing")
	}
	uitest.LayoutWidget(p, 640, 400)
	if fake.n != 1 {
		t.Fatalf("rendered %d times", fake.n)
	}
}

func TestDiagramDropsAnOversizedRaster(t *testing.T) {
	diagram.Reset()
	t.Cleanup(diagram.Reset)
	diagram.Register(&fakeDiagram{img: image.NewNRGBA(image.Rect(0, 0, 100, 6000))})
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("```mermaid\ngraph TD\nA-->B\n```\n")))
	if len(drawPage(p, 640, 800).Images) != 1 {
		t.Fatal("diagram was not drawn")
	}
	for _, hit := range p.diagrams {
		b := hit.img.Bounds()
		if b.Dy() >= 6000 || b.Dx() > maxImageEdge || b.Dy() > int(diagramMaxH*2) {
			t.Fatalf("kept %dx%d", b.Dx(), b.Dy())
		}
	}
}

func TestDiagramKeepsItsHeight(t *testing.T) {
	diagram.Reset()
	t.Cleanup(diagram.Reset)
	diagram.Register(&fakeDiagram{img: image.NewNRGBA(image.Rect(0, 0, 1000, 4000))})
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("```mermaid\ngraph TD\nA-->B\n```\n")))
	canvas := drawPage(p, 400, 2000)
	if len(canvas.Images) != 1 {
		t.Fatal("diagram was not drawn")
	}
	h := canvas.Images[0].Image.Bounds().Dy()
	if h < 800 {
		t.Fatalf("diagram height %d was crushed", h)
	}
}

func TestPageImageScaleScalesMermaidDiagram(t *testing.T) {
	diagram.Reset()
	t.Cleanup(diagram.Reset)
	diagram.Register(&fakeDiagram{img: image.NewNRGBA(image.Rect(0, 0, 1200, 800))})
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("```mermaid\ngraph TD\nA-->B\n```\n")))
	full := drawPage(p, 600, 1200)
	if len(full.Images) != 1 {
		t.Fatalf("full images = %d", len(full.Images))
	}
	fullB := full.Images[0].Image.Bounds()
	p.SetImageScale(0.5)
	half := drawPage(p, 600, 1200)
	if len(half.Images) != 1 {
		t.Fatalf("half images = %d", len(half.Images))
	}
	halfB := half.Images[0].Image.Bounds()
	wantW := int(float32(fullB.Dx())*0.5 + 0.5)
	wantH := int(float32(fullB.Dy())*0.5 + 0.5)
	if halfB.Dx() != wantW || halfB.Dy() != wantH {
		t.Fatalf("half %dx%d, want %dx%d (full %dx%d)", halfB.Dx(), halfB.Dy(), wantW, wantH, fullB.Dx(), fullB.Dy())
	}
}

func TestPageMermaidFailureKeepsTheSource(t *testing.T) {
	diagram.Reset()
	t.Cleanup(diagram.Reset)
	diagram.Register(&fakeDiagram{err: &diagram.NotInstalledError{Name: "mmdc"}})
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("```mermaid\ngraph TD\nA-->B\n```\n")))
	rows := glyphs(drawPage(p, 640, 300))
	if !hasGlyph(rows, "mmdc not installed") || !hasGlyph(rows, "A-->B") {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestPageGoFenceIsNotADiagram(t *testing.T) {
	diagram.Reset()
	t.Cleanup(diagram.Reset)
	diagram.Register(&fakeDiagram{img: image.NewNRGBA(image.Rect(0, 0, 4, 4))})
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("```go\nfmt.Println\n```\n")))
	canvas := drawPage(p, 480, 200)
	if len(canvas.Images) != 0 {
		t.Fatal("go fence was rendered as a diagram")
	}
	rows := glyphs(canvas)
	if !hasGlyph(rows, "Println") && !hasGlyph(rows, "fmt.Println") {
		t.Fatal("go source missing")
	}
}

func TestPageHighlightsSource(t *testing.T) {
	src := "import { logger } from '@/lib/sentry';\n/**\n * Used by polling.\n */\nexport const n = 1;\n"
	p := NewPage()
	p.SetPath("poll-retry.ts")
	p.SetBlocks(doc.Render("poll-retry.ts", []byte(src)))
	canvas := drawPage(p, 860, 600)
	var sawKeyword, sawComment bool
	for _, tx := range canvas.StyledTexts {
		if tx.Text == "import" || tx.Text == "export" || tx.Text == "const" {
			if tx.Style.Color != widget.Hex(0x2979FF) {
				t.Fatalf("%q color %v", tx.Text, tx.Style.Color)
			}
			sawKeyword = true
		}
		if strings.Contains(tx.Text, "Used by polling") {
			if tx.Style.Color != widget.Hex(0xA3A3A3) {
				t.Fatalf("comment color %v", tx.Style.Color)
			}
			if !strings.Contains(tx.Text, "*") {
				t.Fatalf("comment lost its mark: %q", tx.Text)
			}
			sawComment = true
		}
	}
	if !sawKeyword || !sawComment {
		t.Fatalf("keyword %v comment %v", sawKeyword, sawComment)
	}
	for _, tx := range canvas.StyledTexts {
		if tx.Text == "▪" || tx.Text == "•" {
			t.Fatalf("comment drawn as a bullet %q", tx.Text)
		}
	}
}

func TestPageWordsUseMeasuredAdvances(t *testing.T) {
	p := NewPage()
	p.SetBlocks([]doc.Block{{
		Kind:  "p",
		Spans: []doc.Span{{Text: "Hello "}, {Text: "world"}},
	}})
	uitest.LayoutWidget(p, 480, 200)
	p.SetBounds(geometry.NewRect(0, 0, 480, 200))
	canvas := uitest.DrawWidget(p)
	rows := glyphs(canvas)
	var hello, world *glyph
	for i := range rows {
		if rows[i].text == "Hello" {
			hello = &rows[i]
		}
		if rows[i].text == "world" {
			world = &rows[i]
		}
	}
	if hello == nil || world == nil {
		t.Fatalf("rows = %+v", rows)
	}
	gap := world.y - hello.y
	if gap != 0 {
		t.Fatalf("words wrapped onto separate lines, y %v %v", hello.y, world.y)
	}
	want := helloX(canvas, "Hello") + canvas.MeasureStyledText("Hello ", widget.TextStyle{FontSize: p.theme.Body, FontFamily: p.theme.UIFont})
	if worldX(canvas, "world") != want {
		t.Fatalf("world x = %v, want %v", worldX(canvas, "world"), want)
	}
}

func helloX(c *uitest.MockCanvas, text string) float32 { return wordX(c, text) }
func worldX(c *uitest.MockCanvas, text string) float32 { return wordX(c, text) }

func wordX(c *uitest.MockCanvas, text string) float32 {
	for _, t := range c.Texts {
		if t.Text == text {
			return t.Bounds.Min.X
		}
	}
	for _, t := range c.StyledTexts {
		if t.Text == text {
			return t.Bounds.Min.X
		}
	}
	return -1
}

func TestFrontMatterDrawsTheCard(t *testing.T) {
	src := []byte("---\ntitle: Fern\nclient: Alpha\n---\n\n# Write-up\n")
	p := NewPage()
	p.SetBlocks(doc.Blocks(src))
	uitest.LayoutWidget(p, 640, 800)
	p.SetBounds(geometry.NewRect(0, 0, 640, 800))
	canvas := uitest.DrawWidget(p)
	if wordX(canvas, "Document details") < 0 || wordX(canvas, "title:") >= 0 || wordX(canvas, "Write-up") < 0 {
		t.Fatal("expected only the disclosure and document heading")
	}
	click := &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Position: geometry.Pt(90, 10)}
	if !p.Event(nil, click) {
		t.Fatal("disclosure did not expand")
	}
	uitest.LayoutWidget(p, 640, 800)
	canvas = uitest.DrawWidget(p)
	accent, muted := rgb(p.theme.Accent), rgb(p.theme.Muted)
	var label, key, value, title int
	for _, tx := range canvas.StyledTexts {
		switch tx.Text {
		case "Document details":
			label++
		case "title:":
			key++
			if tx.Style.Color != accent {
				t.Fatalf("key colour %v", tx.Style.Color)
			}
		case "Fern":
			value++
			if tx.Style.Color != muted {
				t.Fatalf("value colour %v", tx.Style.Color)
			}
		case "Write-up":
			title++
		}
	}
	if label != 1 || key != 1 || value != 1 || title != 1 {
		t.Fatalf("label %d key %d value %d title %d", label, key, value, title)
	}
	if wordX(canvas, "Fern") != wordX(canvas, "Alpha") {
		t.Fatal("property values do not share a column")
	}
	var card bool
	for _, r := range canvas.RoundRects {
		if r.Radius >= 6 && r.Bounds.Width() > 200 && r.Color == rgb(p.theme.Surface) {
			card = true
		}
	}
	if !card {
		t.Fatalf("no card %+v", canvas.RoundRects)
	}
}

func TestDocumentDetailsCanEditAndRefold(t *testing.T) {
	src := "---\ntitle: Fern\n---\n\n# Contents"
	p := NewPage()
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	p.Reopen(1)
	uitest.LayoutWidget(p, 640, 800)
	p.SetBounds(geometry.NewRect(0, 0, 640, 800))
	click := func(y float32) {
		t.Helper()
		if !p.Event(nil, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Position: geometry.Pt(100, y)}) {
			t.Fatal("click ignored")
		}
		uitest.LayoutWidget(p, 640, 800)
	}
	if p.frontExpanded {
		t.Fatal("initial caret expanded details")
	}
	click(10)
	click(p.LineTop(2) + 1)
	if p.OpenLine() != 2 || p.buf.CaretLine() != 1 {
		t.Fatalf("open %d caret %d", p.OpenLine(), p.buf.CaretLine())
	}
	if !p.Event(nil, uitest.KeyType(event.KeyI, 'i', 0)) || !p.Event(nil, uitest.KeyType(event.KeyX, 'X', 0)) {
		t.Fatal("metadata editor did not consume typing")
	}
	edited := p.buf.Text()
	if strings.Replace(edited, "X", "", 1) != src || !strings.Contains(strings.Split(edited, "\n")[1], "X") {
		t.Fatalf("unexpected source after editing details: %q", edited)
	}
	click(10)
	if p.frontExpanded || p.buf.Text() != edited {
		t.Fatal("fold changed source or stayed open")
	}
	p.Reopen(2)
	if !p.frontExpanded {
		t.Fatal("metadata navigation did not reveal target")
	}
}

func TestPageDrawsStyledMarkdown(t *testing.T) {
	src := []byte("A **bold** word.\n\n> quoted\n\n| A | B |\n| - | - |\n| 1 | 2 |\n")
	p := NewPage()
	p.SetBlocks(doc.Blocks(src))
	uitest.LayoutWidget(p, 480, 800)
	p.SetBounds(geometry.NewRect(0, 0, 480, 800))
	rows := glyphs(uitest.DrawWidget(p))

	var sawBold, sawQuote, sawCell bool
	for _, tx := range rows {
		if strings.Contains(tx.text, "│") || strings.Contains(tx.text, "─") {
			t.Fatalf("box drawing glyph %q", tx.text)
		}
		if tx.bold && tx.text == "bold" {
			sawBold = true
		}
		if tx.text == "quoted" {
			sawQuote = true
		}
		if tx.text == "2" {
			sawCell = true
		}
	}
	if !sawBold || !sawQuote || !sawCell {
		t.Fatalf("bold=%v quote=%v cell=%v texts=%+v", sawBold, sawQuote, sawCell, rows)
	}
	canvas := uitest.DrawWidget(p)
	if !verticalBar(canvas) {
		t.Fatal("quote has no bar")
	}
}

func TestTableUsesOneGrid(t *testing.T) {
	src := []byte(strings.TrimSpace(`
| Command | Notes |
| --- | --- |
| bun dev | Run API with hot reload. Don't kill the dev server between iterations — it reloads on file save. |
| bun check | TypeScript check. May OOM — fall back to a larger heap. |
| bun generate | Regenerate Prisma client after schema changes. |
| bun test:rate-limit / bun test:load / bun test:soak | Targeted suites for the load harness and the rate limit checks that run before release. |
`) + "\n")
	p := NewPage()
	p.SetBlocks(doc.Blocks(src))
	uitest.LayoutWidget(p, 860, 900)
	p.SetBounds(geometry.NewRect(0, 0, 860, 900))
	canvas := uitest.DrawWidget(p)
	rows := glyphs(canvas)
	for _, want := range []string{"bun generate", "bun check", "save.", "release.", "soak"} {
		if !glyphHas(rows, want) {
			t.Fatalf("missing %q in %+v", want, rows)
		}
	}
	if !hasGlyph(rows, "bun check") || !hasGlyph(rows, "bun generate") {
		t.Fatalf("command clipped: %+v", rows)
	}
	xs := map[int]map[int]bool{}
	var ruleW float32
	rules := 0
	for _, ln := range canvas.Lines {
		if ln.From.X == ln.To.X && ln.To.Y > ln.From.Y {
			y := int(ln.From.Y)
			if xs[y] == nil {
				xs[y] = map[int]bool{}
			}
			xs[y][int(ln.From.X+0.5)] = true
		}
		if ln.From.Y == ln.To.Y && ln.To.X > ln.From.X {
			w := ln.To.X - ln.From.X
			if rules == 0 {
				ruleW = w
			} else if w < ruleW-1 || w > ruleW+1 {
				t.Fatalf("row width %v, first row %v", w, ruleW)
			}
			rules++
		}
	}
	if len(xs) != 0 {
		t.Fatalf("table drew vertical rules %v", xs)
	}
	measure := 860 - p.gutterWidth()
	if ruleW < measure-1 || ruleW > measure+1 {
		t.Fatalf("table width %v, want %v", ruleW, measure)
	}
	var card bool
	for _, r := range canvas.RoundRects {
		if r.Bounds.Width() > measure-2 && r.Bounds.Width() < measure+2 && r.Radius >= 8 {
			card = true
		}
	}
	if !card {
		t.Fatal("table has no card")
	}
}

func TestFigureRowAndAlert(t *testing.T) {
	src := []byte(strings.TrimSpace(`
> [!WARNING]
> **Ship Basic.**
>
> Hold the rest.

| 4 | 5 | 1 | 11 |
| --- | --- | --- | --- |
| Holds before one number | Guides that misdirect | Scorer on the analytics path | Catalogue readers, of 270 names |

| Hold | Where |
| --- | --- |
| • Advanced analytics | overview.ts |
`) + "\n")
	p := NewPage()
	p.SetBlocks(doc.Blocks(src))
	uitest.LayoutWidget(p, 860, 900)
	p.SetBounds(geometry.NewRect(0, 0, 860, 900))
	canvas := uitest.DrawWidget(p)
	rows := glyphs(canvas)
	if glyphHas(rows, "WARNING") || glyphHas(rows, "[!") {
		t.Fatalf("alert tag drawn %+v", rows)
	}
	if !glyphHas(rows, "Ship") || !glyphHas(rows, "⚠") || !glyphHas(rows, "Hold") {
		t.Fatalf("alert %+v", rows)
	}
	var numSize float32
	for _, tx := range canvas.StyledTexts {
		if tx.Text == "4" && tx.Style.FontSize > numSize {
			numSize = tx.Style.FontSize
		}
	}
	for _, tx := range canvas.Texts {
		if tx.Text == "4" && tx.FontSize > numSize {
			numSize = tx.FontSize
		}
	}
	if numSize < 28 {
		t.Fatalf("figure size %v", numSize)
	}
	if !glyphHas(rows, "Holds before one number") || !glyphHas(rows, "Advanced analytics") {
		t.Fatalf("captions %+v", rows)
	}
	if len(canvas.Circles) == 0 {
		t.Fatal("table bullet was a glyph")
	}
}

func glyphHas(rows []glyph, sub string) bool {
	for _, r := range rows {
		if strings.Contains(r.text, sub) {
			return true
		}
	}
	return false
}

func keysOf(set map[int]bool) string {
	var ns []int
	for n := range set {
		ns = append(ns, n)
	}
	sortInts(ns)
	s := ""
	for _, n := range ns {
		if s != "" {
			s += ","
		}
		s += strconv.Itoa(n)
	}
	return s
}

func sortInts(ns []int) {
	for i := 1; i < len(ns); i++ {
		j := i
		for j > 0 && ns[j] < ns[j-1] {
			ns[j], ns[j-1] = ns[j-1], ns[j]
			j--
		}
	}
}

func TestLinkPunctuationStaysTightAndClicks(t *testing.T) {
	var got string
	p := NewPage()
	p.SetFollow(func(u string) { got = u })
	p.SetBlocks(doc.Blocks([]byte("Sources: [authentication](authentication.md), [mail integrations](mail.md).\n")))
	canvas := drawPage(p, 860, 200)
	ax := wordX(canvas, "authentication")
	cx := wordX(canvas, ",")
	aw := canvas.MeasureStyledText("authentication", widget.TextStyle{FontSize: p.theme.Body, FontFamily: p.theme.UIFont})
	if ax < 0 || cx < 0 || cx != ax+aw {
		t.Fatalf("comma x %v, authentication x %v width %v", cx, ax, aw)
	}
	for _, tx := range canvas.StyledTexts {
		if tx.Text == "," && tx.Style.Color == widget.Hex(0x2979FF) {
			t.Fatal("comma took the link colour")
		}
	}
	if len(p.hits) < 2 || p.hits[0].url != "authentication.md" {
		t.Fatalf("hits %+v", p.hits)
	}
	h := p.hits[0].rect
	if !uitest.SimulateClick(p, h.Min.X+2, h.Min.Y+2) {
		t.Fatal("click was not consumed")
	}
	if got != "authentication.md" {
		t.Fatalf("opened %q", got)
	}
}

func TestLineNumberSitsOnTheHeadingBaseline(t *testing.T) {
	p := NewPage()
	p.SetLineNumbers(true)
	p.SetBlocks(doc.Blocks([]byte("# Title\n")))
	uitest.LayoutWidget(p, 640, 200)
	p.SetBounds(geometry.NewRect(0, 0, 640, 200))
	rows := glyphs(uitest.DrawWidget(p))
	num, title := glyphYOf(rows, "1"), glyphYOf(rows, "Title")
	shift := baselineShift(p.theme.H1, p.theme.Meta)
	if num < 0 || title < 0 {
		t.Fatalf("num %v title %v", num, title)
	}
	if num < title+shift-0.6 || num > title+shift+0.6 {
		t.Fatalf("number y %v title y %v shift %v", num, title, shift)
	}
}

func TestFormattedParagraphSeparatorUsesLessThanOneLine(t *testing.T) {
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("one two three four five six seven eight nine ten eleven twelve\n\nNext.\n")))
	uitest.LayoutWidget(p, 180, 400)
	var wrap, gap float32
	for i, ln := range p.lines {
		if ln.gap {
			gap = p.rowHeight(ln)
			continue
		}
		if i > 0 && ln.num == 0 && len(ln.pieces) > 0 && wrap == 0 {
			wrap = p.rowHeight(ln)
		}
	}
	lead := p.theme.Body * proseLead
	if wrap != lead {
		t.Fatalf("wrap height %v want %v", wrap, lead)
	}
	if gap <= 0 || gap >= wrap {
		t.Fatalf("paragraph separator %v should be positive and shorter than a full line %v", gap, wrap)
	}
}

func glyphYOf(rows []glyph, text string) float32 {
	for _, r := range rows {
		if r.text == text {
			return r.y
		}
	}
	return -1
}

func TestPageNumbersSourceLines(t *testing.T) {
	p := NewPage()
	p.SetLineNumbers(true)
	p.SetBlocks(doc.Blocks([]byte("# Title\n\nHello\n")))
	uitest.LayoutWidget(p, 640, 400)
	p.SetBounds(geometry.NewRect(0, 0, 640, 400))
	rows := glyphs(uitest.DrawWidget(p))
	need := []string{"1", "h1", "Title", "2", "3", "Hello"}
	for _, want := range need {
		if !hasGlyph(rows, want) {
			t.Fatalf("missing %q in %+v", want, rows)
		}
	}
}

func TestFootnoteAndDocLinkRender(t *testing.T) {
	const (
		uri  = "doc:///research/sample-orchard-field-survey/PROPOSAL.md"
		note = "Count the trees before recording the plot area."
	)
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte(complianceNote)))
	p.toggleDetails()
	uitest.LayoutWidget(p, 720, 2000)
	p.SetBounds(geometry.NewRect(0, 0, 720, 2000))
	canvas := uitest.DrawWidget(p)
	var flat strings.Builder
	for _, tx := range canvas.StyledTexts {
		flat.WriteString(tx.Text)
	}
	text := flat.String()
	if strings.Contains(text, "[^") {
		t.Fatalf("raw footnote:\n%s", text)
	}
	if strings.Count(text, note) != 1 {
		t.Fatalf("footnote sentence:\n%s", text)
	}
	var linked, coded bool
	for _, tx := range canvas.StyledTexts {
		if tx.Text != uri {
			continue
		}
		if tx.Style.FontFamily == sourceFamily("", false, false) {
			coded = tx.Style.Color != widget.Hex(0x2979FF)
		}
		if tx.Style.Color == widget.Hex(0x2979FF) && tx.Style.FontFamily != sourceFamily("", false, false) {
			linked = true
		}
	}
	if !linked || !coded {
		t.Fatalf("linked %v coded %v", linked, coded)
	}
}

const complianceNote = "" +
	"---\n" +
	"title: Orchard Survey and Sampling Plan\n" +
	"type: topic\n" +
	"sources: [doc:///research/sample-orchard-field-survey/PROPOSAL.md]\n" +
	"---\n" +
	"\n" +
	"The orchard survey covers six sampling sites.[^1]\n" +
	"\n" +
	"A path in a code span stays a path: `doc:///research/sample-orchard-field-survey/PROPOSAL.md`\n" +
	"\n" +
	"[^1]: Count the trees before recording the plot area.\n"

func TestWikiLinkShowsTheLabelOnce(t *testing.T) {
	const label = "Orchard Planting Calendar (Now, Next, Later)"
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("Unifies Grove-P, [[Grove-F]], and regional planting plots.\n\n- [[" + label + "|" + label + "]]\n\n`[[Grove-F]]`\n")))
	uitest.LayoutWidget(p, 720, 800)
	p.SetBounds(geometry.NewRect(0, 0, 720, 800))
	canvas := uitest.DrawWidget(p)
	var flat strings.Builder
	var linked bool
	for _, tx := range canvas.StyledTexts {
		flat.WriteString(tx.Text)
		if tx.Text == "Grove-F" && tx.Style.Color == widget.Hex(0x2979FF) {
			linked = true
		}
	}
	text := flat.String()
	if strings.Count(text, label) != 1 || strings.Count(text, "[[Grove-F]]") != 1 {
		t.Fatalf("label or code:\n%s", text)
	}
	if strings.Contains(strings.ReplaceAll(text, "[[Grove-F]]", ""), "[[") {
		t.Fatalf("a wiki link kept its brackets:\n%s", text)
	}
	if !linked {
		t.Fatal("Grove-F was not a link")
	}
}

func TestNumberedWrapHangsUnderTheText(t *testing.T) {
	p := NewPage()
	p.measure = func(text string, size float32, bold bool, family string) float32 {
		em := float32(0.5)
		if family == p.theme.CodeFont {
			em = 0.62
		}
		return float32(len([]rune(text))) * size * em
	}
	src := "1. Event-invite RSVP links fail at our API. Production sends the caller address in a `Forwarded` header. The limiter never reads it, so every pixel and every RSVP link shares one counter called `unknown`.\n"
	var li doc.Block
	for _, b := range doc.Blocks([]byte(src)) {
		if b.Kind == "li" {
			li = b
			break
		}
	}
	if li.Kind != "li" {
		t.Fatal("no list item")
	}
	const col = float32(480)
	lines := p.layoutFlow(li, li.Spans, col, 16, 0, rgb(0xFFFFFF), false, widget.Color{}, p.theme.UIFont)
	if len(lines) < 2 {
		t.Fatalf("lines %d", len(lines))
	}
	if lines[0].pieces[0].text != "1.  " {
		t.Fatalf("marker %q", lines[0].pieces[0].text)
	}
	hang := p.pieceWidth(lines[0].pieces[0])
	var body strings.Builder
	for i, ln := range lines {
		if w := p.piecesWidth(ln.pieces); w > col+0.5 {
			t.Fatalf("line %d width %v over %v", i, w, col)
		}
		if i > 0 {
			if ln.pieces[0].pad <= 0 || abs32(ln.pieces[0].pad-hang) > 0.5 {
				t.Fatalf("line %d hang %v want %v", i, ln.pieces[0].pad, hang)
			}
		}
		for _, pc := range ln.pieces {
			if pc.pad > 0 || pc.text == "1.  " {
				continue
			}
			body.WriteString(pc.text)
		}
	}
	if strings.Contains(body.String(), "  ") {
		t.Fatalf("double space:\n%s", body.String())
	}
	if !strings.Contains(body.String(), "fail at") || !strings.Contains(body.String(), "Forwarded") {
		t.Fatalf("text:\n%s", body.String())
	}
}

func TestBulletWrapHangsUnderTheText(t *testing.T) {
	p := NewPage()
	p.measure = func(text string, size float32, bold bool, family string) float32 {
		return float32(len([]rune(text))) * size * 0.5
	}
	var li doc.Block
	for _, b := range doc.Blocks([]byte("- Offices that cannot open the sites at all match Trend Micro's rating on every host and still need a business category.\n")) {
		if b.Kind == "li" {
			li = b
		}
	}
	lines := p.layoutFlow(li, li.Spans, 280, 16, 0, rgb(0xFFFFFF), false, widget.Color{}, p.theme.UIFont)
	if len(lines) < 2 {
		t.Fatalf("lines %d", len(lines))
	}
	if !lines[0].pieces[0].bullet {
		t.Fatal("first line has no bullet")
	}
	hang := p.pieceWidth(lines[0].pieces[0])
	for i, ln := range lines {
		if i == 0 {
			continue
		}
		if abs32(ln.pieces[0].pad-hang) > 0.5 {
			t.Fatalf("line %d hang %v want %v", i, ln.pieces[0].pad, hang)
		}
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestWrappedLineDoesNotLeadWithASpace(t *testing.T) {
	p := NewPage()
	text := "When the Source is Phone and you start typing, a chip shows On a call with a running timer. Its elapsed time is with the lead as the length of the first call attempt, shown on the timeline as, for example, Reached, 4 min."
	lines := p.layoutFlow(doc.Block{Kind: "p"}, []doc.Span{{Text: text}}, 320, 16, 0, rgb(0xFFFFFF), false, widget.Color{}, "Inter")
	if len(lines) < 2 {
		t.Fatalf("lines %d", len(lines))
	}
	for i, ln := range lines {
		if len(ln.pieces) == 0 {
			t.Fatalf("line %d empty", i)
		}
		if strings.TrimSpace(ln.pieces[0].text) == "" {
			t.Fatalf("line %d leads with %q", i, ln.pieces[0].text)
		}
	}
}

func TestPageLinkIsTheLabel(t *testing.T) {
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("[name](https://example.com)\n")))
	uitest.LayoutWidget(p, 640, 200)
	p.SetBounds(geometry.NewRect(0, 0, 640, 200))
	canvas := uitest.DrawWidget(p)
	var saw bool
	for _, tx := range canvas.StyledTexts {
		if strings.Contains(tx.Text, "example.com") {
			t.Fatalf("url drawn: %q", tx.Text)
		}
		if tx.Text == "name" {
			saw = true
			if tx.Style.Color != widget.Hex(0x2979FF) {
				t.Fatalf("link color %v", tx.Style.Color)
			}
		}
	}
	if !saw {
		t.Fatal("link label was not drawn")
	}
}

func hasGlyph(rows []glyph, text string) bool {
	for _, r := range rows {
		if r.text == text {
			return true
		}
	}
	return false
}

func verticalBar(c *uitest.MockCanvas) bool {
	for _, ln := range c.Lines {
		if ln.From.X == ln.To.X && ln.To.Y-ln.From.Y > 8 {
			return true
		}
	}
	return false
}

func TestInlineCodeSpacing(t *testing.T) {
	for _, prefix := range []string{"", "> "} {
		for _, width := range []float32{265, 850} {
			for _, scale := range []float32{1, 1.5} {
				src := prefix + "At the margin (`example-id`). Use  `beta` here; then `gamma`, again."
				p := NewPage()
				p.SetTheme(p.theme.Scale(scale))
				b := edit.New(src)
				p.UseBuffer(b)
				p.SetBlocks(doc.Blocks([]byte(src)))
				c := drawPage(p, width, 900)
				var row string
				var displayed []string
				var lastY, end float32
				for _, tx := range c.StyledTexts {
					if row != "" && tx.Bounds.Min.Y != lastY {
						displayed = append(displayed, row)
						row = ""
					}
					code := tx.Style.FontFamily == sourceFamily("", false, false)
					if code {
						end += inlineInset
					}
					if row != "" && math.Abs(float64(tx.Bounds.Min.X-end)) > 0.001 {
						t.Fatalf("unexpected gap or overlap at %q, %v != %v", tx.Text, tx.Bounds.Min.X, end)
					}
					row += tx.Text
					lastY = tx.Bounds.Min.Y
					end = tx.Bounds.Min.X + c.MeasureStyledText(tx.Text, tx.Style)
					if code {
						end += inlineInset
					}
					if end > width+.01 {
						t.Fatalf("%q clips at width %v, scale %v", row, width, scale)
					}
					if tx.Text == "example-id" && (!code || tx.Style.FontSize != p.theme.Body*inlineCodeScale) {
						t.Fatalf("wrong code face: %+v", tx.Style)
					}
				}
				displayed = append(displayed, row)
				result := strings.Join(displayed, " ")
				if !strings.Contains(result, "(example-id).") || !strings.Contains(result, "gamma,") || !strings.Contains(result, "beta here;") {
					t.Fatalf("width %v scale %v: %q", width, scale, displayed)
				}
				if width == 850 && !strings.Contains(result, "Use  beta here;") {
					t.Fatalf("lost source spaces: %q", result)
				}
				if b.Text() != src || b.Dirty() {
					t.Fatal("painting changed the raw draft")
				}
			}
		}
	}
}

func TestQuotePanelSpansThePassage(t *testing.T) {
	src, err := os.ReadFile("../../testdata/cedar-interview.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, light := range []bool{false, true} {
		for _, width := range []float32{310, 950} {
			p := NewPage()
			if light {
				p.theme.Canvas, p.theme.Ink, p.theme.Muted, p.theme.Accent, p.theme.CodeFill = 0xffffff, 0x202020, 0x454545, 0x16519a, 0xebebeb
			}
			b := edit.New(string(src))
			p.UseBuffer(b)
			p.SetBlocks(doc.Blocks(src))
			c := drawPage(p, width, 1200)
			var panels []geometry.Rect
			for _, r := range c.Rects {
				if r.Color == mixHex(p.theme.Canvas, p.theme.Ink, 0.07) {
					panels = append(panels, r.Bounds)
				}
			}
			if len(panels) != 2 || panels[0].Max.Y >= panels[1].Min.Y {
				t.Fatalf("panels %+v", panels)
			}
			var rules int
			for _, l := range c.Lines {
				if l.From.X != l.To.X {
					continue
				}
				if l.Color != rgb(p.theme.Accent) || rules >= len(panels) || l.From.Y != panels[rules].Min.Y || l.To.Y != panels[rules].Max.Y {
					t.Fatalf("discontinuous rule %+v", l)
				}
				rules++
			}
			if rules != 2 {
				t.Fatalf("rules %d", rules)
			}
			seen := map[string]bool{}
			for _, tx := range c.StyledTexts {
				switch tx.Text {
				case "Mira", "We":
					if tx.Bounds.Min.X != panels[0].Min.X+quotePad || !panels[0].Contains(tx.Bounds.Min) {
						t.Fatalf("first quote %+v", tx)
					}
					if tx.Text == "Mira" && !tx.Style.Bold {
						t.Fatal("lost attribution emphasis")
					}
				case "field":
					if !panels[0].Contains(tx.Bounds.Min) || tx.Style.Color != rgb(p.theme.Accent) {
						t.Fatal("lost link")
					}
				case "File":
					if tx.Bounds.Min.Y < panels[1].Max.Y {
						t.Fatal("following list inside quote")
					}
				default:
					continue
				}
				seen[tx.Text] = true
			}
			if len(seen) != 4 {
				t.Fatalf("missing quote content: %v", seen)
			}
			var wraps int
			for _, row := range p.lines {
				if row.quoteLine == 5 && row.src == 7 && len(row.pieces) > 0 {
					wraps++
					if row.pieces[0].pad != 0 || strings.HasPrefix(row.pieces[0].text, " ") {
						t.Fatal("continuation misaligned")
					}
				}
			}
			if width == 310 && wraps < 2 {
				t.Fatal("fixture did not wrap")
			}
			start := strings.Index(string(src), "We label")
			b.Modal.Drag(b, start, start+2)
			p.openLine = 7
			c = drawPage(p, width, 1200)
			var selected bool
			for _, r := range c.Rects {
				if r.Color == rgba(p.theme.Selection) && r.Bounds.Min.X >= panels[0].Min.X+quotePad {
					selected = true
				}
			}
			if !selected {
				t.Fatal("selection missing from inset quote")
			}
		}
	}
}

// Inspect the space in the replayed desktop scene, including its highlight.
func TestMarkedBoldWordSpacing(t *testing.T) {
	const src = "- [**Label (first word):** more text]{.mark}"
	const label = "Label (first word):"
	for _, zoom := range []float32{1, 1.5} {
		for _, wrapped := range []bool{false, true} {
			t.Run(fmt.Sprintf("zoom=%g/wrapped=%t", zoom, wrapped), func(t *testing.T) {
				p := NewPage()
				p.SetTheme(p.theme.Scale(zoom))
				buf := edit.New(src)
				p.UseBuffer(buf)
				p.SetBlocks(doc.Blocks([]byte(src)))
				width := 600
				if wrapped {
					width = 32 + int(150*zoom)
				}
				const height = 160
				p.SetBounds(geometry.NewRect(0, 0, float32(width), height))
				sc := scene.NewScene()
				canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, width, height)
				defer closeRecorder()
				p.Draw(nil, canvas)
				if (len(p.lines) > 1) != wrapped || len(p.lines) == 0 {
					t.Fatalf("unexpected line count %d", len(p.lines))
				}

				line := p.lines[0]
				x := p.gutterWidth() + p.pieceWidth(line.pieces[0]) // bullet
				const displayScale = 2
				positions := canvas.(widget.TextCaretPositioner)
				offsets := positions.CaretOffsets("Label (first ", p.theme.Body, true)
				start := int((x + offsets[len(offsets)-2]) * displayScale)
				end := int((x + offsets[len(offsets)-1]) * displayScale)
				if end-start < 2 {
					t.Fatalf("space only %d pixels wide", end-start)
				}
				dc := gg.NewContext(width, height, gg.WithDeviceScale(displayScale))
				defer dc.Close()
				if err := scene.NewGPUSceneRenderer(dc).RenderScene(sc); err != nil {
					t.Fatal(err)
				}
				img := dc.Image()
				top := int(line.before * displayScale)
				background := img.At(int(x*displayScale), top)
				if _, _, _, alpha := background.RGBA(); alpha == 0 {
					t.Fatal("missing label highlight")
				}
				// Ignore one edge pixel for glyph overhang and rounding.
				for px := start + 1; px < end; px++ {
					for py := top; py < top+int(p.rowHeight(line)*displayScale); py++ {
						if img.At(px, py) != background {
							t.Fatalf("space lost ink separation or highlight at (%d,%d)", px, py)
						}
					}
				}
				var bold strings.Builder
				var prose string
				for _, row := range p.lines {
					for _, pc := range row.pieces {
						if pc.bold && pc.marked {
							bold.WriteString(pc.text)
						} else if pc.marked {
							prose += pc.text
						}
					}
				}
				if bold.String() != label {
					t.Fatalf("bold highlighted label %q", bold.String())
				}
				if strings.TrimSpace(prose) != "more text" || buf.Text() != src || buf.Dirty() {
					t.Fatalf("regular highlighted prose %q, raw draft %q", prose, buf.Text())
				}
			})
		}
	}
}

func TestFormattedAssessmentUsesShapedAdvance(t *testing.T) {
	const src = "A completed design assessment establishes what the policy says."
	for _, scale := range []float32{0.5, 0.75, 1, 1.25, 1.5, 2} {
		p := NewPage()
		p.SetTheme(p.theme.Scale(scale))
		p.SetBlocks(doc.Blocks([]byte(src)))
		p.SetBounds(geometry.NewRect(0, 0, 900, 100))
		sc := scene.NewScene()
		canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, 900, 100)
		p.Draw(nil, canvas)
		pos := canvas.(widget.TextCaretPositioner)
		for _, pc := range p.lines[0].pieces {
			offsets := pos.CaretOffsets(pc.text, pc.size, pc.bold)
			want := offsets[len(offsets)-1]
			if got := p.pieceWidth(pc); got != want {
				t.Errorf("scale %v: %q advances %v, drawn advance %v", scale, pc.text, got, want)
			}
		}
		closeRecorder()
	}
}

func TestReadingLinksUnderlinedAcrossThemes(t *testing.T) {
	src := []byte("A [passage](p.md).\n\n> A [quotation](q.md).\n\n| Entry |\n| --- |\n| A [cell](t.md) |\n")
	for _, preset := range []theme.ReadingPreset{theme.Configured, theme.Paper, theme.Graphite, theme.HighContrast} {
		p := NewPage()
		p.SetTheme(preset.Apply(p.theme))
		p.SetBlocks(doc.Blocks(src))
		c := drawPage(p, 600, 400)
		for _, word := range []string{"passage", "quotation", "cell"} {
			matched := false
			for _, tx := range c.StyledTexts {
				if tx.Text != word {
					continue
				}
				for _, l := range c.Lines {
					if l.Color == rgb(p.theme.Accent) && l.From.X == tx.Bounds.Min.X && l.To.X == tx.Bounds.Max.X-1 && l.From.Y == l.To.Y && l.To.Y > tx.Bounds.Center().Y && l.To.Y < tx.Bounds.Max.Y {
						matched = true
					}
				}
			}
			if !matched {
				t.Errorf("%s: no underline under %s", preset, word)
			}
		}
	}
}

func TestFormattedProseHTMLBreaks(t *testing.T) {
	src := "First<br><br>Second<br>Third\n\n<BR />\n**After** and `<br>`"
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte(src)))
	c := drawPage(p, 640, 600)
	first, second, third := glyphY(c, "First"), glyphY(c, "Second"), glyphY(c, "Third")
	if first < 0 || third <= second || second-first < 1.9*(third-second) || glyphY(c, "After") <= third || glyphY(c, "<br>") < 0 {
		t.Fatalf("painted breaks %v", glyphs(c))
	}
}
