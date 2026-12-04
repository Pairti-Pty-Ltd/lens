package theme

import (
	"math"
	"testing"
)

func luminance(rgb uint32) float64 {
	channel := func(v uint32) float64 {
		s := float64(v&255) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(rgb>>16) + 0.7152*channel(rgb>>8) + 0.0722*channel(rgb)
}

func TestReadingPresetContrast(t *testing.T) {
	for _, preset := range []ReadingPreset{Graphite, Paper, HighContrast} {
		th := preset.Apply(Pairti())
		minimum := 4.5
		if preset == HighContrast {
			minimum = 7
		}
		for _, fg := range []uint32{th.Ink, th.Muted, th.Accent, th.String, th.Number} {
			for _, bg := range []uint32{th.Canvas, th.Surface, th.CodeFill} {
				a, b := luminance(fg), luminance(bg)
				if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < minimum {
					t.Errorf("%s #%06x on #%06x = %.3f, want >= %.1f", preset, fg, bg, ratio, minimum)
				}
			}
		}
	}
}
