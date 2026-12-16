//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"

	"pairti-lense/internal/index"
	"pairti-lense/internal/ui"
)

func TestDiskPaletteKeepsTheShortRow(t *testing.T) {
	const (
		title = "Orchard survey coverage and the seasonal planting review"
		rel   = "grove/notes/orchard-survey-coverage-and-the-seasonal-planting-review-for-the-west-orchard.md"
		snip  = "the cohort calls we will not repeat"
		other = "a different secret phrase from the second note"
	)
	grove := t.TempDir()
	plate := t.TempDir()
	writeProjectNote(t, grove, rel, "# "+title+"\n\n"+snip+" assay. coverage stays in the note.\n")
	writeProjectNote(t, plate, "notes/plate.md", "# Plate map\n\n"+other+" assay. coverage stays.\n")
	dir := t.TempDir()
	x, err := index.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	x.Sync(grove)
	x.Sync(plate)
	found := x.Search("assay coverage", 8)
	if len(found) != 2 {
		t.Fatalf("hits %d", len(found))
	}
	rows := make([]ui.PaletteHit, len(found))
	var sawLong bool
	for i, h := range found {
		if h.Title == "" || h.Rel == "" || h.Snippet == "" {
			t.Fatalf("empty %+v", h)
		}
		if h.Rel == rel {
			sawLong = true
			if !strings.Contains(h.Snippet, snip) {
				t.Fatalf("snippet %q", h.Snippet)
			}
		}
		rows[i] = ui.PaletteHit{Title: h.Title, Rel: h.Rel, Snippet: h.Snippet, Path: h.Path, Root: h.Root}
	}
	if !sawLong {
		t.Fatal("long note was not in the eight hits")
	}
	p := ui.NewPalette(nil, nil)
	p.Show()
	p.SetBounds(geometry.NewRect(0, 0, 800, 600))
	for _, r := range "assay coverage" {
		p.Event(nil, event.NewKeyEvent(event.KeyPress, 0, r, 0))
	}
	p.SetHits(rows)
	var text strings.Builder
	for _, op := range uitest.DrawWidget(p).StyledTexts {
		text.WriteString(op.Text)
		text.WriteByte('\n')
	}
	got := text.String()
	if strings.Count(got, "assay coverage") != 1 {
		t.Fatalf("query:\n%s", got)
	}
	if strings.Contains(got, rel) {
		t.Fatalf("long path was painted:\n%s", got)
	}
	if strings.Contains(got, other) {
		t.Fatalf("closed row snippet was painted:\n%s", got)
	}
	if strings.Contains(got, "0.") {
		t.Fatalf("score was painted:\n%s", got)
	}
}

func writeProjectNote(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
