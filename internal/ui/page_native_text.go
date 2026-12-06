package ui

import (
	"math"
	"strings"

	"github.com/gogpu/gg"
	"github.com/gogpu/gg/scene"
	"github.com/gogpu/gg/text"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// Direct desktop canvases may hint advances at different pixel sizes when
// measuring and rasterizing. Shape once in logical units and submit those
// positions to the same glyph renderer used for recorded desktop scenes.
type directPageCanvas interface {
	widget.Canvas
	Context() *gg.Context
}

type recordedPageCanvas interface {
	widget.Canvas
	Scene() *scene.Scene
	DeviceScale() float32
}

func codeCanvasScale(canvas widget.Canvas) float64 {
	switch c := canvas.(type) {
	case directPageCanvas:
		return c.Context().DeviceScale()
	case recordedPageCanvas:
		return float64(c.DeviceScale())
	default:
		return 0
	}
}

type pageFace struct {
	family       string
	size         float32
	bold, italic bool
}
type pageRunKey struct {
	pageFace
	text string
}
type pageGlyphRun struct {
	face   text.Face
	glyphs []text.ShapedGlyph
	width  float32
}
type pageTextCache struct {
	scale float64
	faces map[pageFace]text.Face
	runs  map[pageRunKey]pageGlyphRun
}

func (c *pageTextCache) run(s string, style pageFace) pageGlyphRun {
	key := pageRunKey{style, s}
	if r, ok := c.runs[key]; ok {
		return r
	}
	face := c.faces[style]
	if face == nil {
		// Resolve custom fonts and fallback faces exactly as DrawStyledText does.
		sc := scene.NewScene()
		canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, 128, 128)
		canvas.(widget.StyledTextDrawer).DrawStyledText("M", geometry.NewRect(0, 0, 128, 128), widget.TextStyle{FontFamily: style.family, FontSize: style.size, Bold: style.bold, Italic: style.italic})
		closeRecorder()
		for _, source := range sc.FontRegistry() {
			face = source.Face(float64(style.size))
			break
		}
		if face == nil {
			return pageGlyphRun{}
		}
		if c.faces == nil {
			c.faces = make(map[pageFace]text.Face)
		}
		c.faces[style] = face
	}
	glyphs := text.Shape(s, face)
	r := pageGlyphRun{face: face, glyphs: glyphs}
	// Snap absolute origins, not individual advances: per-cell rounding
	// accumulates over a long filename on the GPU's hinted glyph grid.
	var width float64
	for i := range glyphs {
		g := &glyphs[i]
		g.X = math.Round(g.X*c.scale) / c.scale
		width += g.XAdvance
	}
	r.width = float32(math.Round(width*c.scale) / c.scale)
	if len(s) <= 256 {
		if len(c.runs) >= 2048 || c.runs == nil {
			c.runs = make(map[pageRunKey]pageGlyphRun)
		}
		key.text = strings.Clone(s)
		c.runs[key] = r
	}
	return r
}

func (r pageGlyphRun) draw(canvas widget.Canvas, s string, rect geometry.Rect, col widget.Color) {
	rect = rect.Translate(canvas.TransformOffset())
	if len(r.glyphs) == 0 || !canvas.ClipBounds().Intersects(rect) {
		return
	}
	metrics := r.face.Metrics()
	y := math.Round(float64(rect.Center().Y) + (metrics.Ascent-metrics.Descent)/2)
	x := math.Round(float64(rect.Min.X))
	switch c := canvas.(type) {
	case directPageCanvas:
		dc := c.Context()
		dc.SetRGBA(float64(col.R), float64(col.G), float64(col.B), float64(col.A))
		dc.DrawShapedGlyphs(r.glyphs, r.face, x, y)
	case recordedPageCanvas:
		brush := scene.SolidBrush(gg.RGBA{R: float64(col.R), G: float64(col.G), B: float64(col.B), A: float64(col.A)})
		_ = c.Scene().DrawGlyphs(s, r.glyphs, r.face, float32(x), float32(y), brush)
	}
}
