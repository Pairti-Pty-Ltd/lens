package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibraryMentionsTrackedSaveAndConflict(t *testing.T) {
	l, dir := exportLibrary(t)
	for _, name := range []string{"a/Plan.md", "b/Plan.md", "b/Review.md"} {
		stageReportFile(t, dir, name, "# Title\n")
	}
	path := filepath.Join(dir, "b/Review.md")
	const old = "Refer to [[Plan]]."
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private.md"), []byte("Secret [[Plan]]"), 0600); err != nil {
		t.Fatal(err)
	}
	h := l.handler(dir)
	req := func(method, url, body, rev string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:8081"+url, strings.NewReader(body))
		r.Header.Set("If-Match", rev)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	before := req("GET", "/api/mentions", "", "").Body.String()
	if !strings.Contains(before, "/Library/b/Plan.md") || strings.Contains(before, "/Library/a/Plan.md") || strings.Contains(before, "private") {
		t.Fatal(before)
	}
	const url = "/api/document?path=b/Review.md"
	if w := req("PUT", url, "Removed.", revision([]byte(old))); w.Code != 204 {
		t.Fatal(w)
	}
	if got := req("GET", "/api/mentions", "", "").Body.String(); strings.TrimSpace(got) != "{}" {
		t.Fatal(got)
	}
	if w := req("PUT", url, "Stale draft", revision([]byte(old))); w.Code != 412 {
		t.Fatal(w)
	}
}
