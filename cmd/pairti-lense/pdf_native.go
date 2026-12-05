//go:build !js

package main

import (
	"os"
	"path/filepath"

	"pairti-lense/internal/pdfreview"
	"pairti-lense/internal/ui"
)

func pdfSource(it ui.Item) (pdfreview.Source, func(), error) {
	root, e := os.OpenRoot(filepath.Dir(it.Path))
	if e != nil {
		return nil, nil, e
	}
	return pdfreview.File{Root: root, Path: filepath.Base(it.Path)}, func() { root.Close() }, nil
}

func (s *shell) promptPDFNote(save func(string)) {
	s.rename.Prompt("PDF comment", "", save)
	if s.menuContext != nil {
		s.menuContext.RequestFocus(s.rename.Field())
	}
}
