package ui

import (
	"math"
	"testing"

	"github.com/gogpu/gg/scene"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
)

func TestEditorCaretUsesTheSettledCell(t *testing.T) {
	const src = "abcdefghijklmnopqrstuvwxyz"
	ed := NewEditor(nil, nil)
	ed.SetFile("note.md")
	ed.SetBuffer(src)
	ed.SetFocused(true)
	ed.buf.Place(0, 10)
	ed.SetBounds(geometry.NewRect(0, 0, 800, 80))
	sc := scene.NewScene()
	canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, 800, 80)
	defer closeRecorder()
	ed.Draw(nil, canvas)

	var step float32
	var found bool
	dec := scene.NewDecoder(sc.Encoding())
	for dec.Next() {
		if dec.Tag() != scene.TagText {
			continue
		}
		_, glyphs, line, _ := dec.Text()
		if line != src || len(glyphs) < 11 {
			continue
		}
		found = true
		step = glyphs[1].X - glyphs[0].X
		for i := range glyphs {
			want := float32(i) * ed.charW()
			if math.Abs(float64(glyphs[i].X-want)) > 0.05 {
				t.Fatalf("glyph %d at %.3f, cell %d is %.3f", i, glyphs[i].X, i, want)
			}
		}
	}
	if !found || math.Abs(float64(step-ed.charW())) > 0.05 {
		t.Fatalf("cell %.3f, painted step %.3f, found %v", ed.charW(), step, found)
	}
}

func TestFormattedCaretReadsTheShapedRun(t *testing.T) {
	const src = "AV Wave"
	p := NewPage()
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	p.SetBounds(geometry.NewRect(0, 0, 600, 80))
	sc := scene.NewScene()
	canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, 600, 80)
	defer closeRecorder()
	p.Draw(nil, canvas)
	if len(p.lines) == 0 || len(p.lines[0].pieces) == 0 {
		t.Fatal("no prose")
	}
	pc := p.lines[0].pieces[0]
	for pc.text == "" && len(p.lines[0].pieces) > 1 {
		pc = p.lines[0].pieces[1]
	}
	marks := p.boundaries(pc.text, pc.size, pc.bold, pc.family)
	if len(marks) < 2 {
		t.Fatal("no caret boundaries")
	}
	if got := p.prefixWidth(p.lines[0], 1); math.Abs(float64(got-pc.leftInset-marks[1])) > 0.01 {
		t.Fatalf("caret before the second rune at %.3f, shaped boundary %.3f", got, marks[1])
	}
	if got := p.pieceWidth(pc); math.Abs(float64(got-pc.leftInset-pc.rightInset-marks[len(marks)-1])) > 0.05 {
		t.Fatalf("piece width %.3f, shaped end %.3f", got, marks[len(marks)-1])
	}
}
