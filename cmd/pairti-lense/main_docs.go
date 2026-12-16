package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
	"pairti-lense/internal/report"
	"pairti-lense/internal/session"
	"pairti-lense/internal/ui"
	"pairti-lense/internal/watch"
)

func (s *shell) focusedIndex() int {
	i := s.paneAt(s.focus).active
	if i >= 0 && i < len(s.docs) {
		return i
	}
	return -1
}

func (s *shell) currentPage() *ui.Page { return s.paneAt(s.focus).page }

func (s *shell) currentEditor() *ui.Editor { return s.paneAt(s.focus).editor }

func (s *shell) currentFrame() *ui.Frame { return s.paneAt(s.focus).frame }

func (s *shell) sharedTab(i int) bool {
	for _, id := range s.layoutTree().Leaves() {
		if id != s.focus && s.paneAt(id).active == i {
			return true
		}
	}
	return false
}

func (s *shell) bindBuf(b *edit.Buffer) {
	s.buf = b
	if s.viewing != "" {
		return
	}
	i := s.focusedIndex()
	if i >= 0 {
		s.docs[i].buf = b
	}
}

func (s *shell) indexOf(path string) int {
	if path == "" {
		return -1
	}
	for i, d := range s.docs {
		if d.path == path {
			return i
		}
	}
	return -1
}

// A disk conflict belongs to the tab even when a report or the other pane has focus.
func (s *shell) pendingDisk() *string {
	if i := s.indexOf(s.docPath); i >= 0 {
		return s.docs[i].pending
	}
	return nil
}

func (s *shell) setPendingDisk(text *string) {
	if i := s.indexOf(s.docPath); i >= 0 {
		s.docs[i].pending = text
	}
}

func (s *shell) remember() {
	if s.viewing != "" {
		return
	}
	i := s.focusedIndex()
	if i < 0 {
		return
	}
	if ed := s.currentEditor(); ed != nil && ed.Buffer() != nil && s.editing {
		s.buf = ed.Buffer()
	}
	d := &s.docs[i]
	d.buf = s.buf
	d.editing = s.editing
	s.paneAt(s.focus).raw = s.editing

	if s.docPath != "" {
		d.path = s.docPath
		d.rel = s.docRel
		d.project = s.docProject
	}
}

func (s *shell) loadPane(pane int) {
	if s.diff != nil && s.diff.pane == pane {
		s.closeDiff()
	}
	p := s.paneAt(pane)
	idx := p.active
	if p.frame != nil {
		p.frame.SetOverlay(nil)
	}
	page, editor, frame := p.page, p.editor, p.frame
	if idx < 0 || idx >= len(s.docs) {
		p.raw = false
		if editor != nil {
			editor.UseBuffer(nil)
		}
		if page != nil {
			page.UseBuffer(nil)
			page.SetBlocks(nil)
		}
		if frame != nil {
			frame.ShowB(false)
		}
		s.showGlow(pane)
		return
	}
	d := s.docs[idx]
	if d.report != "" {
		s.loadReportTab(pane, idx)
		return
	}
	if doc.IsViewed(d.path) {
		p.raw = false
		if editor != nil {
			editor.UseBuffer(nil)
		}
		if page != nil {
			page.UseBuffer(nil)
			page.SetBlocks(nil)
		}
		if doc.IsImage(d.path) {
			s.loadImage(pane, d)
		} else {
			s.loadPDF(pane, d)
		}
		s.showGlow(pane)
		return
	}
	p.raw = d.editing
	if editor != nil {
		editor.UseBuffer(d.buf)
		editor.SetFile(d.path)
		editor.SetFocused(d.editing && pane == s.focus)
	}
	if frame != nil {
		frame.ShowB(d.editing)
	}
	if page != nil && d.buf != nil {
		page.UseBuffer(d.buf)
		page.SetPath(d.path)
		page.SetSource(filepath.Dir(d.path), doc.Render(d.path, []byte(d.buf.Text())))
		if s.buf != nil {
			page.Reopen(d.buf.CaretLine() + 1)
		}
	}
	s.showGlow(pane)
}

func (s *shell) notePage(pane int) {
	if s.diff != nil && s.diff.pane != pane {
		s.closeDiff()
	}
	if pane != s.focus {
		s.remember()
		s.focus = pane
		i := s.focusedIndex()
		if s.viewing != "" || i >= 0 && s.docs[i].report != "" {
			// Into or out of a report tab: the organiser follows it.
			s.applyFocus()
		} else if i >= 0 && i < len(s.docs) {
			d := s.docs[i]
			s.docPath = d.path
			s.docRel = d.rel
			s.docProject = d.project
			s.editing = s.paneAt(s.focus).raw

			s.buf = d.buf
		}
	}
	if page := s.currentPage(); page != nil && page.Buffer() != nil {
		s.bindBuf(page.Buffer())
	}
	if s.buf != nil {
		s.line3.Set(s.modeLine())
		if s.editorStats() {
			s.panels()
		}
	}
	s.syncAction()
	s.syncCommand()
}

func (s *shell) modeName() string {
	if s.editing {
		if ed := s.currentEditor(); ed != nil {
			return ed.ModeName()
		}
	}
	if p := s.currentPage(); p != nil && p.Open() {
		return p.ModeName()
	}
	return ""
}

func (s *shell) syncCommand() {
	if s.cmdLine == nil {
		return
	}
	if s.diff != nil {
		s.cmdLine.Set(false, "")
		return
	}
	on, text := false, ""
	if s.editing {
		if ed := s.currentEditor(); ed != nil && ed.CommandOn() {
			on, text = true, ed.Command()
		}
	} else if p := s.currentPage(); p != nil && p.CommandOn() {
		on, text = true, p.Command()
	}
	if on && s.buf != nil {
		s.cmdLine.SetPrompt(s.buf.Modal.Prompt())
	}
	s.cmdLine.Set(on, text)
}

func (s *shell) runCmd(cmd string) {
	switch strings.TrimSpace(cmd) {
	case "w":
		s.saveDoc()
	case "w!":
		s.writeDoc(true)
	case "wq", "x":
		s.saveDoc()
		s.leaveModal()
	case "wq!", "x!":
		s.writeDoc(true)
		s.leaveModal()
	case "q":
		if s.buf != nil && s.buf.Dirty() {
			if s.line3 != nil {
				s.line3.Set("Unsaved")
			}
			s.writeFooter()
			s.syncCommand()
			return
		}
		s.leaveModal()
	case "q!":
		s.discard()
	case "sp", "split":
		s.divide(s.focusedIndex(), true)
	case "vsp", "vsplit":
		s.divide(s.focusedIndex(), false)
	default:
		trimmed := strings.TrimSpace(cmd)
		if trimmed == "template" || strings.HasPrefix(trimmed, "template ") {
			s.useTemplate(strings.TrimSpace(strings.TrimPrefix(trimmed, "template")))
			return
		}
		if strings.TrimSpace(cmd) != "" && s.line3 != nil {
			s.line3.Set(strings.TrimSpace(cmd))
		}
		s.syncAction()
		s.syncCommand()
	}
}

func (s *shell) useTemplate(name string) {
	if s.remote != nil {
		s.showMessage("Choose a saved report and its template in Reports → Export Report.")
		return
	}
	root := s.projectRoot()
	if root == "" {
		if s.line3 != nil {
			s.line3.Set("Open a project")
		}
		s.writeFooter()
		return
	}
	if name == "" {
		if s.line3 != nil {
			s.line3.Set(strings.Join(report.Templates(root), " "))
		}
		s.writeFooter()
		s.syncCommand()
		return
	}
	if err := report.SetTemplate(root, name); err != nil {
		if s.line3 != nil {
			s.line3.Set(err.Error())
		}
		s.writeFooter()
		s.syncCommand()
		return
	}
	s.exportReport()
}

func (s *shell) leaveModal() {
	if s.editing {
		s.editing = false
		if ed := s.currentEditor(); ed != nil {
			ed.SetFocused(false)
		}
		if fr := s.currentFrame(); fr != nil {
			fr.ShowB(false)
		}
	}
	if p := s.currentPage(); p != nil {
		p.Close()
	}
	if s.line3 != nil {
		s.line3.Set(s.modeLine())
	}
	s.syncAction()
	s.syncCommand()
}

func (s *shell) pageOpen() bool {
	return s.currentPage() != nil && s.currentPage().Open()
}

func (s *shell) applyFocus() {
	defer s.syncCommand()
	// The organiser shows exactly while a report tab is the active tab.
	defer s.syncOrganiser()
	s.syncDocuments()
	s.viewing = ""
	if s.diff != nil && s.diff.pane != s.focus {
		s.closeDiff()
	}
	i := s.focusedIndex()
	if i < 0 {
		s.docPath = ""
		s.docRel = ""
		s.docProject = ""
		s.buf = nil
		s.editing = false
		if s.line1 != nil {
			s.line1.Set(s.idleLine())
		}
		if s.line2 != nil {
			s.line2.Set("")
		}
		s.noteMCP()
		if s.words != nil {
			s.words.Set("")
		}
		s.syncAction()
		s.fillRail()
		return
	}
	d := s.docs[i]
	if d.report != "" {
		s.focusReport(d)
		return
	}
	s.docPath = d.path
	s.docRel = d.rel
	s.docProject = d.project
	s.buf = d.buf
	s.editing = s.paneAt(s.focus).raw
	if root, _, _ := s.placeOf(d.path); root != "" {
		s.followProject(root)
	}
	text := ""
	if s.buf != nil {
		text = s.buf.Text()
	}
	if s.line1 != nil {
		s.line1.Set(fileTitle(d.path))
	}
	if s.line2 != nil {
		s.line2.Set(doc.ShortPath(d.rel))
	}
	s.stats(text)
	if s.line3 != nil {
		s.line3.Set(s.modeLine())
	}
	s.syncAction()
	s.panels()
}

// panels points the file tree and the right rail at the focused pane.
func (s *shell) panels() {
	if s.rail != nil && s.railPath != s.docPath {
		s.rail.Home()
		s.railPath = s.docPath
	}
	s.fillRail()
	// Reveal a document once when it becomes active; refocusing it keeps folders the writer closed.
	if s.docPath != s.shownPath {
		s.shownPath = s.docPath
		s.showFile(s.docPath)
	} else if s.side != nil && s.docPath != "" && s.side.Selected() != s.docPath {
		s.side.Select(s.docPath)
	}
}

// showFile marks path in the tree and opens the folders that hide it.
func (s *shell) showFile(path string) {
	if s.side == nil || path == "" {
		return
	}
	if s.reveal(path) {
		s.refresh()
	}
	if s.side.Selected() != path {
		s.side.Select(path)
	}
}

// reveal expands each folder from the project root down to path.
// It reports whether the tree has to be rebuilt.
func (s *shell) reveal(path string) bool {
	root, _, _ := s.placeOf(path)
	if root == "" {
		return false
	}
	changed := false
	if !s.expanded[root] {
		s.expanded[root] = true
		changed = true
	}
	dir := filepath.Dir(path)
	var chain []string
	for dir != root && strings.HasPrefix(dir, root) {
		chain = append(chain, dir)
		next := filepath.Dir(dir)
		if next == dir {
			break
		}
		dir = next
	}
	for i := len(chain) - 1; i >= 0; i-- {
		d := chain[i]
		if _, ok := s.cache[d]; !ok {
			entries, err := doc.ReadDir(d, root, s.listOf(root))
			if err == nil {
				s.cache[d] = entries
				changed = true
			}
		}
		if !s.expanded[d] {
			s.expanded[d] = true
			changed = true
		}
	}
	return changed
}

// showPane displays document i in the selected pane.
func (s *shell) showPane(pane, i int) {
	if i < 0 || i >= len(s.docs) {
		return
	}
	s.closeDiff()
	s.remember()
	s.paneAt(pane).active = i
	s.focus = pane
	s.loadPane(pane)
	s.applyFocus()
	s.focusDoc()
	d := s.docs[i]
	s.noteHist(ui.Item{Path: d.path, Rel: d.rel, ProjectName: d.project, ProjectRoot: s.projectRoot()})
	s.saveSession()
	s.redraw()
}

func (s *shell) show(i int) {
	if i < 0 || i >= len(s.docs) {
		return
	}
	if i == s.focusedIndex() && s.viewing == "" {
		s.syncTabs()
		return
	}
	s.showPane(s.focus, i)
}

func (s *shell) closeDoc(i int) {
	if i < 0 || i >= len(s.docs) {
		return
	}
	s.remember()
	if s.docs[i].buf != nil && s.docs[i].buf.Dirty() {
		if s.line3 != nil {
			s.line3.Set("Unsaved")
		}
		s.syncAction()
		return
	}
	s.dropDoc(i)
}

func (s *shell) dropDoc(i int) {
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if v := p.pdfViews[s.docs[i].path]; v != nil {
			if v.Saving() {
				return
			}
		}
	}
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if v := p.pdfViews[s.docs[i].path]; v != nil {
			v.Close()
			delete(p.pdfViews, s.docs[i].path)
		}
		if v := p.imageViews[s.docs[i].path]; v != nil {
			v.Close()
			delete(p.imageViews, s.docs[i].path)
		}
	}
	s.docs = append(s.docs[:i], s.docs[i+1:]...)
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if p.active == i {
			p.active = min(max(0, i-1), len(s.docs)-1)
			s.loadPane(id)
		} else if p.active > i {
			p.active--
		}
	}
	s.applyFocus()
	s.saveSession()
}

// closeWhere closes every tab for which drop reports true, from the right
// so earlier indexes stay put. A dirty tab stays open.
func (s *shell) closeWhere(drop func(int) bool) {
	refused := false
	for i := len(s.docs) - 1; i >= 0; i-- {
		if !drop(i) {
			continue
		}
		n := len(s.docs)
		s.closeDoc(i)
		if len(s.docs) == n {
			refused = true
		}
	}
	if refused && s.line3 != nil {
		s.line3.Set("Unsaved")
		s.writeFooter()
	}
}

func (s *shell) toggleShell() {
	if s.console == nil {
		return
	}
	if s.console.Open() {
		s.console.SetOpen(false)
		return
	}
	if s.side != nil && !s.reportMode && !s.histMode {
		path := s.side.Selected()
		if path != "" {
			if st, err := os.Stat(path); err == nil && st.IsDir() {
				s.showShell(s.console.StartInFolder(path, s.wake))
				return
			}
		}
	}
	dir := s.chosen
	if s.docPath != "" {
		dir = filepath.Dir(s.docPath)
	}
	s.showShell(s.console.Start(dir, s.wake))
}

func (s *shell) showShell(err error) {
	if err != nil {
		if s.line3 != nil {
			s.line3.Set(err.Error())
		}
		s.writeFooter()
		return
	}
	s.console.SetFocused(true)
	s.armFocus = true
}

func (s *shell) splitDoc(i int) {
	if i < 0 || i >= len(s.docs) {
		return
	}
	s.divide(i, false)
}

func (s *shell) saveSession() {
	if s.holdSave || s.sessionPath == "" {
		return
	}
	s.remember()
	st := session.State{Recent: s.recent, Active: s.active, Split: -1, Layout: s.layoutTree(), Views: map[int]session.PaneView{}, Focus: s.focus, HideRawNumbers: s.hideRawNumbers, FormattedNumbers: s.formattedNumbers}
	for _, d := range s.docs {
		if d.path == "" {
			continue // A report tab is not kept: it reopens from the Reports folder.
		}
		st.Docs = append(st.Docs, session.Doc{Path: d.path, Raw: d.editing})
	}
	for path, on := range s.expanded {
		if on && strings.TrimSpace(path) != "" {
			st.Expanded = append(st.Expanded, path)
		}
	}
	for _, id := range st.Layout.Leaves() {
		p := s.paneAt(id)
		v := session.PaneView{Raw: p.raw, Zoom: p.zoom}
		if p.active >= 0 && p.active < len(s.docs) {
			v.Path = s.docs[p.active].path
		}
		if p.scroll != nil {
			v.Scroll = keptScroll(p.scroll.Get())
		}
		st.Views[id] = v
	}
	if s.split != nil {
		st.Sidebar = s.split.Width()
		st.HideSide = !s.split.Shown()
	}
	if s.railSplit != nil {
		st.Rail = s.railSplit.Shown()
	}
	if err := session.Save(s.sessionPath, st); err != nil {
		log.Printf("session: %v", err)
	}
}

func (s *shell) restoreDocs(st session.State) {
	s.recent = st.Recent
	s.hideRawNumbers = st.HideRawNumbers
	s.formattedNumbers = st.FormattedNumbers
	s.applyLineNumbers()
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("session: restore stopped: %v", rec)
		}
	}()
	active, split := "", ""
	if st.Active >= 0 && st.Active < len(st.Docs) {
		active = st.Docs[st.Active].Path
	}
	if st.Split >= 0 && st.Split < len(st.Docs) {
		split = st.Docs[st.Split].Path
	}
	for _, d := range st.Docs {
		s.openSaved(d.Path, d.Raw)
	}
	if len(s.docs) == 0 {
		return
	}
	if i := s.indexOf(active); i >= 0 {
		s.active = i
	} else {
		s.active = 0
	}
	tree := &session.Pane{}
	views := map[int]session.PaneView{0: {Path: active, Scroll: st.Scroll}}
	if st.Layout.Valid(st.Views) {
		tree = st.Layout
		views = st.Views
	} else if s.indexOf(split) >= 0 {
		tree.Divide(1, false, false)
		views[1] = session.PaneView{Path: split, Scroll: st.ScrollB}
	}
	s.layout = tree
	s.focus = tree.Leaves()[0]
	if tree.Find(st.Focus) != nil {
		s.focus = st.Focus
	}
	for _, id := range tree.Leaves() {
		s.paneAt(id).zoom = views[id].Zoom
		s.initPane(id)
		p := s.paneAt(id)
		p.active = max(0, s.indexOf(views[id].Path))
		s.loadPane(id)
		if st.Layout == tree {
			p.raw = views[id].Raw
			if p.frame != nil {
				p.frame.ShowB(p.raw)
			}
		}
		p.scroll.Set(keptScroll(views[id].Scroll))
	}
	s.applyFocus()
	s.focusDoc()
}

func (s *shell) openSaved(path string, raw bool) {
	path = filepath.Clean(strings.TrimSpace(path))
	before := len(s.docs)
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("session: skip %s: %v", path, rec)
			s.undoOpened(path, before)
		}
	}()
	if path == "" || path == "." {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		log.Printf("session: skip %s", path)
		return
	}
	root, name, rel := s.placeOf(path)
	s.open(ui.Item{Path: path, Rel: rel, ProjectName: name, ProjectRoot: root})
	if s.openSavedHook != nil {
		s.openSavedHook(path)
	}
	if raw && s.docPath == path {
		s.showRaw(true)
		s.remember()
	}
}

// undoOpened drops a note that panicked while opening, so restore can continue.
func (s *shell) undoOpened(path string, before int) {
	if before < 0 {
		before = 0
	}
	if before > len(s.docs) {
		before = len(s.docs)
	}
	kept := append([]openDoc{}, s.docs[:before]...)
	for _, d := range s.docs[before:] {
		if d.path != path {
			kept = append(kept, d)
		}
	}
	s.docs = kept
	if len(s.docs) == 0 {
		s.active = -1
	} else if s.active >= len(s.docs) {
		s.active = len(s.docs) - 1
	}
	if s.docPath == path {
		s.docPath = ""
		s.docRel = ""
		s.docProject = ""
		s.buf = nil
		s.editing = false

	}
}

func (s *shell) placeOf(path string) (root, name, rel string) {
	rel = filepath.Base(path)
	for _, p := range s.projects {
		if len(p.Root) <= len(root) {
			continue
		}
		relative, err := filepath.Rel(p.Root, path)
		if err == nil && filepath.IsLocal(relative) {
			root, name, rel = p.Root, p.Name, relative
		}
	}
	return root, name, rel
}

func keptScroll(y float32) float32 {
	if y != y || y < 0 || y > 1e7 {
		return 0
	}
	return y
}

func (s *shell) syncTabs() {
	if s.paneAt(s.focus).tabs == nil {
		return
	}
	focus := s.focusedIndex()
	items := make([]ui.Tab, len(s.docs))
	for i, d := range s.docs {
		dirty := d.buf != nil && d.buf.Dirty()
		if i == focus && s.buf != nil {
			dirty = s.buf.Dirty()
		}
		items[i] = ui.Tab{Label: tabTitle(d), Dirty: dirty, Updated: d.glow != nil && !d.glow.Armed()}
	}
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if p.tabs != nil {
			p.tabs.ReserveGrip(s.layoutTree().First != nil)
			p.tabs.Set(items, p.active, -1)
			if p.crumbs != nil {
				root, path := "", ""
				if p.active >= 0 && p.active < len(s.docs) {
					path = s.docs[p.active].path
					root, _, _ = s.placeOf(path)
				}
				p.crumbs.Set(root, path)
			}
		}
	}
}

func (s *shell) fillRail() {
	if s.rail == nil {
		return
	}
	page := s.currentPage()
	if page == nil {
		return
	}
	if s.activeImage() != nil {
		s.rail.SetOutline(nil)
		s.rail.SetLinks(nil)
		s.rail.SetPictures(nil)
		s.rail.SetInfo([]string{fileTitle(s.docPath), s.docRel})
		return
	}
	if pdf := s.activePDF(); pdf != nil {
		heads, links := pdf.Navigation()
		s.rail.SetOutline(heads)
		s.rail.SetLinks(links)
		s.rail.SetPictures(nil)
		s.rail.SetInfo([]string{fileTitle(s.docPath), s.docRel})
		return
	}
	s.rail.SetOutline(page.Outline())
	s.rail.SetLinks(page.Links())
	s.fillMentions()
	s.rail.SetPictures(page.Pictures())
	var info []string
	if s.docPath != "" || s.viewing != "" {
		if s.viewing != "" {
			info = append(info, s.docProject)
		} else {
			info = append(info, fileTitle(s.docPath))
		}
		if s.docRel != "" {
			info = append(info, doc.ShortPath(s.docRel))
		}
		if s.words != nil && s.words.Get() != "" {
			info = append(info, s.words.Get())
		}
		if s.chars != nil && s.chars.Get() != "" {
			info = append(info, s.chars.Get())
		}
	}
	s.rail.SetInfo(info)
}

func (s *shell) fillMentions() {
	if s.rail == nil {
		return
	}
	if s.remote != nil {
		s.rail.SetMentions(s.remote.mentions[s.docPath])
		return
	}
	if s.idx != nil {
		s.rail.SetMentions(s.idx.Backlinks(s.docPath))
	}
}

func (s *shell) openMention(ref index.Mention) {
	if s.remote != nil {
		it := ui.Item{Path: ref.Path, Rel: ref.Rel, ProjectRoot: filepath.Clean(strings.TrimSuffix(ref.Path, ref.Rel)), ProjectName: "Library"}
		open := func(it ui.Item) { s.open(it); s.jumpMention(ref) }
		if !s.awaitDocument(it, open) {
			open(it)
		}
		return
	}
	s.openPath(ref.Path)
	s.jumpMention(ref)
}

func (s *shell) jumpMention(ref index.Mention) {
	if s.docPath != ref.Path || s.buf == nil {
		return
	}
	line := ref.Line
	lines := strings.Split(s.buf.Text(), "\n")
	if line < 1 || line > len(lines) || strings.TrimSpace(lines[line-1]) != ref.Context {
		// The open draft may have gained or lost lines since it was indexed.
		line = 0
		for i, text := range lines {
			if strings.TrimSpace(text) == ref.Context {
				if line != 0 {
					line = 0
					break
				}
				line = i + 1
			}
		}
		if line == 0 {
			s.showMessage("The linked passage has changed.")
			return
		}
	}
	if s.editing {
		s.jump(line)
		return
	}
	s.buf.GoLine(line)
	if page := s.currentPage(); page != nil {
		page.ResumeFormatted(ui.Passage{Line: line})
	}
	s.redraw()
}

func (s *shell) jump(line int) {
	if pdf := s.activePDF(); pdf != nil {
		pdf.Jump(line)
		s.redraw()
		return
	}
	if s.editing {
		ed := s.currentEditor()
		if ed == nil || ed.Buffer() == nil {
			return
		}
		ed.ShowLine(line)
		if s.buf != nil {
			s.stats(s.buf.Text())
			s.writeFooter()
		}
		if s.wake != nil {
			s.wake()
		}
		return
	}
	page := s.currentPage()
	if page == nil {
		return
	}
	y := page.LineY(line)
	if scroll := s.paneAt(s.focus).scroll; scroll != nil {
		scroll.Set(y)
	}
}

func (s *shell) listOf(root string) doc.List {
	if s.lib == nil {
		return doc.List{}
	}
	v := s.lib.View(root)
	return doc.List{ShowDot: v.ShowDot, ShowIgnored: v.ShowIgnored, AllDirs: v.AllDirs}
}

func (s *shell) chosenProject() string {
	if s.chosen != "" {
		return s.chosen
	}
	for _, p := range s.projects {
		if !p.Absent && p.Root != "" {
			return p.Root
		}
	}
	if s.lib != nil {
		for _, p := range s.lib.Paths {
			if p != "" {
				return p
			}
		}
	}
	return ""
}

func (s *shell) rereadProject(root string) {
	if s.remote != nil {
		s.remote.list()
		return
	}
	if root == "" {
		return
	}
	sep := string(filepath.Separator)
	var dirs []string
	for dir := range s.cache {
		if dir == root || strings.HasPrefix(dir, root+sep) {
			dirs = append(dirs, dir)
		}
	}
	listed, errs := doc.ReadDirs(dirs, root, s.listOf(root))
	for dir := range errs {
		delete(s.cache, dir)
	}
	for dir, entries := range listed {
		s.cache[dir] = entries
	}
}

func (s *shell) syncActions() {
	if s.actions == nil {
		return
	}
	root := s.chosenProject()
	if root == "" {
		s.actions.Set("", false, false, false, false)
		return
	}
	v := library.View{}
	if s.lib != nil {
		v = s.lib.View(root)
	}
	s.actions.Set(filepath.Base(root), v.ShowDot, v.ShowIgnored, v.Names, !v.AllDirs)
}

func (s *shell) onProjectView(showDot, showIgnored bool) {
	if s.lib == nil {
		return
	}
	for _, root := range s.projectRoots() {
		v := s.lib.View(root)
		v.ShowDot = showDot
		v.ShowIgnored = showIgnored
		s.lib.SetView(root, v)
		s.rereadProject(root)
	}
	s.save()
	s.refresh()
}

func (s *shell) toggleRail() {
	if s.railSplit == nil {
		return
	}
	s.railSplit.Toggle()
	s.fillRail()
}

func (s *shell) documentColumn() widget.Widget {
	s.pair = ui.NewPair(nil, nil)
	s.pair.Tree = s.layoutTree()
	s.pair.SetTheme(s.workspaceTheme())
	for _, id := range s.layout.Leaves() {
		s.pair.Attach(id, s.paneWidget(id))
	}
	s.pair.OnChange = s.saveSession
	s.pair.OnFocus = func(id int) {
		if id != s.focus {
			s.activatePane(id)
		}
	}
	s.cmdLine = ui.NewCommandLine()
	s.cmdLine.SetTheme(s.workspaceTheme())
	children := []widget.Widget{primitives.Expanded(s.pair)}
	if s.console != nil {
		s.console.SetTheme(s.workspaceTheme())
		children = append(children, s.console)
	}
	column := primitives.Box(append(children, s.cmdLine)...)
	s.rail = ui.NewRail(s.jump, s.follow)
	if s.idx != nil && (s.remote == nil || s.remote.history != nil) {
		s.rail.OnMention = s.openMention
	}
	s.rail.SetTheme(s.workspaceTheme())
	s.railSplit = ui.NewSplit(s.rail, s.organiserColumn(column), 300)
	s.railSplit.SetTheme(s.workspaceTheme())
	s.railSplit.SetRight(true)
	s.railSplit.Toggle()
	s.syncTabs()
	return s.railSplit
}

func (s *shell) syncDocuments() {
	if s.watch == nil {
		return
	}
	saved := make(map[string]string, len(s.docs))
	for _, d := range s.docs {
		if d.buf != nil && d.path != "" { // a report tab has no file to watch
			saved[d.path] = d.buf.Saved()
		}
	}
	s.watch.Documents(saved)
}

func (s *shell) receiveFile(path string, file watch.File) bool {
	i := s.indexOf(path)
	if i < 0 {
		return false
	}
	d := &s.docs[i]
	if d.buf == nil {
		return false
	}
	wasMissing := d.missing
	d.missing = file.Missing
	focused := s.docPath == path
	if file.Missing {
		d.pending = nil
		if focused {
			s.line3.Set(s.modeLine())
			s.syncAction()
		}
		return true
	}
	if s.liveMerge(i, file.Text) {
		return true
	}
	if focused {
		changed := s.onDisk(file.Text)
		if wasMissing {
			s.line3.Set(s.modeLine())
			s.syncAction()
		}
		if !changed && !wasMissing {
			return false
		}
	} else if file.Text == d.buf.Text() {
		d.buf.MarkSaved()
		d.pending = nil
	} else if d.buf.Dirty() {
		if file.Text != d.buf.Saved() {
			d.pending = &file.Text
		} else {
			d.pending = nil
		}
	} else {
		d.buf = edit.New(file.Text)
		d.pending = nil
	}
	// Refresh any other visible copy without transferring keyboard focus.
	for _, pane := range s.layoutTree().Leaves() {
		p := s.paneAt(pane)
		idx := p.active
		if idx != i || pane == s.focus && (focused || s.viewing != "") {
			continue
		}
		page, ed := p.page, p.editor
		if ed != nil && ed.Buffer() != d.buf {
			ed.UseBuffer(d.buf)
		}
		if page != nil && page.Buffer() != d.buf {
			page.UseBuffer(d.buf)
			page.SetPath(path)
			page.SetSource(filepath.Dir(path), doc.Render(path, []byte(d.buf.Text())))
		}
	}
	s.syncTabs()
	return true
}
