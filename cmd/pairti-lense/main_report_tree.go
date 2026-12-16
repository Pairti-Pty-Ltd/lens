package main

import (
	"log"
	"slices"
	"strings"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/project"
	"pairti-lense/internal/ui"
)

// Reports live in the Files tree. Each project with reports has a Reports
// folder pinned above its files. The folder and its rows are virtual: their
// paths start with "report:" and no file action, watcher, index or Git
// lookup treats them as files. Choosing a report opens it as a read-only tab
// whose reading is the joined notes, and the organiser shows exactly while
// that tab is the active tab. A session does not keep report tabs: they have
// no path, so the restored window has the notes only.

const reportPrefix = "report:"

func isReportPath(path string) bool { return strings.HasPrefix(path, reportPrefix) }

func reportFolderPath(root string) string { return reportPrefix + root }

func reportRowPath(root, id string) string { return reportPrefix + root + "#" + id }

// virtualRow reports whether a tree row has no file behind it.
func virtualRow(it ui.Item) bool { return it.Report != 0 || isReportPath(it.Path) }

// refuseVirtual stops a file action on a report row, and says why.
func (s *shell) refuseVirtual(it ui.Item) bool {
	if !virtualRow(it) {
		return false
	}
	s.showMessage("A report is a list of notes, not a file on disk.")
	return true
}

func cloneBook(b project.Book) project.Book {
	out := project.Book{Open: b.Open, Reports: make([]project.Report, len(b.Reports))}
	for i, r := range b.Reports {
		r.Files = slices.Clone(r.Files)
		out.Reports[i] = r
	}
	return out
}

// bookOf is one project's reports. The loaded book is live; the others are
// read once and kept until the library is scanned again.
func (s *shell) bookOf(root string) project.Book {
	if root == "" {
		return project.Book{}
	}
	if root == s.reportRoot {
		return s.book
	}
	if b, ok := s.books[root]; ok {
		return b
	}
	b, err := project.LoadBook(root)
	if err != nil {
		log.Printf("reports: %s: %v", root, err)
		b = project.Book{}
	}
	if s.books == nil {
		s.books = map[string]project.Book{}
	}
	s.books[root] = b
	return b
}

// loadReportsAt makes root's book the one that report commands change. The
// Reports menu follows it until another report, note or project is chosen.
func (s *shell) loadReportsAt(root string) {
	if root == "" || !s.projectKnown(root) {
		return
	}
	s.reportPick = root
	if root == s.reportRoot {
		return
	}
	if s.reportRoot != "" {
		if s.books == nil {
			s.books = map[string]project.Book{}
		}
		s.books[s.reportRoot] = cloneBook(s.book)
	}
	book := s.bookOf(root)
	s.reportRoot = root
	s.book = cloneBook(book)
	s.reportOpen = nil
	s.invalidateMenus()
}

// followProject points the Reports menu at the project of the note or tree
// row the writer chose. The browser workspace has one project, so it stays.
func (s *shell) followProject(root string) {
	if root == "" || root == s.reportRoot {
		return
	}
	s.loadReportsAt(root)
}

// reportFolderItems is the Reports folder of one project and, while it is
// open, a row per report and the New report row. A project with no reports
// has no folder. The rows ignore the tree filter, so a search keeps them.
func (s *shell) reportFolderItems(p doc.Project) []ui.Item {
	if p.Root == "" {
		return nil
	}
	book := s.bookOf(p.Root)
	if len(book.Reports) == 0 {
		return nil
	}
	open := !s.reportShut[p.Root]
	out := []ui.Item{{
		Depth: 1, Label: "Reports", Path: reportFolderPath(p.Root),
		ProjectRoot: p.Root, ProjectName: p.Name, Dir: true, Expanded: open, Report: ui.ReportFolder,
	}}
	if !open {
		return out
	}
	for _, r := range book.Reports {
		out = append(out, ui.Item{
			Depth: 2, Label: r.Name, Path: reportRowPath(p.Root, r.ID), Rel: r.ID,
			ProjectRoot: p.Root, ProjectName: p.Name, Report: ui.ReportRow,
		})
	}
	return append(out, ui.Item{
		Depth: 2, Label: "New report", Rel: "new",
		ProjectRoot: p.Root, ProjectName: p.Name, Report: ui.ReportNew,
	})
}

// hasReports reports whether a project shows a Reports folder.
func (s *shell) hasReports(root string) bool {
	return len(s.bookOf(root).Reports) > 0
}

// onReportRow is a click on a virtual row.
func (s *shell) onReportRow(it ui.Item) {
	switch it.Report {
	case ui.ReportFolder:
		s.toggleReportFolder(it.ProjectRoot)
	case ui.ReportRow:
		s.openReportIn(it.ProjectRoot, it.Rel)
	case ui.ReportNew:
		s.newReportIn(it.ProjectRoot)
	}
}

func (s *shell) toggleReportFolder(root string) {
	if s.reportShut == nil {
		s.reportShut = map[string]bool{}
	}
	s.reportShut[root] = !s.reportShut[root]
	s.refresh()
}

// newReportIn adds a report to root and opens it, so notes can be dragged in.
func (s *shell) newReportIn(root string) {
	s.loadReportsAt(root)
	if s.reportRoot != root {
		return
	}
	made := s.book.Add()
	s.saveReports()
	s.expanded[root] = true
	delete(s.reportShut, root)
	s.openReportIn(root, made.ID)
}

// reportTab is the tab showing report id of root, or -1.
func (s *shell) reportTab(root, id string) int {
	for i, d := range s.docs {
		if d.report == id && d.reportRoot == root {
			return i
		}
	}
	return -1
}

// openReportIn opens the report as a tab, or shows its tab. A report tab
// that has focus is switched to the new report in place; any other tab
// stays, so unsaved notes are never replaced.
func (s *shell) openReportIn(root, id string) {
	s.loadReportsAt(root)
	if s.reportRoot != root || s.bookReport(id) == nil {
		return
	}
	s.closeDiff()
	s.remember()
	s.book.Open = id
	s.saveReports()
	i := s.reportTab(root, id)
	if i < 0 {
		if f := s.focusedIndex(); f >= 0 && s.docs[f].report != "" && !s.sharedTab(f) {
			i = f
			s.docs[f] = openDoc{report: id, reportRoot: root}
		} else {
			s.docs = append(s.docs, openDoc{report: id, reportRoot: root})
			i = len(s.docs) - 1
		}
	}
	s.paneAt(s.focus).active = i
	s.loadPane(s.focus)
	if scroll := s.paneAt(s.focus).scroll; scroll != nil {
		scroll.Set(0)
	}
	s.applyFocus()
	if s.rail != nil {
		s.rail.ShowContents()
	}
	s.focusDoc()
	s.saveSession()
	s.refresh()
	s.redraw()
}

// reportReading joins the notes of one report. Missing files stay in place
// as a visible line, so the reading and the organiser keep the same order.
func (s *shell) reportReading(root, id string) (src []byte, starts []int, name string, empty bool) {
	book := s.bookOf(root)
	for _, r := range book.Reports {
		if r.ID != id {
			continue
		}
		if len(r.Files) == 0 {
			return []byte("# " + r.Name + "\n"), nil, r.Name, true
		}
		if s.remote != nil {
			src, starts = s.remoteReading(root, r.Files)
		} else {
			src, starts = project.Reading(root, r.Files)
		}
		return src, starts, r.Name, false
	}
	return []byte("# Report removed\n"), nil, "Report", true
}

// loadReportTab fills tab idx with its report's reading in one pane. The
// reading is joined again each time, so a change made while another tab had
// focus shows when the report comes back.
func (s *shell) loadReportTab(pane, idx int) {
	p := s.paneAt(pane)
	d := &s.docs[idx]
	src, starts, name, _ := s.reportReading(d.reportRoot, d.report)
	d.buf = edit.New(string(src))
	d.buf.MarkSaved()
	d.starts = starts
	d.project = name
	d.editing = false
	p.raw = false
	if p.editor != nil {
		p.editor.UseBuffer(nil)
	}
	if p.frame != nil {
		p.frame.ShowB(false)
	}
	if p.page != nil {
		p.page.UseBuffer(nil) // Joined report pages have no writable Markdown file.
		p.page.SetPath("")
		p.page.SetSource(d.reportRoot, doc.Render("", src))
	}
	if pane == s.focus && s.viewing == d.report {
		s.buf = d.buf
		s.reportStarts = d.starts
	}
	s.showGlow(pane)
}

// focusReport puts the shell on the focused report tab.
func (s *shell) focusReport(d openDoc) {
	s.loadReportsAt(d.reportRoot)
	if s.book.Open != d.report && s.bookReport(d.report) != nil {
		s.book.Open = d.report
		s.saveReports()
	}
	_, _, _, empty := s.reportReading(d.reportRoot, d.report)
	s.viewing = d.report
	s.reportStarts = d.starts
	s.docPath = ""
	s.docRel = ""
	s.docProject = d.project
	s.buf = d.buf
	s.editing = false
	if s.line1 != nil {
		s.line1.Set(d.project)
	}
	if s.line2 != nil {
		s.line2.Set("Report")
	}
	if s.line3 != nil {
		if empty {
			s.line3.Set("Add a file to the report")
		} else {
			s.line3.Set("Report")
		}
		s.writeFooter()
	}
	text := ""
	if s.buf != nil {
		text = s.buf.Text()
	}
	s.stats(text)
	s.syncAction()
	s.fillRail()
	if s.side != nil {
		s.side.Select(reportRowPath(d.reportRoot, d.report))
	}
}

// closeReportTabs closes every tab of one report, after it is deleted.
func (s *shell) closeReportTabs(root, id string) {
	for i := len(s.docs) - 1; i >= 0; i-- {
		if s.docs[i].report == id && s.docs[i].reportRoot == root {
			s.dropDoc(i)
		}
	}
}

// tabTitle is a tab's label: the file name, or a report's name.
func tabTitle(d openDoc) string {
	if d.report != "" {
		return d.project
	}
	return fileTitle(d.path)
}

// exportReportIn opens the export sheet for one report of root.
func (s *shell) exportReportIn(root, id string) {
	s.loadReportsAt(root)
	if s.reportRoot != root || s.bookReport(id) == nil {
		return
	}
	s.book.Open = id
	s.saveReports()
	s.openExportScope(true)
}
