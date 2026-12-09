package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogpu/ui/state"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/report"
	"pairti-lense/internal/ui"
)

func TestFooterShowsADownload(t *testing.T) {
	s := &shell{
		line3:    state.NewSignal("Formatted"),
		words:    state.NewSignal("863 words"),
		chars:    state.NewSignal("5,367 characters"),
		caret:    state.NewSignal(""),
		foot:     state.NewSignal(""),
		transfer: "Downloading Typst 0.15.1 · 6.0 MB / 14.0 MB",
	}
	s.writeFooter()
	want := "Formatted   ·   863 words   ·   5,367 characters   ·   Downloading Typst 0.15.1 · 6.0 MB / 14.0 MB"
	if s.foot.Get() != want {
		t.Fatalf("%q", s.foot.Get())
	}
	s.transfer = ""
	s.writeFooter()
	if strings.Contains(s.foot.Get(), "Downloading") {
		t.Fatalf("cleared footer %q", s.foot.Get())
	}
	if s.foot.Get() != "Formatted   ·   863 words   ·   5,367 characters" {
		t.Fatalf("resting footer %q", s.foot.Get())
	}
}

func TestTickCopiesTheDownload(t *testing.T) {
	report.WatchTransfer(nil)
	t.Cleanup(func() {
		report.SetTransfer("")
		report.Transfer()
	})
	s := &shell{
		line3: state.NewSignal("http://127.0.0.1:64794/mcp"),
		foot:  state.NewSignal(""),
	}
	report.SetTransfer("Downloading Typst 0.15.1")
	s.tick(nil)
	if s.foot.Get() != "http://127.0.0.1:64794/mcp   ·   Downloading Typst 0.15.1" {
		t.Fatalf("%q", s.foot.Get())
	}
	report.SetTransfer("")
	s.tick(nil)
	if s.foot.Get() != "http://127.0.0.1:64794/mcp" {
		t.Fatalf("cleared %q", s.foot.Get())
	}
}

func TestShowMessagePreservesRenderedPageAndFooterStats(t *testing.T) {
	src := "---\ntitle: Brief\n---\n\n# TGA Regulatory Brief\n\nBody text.\n"
	buf := edit.New(src)
	page := ui.NewPage()
	page.UseBuffer(buf)
	page.SetBlocks(doc.Blocks([]byte(src)))
	page.Reopen(1)

	s := &shell{
		page:  page,
		buf:   buf,
		line2: state.NewSignal("doc/brief.md"),
		line3: state.NewSignal("Formatted"),
		words: state.NewSignal("6 words"),
		chars: state.NewSignal("55 characters"),
		caret: state.NewSignal("1:0"),
		foot:  state.NewSignal(""),
	}
	s.showMessage("Copied")

	if heads := s.page.Outline(); len(heads) != 1 || heads[0].Text != "TGA Regulatory Brief" {
		t.Fatalf("rendered page outline lost after showMessage: %+v", heads)
	}
	if s.page.Buffer() != buf {
		t.Fatalf("page buffer detached after showMessage")
	}
	if s.line2.Get() != "doc/brief.md" {
		t.Fatalf("line2 cleared: %q", s.line2.Get())
	}
	if s.line3.Get() != "Copied" {
		t.Fatalf("line3 = %q, want Copied", s.line3.Get())
	}
	want := "Copied   ·   6 words   ·   55 characters   ·   1:0"
	if s.foot.Get() != want {
		t.Fatalf("foot = %q, want %q", s.foot.Get(), want)
	}
}

func TestCloseLastDocDetachesPageBuffer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "brief.md")
	src := "---\ntitle: Brief\n---\n\n# Brief\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &shell{
		documentPane: documentPane{active: -1, page: ui.NewPage(), editor: ui.NewEditor(nil, nil)},
		line1:        state.NewSignal(""),
		line2:        state.NewSignal(""),
		line3:        state.NewSignal(""),
		words:        state.NewSignal(""),
		chars:        state.NewSignal(""),
		caret:        state.NewSignal(""),
		foot:         state.NewSignal(""),
	}
	s.open(ui.Item{Path: path, Rel: "brief.md", ProjectRoot: dir, ProjectName: "proj"})
	s.page.Reopen(1)
	if !s.page.Open() || s.page.Buffer() == nil {
		t.Fatalf("expected open line on active page")
	}

	s.closeDoc(0)
	if s.page.Buffer() != nil {
		t.Fatalf("expected page buffer detached after closing last doc")
	}
	if s.page.Open() {
		t.Fatalf("expected open line cleared after closing last doc, got %d", s.page.OpenLine())
	}
	if heads := s.page.Outline(); len(heads) != 0 {
		t.Fatalf("expected empty outline after closing last doc, got %+v", heads)
	}
}

func TestPDFPaneFooterOmitsCounts(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "brief.md")
	if err := os.WriteFile(md, []byte("# Brief\n\nBody text.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "plan.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.7\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &shell{
		documentPane: documentPane{active: -1},
		line1:        state.NewSignal(""),
		line2:        state.NewSignal(""),
		line3:        state.NewSignal(""),
		words:        state.NewSignal(""),
		chars:        state.NewSignal(""),
		caret:        state.NewSignal(""),
		foot:         state.NewSignal(""),
	}
	s.open(ui.Item{Path: md, Rel: "brief.md", ProjectRoot: dir, ProjectName: "proj"})
	s.writeFooter()
	if got := s.foot.Get(); !strings.Contains(got, "words") || !strings.Contains(got, "characters") {
		t.Fatalf("markdown footer lost its counts: %q", got)
	}

	s.open(ui.Item{Path: pdf, Rel: "plan.pdf", ProjectRoot: dir, ProjectName: "proj"})
	s.writeFooter()
	if got := s.foot.Get(); got != "PDF" {
		t.Fatalf("pdf footer = %q, want %q", got, "PDF")
	}

	s.show(s.indexOf(md))
	s.writeFooter()
	if got := s.foot.Get(); !strings.Contains(got, "3 words") {
		t.Fatalf("markdown footer after returning from the pdf = %q", got)
	}
}
