package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPDFReviewTrackedFilesOnly(t *testing.T) {
	dir := t.TempDir()
	if out, e := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	for _, name := range []string{"Review.PDF", "private.pdf"} {
		if e := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.Symlink("private.pdf", filepath.Join(dir, "link.pdf")); e != nil {
		t.Fatal(e)
	}
	if out, e := exec.Command("git", "-C", dir, "add", "Review.PDF", "link.pdf").CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	handler := (&library{root: root}).handler(dir)
	request := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:8081"+path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if got := request("GET", "/api/documents").Body.String(); got != "[\"Review.PDF\"]\n" {
		t.Fatal(got)
	}
	for _, path := range []string{"private.pdf", "link.pdf", "../Review.PDF"} {
		for _, method := range []string{"GET", "POST"} {
			if w := request(method, "/api/pdf?path="+path); w.Code != http.StatusNotFound {
				t.Fatalf("%s %s: %d", method, path, w.Code)
			}
		}
	}
	if w := request("PUT", "/api/document?path=Review.PDF"); w.Code != http.StatusNotFound {
		t.Fatalf("PDF routed to Markdown save: %d", w.Code)
	}
}
