package main

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"slices"

	"pairti-lense/internal/doc"
)

// maxImageBytes is the largest picture the image pane opens.
const maxImageBytes = 8 << 20

// rasterImage reports a picture the browser's image pane opens. An SVG is
// not one: the library does not serve SVG.
func rasterImage(p string) bool { return doc.IsImage(p) && !doc.IsSVG(p) }

// image serves one tracked picture as it is, for the browser's image pane.
func (l *library) image(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if !fs.ValidPath(p) || !rasterImage(p) {
		http.NotFound(w, r)
		return
	}
	names, e := l.tracked(r.Context(), p, rasterImage)
	if e != nil || !slices.Contains(names, p) {
		http.NotFound(w, r)
		return
	}
	f, e := l.root.Open(p)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if e != nil {
		http.Error(w, "Cannot read image.", 500)
		return
	}
	if len(data) > maxImageBytes {
		http.Error(w, "Image is larger than 8 MB.", 413)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", mime.TypeByExtension(filepath.Ext(p)))
	w.Write(data)
}
