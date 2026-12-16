package main

import (
	"path"
	"sort"
	"strings"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/index"
	"pairti-lense/internal/ui"
)

// webRoot is the browser workspace's one project: the library served by
// lens-library, or the imported notes.
const webRoot = "/Library"

// Browser reads complete after the input event returns. Re-enter the normal
// tab-opening path so the current tab's dirty state is checked at completion.
type browserFiles struct {
	mentions  map[string][]index.Mention
	history   *libraryHistory
	formats   []ui.ExportFormat
	export    func(reportID, name, output string)
	load      func(ui.Item, func(ui.Item))
	save      func(string, *edit.Buffer)
	list      func()
	reports   remoteBook
	readyPath string
	data      []byte
	request   uint64
}

func (s *shell) awaitDocument(it ui.Item, open func(ui.Item)) bool {
	r := s.remote
	if r == nil || it.Path == r.readyPath {
		return false
	}
	r.request++
	if s.indexOf(it.Path) >= 0 {
		return false
	}
	r.load(it, open)
	return true
}

func (s *shell) readDocument(path string) ([]byte, error) {
	if s.remote != nil && s.remote.readyPath == path {
		return s.remote.data, nil
	}
	return doc.Read(path)
}

// populateBrowserTree lists the library's tracked files as the Files tree.
func (s *shell) populateBrowserTree(names []string) {
	s.cache = map[string][]doc.DirEntry{webRoot: nil}
	view := s.lib.View(webRoot)
	seen := map[string]bool{}
	for _, name := range names {
		parent := webRoot
		parts := strings.Split(name, "/")
		for i, part := range parts {
			if !view.ShowDot && strings.HasPrefix(part, ".") {
				break
			}
			full := path.Join(parent, part)
			dir := i < len(parts)-1
			if !seen[full] {
				seen[full] = true
				s.cache[parent] = append(s.cache[parent], doc.DirEntry{Name: part, Title: part, Rel: strings.TrimPrefix(full, webRoot+"/"), Abs: full, IsDir: dir})
			}
			parent = full
		}
	}
	for _, entries := range s.cache {
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].IsDir != entries[j].IsDir {
				return entries[i].IsDir
			}
			return entries[i].Name < entries[j].Name
		})
	}
	s.refresh()
	s.redraw()
}
