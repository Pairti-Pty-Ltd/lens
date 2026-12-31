package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/gg/scene"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/plugin"
	"github.com/gogpu/ui/render"
	"github.com/gogpu/ui/widget"
	"golang.org/x/image/font/gofont/gomono"

	"pairti-lense/internal/theme"
)

// GoGPU rounds advances at the current font size. A 100pt measurement
// scaled to 14pt can leave a visible gap after long syntax-highlighted runs.
func TestSourceFontUsesActualGlyphAdvances(t *testing.T) {
	const custom = "Test configured mono"
	if err := plugin.NewDefaultPluginContext().Assets.LoadFont(custom, gomono.TTF); err != nil {
		t.Fatal(err)
	}
	dc := gg.NewContext(650, 80)
	defer dc.Close()
	canvas := render.NewCanvas(dc, 650, 80)
	styled := canvas.(widget.StyledTextDrawer)
	for _, family := range []string{"", custom, "Missing font"} {
		t.Run(family, func(t *testing.T) {
			ed := NewEditor(nil, nil)
			th := theme.Pairti()
			th.RawFont = family
			ed.SetTheme(th)
			ed.SetBounds(geometry.NewRect(0, 0, 650, 80))
			ed.SetBuffer("Its analytics treat the **organisation** as the unit of interest.")
			ed.Draw(nil, canvas)
			if (ed.customFace == custom) != (family == custom) {
				t.Fatalf("configured %q, used %q", family, ed.customFace)
			}
			for _, bold := range []bool{false, true} {
				for _, italic := range []bool{false, true} {
					run := "**organisation**"
					got := styled.MeasureStyledText(run, widget.TextStyle{FontFamily: ed.sourceFamily(bold, italic), FontSize: th.Code, Bold: bold, Italic: italic})
					want := float32(len(run)) * ed.charW()
					if got > want+0.25 || got < want-0.25 {
						t.Fatalf("rendered run width %.2f, editor reserved %.2f", got, want)
					}
				}
			}
		})
	}
}

func TestRawWrappedLinkSceneSpacing(t *testing.T) {
	const src = "I'm experimenting with how far engineering and AI can go together. As I wrote in [Start With Done](/blog/start-with-done.html), you start by writing down what done means."
	ed := NewEditor(nil, nil)
	ed.SetFile("note.md")
	ed.SetBuffer(src)
	ed.SetBounds(geometry.NewRect(0, 0, 830, 100))
	sc := scene.NewScene()
	canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, 830, 100)
	defer closeRecorder()
	ed.Draw(nil, canvas)
	dec := scene.NewDecoder(sc.Encoding())
	var prevEnd, prevY float32
	var rows int
	var drawn strings.Builder
	for dec.Next() {
		if dec.Tag() != scene.TagText {
			continue
		}
		run, glyphs, str, _ := dec.Text()
		if str == "1" {
			continue
		}
		start := run.OriginX
		if len(glyphs) > 0 {
			start += glyphs[0].X
		}
		if run.OriginY != prevY {
			rows++
		} else if math.Abs(float64(start-prevEnd)) > 1 {
			t.Errorf("%q starts at %.2f, preceding run ends at %.2f", str, start, prevEnd)
		}
		if len(glyphs) > 1 {
			// The fixture is ASCII in a fixed-pitch face. Glyph X is the
			// column on the row, so the run origin stays at the row start.
			cell := glyphs[1].X - glyphs[0].X
			prevEnd = run.OriginX + glyphs[len(glyphs)-1].X + cell
		} else {
			prevEnd = start + ed.charW()
		}
		if prevEnd > ed.Bounds().Max.X {
			t.Errorf("%q clipped at %.2f", str, prevEnd)
		}
		drawn.WriteString(str)
		prevY = run.OriginY
	}
	if rows < 2 || drawn.String() != src {
		t.Fatalf("%d rows, painted %q", rows, drawn.String())
	}
}
