package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pairti-lense/internal/project"
)

// reportsLibrary is a library with two project folders and a saved book.
func reportsLibrary(t *testing.T) (l *library, dir string, serve func(method, url, body, tag string, header ...string) *httptest.ResponseRecorder) {
	t.Helper()
	l, dir = exportLibrary(t)
	stageReportFile(t, dir, "alpha/one.md", "# One\n")
	stageReportFile(t, dir, "alpha/three.md", "# Three\n")
	stageReportFile(t, dir, "beta/two.md", "# Two\n")
	book := project.Book{}
	book.Rename(book.Add().ID, "Quarterly")
	book.AddFile("alpha/one.md")
	book.AddFile("beta/two.md")
	if err := project.SaveBook(dir, book); err != nil {
		t.Fatal(err)
	}
	stageReportFile(t, dir, ".pairti-reports.json", string(readFile(t, filepath.Join(dir, ".pairti-reports.json"))))
	handler := l.handler(t.TempDir())
	serve = func(method, url, body, tag string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:8081"+url, strings.NewReader(body))
		if tag != "" {
			r.Header.Set("If-Match", tag)
		}
		for i := 0; i+1 < len(header); i += 2 {
			if header[i] == "Host" {
				r.Host = header[i+1]
				continue
			}
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	return l, dir, serve
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type catalogue struct {
	Book    project.Book `json:"book"`
	Version string       `json:"version"`
}

func listReports(t *testing.T, serve func(string, string, string, string, ...string) *httptest.ResponseRecorder) catalogue {
	t.Helper()
	w := serve("GET", "/api/reports", "", "")
	var c catalogue
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil || c.Version == "" || w.Header().Get("ETag") != c.Version {
		t.Fatalf("GET /api/reports: %d %s etag %q", w.Code, w.Body, w.Header().Get("ETag"))
	}
	return c
}

func bookJSON(t *testing.T, b project.Book) string {
	t.Helper()
	data, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The save endpoint writes the book: an unchanged relative book stays byte
// for byte, and a drag-in, reorder and remove land on disk in order.
func TestSaveReportsWritesTheBook(t *testing.T) {
	_, dir, serve := reportsLibrary(t)
	file := filepath.Join(dir, ".pairti-reports.json")
	before := readFile(t, file)
	c := listReports(t, serve)
	if c.Version != revision(before) {
		t.Fatalf("version %s, want the file's", c.Version)
	}
	w := serve("PUT", "/api/reports", bookJSON(t, c.Book), c.Version)
	if w.Code != http.StatusNoContent || w.Header().Get("ETag") != c.Version {
		t.Fatalf("unchanged save: %d %s", w.Code, w.Body)
	}
	if after := readFile(t, file); string(after) != string(before) {
		t.Fatalf("unchanged book rewritten:\n%s\nwas\n%s", after, before)
	}
	// Drag alpha/three.md in at the top, move beta/two.md above alpha/one.md,
	// then remove alpha/one.md.
	book := c.Book
	book.InsertFile("alpha/three.md", 0)
	book.MoveTo(book.Open, 2, 1)
	book.RemoveFile(book.Open, "alpha/one.md")
	w = serve("PUT", "/api/reports", bookJSON(t, book), c.Version)
	if w.Code != http.StatusNoContent {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	after := readFile(t, file)
	want, _ := project.EncodeBook(book)
	if string(after) != string(want) || w.Header().Get("ETag") != revision(after) {
		t.Fatalf("saved\n%s\nwant\n%s", after, want)
	}
	saved, err := project.LoadBook(dir)
	rep, _ := saved.Current()
	if err != nil || !slices.Equal(rep.Files, []string{"alpha/three.md", "beta/two.md"}) {
		t.Fatalf("files %v %v", rep.Files, err)
	}
	if got := listReports(t, serve); got.Version != revision(after) {
		t.Fatal("GET does not return the saved version")
	}
	// A path outside the library is refused and nothing is written.
	bad := book
	bad.Reports = []project.Report{{ID: "x", Name: "X", Files: []string{"../outside.md"}}}
	if w := serve("PUT", "/api/reports", bookJSON(t, bad), revision(after)); w.Code != 422 {
		t.Fatalf("outside path: %d", w.Code)
	}
	if w := serve("PUT", "/api/reports", "not json", revision(after)); w.Code != 422 {
		t.Fatalf("bad body: %d", w.Code)
	}
	if string(readFile(t, file)) != string(after) {
		t.Fatal("a refused save changed the file")
	}
}

// A save against an older version is refused the way a note save is.
func TestSaveReportsRefusesAStaleWrite(t *testing.T) {
	_, dir, serve := reportsLibrary(t)
	file := filepath.Join(dir, ".pairti-reports.json")
	c := listReports(t, serve)
	first := c.Book
	first.InsertFile("alpha/three.md", -1)
	if w := serve("PUT", "/api/reports", bookJSON(t, first), c.Version); w.Code != http.StatusNoContent {
		t.Fatalf("first save: %d %s", w.Code, w.Body)
	}
	saved := readFile(t, file)
	second := c.Book
	second.RemoveFile(second.Open, "alpha/one.md")
	for _, tag := range []string{c.Version, "", `"other"`} {
		w := serve("PUT", "/api/reports", bookJSON(t, second), tag)
		if w.Code != http.StatusPreconditionFailed || !strings.Contains(w.Body.String(), "File changed on the server") {
			t.Fatalf("stale save with %q: %d %s", tag, w.Code, w.Body)
		}
	}
	if string(readFile(t, file)) != string(saved) {
		t.Fatal("a stale save changed the file")
	}
	// A change made on disk by someone else also makes the version stale.
	now := listReports(t, serve).Version
	if err := os.WriteFile(file, []byte(`{"reports":[]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := serve("PUT", "/api/reports", bookJSON(t, second), now); w.Code != http.StatusPreconditionFailed {
		t.Fatalf("external change: %d", w.Code)
	}
}

// The save endpoint keeps the host check and cross-origin protection.
func TestSaveReportsKeepsTheHostCheck(t *testing.T) {
	_, dir, serve := reportsLibrary(t)
	file := filepath.Join(dir, ".pairti-reports.json")
	before := readFile(t, file)
	c := listReports(t, serve)
	c.Book.RemoveFile(c.Book.Open, "alpha/one.md")
	body := bookJSON(t, c.Book)
	if w := serve("PUT", "/api/reports", body, c.Version, "Host", "evil.example:8081"); w.Code != http.StatusForbidden {
		t.Fatalf("foreign host: %d", w.Code)
	}
	if w := serve("GET", "/api/reports", "", "", "Host", "lens.example"); w.Code != http.StatusForbidden {
		t.Fatalf("foreign host list: %d", w.Code)
	}
	if w := serve("PUT", "/api/reports", body, c.Version, "Sec-Fetch-Site", "cross-site"); w.Code != http.StatusForbidden {
		t.Fatalf("cross-site save: %d", w.Code)
	}
	if w := serve("PUT", "/api/reports", body, c.Version, "Origin", "https://evil.example"); w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin save: %d", w.Code)
	}
	if string(readFile(t, file)) != string(before) {
		t.Fatal("a refused request changed the file")
	}
	if w := serve("PUT", "/api/reports", body, c.Version, "Host", "127.0.0.1:8081"); w.Code != http.StatusNoContent {
		t.Fatalf("library host: %d %s", w.Code, w.Body)
	}
}

// A library with no reports file yet takes a first save at the empty version.
func TestSaveReportsCreatesTheBook(t *testing.T) {
	l, dir := exportLibrary(t)
	stageReportFile(t, dir, "alpha/one.md", "# One\n")
	handler := l.handler(t.TempDir())
	serve := func(method, url, body, tag string, _ ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:8081"+url, strings.NewReader(body))
		r.Header.Set("If-Match", tag)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	c := listReports(t, serve)
	if c.Version != revision(nil) || len(c.Book.Reports) != 0 {
		t.Fatalf("empty library: %+v", c)
	}
	c.Book.Add()
	c.Book.AddFile("alpha/one.md")
	if w := serve("PUT", "/api/reports", bookJSON(t, c.Book), c.Version); w.Code != http.StatusNoContent {
		t.Fatalf("first save: %d %s", w.Code, w.Body)
	}
	// The file is not committed, as a note save is not, and is still listed.
	got := listReports(t, serve)
	if rep, ok := got.Book.Current(); !ok || !slices.Equal(rep.Files, []string{"alpha/one.md"}) {
		t.Fatalf("listed %+v", got.Book)
	}
}

// Export follows the saved order, including a note from another project
// folder, stored relative to the library or in the desktop's foreign form.
func TestExportFollowsTheSavedOrderAcrossProjectFolders(t *testing.T) {
	l, dir, serve := reportsLibrary(t)
	c := listReports(t, serve)
	book := c.Book
	book.Reports[0].Files = []string{"beta/two.md", project.ForeignEntry(dir, "alpha/three.md"), "alpha/one.md"}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		book.Reports[0].Files[1] = project.ForeignEntry(filepath.Join(real, "alpha"), "three.md")
	}
	if w := serve("PUT", "/api/reports", bookJSON(t, book), c.Version); w.Code != http.StatusNoContent {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	snap, err := l.reportSnapshot(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, src, err := l.reportSource(snap, book.Open)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(src); got != "# Two\n\n\n# Three\n\n\n# One\n" {
		t.Fatalf("joined %q", got)
	}
	// A foreign entry outside the library is kept on save but not exported.
	snap.book.Reports[0].Files = []string{project.ForeignEntry(t.TempDir(), "one.md")}
	if _, _, err := l.reportSource(snap, book.Open); err == nil {
		t.Fatal("exported a note outside the library")
	}
}
