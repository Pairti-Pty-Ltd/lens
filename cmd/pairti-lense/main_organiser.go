package main

import (
	"os"
	"path/filepath"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/project"
	"pairti-lense/internal/ui"
)

// organiserColumn puts the organiser to the left of the reading. It is shown
// while a report is the reading, so with the file tree closed it is the left
// column, and the contents panel on the right does not move.
func (s *shell) organiserColumn(reading widget.Widget) widget.Widget {
	s.organiser = ui.NewOrganiser()
	s.organiser.SetTheme(s.workspaceTheme())
	s.organiser.OnPick(s.showReportNote)
	s.organiser.OnMove(func(from, to int) {
		if s.book.MoveTo(s.book.Open, from, to) {
			s.reportChanged(s.book.Open)
		}
	})
	s.organiser.OnStep(func(i, dir int) {
		if rep, ok := s.book.Current(); ok && i >= 0 && i < len(rep.Files) {
			s.book.Move(rep.ID, rep.Files[i], dir)
			s.reportChanged(rep.ID)
		}
	})
	s.organiser.OnRemove(func(i int) {
		if rep, ok := s.book.Current(); ok && i >= 0 && i < len(rep.Files) {
			s.book.RemoveFile(rep.ID, rep.Files[i])
			s.reportChanged(rep.ID)
		}
	})
	s.organiser.OnSwitch(s.openReport)
	s.organiser.OnMenu(s.showTreeMenu)
	s.orgSplit = ui.NewSplit(s.organiser, reading, 260)
	s.orgSplit.SetTheme(s.workspaceTheme())
	s.orgSplit.SetShown(false)
	return s.orgSplit
}

// organiserShown reports whether a report tab is the active tab. Its
// reading is the joined report; viewing is set only while it has focus.
func (s *shell) organiserShown() bool {
	return s.remote == nil && s.viewing != "" && s.bookReport(s.viewing) != nil
}

// syncOrganiser shows the organiser while a report is the reading and fills
// its rows from the saved book.
func (s *shell) syncOrganiser() {
	if s.organiser == nil {
		return
	}
	shown := s.organiserShown()
	if s.orgSplit != nil {
		s.orgSplit.SetShown(shown)
	}
	if !shown {
		return
	}
	rep := s.bookReport(s.viewing)
	var reports []ui.OrganiserReport
	for _, r := range s.book.Reports {
		reports = append(reports, ui.OrganiserReport{ID: r.ID, Name: r.Name})
	}
	s.organiser.Set(rep.ID, rep.Name, filepath.Base(s.reportRoot), reports, s.organiserItems())
	s.organiser.SetTheme(s.workspaceTheme())
}

// organiserItems is one row per note of the open report: the file name only.
func (s *shell) organiserItems() []ui.Item {
	rep, ok := s.book.Current()
	if !ok {
		return nil
	}
	out := make([]ui.Item, 0, len(rep.Files))
	for _, entry := range rep.Files {
		root, rel := project.SplitEntry(entry)
		if root == "" {
			root = s.reportRoot
		}
		path := project.EntryPath(s.reportRoot, entry)
		_, err := os.Stat(path)
		out = append(out, ui.Item{
			Label: ui.OrganiserLabel(filepath.Base(rel)), Path: path, Rel: entry, Note: rep.ID,
			ProjectRoot: root, ProjectName: filepath.Base(root), Missing: err != nil,
		})
	}
	return out
}

// reportEntry is how the open book stores a note: a path relative to the
// owning project, or a foreign project's root and the path within it.
func (s *shell) reportEntry(it ui.Item) string {
	if it.Dir || it.Path == "" || s.reportRoot == "" || virtualRow(it) {
		return ""
	}
	if rel, err := filepath.Rel(s.reportRoot, it.Path); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	root := it.ProjectRoot
	if root == "" {
		root, _, _ = s.placeOf(it.Path)
	}
	if root == "" {
		root = filepath.Dir(it.Path)
	}
	rel, err := filepath.Rel(root, it.Path)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	return project.ForeignEntry(root, rel)
}

// insertNote puts a note from the file tree at index at of the open report.
// The same note is refused a second time.
func (s *shell) insertNote(it ui.Item, at int) bool {
	s.useReports()
	entry := s.reportEntry(it)
	if entry == "" || !s.book.InsertFile(entry, at) {
		return false
	}
	s.reportChanged(s.book.Open)
	return true
}

// dragNote follows a note dragged out of the file tree. Only the organiser
// takes the drop. The reading does not, because it cannot say where the
// note goes in the order.
func (s *shell) dragNote(it ui.Item, at geometry.Point, drop bool) {
	if s.organiser == nil || !s.organiserShown() {
		return
	}
	i, ok := s.organiser.DropIndex(at)
	if !drop {
		if !ok {
			i = -1
		}
		s.organiser.SetDrop(i)
		s.redraw()
		return
	}
	s.organiser.SetDrop(-1)
	if ok {
		s.insertNote(it, i)
	}
	s.redraw()
}

// reportChanged saves the book and, when that report is the reading,
// joins it again and rebuilds the contents. The reading keeps its place.
func (s *shell) reportChanged(id string) {
	if s.viewing == "" || s.viewing != id || s.remote != nil {
		s.saveReports()
		s.refresh()
		return
	}
	var y float32
	scroll := s.paneAt(s.focus).scroll
	if scroll != nil {
		y = scroll.Get()
	}
	s.openReport(id)
	if scroll != nil {
		scroll.Set(y)
	}
}

// showReportNote scrolls the reading to the start of the note in row i.
// It does not open the note's own file.
func (s *shell) showReportNote(i int) {
	if i < 0 || i >= len(s.reportStarts) {
		return
	}
	s.jump(s.reportStarts[i])
	s.redraw()
}
