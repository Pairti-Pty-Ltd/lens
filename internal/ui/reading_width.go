package ui

import (
	"pairti-lense/internal/doc"
	"pairti-lense/internal/theme"
)

func (p *Page) SetReadingWidth(width theme.ReadingWidth) {
	if p.readingWidth == width {
		return
	}
	if len(p.lines) > 0 && p.anchor.Line == 0 {
		p.anchor = p.Passage()
	}
	p.readingWidth = width
	p.MarkNeedsLayout()
	p.SetNeedsRedraw(true)
}

func (p *Page) proseWidth(available float32) float32 {
	if p.path != "" && !doc.IsMarkdown(p.path) {
		return available
	}
	// Approximate an average prose character as half the current body em.
	switch p.readingWidth {
	case theme.StandardWidth:
		return min(available, p.theme.Body*0.5*75)
	case theme.WideWidth:
		return min(available, p.theme.Body*0.5*95)
	default:
		return available
	}
}
