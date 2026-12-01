package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/gogpu/gg/scene"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

func TestRawWrapFitsDesktopScene(t *testing.T) {
	const width, height = 1234, 200
	ed := NewEditor(nil, nil)
	ed.SetFile("notes.md")
	source := strings.Repeat("windmill ", 70)
	ed.SetBuffer(source)
	ed.SetBounds(geometry.NewRect(0, 0, width, height))
	ed.SetFocused(true)
	ed.buf.Place(0, len(source))
	sc := scene.NewScene()
	canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, width, height)
	defer closeRecorder()
	ed.Draw(nil, canvas)

	var painted strings.Builder
	dec := scene.NewDecoder(sc.Encoding())
	for dec.Next() {
		if dec.Tag() != scene.TagText {
			continue
		}
		run, glyphs, line, _ := dec.Text()
		if line == "1" {
			continue // gutter
		}
		painted.WriteString(line)
		last := glyphs[len(glyphs)-1]
		cell := glyphs[1].X - glyphs[0].X
		right := run.OriginX + last.X + cell
		if right > width {
			t.Fatalf("row ends at %.2f, pane ends at %d", right, width)
		}
		if painted.Len() == len(source) {
			row := ed.visualRows()[ed.caretRow()]
			caret := ed.gutterWidth() + float32(ed.buf.CaretCol()-row.col)*ed.charW()
			if math.Abs(float64(right-caret)) > 1 || caret+cell > width {
				t.Fatalf("end caret at %.2f, painted text ends at %.2f", caret, right)
			}
		}
	}
	if painted.String() != source {
		t.Fatal("wrapped rows lost source text")
	}
}
