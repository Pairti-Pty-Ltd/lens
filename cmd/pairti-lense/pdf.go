package main

import (
	"path/filepath"

	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
)

func (s *shell) activePDF() *ui.PDFReview {
	p := s.paneAt(s.focus)
	if p.active < 0 || p.active >= len(s.docs) {
		return nil
	}
	return p.pdfViews[s.docs[p.active].path]
}

// openViewed opens a PDF or an image in its own tab. Neither has a text buffer.
func (s *shell) openViewed(it ui.Item) {
	if s.remote != nil {
		s.remote.request++
	}
	s.chosen = it.ProjectRoot
	if i := s.indexOf(it.Path); i >= 0 {
		s.show(i)
		return
	}
	s.remember()
	s.docs = append(s.docs, openDoc{path: it.Path, rel: it.Rel, project: it.ProjectName})
	s.paneAt(s.focus).active = len(s.docs) - 1
	s.present(it)
}
func (s *shell) loadPDF(id int, d openDoc) {
	p := s.paneAt(id)
	if p.pdfViews == nil {
		p.pdfViews = map[string]*ui.PDFReview{}
	}
	v := p.pdfViews[d.path]
	if v == nil {
		src, release, err := pdfSource(ui.Item{Path: d.path, Rel: d.rel})
		if err != nil {
			s.fileError(err)
			return
		}
		v = ui.NewPDFReview(s.redraw)
		p.pdfViews[d.path] = v
		v.OnActivate = func() {
			if s.focus != id {
				s.activatePane(id)
			}
		}
		v.OnNavigation = func() {
			if s.activePDF() == v {
				s.fillRail()
			}
		}
		v.Show(filepath.Base(d.path), src, release, s.workspaceTheme(), s.promptPDFNote)
		v.SetZoom(theme.ZoomScale(s.paneZoom(id)))
	}
	if p.frame != nil {
		p.frame.SetOverlay(v)
	}
}
