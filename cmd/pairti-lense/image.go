package main

import (
	"fmt"
	"os"

	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
)

func (s *shell) activeImage() *ui.ImageView {
	p := s.paneAt(s.focus)
	if p.active < 0 || p.active >= len(s.docs) {
		return nil
	}
	return p.imageViews[s.docs[p.active].path]
}

// imageLine is the footer text for an image pane: the kind and the pixel size.
func (s *shell) imageLine() string {
	if v := s.activeImage(); v != nil {
		if w, h, ok := v.Size(); ok {
			return fmt.Sprintf("Image · %s × %s", comma(w), comma(h))
		}
	}
	return "Image"
}

// imageVersion changes when the file at path is written. It is empty when
// the file cannot be seen.
func imageVersion(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano())
}

// reloadImages reads again each open picture whose file an agent or a
// drawing tool has saved since the pane loaded it.
func (s *shell) reloadImages() {
	for _, id := range s.layoutTree().Leaves() {
		for path, v := range s.paneAt(id).imageViews {
			if now := imageVersion(path); now != "" && now != v.Version {
				v.Version = now
				v.Reload()
			}
		}
	}
}

func (s *shell) loadImage(id int, d openDoc) {
	p := s.paneAt(id)
	if p.imageViews == nil {
		p.imageViews = map[string]*ui.ImageView{}
	}
	v := p.imageViews[d.path]
	if v == nil {
		v = ui.NewImageView(s.redraw)
		p.imageViews[d.path] = v
		v.OnActivate = func() {
			if s.focus != id {
				s.activatePane(id)
			}
		}
		v.OnLoad = func() {
			if s.activeImage() == v && s.line3 != nil {
				s.line3.Set(s.modeLine())
				s.writeFooter()
			}
		}
		v.Version = imageVersion(d.path)
		v.Show(imageLoader(ui.Item{Path: d.path, Rel: d.rel}), s.workspaceTheme())
		v.SetZoom(theme.ZoomScale(s.paneZoom(id)))
	}
	if p.frame != nil {
		p.frame.SetOverlay(v)
	}
}
