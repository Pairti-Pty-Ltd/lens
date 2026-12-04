package theme

// ReadingWidth is a display preference. Its zero value uses the full pane.
type ReadingWidth int

const (
	FullWidth ReadingWidth = iota
	StandardWidth
	WideWidth
)

func (w ReadingWidth) String() string {
	switch w {
	case StandardWidth:
		return "Standard"
	case WideWidth:
		return "Wide"
	default:
		return "Full Width"
	}
}

func ParseReadingWidth(label string) ReadingWidth {
	switch label {
	case StandardWidth.String():
		return StandardWidth
	case WideWidth.String():
		return WideWidth
	default:
		return FullWidth
	}
}
