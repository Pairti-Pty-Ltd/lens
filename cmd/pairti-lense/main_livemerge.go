package main

import (
	"path/filepath"
	"strconv"
	"time"

	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/ui"
)

func (s *shell) clock() func() time.Time {
	if s.now != nil {
		return s.now
	}
	return time.Now
}

// liveMerge folds an outside change to document i into its buffer when it
// does not touch lines the writer changed. The caret, selection, scroll and
// undo history stay with the writer's text, and the lines the change
// produced glow in every view of the document. It reports false when the
// change needs the writer: an open disk conflict, or overlapping edits.
func (s *shell) liveMerge(i int, theirs string) bool {
	d := &s.docs[i]
	b := d.buf
	focused := s.docPath == d.path && s.viewing == ""
	if focused && s.buf != nil {
		b = s.buf
	}
	if b == nil || d.pending != nil || theirs == b.Saved() || theirs == b.Text() {
		return false
	}
	splices, ok := edit.LiveMerge(b.Saved(), b.Text(), theirs)
	if !ok {
		return false
	}
	type view struct {
		pane     int
		raw      bool
		passage  ui.Passage
		openLine int
	}
	var views []view
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if p.active != i || (id == s.focus && s.viewing != "") {
			continue
		}
		v := view{pane: id, raw: p.raw}
		if v.raw && p.editor != nil && p.editor.Buffer() == b {
			v.passage = p.editor.Passage()
		} else if !v.raw && p.page != nil && p.page.Buffer() == b {
			v.passage = p.page.Passage()
			v.openLine = p.page.OpenLine()
		}
		views = append(views, v)
	}
	change := b.ApplyExternal(splices)
	b.SetSaved(theirs)
	d.buf = b
	d.pending = nil
	d.glow = ui.NewGlow(change.Touches, s.clock())
	text := b.Text()
	blocks := doc.Render(d.path, []byte(text))
	for _, v := range views {
		p := s.paneAt(v.pane)
		anchor := v.passage
		if anchor.Line > 0 {
			anchor.Line = change.MapLine(anchor.Line-1) + 1
		}
		if p.editor != nil {
			if p.editor.Buffer() != b {
				p.editor.UseBuffer(b)
			}
			p.editor.MarkNeedsLayout()
			p.editor.SetNeedsRedraw(true)
			if v.raw && anchor.Line > 0 {
				p.editor.RestorePassage(anchor)
			}
			p.editor.SetGlow(d.glow)
		}
		if p.page != nil {
			p.page.UseBuffer(b)
			p.page.SetPath(d.path)
			p.page.SetSource(filepath.Dir(d.path), blocks)
			if v.openLine > 0 {
				p.page.Reopen(b.CaretLine() + 1)
			}
			if !v.raw && anchor.Line > 0 {
				p.page.ResumeFormatted(anchor)
			}
			p.page.SetGlow(d.glow)
		}
		d.glow.Arm()
	}
	if focused {
		s.stats(text)
		title := ""
		if doc.IsMarkdown(d.path) {
			title = doc.Title([]byte(text))
		}
		if title == "" {
			title = filepath.Base(d.path)
		}
		s.retitle(d.path, title)
		if s.line3 != nil {
			s.line3.Set(updatedLine(change.Lines()))
		}
		s.syncAction()
		s.fillRail()
	}
	s.syncTabs()
	s.redraw()
	return true
}

func updatedLine(n int) string {
	if n == 1 {
		return "Updated from disk · 1 line"
	}
	return "Updated from disk · " + strconv.Itoa(n) + " lines"
}

// showGlow gives a pane's views the glow of the document it now shows, and
// starts the fade the first time the document is seen.
func (s *shell) showGlow(pane int) {
	p := s.paneAt(pane)
	var g *ui.Glow
	if p.active >= 0 && p.active < len(s.docs) && !doc.IsViewed(s.docs[p.active].path) {
		g = s.docs[p.active].glow
	}
	if p.page != nil {
		p.page.SetGlow(g)
	}
	if p.editor != nil {
		p.editor.SetGlow(g)
	}
	g.Arm()
}

// pumpGlows keeps frames coming while a glow fades and forgets faded ones.
func (s *shell) pumpGlows(ctx widget.Context) bool {
	active, faded := false, false
	for i := range s.docs {
		g := s.docs[i].glow
		if g == nil || !g.Armed() {
			continue
		}
		if g.Active() {
			active = true
		} else {
			s.docs[i].glow = nil
			faded = true
		}
	}
	if !active && !faded {
		return false
	}
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if p.page != nil && p.page.Glow() != nil {
			p.page.SetNeedsRedraw(true)
		}
		if p.editor != nil && p.editor.Glow() != nil {
			p.editor.SetNeedsRedraw(true)
		}
	}
	if active {
		s.redraw()
	}
	return true
}
