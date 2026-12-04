package main

import "pairti-lense/internal/theme"

func (s *shell) setReadingWidth(width theme.ReadingWidth) {
	s.readingWidth = width
	for _, id := range s.layoutTree().Leaves() {
		if page := s.paneAt(id).page; page != nil {
			page.SetReadingWidth(width)
		}
	}
	if s.saveReadingWidth != nil {
		if err := s.saveReadingWidth(width.String()); err != nil {
			s.showMessage("Could not save reading width: " + err.Error())
		}
	}
	s.redraw()
}
