package ui

import (
	"math"
	"path/filepath"
	"strings"

	"github.com/gogpu/ui/event"
	"testing"

	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/uitest"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/theme"
)

func TestReadingWidthGeometryAndHit(t *testing.T) {
	src := "# Title\n\n" + strings.Repeat("a passage ", 100) + "\n\n| A | B |\n|---|---|\n| " + strings.Repeat("wide cell ", 40) + " | value |\n"
	p := NewPage()
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	for _, tc := range []struct {
		preset     theme.ReadingWidth
		pane, want float32
	}{
		{theme.FullWidth, 1200, 1184}, {theme.StandardWidth, 1200, 600}, {theme.WideWidth, 1200, 760}, {theme.StandardWidth, 420, 404},
	} {
		p.SetReadingWidth(tc.preset)
		uitest.LayoutWidget(p, tc.pane, 2000)
		p.SetBounds(geometry.NewRect(0, 0, tc.pane, 2000))
		uitest.DrawWidget(p)
		row := p.lines[0]
		if got := tc.pane - p.gutterWidth() - 2*row.inset; got != tc.want {
			t.Fatalf("%s prose width %v, want %v", tc.preset, got, tc.want)
		}
		x := row.inset + p.gutterWidth()
		line, col := p.pointSource(geometry.Pt(x+1, row.before+2))
		if line != 1 || col != 2 {
			t.Fatalf("%s click at start of heading = %d:%d", tc.preset, line, col)
		}
		for _, table := range p.lines {
			if len(table.cols) == 0 {
				continue
			}
			var width float32
			for _, col := range table.cols {
				width += col
			}
			if table.inset != row.inset || math.Abs(float64(width-tc.want)) > 0.01 {
				t.Fatalf("%s table inset %v width %v", tc.preset, table.inset, width)
			}
		}
	}
}

func TestReadingWidthKeepsWrappedPassage(t *testing.T) {
	src := "# First\n\n" + strings.Repeat("the next word ", 900)
	p := NewPage()
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	offset := state.NewSignal(float32(0))
	sv := scrollview.New(ScrollInset(p), scrollview.DirectionOpt(scrollview.Vertical), scrollview.ScrollYSignal(offset))
	p.OnScroll(offset.Set)
	layout := func() { uitest.LayoutWidget(sv, 1400, 400); uitest.DrawWidget(sv) }
	layout()
	offset.Set(470)
	anchor := p.Passage()
	if anchor.Line != 3 || anchor.Col <= 0 {
		t.Fatalf("scrolled passage %+v", anchor)
	}
	p.SetReadingWidth(theme.StandardWidth)
	layout()
	if top := p.passageY(anchor) - offset.Get(); top < anchor.Offset-0.01 || top > anchor.Offset+0.01 {
		t.Fatalf("passage on screen moved from %v to %v", anchor.Offset, top)
	}
}

func TestReadingWidthQuoteAndCellOffsets(t *testing.T) {
	src := "> Quoted text with a `label`\n> on another line.\n\n| Name | Meaning |\n| --- | --- |\n| α | **éclair** |"
	for _, preset := range []theme.ReadingWidth{theme.FullWidth, theme.StandardWidth, theme.WideWidth} {
		p := NewPage()
		p.UseBuffer(edit.New(src))
		p.SetBlocks(doc.Blocks([]byte(src)))
		p.SetReadingWidth(preset)
		c := drawPage(p, 1400, 800)
		x := p.lines[0].inset + p.gutterWidth()
		var fill, rule bool
		for _, r := range c.Rects {
			if r.Color == mixHex(p.theme.Canvas, p.theme.Ink, 0.07) {
				fill = r.Bounds.Min.X == x && r.Bounds.Max.X == 1400-p.lines[0].inset
			}
		}
		for _, l := range c.Lines {
			if l.From.X == x+1 && l.To.X == x+1 {
				rule = true
			}
		}
		if !fill || !rule {
			t.Fatalf("%v quote fill %v rule %v", preset, fill, rule)
		}
		box := glyphBox(c, "éclair")
		if !p.openAt(nil, geometry.Pt(box.Min.X+1, box.Min.Y+1)) || p.buf.CaretLine() != 5 || p.buf.CaretCol() != 8 {
			t.Fatalf("%v cell click %d:%d", preset, p.buf.CaretLine(), p.buf.CaretCol())
		}
		c = drawPage(p, 1400, 800)
		if glyphBox(c, "**éclair**").Min.X < 0 || glyphBox(c, "α").Min.X < 0 {
			t.Fatalf("%v active cell", preset)
		}
	}
}

func TestReadingWidthDecorationsInOffsetPane(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "sample.png"), 32, 16)
	src := "---\ntitle: Example\n---\n\n# Heading\n\n---\n\n> [Link](target.md)\n\n![sample](sample.png)"
	for _, preset := range []theme.ReadingWidth{theme.FullWidth, theme.StandardWidth, theme.WideWidth} {
		p := NewPage()
		p.SetSource(dir, doc.Blocks([]byte(src)))
		p.UseBuffer(edit.New(src))
		p.SetReadingWidth(preset)
		p.SetLineNumbers(true)
		uitest.LayoutWidget(p, 1200, 900)
		p.SetBounds(geometry.NewRect(190, -15, 1200, 900))
		c := uitest.DrawWidget(p)
		left := p.Bounds().Min.X + p.gutterWidth() + p.lines[0].inset
		label := glyphBox(c, "Document details")
		press := func(x float32) {
			p.Event(nil, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Position: geometry.Pt(x, label.Min.Y+4)})
		}
		press(left - 1)
		if p.frontExpanded {
			t.Fatalf("%v disclosure opened outside column", preset)
		}
		press(label.Min.X + 1)
		if !p.frontExpanded {
			t.Fatalf("%v disclosure hit missed", preset)
		}
		p.openLine = 0
		p.lines = p.layoutBlocks(1200 - p.gutterWidth())
		c = uitest.DrawWidget(p)
		if len(c.Images) != 1 || c.Images[0].At.X != left || glyphBox(c, "title:").Min.X != left+12 || glyphBox(c, "Heading").Min.X != left {
			t.Fatalf("%v image, card or heading misplaced", preset)
		}
		link := glyphBox(c, "Link")
		if len(p.hits) != 1 || !p.hits[0].rect.Contains(link.Min) || link.Min.X != left+quotePad {
			t.Fatalf("%v quote link hit misplaced", preset)
		}
		hasRule := false
		for _, l := range c.Lines {
			if l.From.X == left && l.To.X == p.Bounds().Max.X-p.lines[0].inset {
				hasRule = true
			}
		}
		if !hasRule {
			t.Fatalf("%v missing horizontal rule", preset)
		}
	}
}

func TestReadingWidthEmptyTableHeader(t *testing.T) {
	src := "## Process\n\n| | |\n|---|---|\n| Was | A short entry |\n| Why | " + strings.Repeat("longer explanation ", 30) + " |"
	p := NewPage()
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	p.SetReadingWidth(theme.StandardWidth)
	c := drawPage(p, 1400, 1300)
	if len(c.StrokeRoundRects) != 1 || len(c.RoundRects) != 1 {
		t.Fatalf("headerless table drew %d backgrounds", len(c.RoundRects))
	}
	found := false
	for _, ln := range p.lines {
		if ln.tableH > 0 {
			found = ln.headerless && ln.src == 5
		}
	}
	if !found {
		t.Fatal("first visible row must map to the first Markdown body row")
	}
	p.Reopen(3)
	drawPage(p, 1400, 1300)
	if p.LineTop(3) >= p.LineTop(5) {
		t.Fatal("empty header inaccessible when editing")
	}
}
