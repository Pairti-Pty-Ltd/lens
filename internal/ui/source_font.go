package ui

import (
	"math"
	"sync"

	"github.com/gogpu/gg/scene"
	"github.com/gogpu/gg/text"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/plugin"
	"github.com/gogpu/ui/widget"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
)

// Load the four actual fixed-pitch faces. The toolkit asset loader registers
// each resource at regular weight, so address each face by its own family name.
var loadSourceFont = sync.OnceValues(func() (float32, error) {
	ctx := plugin.NewDefaultPluginContext()
	fonts := map[string][]byte{
		"Go Mono":             gomono.TTF,
		"Go Mono Bold":        gomonobold.TTF,
		"Go Mono Italic":      gomonoitalic.TTF,
		"Go Mono Bold Italic": gomonobolditalic.TTF,
	}
	for name, data := range fonts {
		if err := ctx.Assets.LoadFont(name, data); err != nil {
			return 0.6, err
		}
	}
	src, err := text.NewFontSource(gomono.TTF)
	if err != nil {
		return 0.6, err
	}
	return float32(advanceOf(src.Face(100), "M") / 100), nil
})

// settleGrid chooses the source face once, then takes the cell width from the
// shaped "M" that drawing will use. A later zoom measures again. The caret
// and the glyphs both use that width; wrap rows are rebuilt from it.
func (e *Editor) settleGrid(canvas widget.Canvas) {
	size := e.theme.Code
	if size < 1 {
		size = 14
	}
	if e.checkFace {
		family, width := measuredSourceFont(canvas, e.theme.RawFont, size)
		e.checkFace = false
		if family != "" || width > 0 {
			e.customFace = family
		}
	}
	scale := codeCanvasScale(canvas)
	if scale <= 0 {
		return
	}
	if e.shaped != nil && e.shaped.scale == scale && e.shapedSize == size && e.shapedFamily == e.customFace {
		return
	}
	if e.shaped == nil || e.shaped.scale != scale {
		e.shaped = &pageTextCache{scale: scale}
	}
	e.shapedSize = size
	e.shapedFamily = e.customFace
	run := e.shaped.run("M", pageFace{e.sourceFamily(false, false), size, false, false})
	if run.width <= 0 {
		return
	}
	next := run.width / size
	if next == e.cellRatio {
		return
	}
	anchor := e.Passage()
	e.cellRatio = next
	e.cols = -1
	e.restoreRows(anchor, e.visualRows())
	e.clampScroll()
	e.MarkNeedsLayout()
}

// measuredSourceFont returns a verified custom family or the bundled Go Mono,
// together with the rendered advance of one source cell at this size.
func measuredSourceFont(canvas widget.Canvas, custom string, size float32) (string, float32) {
	styled, ok := canvas.(widget.StyledTextDrawer)
	if !ok {
		return "", 0
	}
	base := widget.TextStyle{FontFamily: custom, FontSize: size}
	width := styled.MeasureStyledText("MMMMMMMM", base)
	if custom == "" || width <= 0 || !fixedPitch(styled, base, width) {
		custom = ""
		base.FontFamily = sourceFamily("", false, false)
		width = styled.MeasureStyledText("MMMMMMMM", base)
	}
	// SceneCanvas measures hinted glyphs but paints shaped runs. Sample two
	// painted cells once per face/size, including for registered custom faces.
	if recorder, ok := canvas.(widget.BoundaryRecorder); ok && recorder.IsBoundaryRecording() {
		sc := scene.NewScene()
		probe, closeRecorder := widget.GetSceneRecorderFactory()(sc, 256, 256)
		defer closeRecorder()
		probe.(widget.StyledTextDrawer).DrawStyledText("MM", geometry.NewRect(0, 0, 256, 256), base)
		dec := scene.NewDecoder(sc.Encoding())
		if dec.Next() && dec.Tag() == scene.TagText {
			_, glyphs, _, _ := dec.Text()
			if len(glyphs) == 2 && glyphs[1].X > glyphs[0].X {
				return custom, glyphs[1].X - glyphs[0].X
			}
		}
	}
	return custom, width / 8
}

func fixedPitch(styled widget.StyledTextDrawer, base widget.TextStyle, width float32) bool {
	for _, bold := range []bool{false, true} {
		for _, italic := range []bool{false, true} {
			style := base
			style.Bold, style.Italic = bold, italic
			for _, sample := range []string{"iiiiiiii", "MMMMMMMM"} {
				if math.Abs(float64(styled.MeasureStyledText(sample, style)-width)) > 0.25 {
					return false
				}
			}
		}
	}
	return true
}

func (e *Editor) sourceFamily(bold, italic bool) string {
	return sourceFamily(e.customFace, bold, italic)
}

func sourceFamily(custom string, bold, italic bool) string {
	if custom != "" {
		return custom
	}
	name := "Go Mono"
	if bold {
		name += " Bold"
	}
	if italic {
		name += " Italic"
	}
	return name
}
