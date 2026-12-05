package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/pdfreview"
)

var pdfRenderSlots = make(chan struct{}, 2)

func (l *library) pdf(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := q.Get("path")
	if !fs.ValidPath(p) || !doc.IsPDF(p) {
		http.NotFound(w, r)
		return
	}
	names, e := l.tracked(r.Context(), p, doc.IsPDF)
	if e != nil || !slices.Contains(names, p) {
		http.NotFound(w, r)
		return
	}
	f := pdfreview.File{Root: l.root, Path: p}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "expected JSON", 415)
			return
		}
		var note pdfreview.Note
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&note); err != nil {
			http.Error(w, "invalid note", 400)
			return
		}
		e = f.Add(r.Context(), q.Get("version"), note)
		if e == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	} else if q.Has("page") {
		n, _ := strconv.Atoi(q.Get("page"))
		width, _ := strconv.Atoi(q.Get("size"))
		select {
		case pdfRenderSlots <- struct{}{}:
			defer func() { <-pdfRenderSlots }()
		case <-r.Context().Done():
			return
		}
		var data []byte
		data, e = f.Raster(r.Context(), q.Get("version"), n, width)
		if e == nil {
			w.Header().Set("Content-Type", "image/png")
			w.Write(data)
			return
		}
	} else {
		var d pdfreview.Document
		d, e = f.Inspect(r.Context())
		if e == nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(d)
			return
		}
	}
	status := http.StatusUnprocessableEntity
	if errors.Is(e, pdfreview.ErrChanged) {
		status = http.StatusConflict
	}
	http.Error(w, e.Error(), status)
}
