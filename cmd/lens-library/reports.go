package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/project"
)

// The browser workspace has one project: the library root, which owns the
// library's .pairti-reports.json. Its project folders are folders inside that
// root, so a note from any of them is stored relative to the root, the way
// the desktop stores a note inside the owning project. An entry in the
// desktop's foreign form (a project root and the path inside it joined by
// "//") is kept as written; export reads it when that root is the library or
// a folder inside it.

// reportsFile is the working tree's reports file, or nil when there is none.
// Lens writes it without committing, as it does notes, so it is read whether
// or not it is tracked; it must still be a regular file at the library root.
func (l *library) reportsFile() ([]byte, error) {
	if _, err := l.root.Lstat(project.BookFile); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return l.readReportInput(project.BookFile)
}

// libraryEntry is the library-relative Markdown file a report entry names,
// or "" when it names nothing inside the library.
func (l *library) libraryEntry(entry string) string {
	root, rel := project.SplitEntry(entry)
	if rel == "" {
		return ""
	}
	if root != "" {
		inside := ""
		for _, base := range l.rootNames() {
			if r, err := filepath.Rel(base, root); err == nil && (r == "." || filepath.IsLocal(r)) {
				inside = filepath.ToSlash(r)
				break
			}
		}
		if inside == "" {
			return ""
		}
		rel = path.Join(inside, rel)
	}
	if !fs.ValidPath(rel) || !doc.IsMarkdown(rel) {
		return ""
	}
	return rel
}

// rootNames is the library folder as given and with its links resolved, so
// a desktop entry under /var or /private/var on macOS names the same folder.
func (l *library) rootNames() []string {
	names := []string{filepath.Clean(l.root.Name())}
	if real, err := filepath.EvalSymlinks(names[0]); err == nil && real != names[0] {
		names = append(names, real)
	}
	return names
}

// saveReports replaces the library's reports file. The body is the whole
// book as JSON. If-Match must be the ETag GET /api/reports or the last save
// returned, the quoted SHA-256 of the file's bytes (of no bytes while there
// is no file), as PUT /api/document uses; any other is refused with 412.
func (l *library) saveReports(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, doc.MaxBytes))
	if err != nil {
		http.Error(w, "Cannot read save (1 MiB maximum).", 413)
		return
	}
	var book project.Book
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&book); err != nil {
		http.Error(w, "Expected the reports as JSON.", 422)
		return
	}
	for _, rep := range book.Reports {
		for _, entry := range rep.Files {
			if root, _ := project.SplitEntry(entry); root == "" && l.libraryEntry(entry) == "" {
				http.Error(w, "A report may only list Markdown files inside the library: "+strings.TrimSpace(entry), 422)
				return
			}
		}
	}
	next, err := project.EncodeBook(book)
	if err != nil {
		http.Error(w, "Could not save reports.", 500)
		return
	}
	l.writes.Lock()
	defer l.writes.Unlock()
	current, err := l.reportsFile()
	if err != nil {
		http.Error(w, "Cannot read the saved reports.", 422)
		return
	}
	if r.Header.Get("If-Match") != revision(current) {
		http.Error(w, "File changed on the server. Showing the saved reports.", http.StatusPreconditionFailed)
		return
	}
	mode := fs.FileMode(0o644)
	if info, err := l.root.Stat(project.BookFile); err == nil {
		mode = info.Mode().Perm()
	}
	if !bytes.Equal(current, next) {
		if err := l.replace(project.BookFile, next, mode); err != nil {
			http.Error(w, "Could not save reports.", 500)
			return
		}
	}
	w.Header().Set("ETag", revision(next))
	w.WriteHeader(http.StatusNoContent)
}

// stageReports copies the reports file into a snapshot and returns its version.
func (l *library) stageReports(dir string) (string, error) {
	b, err := l.reportsFile()
	if err != nil {
		return "", err
	}
	if b != nil {
		if err := os.WriteFile(filepath.Join(dir, project.BookFile), b, 0600); err != nil {
			return "", errors.New("cannot stage project settings")
		}
	}
	return revision(b), nil
}
