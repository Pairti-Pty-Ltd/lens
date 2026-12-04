package theme

// ReadingPreset changes the document and workspace colours while preserving
// the writer's configured type and zoom. The zero value uses the workspace theme.
type ReadingPreset string

const (
	Configured   ReadingPreset = ""
	Graphite     ReadingPreset = "Graphite"
	Paper        ReadingPreset = "Paper"
	HighContrast ReadingPreset = "High Contrast"
)

func ParseReadingPreset(label string) ReadingPreset {
	switch preset := ReadingPreset(label); preset {
	case Graphite, Paper, HighContrast:
		return preset
	default:
		return Configured
	}
}

func (preset ReadingPreset) Apply(t Theme) Theme {
	switch preset {
	case Graphite:
		t.Canvas, t.Surface, t.CodeFill = 0x242427, 0x2c2c30, 0x313136
		t.Ink, t.Muted, t.Rule = 0xe5e3e7, 0xb4b1ba, 0x66636c
		t.Accent, t.String, t.Number = 0xc0acfa, 0xa2d4b4, 0xe3c193
		t.Selection = 0xa98be34d
	case Paper:
		t.Canvas, t.Surface, t.CodeFill = 0xfffaf0, 0xf3eddf, 0xf0eadf
		t.Ink, t.Muted, t.Rule = 0x261f19, 0x50493f, 0x847b6d
		t.Accent, t.String, t.Number = 0x074874, 0x165030, 0x674000
		t.Selection = 0x507db845
	case HighContrast:
		t.Canvas, t.Surface, t.CodeFill = 0, 0x0b0b0b, 0x101010
		t.Ink, t.Muted, t.Rule = 0xffffff, 0xe5e5e5, 0x999999
		t.Accent, t.String, t.Number = 0x84dfff, 0xb4ffbf, 0xffdf89
		t.Selection = 0x5479c275
	}
	return t
}

// Light reports whether native chrome should use a light appearance.
func (t Theme) Light() bool {
	c := t.Canvas
	return 299*((c>>16)&255)+587*((c>>8)&255)+114*(c&255) >= 128000
}
