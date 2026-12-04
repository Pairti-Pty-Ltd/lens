package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/uitest"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
)

func TestCommentDisclosureKeepsSource(t *testing.T) {
	source := "<!--\nPrivate note\n\nAnother line\n-->\n\n# Public title"
	p := NewPage()
	p.UseBuffer(edit.New(source))
	p.SetBlocks(doc.Blocks([]byte(source)))
	p.Reopen(1)
	c := drawPage(p, 720, 460)
	box := glyphBox(c, "Comment")
	if box.Min.X < 0 || hasGlyph(glyphs(c), "Private note") || !hasGlyph(glyphs(c), "Public") {
		t.Fatal("opening the draft did not collapse its comment")
	}
	for _, expanded := range []bool{true, false} {
		if !uitest.SimulateClick(p, box.Min.X+2, box.Min.Y+2) {
			t.Fatal("comment disclosure missed")
		}
		c = drawPage(p, 720, 460)
		if hasGlyph(glyphs(c), "Private note") != expanded || hasGlyph(glyphs(c), "-->") != expanded {
			t.Fatal("incomplete source range")
		}
		if expanded {
			for _, row := range c.StyledTexts {
				if row.Text == "Private note" && (row.Style.Bold || row.Style.FontSize != p.theme.Code) {
					t.Fatal("comment used heading typography")
				}
			}
		}
	}
	if p.buf.Text() != source {
		t.Fatal("toggling comment changed document")
	}
}

func TestViewportPaintStartsInsideTable(t *testing.T) {
	var src strings.Builder
	src.WriteString("| Key | Value |\n|---|---|\n")
	for i := 0; i < 250; i++ {
		fmt.Fprintf(&src, "| key%03d | [link%03d](file-%03d.md) |\n", i, i, i)
	}
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte(src.String())))
	offset := state.NewSignal(float32(0))
	sv := scrollview.New(ScrollInset(p), scrollview.DirectionOpt(scrollview.Vertical), scrollview.ScrollYSignal(offset))
	uitest.LayoutWidget(sv, 720, 260)
	sv.SetBounds(geometry.NewRect(0, 0, 720, 260))
	uitest.DrawWidget(sv)
	offset.Set(p.lines[151].top + 5)
	c := uitest.DrawWidget(sv)
	if len(c.StrokeRoundRects) != 1 || len(p.hits) == 0 || len(p.hits) > 20 {
		t.Fatalf("spanning table borders %d, visible link hits %d", len(c.StrokeRoundRects), len(p.hits))
	}
	if !hasGlyph(glyphs(c), "key150") || hasGlyph(glyphs(c), "key000") || hasGlyph(glyphs(c), "key249") {
		t.Fatal("painted rows outside viewport or missed first visible row")
	}
}
