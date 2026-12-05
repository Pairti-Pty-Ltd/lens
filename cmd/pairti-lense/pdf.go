package main

import (
	"path/filepath"

	"pairti-lense/internal/ui"
)

func (s *shell) openPDF(it ui.Item) {
	if s.pdf == nil {
		return
	}
	src, closeSource, err := pdfSource(it)
	if err != nil {
		s.fileError(err)
		return
	}
	if s.remote != nil {
		s.remote.request++
	}
	s.pdf.Show(filepath.Base(it.Path), src, func() { closeSource(); s.armFocus = true; s.redraw() }, s.workspaceTheme(), s.promptPDFNote)
	if s.menuContext != nil {
		s.menuContext.RequestFocus(s.pdf)
	}
	s.redraw()
}
