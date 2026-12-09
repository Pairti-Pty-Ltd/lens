package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLibraryServesTrackedImagesOnly(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\nbytes")
	for name, data := range map[string][]byte{"plate.PNG": png, "loose.png": png, "huge.gif": make([]byte, maxImageBytes+1), "vector.svg": []byte("<svg/>"), "note.md": []byte("# Note\n")} {
		if e := os.WriteFile(filepath.Join(dir, name), data, 0o600); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.Symlink("loose.png", filepath.Join(dir, "link.png")); e != nil {
		t.Fatal(e)
	}
	if out, e := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	if out, e := exec.Command("git", "-C", dir, "add", "plate.PNG", "huge.gif", "vector.svg", "note.md", "link.png").CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	handler := (&library{root: root}).handler(dir)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:8081"+path, nil))
		return w
	}
	if got := get("/api/documents").Body.String(); got != "[\"huge.gif\",\"note.md\",\"plate.PNG\"]\n" {
		t.Fatal(got)
	}
	w := get("/api/image?path=plate.PNG")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Body.String() != string(png) {
		t.Fatalf("image: %d %q %q", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	for _, path := range []string{"loose.png", "link.png", "vector.svg", "note.md", "../plate.PNG", "missing.png"} {
		if w := get("/api/image?path=" + path); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := get("/api/image?path=huge.gif"); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("huge: %d", w.Code)
	}
}
