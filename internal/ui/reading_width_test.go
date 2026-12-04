package ui

import (
	"strings"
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
		for _, row := range p.lines {
			if len(row.cols) > 0 && row.inset != 0 {
				t.Fatalf("%s wide table inset %v", tc.preset, row.inset)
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
