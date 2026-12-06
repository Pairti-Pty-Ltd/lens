package ui

import (
	"fmt"
	"math"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/gg/scene"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/render"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
)

func TestInlineCodeZoomAdvance(t *testing.T) {
	const filename = "~/src/test-data/harness/samples/overnight-v0.3.0.json"
	for _, zoom := range []float32{.5, .75, 1} {
		for _, dpi := range []float64{1, 2} {
			for _, recorded := range []bool{false, true} {
				t.Run(fmt.Sprintf("%g@%gx/recorded=%t", zoom, dpi, recorded), func(t *testing.T) {
					const width, height = 800, 60
					p := NewPage()
					p.SetTheme(p.theme.Scale(zoom))
					p.SetBlocks(doc.Blocks([]byte("Read `" + filename + "`, rendered.")))
					p.SetBounds(geometry.NewRect(0, 0, width, height))
					dc := gg.NewContext(width, height, gg.WithDeviceScale(dpi))
					defer dc.Close()
					canvas := render.NewCanvas(dc, width, height)
					sc := scene.NewScene()
					if recorded {
						var closeRecorder func()
						canvas, closeRecorder = widget.GetSceneRecorderFactory()(sc, width, height)
						defer closeRecorder()
						canvas.(widget.DeviceScaler).SetDeviceScale(float32(dpi))
					}
					p.Draw(nil, canvas)
					if recorded {
						if err := scene.NewGPUSceneRenderer(dc).RenderScene(sc); err != nil {
							t.Fatal(err)
						}
					}
					// The right-hand padding of the code chip must separate the last
					// glyph of the filename from the comma in the following prose run.
					x := p.gutterWidth()
					line := p.lines[0]
					for _, pc := range line.pieces {
						x += p.pieceWidth(pc)
						if !pc.code {
							continue
						}
						img := dc.Image()
						left := int(math.Ceil(float64(x-pc.rightInset+1) * dpi))
						right := int(math.Floor(float64(x) * dpi))
						for px := left; px < right; px++ {
							for py := int(math.Ceil(float64(line.before+3) * dpi)); py < int(float64(line.before+pc.size+3)*dpi); py++ {
								red, _, _, _ := img.At(px, py).RGBA()
								if red > 0x5000 {
									t.Fatalf("code ink crosses its right padding at (%d,%d)", px, py)
								}
							}
						}
						// Also catch over-reservation: the last glyph should end near the pad.
						lastInk := -1
						for px := int(float64(x)*dpi) - 1; px >= int(float64(p.gutterWidth())*dpi) && lastInk < 0; px-- {
							for py := int(float64(line.before) * dpi); py < int(float64(line.bottom)*dpi); py++ {
								red, _, _, _ := img.At(px, py).RGBA()
								if red > 0x5000 {
									lastInk = px
									break
								}
							}
						}
						gap := float64(x-pc.rightInset) - float64(lastInk+1)/dpi
						if gap > 3 || gap < -1.5 {
							t.Fatalf("code ink ends %.1f logical pixels from its reserved advance", gap)
						}
						return
					}
					t.Fatal("missing inline code")
				})
			}
		}
	}
}
