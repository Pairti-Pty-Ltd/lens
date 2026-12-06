package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/ui"
)

// An external open targets the existing buffer even if Finder supplied a
// different spelling of the path (for example a symlink on macOS).
func (s *shell) externalPath(path string) (string, bool) {
	if s.indexOf(path) >= 0 {
		return path, true
	}
	info, err := os.Stat(path)
	if err == nil {
		for _, d := range s.docs {
			if other, err := os.Stat(d.path); err == nil && os.SameFile(info, other) {
				return d.path, true
			}
		}
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path, false
	}
	best := -1
	for _, p := range s.projects {
		actual, err := filepath.EvalSymlinks(p.Root)
		if err != nil || len(actual) <= best {
			continue
		}
		rel, err := filepath.Rel(actual, real)
		if err == nil && filepath.IsLocal(rel) {
			path = filepath.Join(p.Root, rel)
			best = len(actual)
		}
	}
	return path, false
}

func (s *shell) openExternalHere(path string) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		s.openProjectFolder(path)
		return
	}
	path, _ = s.externalPath(path)
	s.externalFile = path
	root, _, _ := s.placeOf(path)
	if i := s.indexOf(path); i >= 0 && i != s.focusedIndex() {
		for _, id := range s.layoutTree().Leaves() {
			if s.paneAt(id).active == i {
				s.activatePane(id)
				break
			}
		}
	}
	if root != "" {
		if s.filter != "" {
			if s.filterField != nil {
				s.filterField.SetText("")
			}
			s.setFilter("")
		}
		if s.split != nil {
			s.split.SetShown(true)
		}
	}
	if s.reportMode || s.histMode || s.diff != nil {
		s.setSide(ui.SideFiles)
	}
	if i := s.indexOf(path); i >= 0 {
		s.chosen = root
		s.show(i)
		s.rememberPath(path)
	} else {
		s.openPath(path)
	}
	if s.docPath == path {
		s.showFile(path)
		s.refresh()
		if s.side != nil {
			s.side.RevealSelected(root)
		}
		s.focusDoc()
		s.redraw()
	}
}

// A focused note or newly created folder can be absent from the visible listing.
// Expose only its ancestor chain without changing the project's view settings.
func includeTreePath(entries []doc.DirEntry, dir, root, path string, folder bool) []doc.DirEntry {
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return entries
	}
	name, _, directory := strings.Cut(rel, string(filepath.Separator))
	for _, e := range entries {
		if e.Name == name {
			return entries
		}
	}
	if folder {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			return entries
		}
	}
	abs := filepath.Join(dir, name)
	projectRel, _ := filepath.Rel(root, abs)
	return append(slices.Clip(entries), doc.DirEntry{Name: name, Abs: abs, Rel: projectRel, IsDir: directory || folder})
}
