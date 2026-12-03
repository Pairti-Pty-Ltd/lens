package ui

import (
	"context"
	"image"
	"testing"
	"time"

	"pairti-lense/internal/diagram"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
)

type delayedDiagram struct {
	release chan struct{}
}

func (r *delayedDiagram) Languages() []string { return []string{"delayed"} }

func (r *delayedDiagram) Render(ctx context.Context, _ string) (image.Image, error) {
	select {
	case <-r.release:
		return image.NewNRGBA(image.Rect(0, 0, 42, 25)), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestDiagramWorkerSplitAndDocumentSwitch(t *testing.T) {
	r := &delayedDiagram{release: make(chan struct{})}
	diagram.Register(r)
	t.Cleanup(diagram.Reset)
	wake := make(chan struct{}, 1)
	worker := NewDiagramWorker(func() { wake <- struct{}{} })
	defer worker.Close()
	body := "```delayed\nflowchart\n```\n"
	draft := edit.New(body)
	source := doc.Blocks([]byte(body))
	page := func() *Page {
		p := NewPage()
		p.SetDiagramWorker(worker)
		p.UseBuffer(draft)
		p.SetSource("", source)
		return p
	}
	first, second := page(), page()
	pending := drawPage(first, 400, 300)
	if len(pending.Images) != 0 || !hasGlyph(glyphs(pending), "flowchart") {
		t.Fatal("pending graph should display its source")
	}
	second.CopyDiagramCache(first)
	first.SetSource("", doc.Blocks([]byte("Replacement")))
	close(r.release)
	select {
	case <-wake:
	case <-time.After(time.Second):
		t.Fatal("window did not wake")
	}
	second.RefreshPendingDiagrams()
	if shown := drawPage(second, 400, 300); len(shown.Images) != 1 || hasGlyph(glyphs(shown), "flowchart") {
		t.Fatal("split did not replace source with the finished diagram")
	}
	if shown := drawPage(first, 400, 300); len(shown.Images) != 0 || !hasGlyph(glyphs(shown), "Replacement") {
		t.Fatal("old diagram reached the replacement document")
	}
}
