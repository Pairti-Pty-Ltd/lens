package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"unicode/utf8"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/index"
)

func (l *library) mentions(w http.ResponseWriter, r *http.Request) {
	l.writes.Lock()
	defer l.writes.Unlock()
	names, err := l.documents(r.Context(), "")
	if err != nil {
		http.Error(w, "Cannot read the Git index.", 500)
		return
	}
	const prefix = "/Library/"
	seen := make(map[string]os.FileInfo, len(names))
	for _, name := range names {
		if info, err := l.root.Stat(name); err == nil && info.Size() <= doc.MaxBytes {
			seen[prefix+name] = info
		}
	}
	l.mentionsIndex.SyncFiles("/Library", seen, func(path string) ([]byte, error) {
		f, err := l.root.Open(path[len(prefix):])
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, doc.MaxBytes+1))
		if len(data) > doc.MaxBytes || !utf8.Valid(data) {
			return nil, errors.New("invalid Markdown")
		}
		return data, err
	})
	result := map[string][]index.Mention{}
	for path := range seen {
		if refs := l.mentionsIndex.Backlinks(path); len(refs) > 0 {
			result[path] = refs
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(result)
}
