package main

import (
	"slices"

	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/session"
	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
)

type documentPane struct {
	zoom       string // Empty when the pane follows workspace zoom.
	pdfViews   map[string]*ui.PDFReview
	imageViews map[string]*ui.ImageView
	active     int
	raw        bool
	page       *ui.Page
	editor     *ui.Editor
	frame      *ui.Frame
	body       *primitives.BoxWidget
	crumbs     *ui.Breadcrumbs
	tabs       *ui.Tabs
	scroll     state.Signal[float32]
}

func (s *shell) paneAt(id int) *documentPane {
	if id == 0 {
		return &s.documentPane
	}
	if s.panes == nil {
		s.panes = map[int]*documentPane{}
	}
	if s.panes[id] == nil {
		s.panes[id] = &documentPane{active: -1}
	}
	return s.panes[id]
}

func (s *shell) layoutTree() *session.Pane {
	if s.layout == nil {
		s.layout = &session.Pane{}
	}
	return s.layout
}

func (s *shell) initPane(id int) {
	p := s.paneAt(id)
	if p.scroll == nil {
		p.scroll = state.NewSignal(float32(0))
	}
	if p.page == nil {
		p.page = ui.NewPage()
	}
	if p.editor == nil {
		p.editor = ui.NewEditor(s.noteEdit, s.saveDoc)
	}
	p.page.OnTableColumn = func(t *ui.TableSelection, col int, anchor geometry.Rect) {
		s.activatePane(id)
		tableMenu{s: s, p: p.page, t: t, col: col, anchor: anchor}.show()
	}
	p.page.OnApplyTable = func(t *ui.TableSelection, anchor geometry.Rect) {
		s.activatePane(id)
		tableMenu{s: s, p: p.page, t: t, anchor: anchor}.confirmApply()
	}
	p.page.SetDiagramWorker(s.diagramWorker)
	look := s.paneTheme(id)
	p.page.SetTheme(look)
	p.page.SetReadingWidth(s.readingWidth)
	p.page.SetImageScale(theme.ImageScaleValue(s.imgScaleIndex))
	p.editor.SetTheme(look)
	p.page.SetLineNumbers(s.formattedNumbers)
	p.editor.SetLineNumbers(!s.hideRawNumbers)
	p.page.SetFollow(func(raw string) { s.activatePane(id); s.follow(raw) })
	p.page.SetInline(func() { s.notePage(id) }, s.saveDoc, s.runCmd)
	p.page.OnScroll(func(y float32) { p.scroll.Set(y) })
	p.editor.SetCommand(s.runCmd)
	p.editor.SetWindow(s.winCmd)
	p.page.SetWindow(s.winCmd)
	p.editor.SetActivate(func() { s.notePage(id) })
}

func (s *shell) paneWidget(id int) widget.Widget {
	s.initPane(id)
	p := s.paneAt(id)
	p.tabs = ui.NewTabs(func(i int) { s.showPane(id, i) }, s.closeDoc, func(i int) { s.activatePane(id); s.splitDoc(i) })
	p.tabs.OnMenu(func(i int, at geometry.Point) { s.activatePane(id); s.showTabMenu(i, at) })
	p.tabs.SetTheme(s.workspaceTheme())
	view := scrollview.New(ui.ScrollInset(p.page), scrollview.DirectionOpt(scrollview.Vertical), scrollview.ScrollStep(ui.WheelStep), scrollview.ScrollYSignal(p.scroll), scrollview.PainterOpt(ui.ScrollPainter{}))
	p.frame = ui.NewFrame(view, p.editor)
	if p.active >= 0 && p.active < len(s.docs) {
		p.frame.ShowB(p.raw)
		if v := p.pdfViews[s.docs[p.active].path]; v != nil {
			p.frame.SetOverlay(v)
		}
		if v := p.imageViews[s.docs[p.active].path]; v != nil {
			p.frame.SetOverlay(v)
		}
	}
	p.body = primitives.Box(primitives.Expanded(p.frame)).Background(widget.Hex(s.readingPreset.Apply(s.look).Canvas))
	p.crumbs = ui.NewBreadcrumbs(s.workspaceTheme(), func(dir string) { s.activatePane(id); s.revealFolder(dir) })
	return primitives.Box(p.tabs, p.crumbs, primitives.Expanded(p.body))
}

func (s *shell) activatePane(id int) {
	if id != s.focus {
		s.remember()
		s.focus = id
	}
	s.applyFocus()
	s.focusDoc()
	s.redraw()
}

func (s *shell) divide(i int, down bool) {
	if i < 0 || i >= len(s.docs) {
		return
	}
	s.remember()
	tree := s.layoutTree()
	id := 0
	for tree.Find(id) != nil {
		id++
	}
	source := s.paneAt(s.focus)
	same := source.active == i
	var anchor ui.Passage
	if same && s.editing && source.editor != nil {
		anchor = source.editor.Passage()
	} else if same && source.page != nil {
		anchor = source.page.Passage()
	}
	tree.Find(s.focus).Divide(id, down, false)
	s.paneAt(id).zoom = source.zoom
	s.initPane(id)
	p := s.paneAt(id)
	p.active = i
	if s.pair != nil {
		s.pair.Tree = tree
		s.pair.Attach(id, s.paneWidget(id))
		s.pair.Changed()
	}
	s.focus = id
	s.loadPane(id)
	if same && p.page != nil {
		p.page.CopyDiagramCache(source.page)
		p.page.ShareTextWidths(source.page)
	}
	if same && anchor.Line > 0 {
		if s.docs[i].editing {
			p.editor.RestorePassage(anchor)
		} else {
			p.page.ResumeFormatted(anchor)
		}
	}
	s.applyFocus()
	s.focusDoc()
	s.saveSession()
	s.redraw()
}

func (s *shell) closePane() {
	tree := s.layoutTree()
	if tree.First == nil {
		return
	}
	s.remember()
	s.closeDiff()
	old := s.focus
	next, _ := tree.Remove(old)
	if s.pair != nil {
		s.pair.Forget(old)
		s.pair.Changed()
	}
	for _, v := range s.paneAt(old).pdfViews {
		v.Close()
	}
	for _, v := range s.paneAt(old).imageViews {
		v.Close()
	}
	if old != 0 {
		delete(s.panes, old)
	} else {
		s.documentPane = documentPane{active: -1}
	}
	s.focus = next
	s.applyFocus()
	s.focusDoc()
	s.saveSession()
	s.redraw()
}

func (s *shell) winCmd(dir rune) {
	ids := s.layoutTree().Leaves()
	if len(ids) < 2 {
		return
	}
	next := s.focus
	if dir == 'w' {
		next = ids[(slices.Index(ids, s.focus)+1)%len(ids)]
	} else if s.pair != nil {
		next = s.pair.Neighbor(s.focus, dir)
	}
	if next != s.focus {
		s.activatePane(next)
		s.saveSession()
	}
}

// refreshPeerViews updates other views of this draft without resetting their scroll.
func (s *shell) refreshPeerViews(blocks []doc.Block) {
	i := s.focusedIndex()
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if i < 0 || id == s.focus || p.active != i {
			continue
		}
		if p.page != nil {
			if p.page.Buffer() != s.buf {
				p.page.UseBuffer(s.buf)
			}
			p.page.SetBlocks(blocks)
		}
		if p.editor != nil {
			if p.editor.Buffer() != s.buf {
				p.editor.UseBuffer(s.buf)
			} else {
				p.editor.MarkNeedsLayout()
				p.editor.SetNeedsRedraw(true)
			}
		}
	}
}
