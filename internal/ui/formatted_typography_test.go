package ui

import (
	"testing"

	"github.com/gogpu/gg/scene"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/doc"
)

func TestNestedBulletPaint(t *testing.T) {
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("- Parent\n  - Child\n    - Grandchild\n")))
	c := drawPage(p, 400, 200)
	blue := rgb(p.theme.Accent)
	if len(c.Circles) != 1 || len(c.StrokeCircles) != 1 || c.Circles[0].Color != blue || c.StrokeCircles[0].Color != blue {
		t.Fatal("expected a filled and an outlined accent bullet")
	}
	for _, rect := range c.Rects {
		if rect.Color == blue && rect.Bounds.Min.X > c.StrokeCircles[0].Center.X && c.StrokeCircles[0].Center.X > c.Circles[0].Center.X {
			return
		}
	}
	t.Fatal("third-level accent square missing or incorrectly indented")
}

func TestInlineFilenameSceneAdvance(t *testing.T) {
	const name = "Proforma_for_Reg_Assessment__-_Digital_Health_(November_2026).docx"
	p := NewPage()
	p.SetBlocks(doc.Blocks([]byte("Use `" + name + "` section-for-section.")))
	p.SetBounds(geometry.NewRect(0, 0, 1600, 100))
	sc := scene.NewScene()
	canvas, done := widget.GetSceneRecorderFactory()(sc, 1600, 100)
	defer done()
	p.Draw(nil, canvas)
	d := scene.NewDecoder(sc.Encoding())
	var end float32
	for d.Next() {
		if d.Tag() != scene.TagText {
			continue
		}
		run, glyphs, str, _ := d.Text()
		if str == name {
			cell := glyphs[1].X - glyphs[0].X
			end = run.OriginX + glyphs[len(glyphs)-1].X + cell
		} else if end > 0 && str == " " {
			if gap := run.OriginX - end; gap < inlineInset-1 || gap > inlineInset+1 {
				t.Fatalf("space starts %.1f px after filename, want %.1f", gap, inlineInset)
			}
			return
		}
	}
	t.Fatal("filename or following space missing from desktop scene")
}
