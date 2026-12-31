package ui

import (
	"math"
	"strings"
	"unicode/utf8"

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
	// The run width is the drawn end of the last glyph, which is also the
	// caret boundary after the last rune.
	snap := func(v float64) float64 {
		if c.scale <= 0 {
			return v
		}
		return math.Round(v*c.scale) / c.scale
	}
	var end float64
	for i := range glyphs {
		g := &glyphs[i]
		g.X = snap(g.X)
		end = g.X + g.XAdvance
	}
	r.width = float32(snap(end))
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

// boundary is the caret x, in the run's own coordinates, before rune n.
// n equal to the rune count is the drawn end of the run.
func (r pageGlyphRun) boundary(n int) float32 {
	if n <= 0 {
		return 0
	}
	for _, g := range r.glyphs {
		if g.Cluster >= n {
			return float32(g.X)
		}
	}
	return r.width
}

// boundaries is the caret before each rune, plus one entry past the end.
// A cluster with no glyph of its own, such as the inside of a ligature,
// keeps the position of the previous caret.
func (r pageGlyphRun) boundaries(n int) []float32 {
	out := make([]float32, n+1)
	filled := make([]bool, n+1)
	for _, g := range r.glyphs {
		c := g.Cluster
		if c >= 0 && c <= n && !filled[c] {
			out[c] = float32(g.X)
			filled[c] = true
		}
	}
	out[n] = r.width
	filled[n] = true
	var last float32
	for i := 0; i <= n; i++ {
		if !filled[i] {
			out[i] = last
			continue
		}
		last = out[i]
	}
	return out
}

// drawSettledGrid paints s on a cell grid. Glyph i is placed at
// (first+cluster)*cellW from the row origin, which is the same multiply the
// caret uses. scratch is reused across runs in one frame. A canvas that
// cannot draw shaped glyphs returns false so the caller can use its own path.
func drawSettledGrid(cache *pageTextCache, scratch *[]text.ShapedGlyph, canvas widget.Canvas, s string, row geometry.Rect, col widget.Color, cellW float32, first int, face pageFace) bool {
	if cache == nil || s == "" || cellW <= 0 || face.size <= 0 {
		return false
	}
	switch canvas.(type) {
	case directPageCanvas, recordedPageCanvas:
	default:
		return false
	}
	run := cache.run(s, face)
	if len(run.glyphs) == 0 || run.face == nil {
		return false
	}
	glyphs := append((*scratch)[:0], run.glyphs...)
	*scratch = glyphs
	step := float64(cellW)
	for i := range glyphs {
		glyphs[i].X = float64(first+glyphs[i].Cluster) * step
	}
	n := utf8.RuneCountInString(s)
	origin := float32(math.Round(float64(row.Min.X)))
	placed := pageGlyphRun{face: run.face, glyphs: glyphs, width: float32(first+n) * cellW}
	placed.draw(canvas, s, geometry.NewRect(origin, row.Min.Y, placed.width+1, row.Height()), col)
	return true
}
