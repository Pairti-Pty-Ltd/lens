package main

import (
	"bytes"
	"io/fs"
	"path/filepath"
	"strings"

	"pairti-lense/internal/project"
	"pairti-lense/internal/ui"
)

// The browser workspace has one project, the library root, and its book is
// the library's .pairti-reports.json. The Reports folder, report tab and
// organiser are the desktop's; only the reads and the save differ. The book
// is saved through PUT /api/reports with the version the server last gave,
// so a stale save is refused the way a stale note save is, and the notes a
// report joins are read from the library server and kept until they change.
// A note from any folder of the library is inside the owner, so it is stored
// relative to the library root, as the desktop stores a note of its project.

// remoteBook is the browser's link to the library's reports.
type remoteBook struct {
	// save sends the whole book with the version it replaces. done gets the
	// new version; failed gets the server's message.
	save func(book project.Book, version string, done func(version string), failed func(msg string))
	// load reads the saved book and its version again.
	load func(done func(book project.Book, version string), failed func(msg string))
	// read fetches notes by workspace path. A note it cannot read is left
	// out of texts.
	read func(paths []string, done func(texts map[string][]byte))

	version     string
	saved       project.Book // the server's book, to skip saves that only change Open
	saving      bool
	again       bool
	notes       map[string][]byte
	missing     map[string]bool
	fetching    map[string]bool
	unavailable bool
}

// useRemoteBook installs the book the server sent and its version.
func (s *shell) useRemoteBook(book project.Book, version string) {
	r := &s.remote.reports
	if book.Reports == nil {
		book.Reports = []project.Report{}
	}
	if have := s.book.Open; have != "" && s.bookReport(have) != nil {
		for _, rep := range book.Reports {
			if rep.ID == have {
				book.Open = have // The browser keeps the report it is showing.
			}
		}
	}
	s.book = book
	r.saved = cloneBook(book)
	r.version = version
	s.invalidateMenus()
}

// sameBook reports whether two books differ only in the open report.
func sameBook(a, b project.Book) bool {
	a.Open, b.Open = "", ""
	ea, errA := project.EncodeBook(a)
	eb, errB := project.EncodeBook(b)
	return errA == nil && errB == nil && bytes.Equal(ea, eb)
}

// saveRemoteBook sends the book to the library server. One save is in flight
// at a time; a change made meanwhile is sent when it returns, with the new
// version. Choosing a report changes only Open and is not sent.
func (s *shell) saveRemoteBook() {
	r := &s.remote.reports
	if r.save == nil {
		return
	}
	if r.saving {
		r.again = true
		return
	}
	if sameBook(s.book, r.saved) {
		return
	}
	book := cloneBook(s.book)
	r.saving = true
	r.save(book, r.version, func(version string) {
		r.saving = false
		r.version = version
		r.saved = book
		if r.again {
			r.again = false
			s.saveRemoteBook()
		}
		s.redraw()
	}, func(msg string) {
		r.saving = false
		r.again = false
		s.refusedRemoteBook(msg)
	})
}

// refusedRemoteBook follows a refused save. The report tab and the organiser
// stay; the book is read again so they show what the server has, and the
// server's message is shown.
func (s *shell) refusedRemoteBook(msg string) {
	r := &s.remote.reports
	shown := func() {
		s.showMessage(msg)
	}
	if r.load == nil {
		shown()
		return
	}
	r.load(func(book project.Book, version string) {
		s.useRemoteBook(book, version)
		s.reportNotesArrived()
		shown()
	}, func(string) { shown() })
}

// remoteReading joins a report's notes from the notes already read, and asks
// for the rest. A note on its way shows as a loading line in its place.
func (s *shell) remoteReading(root string, files []string) ([]byte, []int) {
	r := &s.remote.reports
	var want []string
	for _, entry := range files {
		path := project.EntryPath(root, entry)
		if path == "" {
			continue
		}
		if _, ok := r.notes[path]; !ok && !r.missing[path] && !r.fetching[path] {
			want = append(want, path)
		}
	}
	if len(want) > 0 && r.read != nil {
		if r.fetching == nil {
			r.fetching = map[string]bool{}
		}
		for _, p := range want {
			r.fetching[p] = true
		}
		// A read that answers at once is joined below; a later one joins
		// the open reports again.
		later := false
		r.read(want, func(texts map[string][]byte) {
			if r.notes == nil {
				r.notes = map[string][]byte{}
			}
			if r.missing == nil {
				r.missing = map[string]bool{}
			}
			for _, p := range want {
				delete(r.fetching, p)
				if text, ok := texts[p]; ok {
					r.notes[p] = text
					delete(r.missing, p)
				} else {
					r.missing[p] = true
				}
			}
			if later {
				s.reportNotesArrived()
			}
		})
		later = true
	}
	return project.ReadingWith(root, files, func(path string) ([]byte, error) {
		if text, ok := r.notes[path]; ok {
			return text, nil
		}
		if r.fetching[path] {
			return []byte("> Loading: " + filepath.Base(path) + "\n"), nil
		}
		return nil, fs.ErrNotExist
	})
}

// remoteNoteMissing reports whether the library server had no such note.
func (s *shell) remoteNoteMissing(path string) bool {
	return s.remote.reports.missing[path]
}

// remoteNoteChanged keeps the copy a report joins in step with a note the
// browser opened or saved.
func (s *shell) remoteNoteChanged(path string, text []byte) {
	r := &s.remote.reports
	if r.notes == nil {
		r.notes = map[string][]byte{}
	}
	r.notes[path] = append([]byte(nil), text...)
	delete(r.missing, path)
}

// reportNotesArrived joins every report tab on show again and refills the
// organiser. Each reading keeps its place.
func (s *shell) reportNotesArrived() {
	ids := []int{0}
	for id := range s.panes {
		ids = append(ids, id)
	}
	for _, id := range ids {
		p := s.paneAt(id)
		if p.active < 0 || p.active >= len(s.docs) || s.docs[p.active].report == "" {
			continue
		}
		var y float32
		if p.scroll != nil {
			y = p.scroll.Get()
		}
		s.loadPane(id)
		if p.scroll != nil {
			p.scroll.Set(y)
		}
	}
	if i := s.focusedIndex(); i >= 0 && s.docs[i].report != "" {
		s.applyFocus()
	}
	s.refresh()
	s.redraw()
}

// remoteTreeAction reports whether a tree or organiser menu action works in
// the browser workspace. Only report actions do, and only those that change
// the book while the library takes saves.
func (s *shell) remoteTreeAction(action string) bool {
	switch action {
	case ui.MenuReportExport:
		return s.remote.export != nil
	case ui.MenuReportAdd, ui.MenuReportUp, ui.MenuReportDown, ui.MenuReportDrop,
		ui.MenuReportRename, ui.MenuReportDelete, ui.MenuReportNew:
		return s.remote.reports.save != nil
	}
	return false
}

// browserReportCommand reports whether a Reports menu command works in the
// browser workspace: opening and exporting with the catalogue, and the
// commands that change the book while the library takes saves.
func (s *shell) browserReportCommand(c menuCommand) bool {
	if strings.HasPrefix(c.group, "Reports\x00Open Report\x00") {
		return s.remote.export != nil || s.remote.reports.save != nil
	}
	if c.title == "Export Report…" {
		return s.remote.export != nil
	}
	return s.remote.reports.save != nil
}
