package theme

// ReadingPreset changes the colours of the document pane while preserving
// the writer's configured type and zoom. The zero value uses the workspace theme.
type ReadingPreset string

const (
	Configured   ReadingPreset = ""
	Paper        ReadingPreset = "Paper"
	HighContrast ReadingPreset = "High Contrast"
)

func (preset ReadingPreset) Apply(t Theme) Theme {
	switch preset {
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
