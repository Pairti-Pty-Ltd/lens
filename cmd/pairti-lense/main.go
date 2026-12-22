// Pairti Lens build 0: several project folders, one rendered Markdown file.
package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/agent"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/gitlog"
	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
	"pairti-lense/internal/project"
	"pairti-lense/internal/report"
	"pairti-lense/internal/session"
	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
	"pairti-lense/internal/watch"
)

func (s *shell) initWidgets() {
	look := s.workspaceTheme()
	s.side = ui.NewSidebar(s.onItem)
	s.wireSidebar()
	s.side.SetTheme(look)
	s.menu = ui.NewTreeMenu(s.onTreeMenu)
	s.menu.SetTheme(look)
	s.tabMenu = ui.NewTabMenu(s.onTabMenu)
	s.tabMenu.SetTheme(look)
	s.palette = ui.NewPalette(s.askIndex, s.openHit)
	s.palette.SetTheme(look)
	s.actions = ui.NewProjectActions(s.onProjectView)
	s.actions.OnNames(s.onFileNames)
	s.actions.OnDocs(s.onDocs)
	s.actions.SetTheme(look)
	s.line1 = state.NewSignal(s.idleLine())
	s.line2 = state.NewSignal("")
	s.line3 = state.NewSignal("")
	s.initPane(0)
	s.words = state.NewSignal("")
	s.chars = state.NewSignal("")
	s.caret = state.NewSignal("")
	s.foot = state.NewSignal("")
	s.holdSave = true
	s.restoreDocs(s.boot)
	if s.boot.RestoreTree {
		s.expanded = map[string]bool{}
		for _, p := range s.boot.Expanded {
			p = strings.TrimSpace(p)
			if p != "" {
				s.expanded[p] = true
			}
		}
	}
	s.holdSave = false
	s.act = ui.NewAction(s.pick)
	s.act.SetTheme(look)
	s.mode = ui.NewViewSegment(s.pick)
	s.mode.SetTheme(look)
	s.side.SetItems(s.items())
	s.syncActions()

}

// wireSidebar connects the file tree's clicks, menu and drag to the shell.
func (s *shell) wireSidebar() {
	s.side.OnChevron(s.onChevron)
	s.side.OnTab(s.openTab)
	s.side.OnMenu(s.showTreeMenu)
	s.side.OnOrder(func(it ui.Item, dir int) {
		s.book.Move(it.Note, it.Rel, dir)
		s.saveReports()
		s.refresh()
	})
	s.side.OnDrag(func(ui.Item) bool { return s.organiserShown() }, s.dragNote)
}

type consolePanel interface {
	widget.Widget
	widget.Focusable
	Open() bool
	Start(string, func()) error
	StartInFolder(string, func()) error
	SetOpen(bool)
	Paste(string)
	Close()
	Pump() bool
	SetTheme(theme.Theme)
}

type shell struct {
	revealedFolder   string
	shownPath        string // document last revealed in the tree
	applyChrome      func(theme.Theme)
	platformChrome   func(theme.Theme)
	readingPreset    theme.ReadingPreset
	readingWidth     theme.ReadingWidth
	saveReadingTheme func(string) error
	saveReadingWidth func(string) error
	diagramWorker    *ui.DiagramWorker
	documentPane
	panes  map[int]*documentPane
	layout *session.Pane
	remote *browserFiles

	finderOpens     []string // delivered on AppKit’s main thread, applied in the next platform update
	files           fileActions
	recent          []string
	menuContext     *widget.ContextImpl
	clipboard       widget.ClipboardProvider
	lastEditorStats struct {
		buffer     *edit.Buffer
		text, path string
		pane       int
		raw        bool
	}
	lib              *library.Library
	libPath          string
	projects         []doc.Project
	cache            map[string][]doc.DirEntry
	expanded         map[string]bool
	searchSaved      map[string]bool
	externalFile     string
	filterField      *textfield.Widget
	filter           string
	chosen           string
	editing          bool
	look             theme.Theme
	base             theme.Theme
	hideRawNumbers   bool
	formattedNumbers bool
	zoomIndex        int
	zoomCtl          *ui.Zoom
	imgScaleIndex    int
	imgScaleCtl      *ui.Zoom
	themePath        string
	docPath          string
	docRel           string
	docProject       string
	buf              *edit.Buffer

	side *ui.Sidebar
	pane *ui.SidePane

	act      *ui.Action
	mode     *ui.Segment
	watch    *watch.Watch
	line1    state.Signal[string]
	line2    state.Signal[string]
	line3    state.Signal[string]
	words    state.Signal[string]
	chars    state.Signal[string]
	caret    state.Signal[string]
	foot     state.Signal[string]
	transfer string
	split    *ui.Split

	actions *ui.ProjectActions

	docs []openDoc

	focus  int
	hist   []ui.Item
	histAt int
	nav    bool

	pair         *ui.Pair
	rail         *ui.Rail
	railSplit    *ui.Split
	cmdLine      *ui.CommandLine
	console      consolePanel
	toolbar      *primitives.BoxWidget
	tools        *ui.ToolBar
	exportBtn    *ui.ToolBar
	sheet        *ui.ExportSheet
	menu         *ui.TreeMenu
	tabMenu      *ui.TabMenu
	palette      *ui.Palette
	indexChanged atomic.Bool
	indexRun     indexRun
	idx          *index.Index
	replaced     replacedDoc

	armFocus      bool
	wake          func()
	now           func() time.Time // glow clock; nil is the wall clock
	railPath      string
	agent         *agent.Hub
	mcpSrv        *http.Server
	mcpURL        string
	mcpToken      string
	mcpErr        string
	mcpHelp       *ui.MCPHelp
	mcpAsk        atomic.Bool
	quitAsked     atomic.Bool
	quit          func()
	refreshMenu   func()
	menusDirty    bool
	exportRoot    string
	exportName    string
	reportMode    bool
	diff          *historyComparison
	histMode      bool
	histRepo      bool
	histMore      bool
	histScopeBar  *ui.ModeBar
	reportPick    string
	reportRoot    string
	reportOpen    map[string]bool
	reports       *ui.ReportBar           // the retired browser Reports tab's project choice; no window builds it
	books         map[string]project.Book // each project's reports, for the file tree
	reportShut    map[string]bool         // projects whose Reports folder is closed
	renameRoot    string
	viewing       string
	book          project.Book
	organiser     *ui.Organiser
	orgSplit      *ui.Split
	reportStarts  []int // Reading line where each note of the open report starts.
	commits       []gitlog.Commit
	histRoot      string
	histRel       string
	histErr       string
	histOpen      map[string]bool
	histFiles     map[string][]string
	branch        string
	branchFor     string
	rename        *ui.Rename
	renameID      string
	renameAsk     atomic.Bool
	sessionPath   string
	boot          session.State
	holdSave      bool
	openSavedHook func(path string) // tests: runs after a restored note opens
	filterScan    *filterScan
	paletteAsync  paletteSearch
	readDirHook   func(dir, root string, opt doc.List) ([]doc.DirEntry, error)
}

// replacedDoc is the tab a tree click displaced. A double click puts it back.
type replacedDoc struct {
	path  string
	index int
	doc   openDoc
	at    time.Time
}

// openDoc is one tab. The focused tab's fields also live on the shell.
type openDoc struct {
	path, rel, project string
	buf                *edit.Buffer
	editing            bool
	pending            *string
	missing            bool
	glow               *ui.Glow // outside change still to show or fading
	// A report tab has no file: path is empty and report is the report's ID
	// in reportRoot's book. Its buffer is the joined reading, read-only, and
	// starts is the reading line where each note begins.
	report, reportRoot string
	starts             []int
}

func (s *shell) rescan() {
	s.cancelFilterScan()
	s.invalidateMenus()
	s.projects = s.projects[:0]
	s.cache = map[string][]doc.DirEntry{}
	s.expanded = map[string]bool{}
	s.books = nil
	s.syncProjectList()
	s.kickIndex()
	s.syncWatch()
}

// syncProjectList retains each loaded tree and initializes only new or returning roots.
func (s *shell) syncProjectList() {
	known := make(map[string]doc.Project, len(s.projects))
	for _, project := range s.projects {
		known[project.Root] = project
	}
	projects := make([]doc.Project, 0, len(s.lib.Paths))
	for _, root := range s.lib.Paths {
		project, exists := known[root]
		if !exists || project.Absent {
			entries, err := s.readDirFn()(root, root, s.listOf(root))
			project = doc.Project{Name: filepath.Base(root), Root: root, Absent: err != nil}
			if err == nil {
				s.cache[root] = entries
				if !exists {
					s.expanded[root] = true
					if s.searchSaved != nil {
						s.searchSaved[root] = true
					}
				}
			}
		}
		projects = append(projects, project)
	}
	s.projects = projects
}

func (s *shell) save() {
	if s.libPath == "" {
		return
	}
	if err := s.lib.Save(s.libPath); err != nil {
		s.showMessage(err.Error())
	}
}

func (s *shell) refresh() {
	s.refreshSidebar()
	s.syncOrganiser()
	s.syncReportBar()
	s.syncActions()
}

// applyTreeWatch applies one watcher batch. Dirs are the project roots under
// which something changed, not the folders whose listings changed. Paths name
// those files. Cache entries from the file up to the nearest expanded folder
// are dropped. That expanded folder is listed again, because a collapsed row
// inside it appears and disappears with the documents under it. The sidebar
// paints only when the rows differ. The open note is left alone.
func (s *shell) applyTreeWatch(changes watch.Changes) {
	if changes.Rescan {
		clear(s.cache)
		for i, p := range s.projects {
			s.projects[i].Absent = library.Absent(p.Root)
			delete(s.books, p.Root)
		}
		s.refreshSidebar()
		s.kickIndexRoots(nil)
		s.reloadImages()
		return
	}
	relist := false
	for _, path := range changes.Paths {
		if s.expanded[path] {
			delete(s.cache, path)
			relist = true
		}
		dir := filepath.Dir(path)
		for {
			if dir == "" || dir == "." {
				break
			}
			delete(s.cache, dir)
			delete(s.books, dir)
			if s.expanded[dir] {
				relist = true
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if len(changes.Paths) == 0 {
		for dir := range changes.Dirs {
			if s.expanded[dir] {
				delete(s.cache, dir)
				relist = true
			}
		}
	}
	for i, p := range s.projects {
		if !changes.Dirs[p.Root] {
			continue
		}
		absent := library.Absent(p.Root)
		if absent == p.Absent {
			continue
		}
		s.projects[i].Absent = absent
		delete(s.books, p.Root)
		delete(s.cache, p.Root)
		relist = true
	}
	if relist {
		s.refreshSidebar()
	}
	if len(changes.Paths) > 0 {
		s.kickIndexPaths(changes.Paths)
	}
	s.reloadImages()
}

func (s *shell) refreshSidebar() {
	if s.side == nil {
		return
	}
	s.side.SetItems(s.items())
}

func (s *shell) setFilter(v string) {
	prev := strings.TrimSpace(s.filter)
	next := strings.TrimSpace(v)
	s.filter = v
	if next == prev {
		s.refresh()
		return
	}
	if prev == "" && next != "" {
		s.searchSaved = copyExpanded(s.expanded)
	}
	if next == "" {
		s.cancelFilterScan()
		if s.searchSaved != nil {
			s.expanded = s.searchSaved
			s.searchSaved = nil
		}
		s.refresh()
		s.syncWatch()
		return
	}
	if s.searchSaved != nil {
		s.expanded = copyExpanded(s.searchSaved)
	}
	q := strings.ToLower(next)
	if s.wake != nil {
		s.openMatchesCached(q)
		s.startFilterScan()
	} else {
		s.openMatches(q)
	}
	s.refresh()
	s.syncWatch()
}

func copyExpanded(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (s *shell) openMatches(q string) {
	for _, p := range s.projects {
		if p.Absent || p.Root == "" {
			continue
		}
		if s.markMatch(p.Root, p.Root, q) {
			s.expanded[p.Root] = true
		}
	}
}

func (s *shell) markMatch(dir, root, q string) bool {
	hit := false
	for _, e := range s.ensureListed(dir, root) {
		if e.More {
			continue
		}
		if e.IsDir {
			if s.markMatch(e.Abs, root, q) {
				s.expanded[e.Abs] = true
				hit = true
			}
			continue
		}
		if s.fileMatch(e, q) {
			hit = true
		}
	}
	return hit
}

func (s *shell) ensureListed(dir, root string) []doc.DirEntry {
	if entries, ok := s.cache[dir]; ok {
		return entries
	}
	entries, err := doc.ReadDir(dir, root, s.listOf(root))
	if err != nil {
		return nil
	}
	s.cache[dir] = entries
	return entries
}

func (s *shell) fileMatch(e doc.DirEntry, q string) bool {
	if strings.HasPrefix(q, "#") {
		return s.tagged(e.Abs, strings.TrimPrefix(q, "#"))
	}
	blob := strings.ToLower(e.Name + "\n" + e.Title + "\n" + e.Rel)
	return strings.Contains(blob, q)
}

func (s *shell) openProjectFolder(dir string) {
	if dir == "" {
		return
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		s.showMessage(dir + " is not a folder")
		return
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		s.fileError(err)
		return
	}
	if err := s.lib.Add(dir); err != nil {
		s.fileError(err)
		return
	}
	s.chosen = dir
	s.reloadProjects()
	s.save()
	s.refresh()
	s.rememberPath(dir)
}

// reloadProjects applies a library or file change without resetting the writer's open folders.
func (s *shell) reloadProjects() {
	s.syncProjectList()
	if s.searchSaved != nil {
		s.cancelFilterScan()
		s.startFilterScan()
	}
	s.invalidateMenus()
	s.kickIndex()
	s.syncWatch()
}

func (s *shell) removeChosen() {
	root := s.chosen
	if root == "" {
		return
	}
	for _, d := range s.docs {
		if strings.HasPrefix(d.path, root+string(filepath.Separator)) && d.buf != nil && d.buf.Dirty() {
			s.fileError(fmt.Errorf("save %s before removing its project", filepath.Base(d.path)))
			return
		}
	}
	s.lib.Remove(root)
	s.chosen = ""
	s.save()
	for dir := range s.cache {
		if underPath(dir, root) {
			delete(s.cache, dir)
		}
	}
	s.reloadProjects()
	s.refresh()
	// Close only this project's tabs so the other panes keep their layout and focus.
	s.dropDocs(root)
}

func (s *shell) idleLine() string {
	if s.lib == nil || len(s.lib.Paths) == 0 {
		return "Open a project folder"
	}
	return "Select a document"
}

func (s *shell) showMessage(msg string) {
	if s.line3 != nil {
		s.line3.Set(msg)
	}
	s.writeFooter()
	s.redraw()
}

func (s *shell) onItem(it ui.Item) {
	if s.histMode {
		s.onHistory(it)
		return
	}
	if s.reportMode {
		s.onReport(it)
		return
	}
	if it.Report != 0 {
		s.onReportRow(it)
		return
	}
	if it.More || it.Path == "" {
		return
	}
	if it.Dir {
		if it.Path != "" && it.Path == it.ProjectRoot {
			s.chosen = it.Path
			s.followProject(it.Path)
		}
		s.toggle(it)
		return
	}
	s.openReplacing(it)
}

// openReplacing shows the file in the focused tab.
// A file that is already open is shown. A dirty tab is left in place and the file opens beside it.
func (s *shell) openReplacing(it ui.Item) {
	if doc.IsViewed(it.Path) {
		s.openViewed(it)
		return
	}
	if s.awaitDocument(it, s.openReplacing) {
		return
	}
	s.chosen = it.ProjectRoot
	if s.side != nil {
		s.side.Select(it.Path)
	}
	s.replaced = replacedDoc{path: it.Path, index: -1, at: time.Now()}
	if i := s.indexOf(it.Path); i >= 0 {
		s.show(i)
		s.rememberPath(it.Path)
		return
	}
	i := s.focusedIndex()
	if i < 0 {
		s.open(it)
		return
	}
	s.remember()
	// A report tab is not replaced: the note opens beside it.
	if doc.IsViewed(s.docs[i].path) || s.docs[i].report != "" || s.docs[i].buf != nil && s.docs[i].buf.Dirty() || s.sharedTab(i) {
		s.open(it)
		return
	}
	prev := s.docs[i]
	src, err := s.readDocument(it.Path)
	if err != nil {
		if s.line3 != nil {
			s.line3.Set(err.Error())
			s.writeFooter()
		}
		return
	}
	s.docs[i] = openDoc{
		path:    it.Path,
		rel:     it.Rel,
		project: it.ProjectName,
		buf:     edit.New(string(src)),
	}
	s.replaced = replacedDoc{path: it.Path, index: i, doc: prev, at: time.Now()}
	s.present(it)
}

// openTab opens the file in its own tab. A double click restores the document
// the first click replaced, then opens this one beside it.
func (s *shell) openTab(it ui.Item) {
	if s.histMode {
		s.onHistory(it)
		return
	}
	if it.Report != 0 {
		s.onReportRow(it)
		return
	}
	s.undoReplace(it)
	s.open(it)
}

func (s *shell) undoReplace(it ui.Item) {
	prev := s.replaced
	s.replaced = replacedDoc{}
	if prev.path != it.Path || prev.index < 0 || prev.doc.path == "" {
		return
	}
	if time.Since(prev.at) > 500*time.Millisecond {
		return
	}
	if prev.index >= len(s.docs) || s.docs[prev.index].path != it.Path {
		return
	}
	s.docs[prev.index] = prev.doc
	s.loadPane(s.focus)
	s.applyFocus()
}

func (s *shell) present(it ui.Item) {
	s.loadPane(s.focus)
	s.applyFocus()
	s.focusDoc()
	s.noteHist(it)
	s.rememberPath(it.Path)
	if s.lib != nil && s.lib.OpenRaw && doc.IsMarkdown(it.Path) {
		s.showRaw(true)
	}
	s.saveSession()
	s.redraw()
}

func (s *shell) toggle(it ui.Item) {
	if virtualRow(it) {
		return
	}
	if s.expanded[it.Path] {
		s.expanded[it.Path] = false
		s.refresh()
		s.syncWatch()
		return
	}
	s.expanded[it.Path] = true
	if _, ok := s.cache[it.Path]; !ok {
		entries, err := doc.ReadDir(it.Path, it.ProjectRoot, s.listOf(it.ProjectRoot))
		if err != nil {
			s.showMessage(err.Error())
			s.expanded[it.Path] = false
			return
		}
		s.cache[it.Path] = entries
	}
	s.refresh()
	s.saveSession()
	s.syncWatch()
}

func (s *shell) syncWatch() {
	if s.watch == nil {
		return
	}
	var roots []string
	for _, p := range s.projects {
		roots = append(roots, p.Root)
	}
	s.watch.Tree(roots)
	s.syncDocuments()
}

func (s *shell) open(it ui.Item) {
	if doc.IsViewed(it.Path) {
		s.openViewed(it)
		return
	}
	if s.awaitDocument(it, s.open) {
		return
	}
	s.chosen = it.ProjectRoot
	if s.side != nil {
		s.side.Select(it.Path)
	}
	if i := s.indexOf(it.Path); i >= 0 {
		s.show(i)
		s.rememberPath(it.Path)
		return
	}
	src, err := s.readDocument(it.Path)
	if err != nil {
		if s.buf != nil {
			s.fileError(err)
			return
		}
		s.docPath = ""
		s.editing = false
		if frame := s.currentFrame(); frame != nil {
			frame.ShowB(false)
		}
		if s.line1 != nil {
			s.line1.Set(it.ProjectName)
		}
		if s.line2 != nil {
			s.line2.Set(doc.ShortPath(it.Rel))
		}
		if s.line3 != nil {
			s.line3.Set("Formatted")
		}
		if page := s.currentPage(); page != nil {
			page.SetBlocks([]doc.Block{{Kind: "p", Text: err.Error()}})
		}
		s.syncAction()
		return
	}
	s.remember()
	s.docs = append(s.docs, openDoc{
		path:    it.Path,
		rel:     it.Rel,
		project: it.ProjectName,
		buf:     edit.New(string(src)),
	})
	idx := len(s.docs) - 1
	s.paneAt(s.focus).active = idx
	s.loadPane(s.focus)
	s.applyFocus()
	s.focusDoc()
	s.noteHist(it)
	s.rememberPath(it.Path)
	if s.lib != nil && s.lib.OpenRaw && doc.IsMarkdown(it.Path) {
		s.showRaw(true)
	}
	s.saveSession()
	s.redraw()
}

func (s *shell) redraw() {
	if s.wake != nil {
		s.wake()
	}
}

func (s *shell) noteEdit() {
	if ed := s.currentEditor(); ed != nil && ed.Buffer() != nil {
		s.bindBuf(ed.Buffer())
	}
	if s.buf != nil {
		s.line3.Set(s.modeLine())
		s.editorStats()
	}
	s.syncAction()
	s.syncCommand()
}

func (s *shell) saveDoc() {
	s.writeDoc(false)
}

// writeDoc saves the focused document. force is :w!, which overwrites a file
// that changed on disk instead of stopping at the conflict.
func (s *shell) writeDoc(force bool) {
	if s.docPath == "" || s.buf == nil {
		return
	}
	if p := s.currentPage(); p != nil {
		p.FinishGrid()
	}
	text := s.buf.Text()
	if s.remote != nil {
		s.remote.save(s.docPath, s.buf)
		return
	}
	disk, err := doc.Read(s.docPath)
	if err != nil {
		s.fileError(err)
		return
	}
	current := string(disk)
	if s.watch != nil {
		s.watch.Observed(s.docPath, watch.File{Text: current})
	}
	if !force && current != s.buf.Saved() && current != text {
		s.receiveFile(s.docPath, watch.File{Text: current})
		if s.pendingDisk() != nil || s.buf == nil || s.buf.Saved() != current {
			return
		}
		// The outside change merged into the draft. Save the result.
		text = s.buf.Text()
	}
	if current != text {
		if err := edit.ReplaceChecked(s.docPath, current, text); err != nil {
			s.fileError(err)
			return
		}
	}
	if s.watch != nil {
		s.watch.Observed(s.docPath, watch.File{Text: text})
	}
	if i := s.indexOf(s.docPath); i >= 0 {
		s.docs[i].missing = false
	}
	s.documentSaved(s.docPath, s.buf, text)
}

// documentSaved updates the buffer which was written, even if another tab is
// now focused or the writer typed during a server save.
func (s *shell) documentSaved(path string, b *edit.Buffer, text string) {
	b.MarkSavedText(text)
	title := doc.Title([]byte(text))
	if !doc.IsMarkdown(path) || title == "" {
		title = filepath.Base(path)
	}
	s.retitle(path, title)
	if s.buf != b {
		s.syncTabs()
		s.refresh()
		return
	}
	s.setPendingDisk(nil)
	if s.idx != nil && doc.IsMarkdown(s.docPath) {
		s.idx.Put(s.docPath, s.projectRoot(), []byte(text))
	}
	doc.ForgetWiki(s.projectRoot())
	text = b.Text()
	blocks := doc.Render(path, []byte(text))
	if page := s.currentPage(); page != nil {
		reopen := page.OpenLine()
		page.SetPath(s.docPath)
		page.SetSource(filepath.Dir(s.docPath), blocks)
		if reopen > 0 {
			page.Reopen(reopen)
		}
	}
	s.line1.Set(fileTitle(s.docPath))
	s.stats(text)
	s.line3.Set(s.modeLine())
	s.syncAction()
	s.syncCommand()
	s.refresh()
	s.fillRail()
}

func (s *shell) discard() {
	if s.docPath == "" {
		return
	}
	var src []byte
	var err error
	if s.remote != nil && s.buf != nil {
		src = []byte(s.buf.Saved())
	} else {
		src, err = os.ReadFile(s.docPath)
	}
	if err != nil {
		s.showMessage(err.Error())
		return
	}
	b := edit.New(string(src))
	s.setPendingDisk(nil)
	s.editing = false
	s.bindBuf(b)
	if page := s.currentPage(); page != nil {
		page.UseBuffer(b)
	}
	if ed := s.currentEditor(); ed != nil {
		ed.UseBuffer(b)
		ed.SetFocused(false)
	}
	if fr := s.currentFrame(); fr != nil {
		fr.ShowB(false)
	}
	s.publish(string(src), "Markdown")
	s.syncCommand()
}

func (s *shell) syncAction() {
	s.syncZoomControl()
	s.syncNumberButton()
	if s.act == nil {
		return
	}
	if s.diff != nil {
		s.act.SetChoices(nil)
		s.act.SetLabel("Close diff")
		if s.mode != nil {
			s.mode.SetShown(false)
		}
		s.writeFooter()
		s.syncTabs()
		return
	}
	if s.pendingDisk() != nil {
		s.act.SetChoices([]string{"Ours", "Theirs", "Merge"})
		s.writeFooter()
		if s.mode != nil {
			s.mode.SetShown(false)
		}
		s.syncTabs()
		return
	}
	s.act.SetChoices(nil)
	if s.docPath == "" || s.buf == nil {
		s.act.SetLabel("")
		if s.mode != nil {
			s.mode.SetShown(false)
		}
		s.writeFooter()
		s.syncTabs()
		return
	}
	if s.mode != nil {
		s.mode.SetShown(true)
		if s.editing {
			s.mode.SetActive("Raw")
		} else {
			s.mode.SetActive("Formatted")
		}
	}
	if s.buf.Dirty() {
		s.act.SetLabel("Save")
	} else {
		s.act.SetLabel("")
	}
	s.writeFooter()
	s.syncTabs()
}

func (s *shell) tick(ctx widget.Context) {
	if s.diagramWorker != nil && s.diagramWorker.Changed() {
		for _, id := range s.layoutTree().Leaves() {
			if page := s.paneAt(id).page; page != nil {
				page.RefreshPendingDiagrams()
			}
		}
	}
	if msg, changed := report.Transfer(); changed {
		s.transfer = msg
		s.writeFooter()
		if ctx != nil {
			ctx.Invalidate()
		}
	}
	for _, id := range s.layoutTree().Leaves() {
		for _, review := range s.paneAt(id).pdfViews {
			review.Pump()
		}
		for _, view := range s.paneAt(id).imageViews {
			view.Pump()
		}
	}
	if s.armFocus {
		s.armFocus = false
		if s.console != nil && s.console.Open() && s.console.IsFocused() {
			ctx.RequestFocus(s.console)
		} else if pdf := s.activePDF(); pdf != nil {
			ctx.RequestFocus(pdf)
		} else if img := s.activeImage(); img != nil {
			ctx.RequestFocus(img)
		} else if s.diff != nil {
			ctx.RequestFocus(s.diff.scroll)
		} else if s.editing {
			if ed := s.currentEditor(); ed != nil {
				ctx.RequestFocus(ed)
			}
		} else if p := s.currentPage(); p != nil && p.IsFocusable() {
			ctx.RequestFocus(p)
		}
	}
	edited := s.receiveDiff()
	if s.indexChanged.Swap(false) {
		s.fillMentions()
		edited = true
	}
	if s.receiveFilterScan() {
		edited = true
	}
	if s.receivePaletteHits() {
		edited = true
	}
	if s.remote != nil && s.remote.history != nil && s.remote.history.receive() {
		edited = true
	}
	if s.drainAgent() {
		edited = true
	}
	if s.pumpGlows(ctx) {
		edited = true
	}
	if s.watch != nil {
		changes := s.watch.Take()
		for path, file := range changes.Files {
			if s.receiveFile(path, file) {
				edited = true
			}
		}
		if changes.Rescan || len(changes.Dirs) > 0 || len(changes.Paths) > 0 {
			// A tree batch must not invalidate the window. That re-records
			// the open note. The sidebar paints itself when its rows change.
			s.applyTreeWatch(changes)
		}
	}
	if s.mcpAsk.Swap(false) && s.mcpHelp != nil {
		s.mcpHelp.SetTheme(s.workspaceTheme())
		s.mcpHelp.Show(s.mcpURL, s.mcpToken, s.mcpErr)
		edited = true
	}
	if s.renameAsk.Swap(false) && s.rename != nil {
		name := ""
		for _, r := range s.bookOf(s.renameRoot).Reports {
			if r.ID == s.renameID {
				name = r.Name
			}
		}
		if s.renameRoot == "" {
			if r := s.bookReport(s.renameID); r != nil {
				name = r.Name
			}
		}
		s.rename.SetTheme(s.workspaceTheme())
		s.rename.Show(name)
		if ctx != nil {
			ctx.RequestFocus(s.rename.Field())
		}
		edited = true
	}
	if s.console != nil && s.console.Pump() {
		edited = true
	}
	if s.syncChromeLayers() {
		edited = true
	}
	if edited {
		ctx.Invalidate()
	}
}

// The native compositor places child textures above the root texture. Paint
// chrome into the root while a Lens overlay is drawn there, to keep its z-order.
func (s *shell) syncChromeLayers() bool {
	if runtime.GOOS != "darwin" || s.toolbar == nil {
		return false
	}
	cache := !s.menuModal() && !ui.TooltipVisible()
	side := cache && s.split.Shown()
	if s.toolbar.IsRepaintBoundary() == cache && s.pane.IsRepaintBoundary() == side {
		return false
	}
	s.toolbar.SetRepaintBoundary(cache)
	s.pane.SetRepaintBoundary(side)
	return true
}

func (s *shell) onDisk(text string) bool {
	if s.docPath == "" || s.buf == nil {
		return false
	}
	if text == s.buf.Saved() && s.pendingDisk() == nil {
		return false
	}
	if text == s.buf.Text() {
		s.setPendingDisk(nil)
		if s.buf.Dirty() {
			s.buf.MarkSaved()
		}
		s.syncAction()
		s.publish(text, s.modeLine())
		return true
	}
	if !s.buf.Dirty() {
		s.adopt(text)
		return true
	}
	if text == s.buf.Saved() {
		s.setPendingDisk(nil)
		s.line3.Set(s.modeLine())
		s.syncAction()
		return true
	}
	s.setPendingDisk(&text)
	s.line3.Set("Changed on disk")
	s.syncAction()
	return true
}

func (s *shell) parkCaret(page *ui.Page, line int) {
	if page == nil || s.buf == nil {
		return
	}
	n := len(s.buf.Lines())
	if n < 1 {
		n = 1
	}
	if line < 1 || line > n {
		line = s.buf.CaretLine() + 1
	}
	if line < 1 {
		line = 1
	}
	if line > n {
		line = n
	}
	s.buf.Place(line-1, s.buf.CaretCol())
	page.Reopen(line)
	page.SetFocused(true)
}

func (s *shell) showRaw(on bool) {
	if s.docPath == "" || s.buf == nil {
		return
	}
	page, ed := s.currentPage(), s.currentEditor()
	if page != nil && ed != nil && (on != s.editing || page.Buffer() != s.buf) {
		if on {
			page.FinishGrid()
			anchor := page.Passage()
			ed.UseBuffer(s.buf)
			ed.RestorePassage(anchor)
		} else {
			anchor := ed.Passage()
			page.UseBuffer(s.buf)
			page.SetPath(s.docPath)
			page.SetSource(filepath.Dir(s.docPath), doc.Render(s.docPath, []byte(s.buf.Text())))
			page.ResumeFormatted(anchor)
		}
	}
	s.editing = on
	s.paneAt(s.focus).raw = on
	if ed != nil {
		if on && ed.Buffer() != s.buf {
			ed.UseBuffer(s.buf)
		}
		ed.SetFile(s.docPath)
		ed.SetFocused(on)
	}
	if fr := s.currentFrame(); fr != nil {
		fr.ShowB(on)
	}
	if s.line3 != nil {
		s.line3.Set(s.modeLine())
	}
	s.stats(s.buf.Text())
	s.syncAction()
	s.focusDoc()
	s.saveSession()
}

func (s *shell) focusDoc() {
	if s.console != nil {
		s.console.SetFocused(false)
	}
	s.armFocus = true
}

func (s *shell) pick(label string) {
	pending := s.pendingDisk()
	switch label {
	case "Close diff":
		s.closeDiff()
		s.syncAction()
		s.syncCommand()
		s.focusDoc()
	case "Formatted":
		s.showRaw(false)
	case "Raw":
		s.showRaw(true)
	case "Save":
		s.saveDoc()
	case "Ours":
		if pending == nil {
			return
		}
		s.buf.SetSaved(*pending)
		s.setPendingDisk(nil)
		s.line3.Set("Unsaved")
		s.syncAction()
	case "Theirs":
		if pending == nil {
			return
		}
		s.adopt(*pending)
	case "Merge":
		if pending == nil || s.buf == nil {
			return
		}
		s.mergeDisk(*pending)
	}
}

func (s *shell) adopt(text string) {
	b := edit.New(text)
	s.setPendingDisk(nil)
	s.bindBuf(b)
	if ed := s.currentEditor(); ed != nil {
		ed.UseBuffer(b)
	}
	s.line3.Set(s.modeLine())
	s.publish(text, s.line3.Get())
}

func (s *shell) mergeDisk(disk string) {
	merged, n := edit.Merge(s.buf.Saved(), s.buf.Text(), disk)
	b := edit.New(merged)
	b.SetSaved(disk)
	s.setPendingDisk(nil)
	s.bindBuf(b)
	if ed := s.currentEditor(); ed != nil {
		ed.UseBuffer(b)
	}
	status := "Markdown"
	if n > 0 {
		s.editing = true
		if ed := s.currentEditor(); ed != nil {
			ed.SetFocused(true)
		}
		if fr := s.currentFrame(); fr != nil {
			fr.ShowB(true)
		}
		status = conflictLine(n)
	} else if b.Dirty() {
		status = "Unsaved"
	}
	s.publish(merged, status)
}

func (s *shell) publish(text, status string) {
	blocks := doc.Render(s.docPath, []byte(text))
	s.refreshPeerViews(blocks)
	if page := s.currentPage(); page != nil {
		line := page.OpenLine()
		page.UseBuffer(s.buf)
		page.SetPath(s.docPath)
		page.SetSource(filepath.Dir(s.docPath), blocks)
		s.parkCaret(page, line)
	}
	s.stats(text)
	title := ""
	if doc.IsMarkdown(s.docPath) {
		title = doc.Title([]byte(text))
	}
	if title == "" {
		title = filepath.Base(s.docPath)
	}
	s.retitle(s.docPath, title)
	if s.docPath != "" {
		s.line1.Set(fileTitle(s.docPath))
	}
	s.line2.Set(doc.ShortPath(s.docRel))
	s.line3.Set(status)
	s.syncAction()
	s.refresh()
	s.fillRail()
}

func conflictLine(n int) string {
	if n == 1 {
		return "1 conflict"
	}
	return strconv.Itoa(n) + " conflicts"
}

func (s *shell) retitle(path, title string) {
	for dir, entries := range s.cache {
		for i := range entries {
			if entries[i].Abs == path {
				entries[i].Title = title
				s.cache[dir] = entries
				return
			}
		}
	}
}

func (s *shell) items() []ui.Item {
	if len(s.projects) == 0 {
		return []ui.Item{{Label: "Open a project folder"}}
	}
	if s.reportMode {
		return s.reportItems()
	}
	if s.histMode {
		return s.historyItems()
	}
	q := strings.ToLower(strings.TrimSpace(s.filter))
	var hits map[string]bool
	if q != "" {
		hits = map[string]bool{}
	}
	var out []ui.Item
	hasProject := false
	for _, p := range s.projects {
		if p.Absent {
			continue
		}
		hasProject = true
		// A project with reports stays under a filter, so its Reports folder does.
		if q != "" && !strings.Contains(strings.ToLower(p.Name), q) && !s.hasReports(p.Root) && !s.branchHitMemo(p.Root, q, hits) {
			continue
		}
		out = append(out, ui.Item{
			Label:       p.Name,
			Path:        p.Root,
			ProjectRoot: p.Root,
			ProjectName: p.Name,
			Dir:         true,
			Expanded:    s.expanded[p.Root],
		})
		if !s.expanded[p.Root] {
			continue
		}
		out = append(out, s.reportFolderItems(p)...)
		out = append(out, s.walk(p.Root, p, 1, q, hits)...)
	}
	if !hasProject {
		return []ui.Item{{Label: "Open a project folder"}}
	}
	disambiguateDirs(out)
	return out
}

// disambiguateDirs adds the parent folder in parentheses when two visible
// directories share a name, the way Zettlr labels a second docs folder.
func disambiguateDirs(items []ui.Item) {
	counts := map[string]int{}
	for _, it := range items {
		if !it.Dir || it.Path == "" || it.Report != 0 {
			continue
		}
		counts[strings.ToLower(filepath.Base(it.Path))]++
	}
	for i, it := range items {
		if !it.Dir || it.Path == "" || it.Report != 0 {
			continue
		}
		base := filepath.Base(it.Path)
		if counts[strings.ToLower(base)] < 2 {
			continue
		}
		parent := filepath.Base(filepath.Dir(it.Path))
		if parent == "" || parent == "." || parent == string(filepath.Separator) {
			continue
		}
		items[i].Label = base + " (" + parent + ")"
	}
}

func (s *shell) walk(dir string, p doc.Project, depth int, q string, hits map[string]bool) []ui.Item {
	var entries []doc.DirEntry
	if q != "" && s.wake != nil {
		entries = s.cache[dir]
	} else {
		entries = s.ensureListed(dir, p.Root)
	}
	if q == "" && s.externalFile != "" && s.externalFile == s.docPath && p.Root == s.chosen {
		entries = includeTreePath(entries, dir, p.Root, s.externalFile, false)
	}
	if q == "" && s.revealedFolder != "" && s.side != nil && s.side.Selected() == s.revealedFolder && p.Root == s.chosen {
		entries = includeTreePath(entries, dir, p.Root, s.revealedFolder, true)
	}
	var out []ui.Item
	shown := 0
	for _, e := range entries {
		if e.More {
			out = append(out, ui.Item{Depth: depth, Label: e.Title, More: true})
			continue
		}
		if e.IsDir {
			if q != "" && !strings.Contains(strings.ToLower(e.Name), q) && !s.branchHitMemo(e.Abs, q, hits) {
				continue
			}
			out = append(out, ui.Item{
				Depth: depth, Label: e.Name, Path: e.Abs, Rel: e.Rel,
				ProjectRoot: p.Root, ProjectName: p.Name,
				Dir: true, Expanded: s.expanded[e.Abs],
			})
			shown++
			if s.expanded[e.Abs] {
				out = append(out, s.walk(e.Abs, p, depth+1, q, hits)...)
			}
			continue
		}
		if strings.HasPrefix(q, "#") {
			if !s.tagged(e.Abs, strings.TrimPrefix(q, "#")) {
				continue
			}
		} else if q != "" && !strings.Contains(strings.ToLower(e.Title), q) && !strings.Contains(strings.ToLower(e.Name), q) && !strings.Contains(strings.ToLower(e.Rel), q) {
			continue
		}
		out = append(out, ui.Item{
			Depth: depth, Label: s.fileLabel(p.Root, e), Path: e.Abs, Rel: e.Rel,
			ProjectRoot: p.Root, ProjectName: p.Name,
		})
		shown++
	}
	if q == "" && shown == 0 {
		out = append(out, ui.Item{Depth: depth, Label: "No visible files"})
	}
	return out
}

func (s *shell) fileLabel(root string, e doc.DirEntry) string {
	if s.lib != nil && s.lib.View(root).Names {
		if e.Name != "" {
			return e.Name
		}
	}
	if e.Title != "" {
		return e.Title
	}
	return e.Name
}

func (s *shell) onDocs(docs bool) {
	if s.lib == nil {
		return
	}
	for _, root := range s.projectRoots() {
		v := s.lib.View(root)
		v.AllDirs = !docs
		s.lib.SetView(root, v)
		s.rereadProject(root)
	}
	s.save()
	s.refresh()
}

func (s *shell) onFileNames(names bool) {
	if s.lib == nil {
		return
	}
	for _, root := range s.projectRoots() {
		v := s.lib.View(root)
		v.Names = names
		s.lib.SetView(root, v)
	}
	s.save()
	s.refresh()
}

func (s *shell) projectRoots() []string {
	var roots []string
	seen := map[string]bool{}
	for _, p := range s.projects {
		if p.Root == "" || p.Absent || seen[p.Root] {
			continue
		}
		seen[p.Root] = true
		roots = append(roots, p.Root)
	}
	if len(roots) == 0 && s.lib != nil {
		for _, p := range s.lib.Paths {
			if p != "" && !seen[p] {
				seen[p] = true
				roots = append(roots, p)
			}
		}
	}
	return roots
}

func (s *shell) tagged(path, tag string) bool {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return false
	}
	if s.lib != nil && s.lib.HasTag(path, tag) {
		return true
	}
	if !doc.IsMarkdown(path) {
		return false
	}
	for _, have := range doc.TagsOf(path) {
		if strings.EqualFold(have, tag) {
			return true
		}
	}
	return false
}

func (s *shell) branchHitMemo(dir, q string, memo map[string]bool) bool {
	if memo != nil {
		if hit, ok := memo[dir]; ok {
			return hit
		}
	}
	hit := false
	if strings.HasPrefix(q, "#") {
		tag := strings.TrimPrefix(q, "#")
		for _, e := range s.cache[dir] {
			if !e.IsDir && s.tagged(e.Abs, tag) {
				hit = true
				break
			}
			if e.IsDir && s.branchHitMemo(e.Abs, q, memo) {
				hit = true
				break
			}
		}
	} else {
		for _, e := range s.cache[dir] {
			if strings.Contains(strings.ToLower(e.Name), q) || strings.Contains(strings.ToLower(e.Title), q) || strings.Contains(strings.ToLower(e.Rel), q) {
				hit = true
				break
			}
			if e.IsDir && s.expanded[e.Abs] && s.branchHitMemo(e.Abs, q, memo) {
				hit = true
				break
			}
		}
	}
	if memo != nil {
		memo[dir] = hit
	}
	return hit
}

func (s *shell) modeLine() string {
	if doc.IsPDF(s.docPath) {
		return "PDF"
	}
	if doc.IsImage(s.docPath) {
		return s.imageLine()
	}
	if i := s.focusedIndex(); i >= 0 && s.docs[i].path == s.docPath && s.docs[i].missing {
		return "Removed from disk"
	}
	if s.pendingDisk() != nil {
		return "Changed on disk"
	}
	if s.buf != nil && s.buf.Dirty() {
		return "Unsaved"
	}
	if s.editing || s.pageOpen() {
		switch s.modeName() {
		case "Edit", "Visual", "Visual Line", "Command":
			return s.modeName()
		default:
			return "View"
		}
	}
	if s.docPath == "" {
		return ""
	}
	return "Formatted"
}

// editorStats refreshes document-wide work only when the text or pane changes.
func (s *shell) editorStats() bool {
	cache := &s.lastEditorStats
	text := s.buf.Text()
	if cache.buffer == s.buf && cache.path == s.docPath && cache.text == text && cache.pane == s.focus && cache.raw == s.editing {
		s.setCaretStatus()
		return false
	}
	blocks := doc.Render(s.docPath, []byte(text))
	s.setStats(text, blocks)
	s.refreshPeerViews(blocks)
	cache.buffer, cache.text, cache.path = s.buf, text, s.docPath
	cache.pane, cache.raw = s.focus, s.editing
	if page := s.currentPage(); s.editing && page != nil && s.rail != nil && doc.IsMarkdown(s.docPath) {
		page.SetBlocks(blocks)
		s.rail.SetOutline(page.Outline())
	}
	return true
}

func (s *shell) stats(text string) {
	s.setStats(text, doc.Render(s.docPath, []byte(text)))
}

func (s *shell) setStats(text string, blocks []doc.Block) {
	s.lastEditorStats.buffer = nil
	if doc.IsViewed(s.docPath) {
		// A PDF or image pane has no text buffer, so there is nothing to count.
		if s.words != nil {
			s.words.Set("")
		}
		if s.chars != nil {
			s.chars.Set("")
		}
		s.setCaretStatus()
		return
	}
	n := doc.CountWords(blocks)
	if s.words != nil {
		s.words.Set(comma(n) + " words")
	}
	if s.chars != nil {
		s.chars.Set(comma(len([]rune(text))) + " characters")
	}
	s.setCaretStatus()
}

func (s *shell) setCaretStatus() {
	if s.caret == nil {
		return
	}
	if s.buf != nil && (s.editing || s.pageOpen()) {
		s.caret.Set(strconv.Itoa(s.buf.CaretLine()+1) + ":" + strconv.Itoa(s.buf.CaretCol()))
	} else {
		s.caret.Set("")
	}
}

func (s *shell) writeFooter() {
	if s.foot == nil {
		return
	}
	if s.diff != nil {
		s.foot.Set("Git diff")
		return
	}
	var parts []string
	if s.line3 != nil && s.line3.Get() != "" {
		status := s.line3.Get()
		if status == "Unsaved" || status == "Changed on disk" {
			if mode := s.modeName(); mode != "" {
				parts = append(parts, mode)
			}
		}
		parts = append(parts, status)
	}
	if s.words != nil && s.words.Get() != "" {
		parts = append(parts, s.words.Get())
	}
	if s.chars != nil && s.chars.Get() != "" {
		parts = append(parts, s.chars.Get())
	}
	if s.caret != nil && s.caret.Get() != "" {
		parts = append(parts, s.caret.Get())
	}
	if s.transfer != "" {
		parts = append(parts, s.transfer)
	}
	s.noteBranch()
	if s.branch != "" {
		parts = append(parts, s.branch)
	}
	s.foot.Set(strings.Join(parts, "   ·   "))
}

func (s *shell) noteBranch() {
	root := s.projectRoot()
	if root == "" {
		root = s.histRoot
	}
	if root == s.branchFor || s.remote != nil {
		return
	}
	s.branchFor = root
	name, err := gitlog.Branch(root)
	if err != nil {
		name = ""
	}
	s.branch = name
}

func (s *shell) noteHist(it ui.Item) {
	if s.nav || it.Path == "" {
		return
	}
	if s.histAt >= 0 && s.histAt < len(s.hist) && s.hist[s.histAt].Path == it.Path {
		return
	}
	cut := 0
	if s.histAt >= 0 {
		cut = s.histAt + 1
	}
	if cut > len(s.hist) {
		cut = len(s.hist)
	}
	s.hist = append(append([]ui.Item{}, s.hist[:cut]...), it)
	s.histAt = len(s.hist) - 1
}

func (s *shell) back() {
	if s.histAt <= 0 {
		return
	}
	s.histAt--
	s.nav = true
	s.open(s.hist[s.histAt])
	s.nav = false
}

func (s *shell) forward() {
	if s.histAt < 0 || s.histAt+1 >= len(s.hist) {
		return
	}
	s.histAt++
	s.nav = true
	s.open(s.hist[s.histAt])
	s.nav = false
}

func (s *shell) findInDoc() {
	q := strings.TrimSpace(s.filter)
	if q == "" || strings.HasPrefix(q, "#") {
		if s.line3 != nil {
			s.line3.Set("Type a search")
		}
		s.writeFooter()
		return
	}
	if s.buf == nil {
		return
	}
	line := edit.FindLine(s.buf.Text(), q, s.buf.CaretLine()+1)
	if line == 0 {
		if s.line3 != nil {
			s.line3.Set("No match")
		}
		s.writeFooter()
		return
	}
	s.buf.Place(line-1, 0)
	if p := s.currentPage(); p != nil {
		p.Reopen(line)
		p.SetFocused(true)
	}
	s.jump(line)
	if s.line3 != nil {
		s.line3.Set(q)
	}
	s.writeFooter()
	s.syncAction()
}

func (s *shell) newDoc() {
	s.newDocIn(s.projectRoot())
}

func (s *shell) newDocIn(dir string) {
	if dir == "" {
		if s.line3 != nil {
			s.line3.Set("Open a project")
		}
		s.writeFooter()
		return
	}
	name := "untitled.md"
	for n := 2; ; n++ {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			break
		}
		name = "untitled-" + strconv.Itoa(n) + ".md"
	}
	path := filepath.Join(dir, name)
	if err := createNote(path); err != nil {
		s.showMessage(err.Error())
		return
	}
	// Folders without documents are hidden, so the new note can surface its ancestors.
	root, _, _ := s.placeOf(dir)
	delete(s.cache, dir)
	for d := dir; d != root && underPath(d, root); d = filepath.Dir(d) {
		delete(s.cache, filepath.Dir(d))
	}
	s.reloadProjects()
	s.refresh()
	s.openPath(path)
	s.showFile(path)
}

func (s *shell) tagCurrent() {
	if s.lib == nil {
		return
	}
	tag := strings.TrimSpace(strings.TrimPrefix(s.filter, "#"))
	if tag == "" {
		if s.line3 != nil {
			s.line3.Set("Type a tag in Search")
		}
		s.writeFooter()
		return
	}
	if s.docPath == "" {
		if s.line3 != nil {
			s.line3.Set("Open a document")
		}
		s.writeFooter()
		return
	}
	s.lib.AddTag(s.docPath, tag)
	s.save()
	if s.line3 != nil {
		s.line3.Set("Tagged " + tag)
	}
	s.writeFooter()
	s.refresh()
}

func (s *shell) toggleOpenRaw() {
	if s.lib == nil {
		return
	}
	s.lib.OpenRaw = !s.lib.OpenRaw
	s.save()
	msg := "Opens in Formatted"
	if s.lib.OpenRaw {
		msg = "Opens in Raw"
	}
	if s.line3 != nil {
		s.line3.Set(msg)
	}
	s.writeFooter()
}

func (s *shell) insertMarkup(kind string) {
	if s.buf == nil {
		return
	}
	text := markup(kind)
	if text == "" {
		return
	}
	s.buf.InsertText(text)
	if p := s.currentPage(); p != nil {
		p.SetBlocks(doc.Render(s.docPath, []byte(s.buf.Text())))
		p.Reopen(s.buf.CaretLine() + 1)
	}
	s.syncAction()
	if s.line3 != nil {
		s.line3.Set(kind)
	}
	s.writeFooter()
}

func markup(kind string) string {
	switch kind {
	case "Code":
		return "\n```\n\n```\n"
	case "Link":
		return "[text](url)"
	case "Image":
		return "![](image)"
	case "Table":
		return "\n| Column | Column |\n| --- | --- |\n|  |  |\n"
	case "Footnote":
		return "[^1]\n\n[^1]: note\n"
	default:
		return ""
	}
}

func (s *shell) projectRoot() string {
	if s.docPath != "" {
		if root, _, _ := s.placeOf(s.docPath); root != "" {
			return root
		}
		return filepath.Dir(s.docPath)
	}
	if s.chosen != "" {
		return s.chosen
	}
	paths := s.libPaths()
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

func (s *shell) libPaths() []string {
	if s.lib == nil {
		return nil
	}
	return s.lib.Paths
}

func (s *shell) exportReport() {
	if s.docPath == "" || s.buf == nil {
		if s.line3 != nil {
			s.line3.Set("Open a document")
		}
		s.writeFooter()
		return
	}
	root := s.projectRoot()
	if root == "" {
		return
	}
	prof := report.LoadProfile(root)
	title := prof.Title
	if title == "" {
		title = doc.Title([]byte(s.buf.Text()))
	}
	date := prof.Date
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	res, err := report.CompileJob(report.Job{
		Root: root, Src: []byte(s.buf.Text()),
		Title: title, Author: prof.Author, Date: date, Template: prof.Template,
	})
	if err != nil {
		if s.line3 != nil {
			s.line3.Set(err.Error())
		}
		s.writeFooter()
		return
	}
	s.showReport(res)
}

func (s *shell) showReport(res report.Result) {
	if s.editing {
		s.showRaw(false)
	}
	var blocks []doc.Block
	for _, page := range res.Pages {
		blocks = append(blocks, doc.Block{
			Kind:  "p",
			Spans: []doc.Span{{Image: true, Link: page}},
		})
	}
	if page := s.currentPage(); page != nil && len(blocks) > 0 {
		page.UseBuffer(nil)
		page.SetSource(filepath.Dir(res.Pages[0]), blocks)
		if s.mode != nil {
			s.mode.SetActive("")
		}
	}
	msg := res.Template + " · out/report.pdf"
	if res.Note != "" {
		msg = res.Note
	}
	if len(blocks) > 0 {
		msg = "Preview · " + msg
	}
	if s.line3 != nil {
		s.line3.Set(msg)
	}
	s.writeFooter()
}

func (s *shell) zoom(dir int) {
	if s.base.Body < 1 {
		s.base = theme.WithPairtiType(s.look)
	}
	i := s.paneZoom(s.focus) + dir
	if i < 0 {
		i = 0
	}
	if i >= theme.ZoomCount() {
		i = theme.ZoomCount() - 1
	}
	label := theme.ZoomLabel(i)
	local := s.paneAt(s.focus).zoom != ""
	if local {
		s.paneAt(s.focus).zoom = label
		s.applyPaneType(s.focus)
		s.saveSession()
	} else {
		s.zoomIndex = i
		s.look = s.zoomTheme(s.focus, i)
		s.applyType()
	}
	s.syncZoomControl()
	if !local && s.themePath != "" {
		if err := theme.WriteZoom(s.themePath, label); err != nil {
			if s.line3 != nil {
				s.line3.Set(err.Error())
				s.writeFooter()
			}
			return
		}
	}
	if s.line3 != nil {
		s.line3.Set(label)
		s.writeFooter()
	}
}

func (s *shell) scaleImages(dir int) {
	i := s.imgScaleIndex + dir
	if i < 0 {
		i = 0
	}
	if i >= theme.ImageScaleCount() {
		i = theme.ImageScaleCount() - 1
	}
	s.imgScaleIndex = i
	s.applyImageScale()
	label := theme.ImageScaleLabel(i)
	if s.imgScaleCtl != nil {
		s.imgScaleCtl.SetLabel(label)
	}
	if s.themePath != "" {
		if err := theme.WriteImageScale(s.themePath, label); err != nil {
			if s.line3 != nil {
				s.line3.Set(err.Error())
				s.writeFooter()
			}
			return
		}
	}
	if s.line3 != nil {
		s.line3.Set("Images " + label)
		s.writeFooter()
	}
}

func (s *shell) applyImageScale() {
	k := theme.ImageScaleValue(s.imgScaleIndex)
	for _, id := range s.layoutTree().Leaves() {
		if page := s.paneAt(id).page; page != nil {
			page.SetImageScale(k)
		}
	}
}

func (s *shell) fitScale(id int) float32 {
	w := float32(720)
	if page := s.paneAt(id).page; page != nil && page.Bounds().Width() > 280 {
		w = page.Bounds().Width() - 68
	}
	body := float32(int(w/36 + 0.5))
	if body < 12 {
		body = 12
	}
	if body > 32 {
		body = 32
	}
	base := s.base.Body
	if base < 1 {
		base = 16
	}
	return body / base
}

func (s *shell) paneZoom(id int) int {
	if label := s.paneAt(id).zoom; label != "" {
		return theme.ZoomIndex(label)
	}
	return s.zoomIndex
}
func (s *shell) zoomTheme(id, index int) theme.Theme {
	k, fit := theme.ZoomScale(index)
	if fit {
		k = s.fitScale(id)
	}
	base := s.base
	if base.Body < 1 {
		base = theme.WithPairtiType(s.look)
	}
	return base.Scale(k)
}
func (s *shell) paneTheme(id int) theme.Theme {
	look := s.look
	if s.paneAt(id).zoom != "" {
		look = s.zoomTheme(id, s.paneZoom(id))
	}
	return s.readingPreset.Apply(look)
}
func (s *shell) syncZoomControl() {
	if s.zoomCtl != nil {
		s.zoomCtl.SetLabel(theme.ZoomLabel(s.paneZoom(s.focus)))
	}
}
func (s *shell) togglePaneZoom() {
	index := s.paneZoom(s.focus)
	linked := s.paneAt(s.focus).zoom == ""
	label := ""
	if linked {
		label = theme.ZoomLabel(index)
	}
	for _, id := range s.layoutTree().Leaves() {
		s.paneAt(id).zoom = label
	}
	if !linked {
		s.zoomIndex = index
		s.zoom(0)
	}
	s.saveSession()
	s.syncZoomControl()
	s.redraw()
}
func (s *shell) workspaceTheme() theme.Theme {
	base := s.base
	if base.Body < 1 {
		base = s.look
	}
	return s.readingPreset.Apply(base)
}

func (s *shell) applyType() {
	if s.cmdLine != nil {
		s.cmdLine.SetTheme(s.workspaceTheme())
	}
	if s.diff != nil {
		s.diff.view.SetTheme(s.readingPreset.Apply(s.look))
	}
	for _, id := range s.layoutTree().Leaves() {
		s.applyPaneType(id)
	}
}
func (s *shell) applyPaneType(id int) {
	look := s.paneTheme(id)
	p := s.paneAt(id)
	if p.tabs != nil {
		p.tabs.SetTheme(s.workspaceTheme())
	}
	if p.crumbs != nil {
		p.crumbs.SetTheme(s.workspaceTheme())
	}
	if p.page != nil {
		p.page.SetTheme(look)
		for _, view := range p.pdfViews {
			view.SetTheme(look)
			view.SetZoom(theme.ZoomScale(s.paneZoom(id)))
		}
		for _, view := range p.imageViews {
			view.SetTheme(look)
			view.SetZoom(theme.ZoomScale(s.paneZoom(id)))
		}
	}
	if p.editor != nil {
		p.editor.SetTheme(look)
	}
	if p.body != nil {
		p.body.Background(widget.Hex(look.Canvas))
		p.body.SetNeedsRedraw(true)
	}
}

func (s *shell) applyLineNumbers() {
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		if p.page != nil {
			p.page.SetLineNumbers(s.formattedNumbers)
		}
		if p.editor != nil {
			p.editor.SetLineNumbers(!s.hideRawNumbers)
		}
	}
	s.syncNumberButton()
}

func (s *shell) syncNumberButton() {
	if s.tools == nil {
		return
	}
	active := ""
	if s.showingLineNumbers() {
		active = "Line numbers"
	}
	s.tools.SetActive(active)
}

func (s *shell) toolAvailable(name string) bool {
	if s.remote != nil {
		switch name {
		case "Export":
			rep, ok := s.book.Current()
			return s.viewing != "" && s.remote.export != nil && ok && len(rep.Files) > 0
		case "Shell", "New Folder", "New Note", "New", "Open", "Remove", "Tag":
			return false
		}
	}
	switch name {
	case "New Folder", "New Note":
		return s.chosenProject() != ""
	case "Back":
		return s.histAt > 0
	case "Forward":
		return s.histAt >= 0 && s.histAt+1 < len(s.hist)
	case "Split":
		return len(s.docs) > 0
	case "Line numbers":
		return s.diff == nil && s.buf != nil && s.docPath != ""
	}
	if s.diff == nil {
		return true
	}
	switch name {
	case "Code", "Image", "Link", "Footnote", "Table", "Line numbers", "Tag", "Search", "Export", "Outline":
		return false
	}
	return true
}

func (s *shell) onTool(name string) {
	if !s.toolAvailable(name) {
		return
	}
	switch name {
	case "Files":
		s.toggleSide()
	case "Outline":
		s.toggleRail()
	case "Split":
		s.divide(s.focusedIndex(), false)
	case "Shell":
		s.toggleShell()
	case "Search":
		s.findInDoc()
	case "New":
		s.newDoc()
	case "New Note":
		s.newDocIn(s.fileActionDir())
	case "New Folder":
		dir := s.fileActionDir()
		if dir != "" && s.rename != nil {
			s.rename.Prompt("New Folder", "", func(name string) { s.createFolder(dir, name) })
			if s.menuContext != nil {
				s.menuContext.RequestFocus(s.rename.Field())
			}
			s.redraw()
		}
	case "Tag":
		s.tagCurrent()
	case "Settings":
		s.toggleOpenRaw()
	case "Line numbers":
		if s.buf == nil || s.docPath == "" {
			return
		}
		if s.editing {
			s.hideRawNumbers = !s.hideRawNumbers
		} else {
			s.formattedNumbers = !s.formattedNumbers
		}
		s.applyLineNumbers()
		s.saveSession()
	case "Back":
		s.back()
	case "Forward":
		s.forward()
	case "Code", "Link", "Image", "Table", "Footnote":
		s.insertMarkup(name)
	case "Export":
		s.openExport()
	case "Open":
		dir, err := pickFolder()
		if err != nil {
			return
		}
		s.openProjectFolder(dir)
	case "Remove":
		s.removeChosen()
	default:
		s.line3.Set(name)
		s.syncAction()
	}
}

func (s *shell) toggleSide() {
	if s.split == nil {
		return
	}
	s.split.Toggle()
	s.saveSession()
}

func (s *shell) follow(raw string) {
	if name, ok := strings.CutPrefix(raw, "wiki:"); ok {
		s.followWiki(name)
		return
	}
	if line, ok := strings.CutPrefix(raw, "#line:"); ok {
		n, err := strconv.Atoi(line)
		if err == nil && n > 0 {
			s.jump(n)
		}
		return
	}
	if frag, ok := strings.CutPrefix(raw, "#"); ok {
		s.followAnchor(frag)
		return
	}
	if path, ok := doc.DocFile(s.docRoot(), raw); ok {
		if isFile(path) {
			root := s.docRoot()
			rel := filepath.Base(path)
			if r, err := filepath.Rel(root, path); err == nil {
				rel = filepath.ToSlash(r)
			}
			name := s.docProject
			if name == "" {
				name = filepath.Base(root)
			}
			s.open(ui.Item{Path: path, Rel: rel, ProjectRoot: root, ProjectName: name})
			return
		}
		if s.line3 != nil {
			s.line3.Set("Missing link")
			s.writeFooter()
		}
		s.syncAction()
		return
	}
	kind, target := resolveLink(s.docPath, raw)
	switch kind {
	case "web":
		openExternal(target)
	case "file":
		root := s.docRoot()
		rel, err := filepath.Rel(root, target)
		if err != nil || rel == "" {
			rel = filepath.Base(target)
		}
		name := s.docProject
		if name == "" {
			name = filepath.Base(root)
		}
		s.open(ui.Item{
			Path:        target,
			Rel:         filepath.ToSlash(rel),
			ProjectRoot: root,
			ProjectName: name,
		})
	case "missing":
		s.line3.Set("Missing link")
		s.syncAction()
	}
}

// followAnchor scrolls to a heading in the open note. frag is the GitHub
// anchor without the leading #.
func (s *shell) followAnchor(frag string) {
	frag = strings.TrimSpace(frag)
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	page := s.currentPage()
	if page == nil {
		s.missLink()
		return
	}
	line := page.HeadingID(frag)
	if line < 1 {
		s.missLink()
		return
	}
	page.Layout(nil, geometry.Constraints{MaxWidth: 880, MaxHeight: geometry.Infinity})
	s.jump(line)
}

func (s *shell) followWiki(raw string) {
	heading := ""
	name := raw
	if i := strings.Index(raw, "#"); i >= 0 {
		heading = strings.TrimSpace(raw[i+1:])
		name = strings.TrimSpace(raw[:i])
	}
	root := s.docRoot()
	if root == "" || name == "" {
		s.missLink()
		return
	}
	path, ok := doc.WikiFile(root, s.docPath, name)
	if !ok {
		dir := filepath.Dir(s.docPath)
		if s.docPath == "" || dir == "" || dir == "." {
			dir = root
		}
		made, err := doc.CreateWiki(dir, name)
		if err != nil {
			s.missLink()
			return
		}
		path = made
		doc.ForgetWiki(root)
		delete(s.cache, dir)
	}
	rel := filepath.Base(path)
	if r, err := filepath.Rel(root, path); err == nil {
		rel = filepath.ToSlash(r)
	}
	project := s.docProject
	if project == "" {
		project = filepath.Base(root)
	}
	s.open(ui.Item{Path: path, Rel: rel, ProjectRoot: root, ProjectName: project})
	if heading == "" {
		return
	}
	page := s.currentPage()
	if page == nil {
		return
	}
	if line := page.HeadingLine(heading); line > 1 {
		page.Layout(nil, geometry.Constraints{MaxWidth: 880, MaxHeight: geometry.Infinity})
		s.jump(line)
	}
}

func (s *shell) missLink() {
	if s.line3 != nil {
		s.line3.Set("Missing link")
		s.writeFooter()
	}
	s.syncAction()
}

func (s *shell) docRoot() string {
	for _, p := range s.projects {
		if s.docPath == p.Root || strings.HasPrefix(s.docPath, p.Root+string(filepath.Separator)) {
			return p.Root
		}
	}
	if s.docPath == "" {
		return ""
	}
	return filepath.Dir(s.docPath)
}

// resolveLink classifies a markdown link against the open document.
// kind is "web", "file", or "missing".
func resolveLink(docPath, raw string) (kind, target string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return "", ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
		return "web", raw
	}
	u := raw
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	if u == "" {
		return "", ""
	}
	if dec, err := url.PathUnescape(u); err == nil {
		u = dec
	}
	u = filepath.FromSlash(u)
	var abs string
	if filepath.IsAbs(u) {
		abs = u
	} else if docPath != "" {
		abs = filepath.Clean(filepath.Join(filepath.Dir(docPath), u))
	} else {
		return "missing", ""
	}
	if isFile(abs) {
		return "file", abs
	}
	low := strings.ToLower(abs)
	if !strings.HasSuffix(low, ".md") && !strings.HasSuffix(low, ".markdown") && isFile(abs+".md") {
		return "file", abs + ".md"
	}
	return "missing", abs
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func fileTitle(path string) string {
	base := filepath.Base(path)
	r := []rune(base)
	if len(r) <= 42 {
		return base
	}
	return string(r[:20]) + "…" + string(r[len(r)-18:])
}

func comma(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		s = s[1:]
	}
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	if n < 0 {
		return "-" + string(out)
	}
	return string(out)
}

func (s *shell) build() widget.Widget {
	fieldLook := s.workspaceTheme()
	field := ui.BoundFieldPainter(&fieldLook)
	s.filterField = textfield.New(
		textfield.Placeholder("Search"),
		textfield.PainterOpt(field),
		textfield.OnChange(func(v string) {
			s.setFilter(v)
		}),
	)
	left := ui.NewSidePane(ui.NewNarrow(s.filterField), s.actions, s.side)
	s.pane = left
	// Reports are listed in the file tree, so the side pane is Files and
	// History in the desktop and the browser workspace alike.
	bar := ui.NewFilesHistoryBar(s.setSide)
	if s.remote != nil {
		bar.SetAvailable(s.browserSideAvailable)
	}
	bar.SetTheme(s.workspaceTheme())
	left.SetBar(bar)
	fileTools := ui.NewToolBar(ui.FileTools(), s.onTool)
	fileTools.SetAvailable(s.toolAvailable)
	fileTools.SetTheme(s.workspaceTheme())
	left.SetFileTools(fileTools)
	s.histScopeBar = ui.NewHistoryScopeBar(func(mode int) {
		s.histRepo = mode == 1
		s.loadHistory()
		s.refresh()
	})
	s.histScopeBar.SetTheme(s.workspaceTheme())
	left.SetHistoryBar(s.histScopeBar)
	left.SetTheme(s.workspaceTheme())

	tools := ui.NewToolBar(ui.DocumentTools(), s.onTool)
	tools.SetAvailable(s.toolAvailable)
	tools.SetTheme(s.workspaceTheme())
	s.tools = tools
	s.syncNumberButton()
	railBtn := ui.NewToolBar([]ui.Tool{ui.RailTool()}, s.onTool)
	railBtn.SetAvailable(s.toolAvailable)
	railBtn.SetTheme(s.workspaceTheme())
	exportBtn := ui.NewToolBar([]ui.Tool{ui.ExportTool()}, s.onTool)
	exportBtn.SetAvailable(s.toolAvailable)
	exportBtn.SetTheme(s.workspaceTheme())
	s.exportBtn = exportBtn
	s.imgScaleCtl = ui.NewImageScale(s.scaleImages)
	s.imgScaleCtl.SetTheme(s.workspaceTheme())
	s.imgScaleCtl.SetLabel(theme.ImageScaleLabel(s.imgScaleIndex))
	s.zoomCtl = ui.NewZoom(s.zoom)
	s.zoomCtl.SetTheme(s.workspaceTheme())
	s.syncZoomControl()
	if s.mode == nil {
		s.mode = ui.NewViewSegment(s.pick)
		s.mode.SetTheme(s.workspaceTheme())
	}
	if s.docPath == "" {
		s.mode.SetShown(false)
	}
	toolbar := primitives.Box(
		tools,
		primitives.Expanded(primitives.Box()),
		s.mode,
		s.act,
		s.imgScaleCtl,
		s.zoomCtl,
		exportBtn,
		railBtn,
	).SetDirection(primitives.DirectionHorizontal).Padding(4).Gap(12).Background(widget.Hex(s.look.Surface))

	s.toolbar = toolbar
	sideW := float32(280)
	if s.boot.Sidebar >= 120 && s.boot.Sidebar <= 2000 {
		sideW = s.boot.Sidebar
	}
	split := ui.NewSplit(left, s.documentColumn(), sideW)
	split.SetTheme(s.workspaceTheme())
	s.split = split

	// An empty string measures as no height, and the text signal only redraws.
	// Pin one meta line so the bar is right before a document is open and
	// stays that tall when the status arrives, without a window resize.
	const footPad = float32(8)
	line := s.look.Meta * 1.2
	foot := primitives.Text("").FontSize(s.look.Meta).LineHeight(1.2).MaxLines(1).Color(widget.Hex(s.look.Muted)).ContentSignal(s.foot)
	footer := primitives.Box(
		primitives.Expanded(foot),
	).SetDirection(primitives.DirectionHorizontal).Padding(footPad).Height(line + footPad*2).Background(widget.Hex(s.look.Surface))

	if s.sheet == nil {
		s.sheet = ui.NewExportSheet(s.commitExport)
	}
	s.sheet.SetTheme(s.workspaceTheme())
	if s.boot.HideSide && s.split != nil {
		s.split.SetShown(false)
	}
	if s.boot.Rail && s.railSplit != nil {
		s.railSplit.SetShown(true)
	}
	rootBox := primitives.Box(
		toolbar,
		primitives.Expanded(split),
		footer,
	).Background(widget.Hex(s.look.Canvas))
	cover := ui.NewCover(rootBox, s.sheet)
	if s.menu != nil {
		s.menu.SetTheme(s.workspaceTheme())
		cover.SetMenu(s.menu)
	}
	if s.tabMenu != nil {
		s.tabMenu.SetTheme(s.workspaceTheme())
		cover.SetTabMenu(s.tabMenu)
	}
	if s.palette != nil {
		s.palette.SetTheme(s.workspaceTheme())
		cover.SetPalette(s.palette)
	}
	s.mcpHelp = ui.NewMCPHelp(copyText, s.openMCPGuide)
	s.mcpHelp.SetTheme(s.workspaceTheme())
	cover.SetHelp(s.mcpHelp)
	s.rename = ui.NewRename(s.renameReport)
	s.rename.SetTheme(s.workspaceTheme())
	cover.SetRename(s.rename)
	s.applyChrome = func(t theme.Theme) {
		fieldLook = t
		for _, w := range []interface{ SetTheme(theme.Theme) }{
			s.side, s.actions, bar, fileTools, left, s.histScopeBar,
			s.act, s.mode, tools, railBtn, exportBtn, s.imgScaleCtl, s.zoomCtl,
			split, s.pair, s.rail, s.railSplit, s.sheet, s.rename, s.mcpHelp,
			s.organiser, s.orgSplit,
		} {
			w.SetTheme(t)
		}
		if s.palette != nil {
			s.palette.SetTheme(t)
		}
		if s.tabMenu != nil {
			s.tabMenu.SetTheme(t)
		}
		if s.menu != nil {
			s.menu.SetTheme(t)
		}
		if s.console != nil {
			s.console.SetTheme(t)
		}
		toolbar.Background(widget.Hex(t.Surface))
		toolbar.SetNeedsRedraw(true)
		footer.Background(widget.Hex(t.Surface))
		footer.SetNeedsRedraw(true)
		foot.Color(widget.Hex(t.Muted))
		foot.SetNeedsRedraw(true)
		rootBox.Background(widget.Hex(t.Canvas))
		rootBox.SetNeedsRedraw(true)
		s.filterField.SetNeedsRedraw(true)
		if s.platformChrome != nil {
			s.platformChrome(t)
		}
	}
	s.applyChrome(s.workspaceTheme())
	cover.OnChord(s.chord)
	return cover
}

func (s *shell) chord(ke *event.KeyEvent) bool {
	if ke.Key != event.KeyK || ke.IsShift() || (!ke.IsSuper() && !ke.IsCtrl()) {
		return false
	}
	if s.palette == nil {
		return false
	}
	if s.palette.Shown() {
		s.palette.Hide()
	} else {
		s.palette.Show()
	}
	s.redraw()
	return true
}

func (s *shell) askIndex(q string) {
	if s.palette == nil || s.idx == nil {
		return
	}
	if s.wake != nil {
		s.askIndexAsync(q)
		return
	}
	found := s.idx.Search(q, 8)
	rows := make([]ui.PaletteHit, len(found))
	for i, h := range found {
		rows[i] = ui.PaletteHit{
			Title: h.Title, Rel: h.Rel, Snippet: h.Snippet,
			Path: h.Path, Root: h.Root,
		}
	}
	s.palette.SetHits(rows)
}

func (s *shell) openHit(h ui.PaletteHit) {
	name := filepath.Base(h.Root)
	s.open(ui.Item{
		Path: h.Path, Rel: h.Rel, ProjectRoot: h.Root, ProjectName: name,
	})
}

// kickIndex brings the search index up to date with every project tree.
func (s *shell) kickIndex() { s.kickIndexRoots(nil) }

// kickIndexRoots reads again only the project trees named in changed. nil
// reads them all. A full walk yields between directories so it does not
// hold a core.
func (s *shell) kickIndexRoots(changed []string) {
	s.startIndex(changed, nil)
}

// kickIndexPaths rereads the named files and does not walk their trees.
func (s *shell) kickIndexPaths(paths []string) {
	s.startIndex(nil, paths)
}

func (s *shell) startIndex(changed, paths []string) {
	if s.idx == nil {
		return
	}
	roots := append([]string{}, s.projectRoots()...)
	idx, wake := s.idx, s.wake
	walk := func(roots, due, paths []string) {
		pause := paceIndex()
		for _, root := range due {
			idx.SyncPaced(root, pause)
		}
		if len(paths) > 0 {
			idx.Touch(roots, paths)
		}
		idx.Keep(roots)
		s.indexChanged.Store(true)
		if wake != nil {
			wake()
		}
	}
	if len(paths) > 0 {
		s.indexRun.kickPaths(roots, paths, walk)
		return
	}
	s.indexRun.kick(roots, changed, walk)
}

func pickFolder() (string, error) {
	return chooseFolder("Open a project folder")
}

func chooseFolder(prompt string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", fmt.Errorf("use the path field")
	}
	prompt = strings.ReplaceAll(prompt, `"`, "")
	out, err := exec.Command("osascript", "-e", `POSIX path of (choose folder with prompt "`+prompt+`")`).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (s *shell) showTreeMenu(it ui.Item, at geometry.Point) {
	if s.menu == nil || s.histMode {
		return
	}
	if it.Path == "" && !(s.reportMode && it.Dir && it.Rel != "" && it.Rel != "new") {
		return
	}
	reportDir := s.reportMode && it.Dir && it.Rel != "" && it.Rel != "new"
	// A report note is a row on the Reports tab or in the organiser.
	reportFile := !it.Dir && it.Note != ""
	s.menu.AllowShell(s.console != nil && s.remote == nil && !s.reportMode)
	s.menu.SetReport(!s.reportMode && !it.Dir && it.Path != "" && it.Note == "" && !virtualRow(it), reportFile, reportDir)
	s.menu.AllowNewReport(!s.reportMode && (s.remote == nil || s.remote.reports.save != nil))
	if s.tabMenu != nil {
		s.tabMenu.Hide()
	}
	s.menu.SetTheme(s.workspaceTheme())
	s.menu.Show(it, at)
	s.redraw()
}

func (s *shell) showTabMenu(i int, at geometry.Point) {
	if s.tabMenu == nil || i < 0 || i >= len(s.docs) {
		return
	}
	if s.menu != nil {
		s.menu.Hide()
	}
	s.tabMenu.SetTheme(s.workspaceTheme())
	s.tabMenu.AllowClosePane(s.layoutTree().First != nil)
	s.tabMenu.AllowLocate(s.docs[i].path != "")
	s.tabMenu.Show(tabTitle(s.docs[i]), i, len(s.docs), at)
	s.redraw()
}

func (s *shell) onTabMenu(i int, action string) {
	switch action {
	case ui.TabLocate:
		if i >= 0 && i < len(s.docs) {
			s.locateFile(s.docs[i].path)
		}
	case ui.TabClosePane:
		s.closePane()
	case ui.TabClose:
		s.closeDoc(i)
	case ui.TabCloseOthers:
		s.closeWhere(func(j int) bool { return j != i })
	case ui.TabCloseRight:
		s.closeWhere(func(j int) bool { return j > i })
	case ui.TabCloseLeft:
		s.closeWhere(func(j int) bool { return j < i })
	case ui.TabCloseAll:
		s.closeWhere(func(int) bool { return true })
	default:
		return
	}
	s.redraw()
}

func (s *shell) onTreeMenu(it ui.Item, action string) {
	if s.remote != nil && !s.remoteTreeAction(action) {
		s.showMessage("Project changes require the desktop app.")
		return
	}
	switch action {
	case ui.MenuShellHere, ui.MenuCopyPath, ui.MenuCopyRel, ui.MenuReveal, ui.MenuOpen, ui.MenuTrash, ui.MenuDelete:
		// A report row has no file: nothing to copy, reveal, open or remove.
		if s.refuseVirtual(it) {
			return
		}
	}
	var err error
	switch action {
	case ui.MenuReportNew:
		s.newReportIn(it.ProjectRoot)
		return
	case ui.MenuReportExport:
		s.exportReportIn(it.ProjectRoot, it.Rel)
		return
	case ui.MenuShellHere:
		if it.Dir && it.Path != "" && s.console != nil {
			s.showShell(s.console.StartInFolder(it.Path, s.wake))
		}
		return
	case ui.MenuCopyPath:
		err = copyText(it.Path)
	case ui.MenuCopyRel:
		rel := it.Rel
		if rel == "" {
			rel = "."
		}
		err = copyText(rel)
	case ui.MenuReveal:
		err = revealPath(it.Path)
	case ui.MenuOpen:
		err = report.Open(it.Path)
	case ui.MenuTrash:
		err = moveToBin(it.Path)
		if err == nil {
			s.afterRemove(it)
		}
	case ui.MenuReportAdd:
		s.addToReport(it)
		return
	case ui.MenuReportDrop:
		s.book.RemoveFile(it.Note, it.Rel)
		s.reportChanged(it.Note)
		return
	case ui.MenuReportUp:
		s.book.Move(it.Note, it.Rel, -1)
		s.reportChanged(it.Note)
		return
	case ui.MenuReportDown:
		s.book.Move(it.Note, it.Rel, 1)
		s.reportChanged(it.Note)
		return
	case ui.MenuReportRename:
		s.renameID = it.Rel
		s.renameRoot = it.ProjectRoot
		if s.renameRoot == "" {
			s.renameRoot = s.reportRoot
		}
		s.renameAsk.Store(true)
		if s.wake != nil {
			s.wake()
		}
		return
	case ui.MenuReportDelete:
		if it.ProjectRoot != "" {
			s.loadReportsAt(it.ProjectRoot)
		}
		root := s.reportRoot
		delete(s.reportOpen, it.Rel)
		s.book.Delete(it.Rel)
		s.saveReports()
		// Closing the tab can move focus to another project's note, so the
		// book is saved first.
		s.closeReportTabs(root, it.Rel)
		s.refresh()
		return
	case ui.MenuDelete:
		err = os.RemoveAll(it.Path)
		if err == nil {
			s.afterRemove(it)
		}
	}
	if err != nil {
		s.showMessage(err.Error())
		return
	}
	if action == ui.MenuCopyPath || action == ui.MenuCopyRel {
		s.showMessage("Copied")
	}
}

func (s *shell) onReport(it ui.Item) {
	s.useReports()
	if s.reportOpen == nil {
		s.reportOpen = map[string]bool{}
	}
	if it.Rel == "new" {
		s.newReport()
		return
	}
	if it.Dir {
		s.openReport(it.Rel)
		return
	}
	if it.Path == "" {
		return
	}
	s.openReplacing(it)
}

func (s *shell) reportItems() []ui.Item {
	s.useReports()
	if s.reportOpen == nil {
		s.reportOpen = map[string]bool{}
	}
	root := s.reportRoot
	name := filepath.Base(root)
	var out []ui.Item
	for _, r := range s.book.Reports {
		// The open report's notes are in the organiser, so the Reports tab
		// is the report names only.
		out = append(out, ui.Item{
			Label: r.Name, Path: "report:" + r.ID, Rel: r.ID, Dir: true,
			ProjectRoot: root, ProjectName: name,
		})
	}
	return out
}

func (s *shell) bookReport(id string) *project.Report {
	for i := range s.book.Reports {
		if s.book.Reports[i].ID == id {
			return &s.book.Reports[i]
		}
	}
	return nil
}

func (s *shell) useReports() {
	root := s.currentReportRoot()
	if root == "" {
		return
	}
	if root == s.reportRoot && s.reportRoot != "" {
		return
	}
	s.loadReportsAt(root)
}

func (s *shell) currentReportRoot() string {
	if s.projectKnown(s.reportPick) {
		return s.reportPick
	}
	s.reportPick = ""
	if root := s.docRoot(); s.projectKnown(root) {
		s.reportPick = root
		return root
	}
	for _, p := range s.projects {
		if !p.Absent && p.Root != "" {
			s.reportPick = p.Root
			return p.Root
		}
	}
	return ""
}

func (s *shell) projectKnown(root string) bool {
	if root == "" {
		return false
	}
	for _, p := range s.projects {
		if p.Root == root && !p.Absent {
			return true
		}
	}
	return false
}

// pickReportProject is the browser Reports tab's project choice.
func (s *shell) pickReportProject(root string) {
	if !s.projectKnown(root) || root == s.reportPick {
		return
	}
	s.reportPick = root
	s.reportRoot = ""
	s.useReports()
	s.refresh()
}

func (s *shell) syncReportBar() {
	if s.reports == nil {
		return
	}
	var present []doc.Project
	count := map[string]int{}
	for _, p := range s.projects {
		if p.Absent || p.Root == "" {
			continue
		}
		present = append(present, p)
		count[strings.ToLower(p.Name)]++
	}
	choices := make([]ui.ReportChoice, 0, len(present))
	for _, p := range present {
		name := p.Name
		if count[strings.ToLower(name)] > 1 {
			parent := filepath.Base(filepath.Dir(p.Root))
			if parent != "" && parent != "." && parent != string(filepath.Separator) {
				name += " (" + parent + ")"
			}
		}
		choices = append(choices, ui.ReportChoice{Name: name, Root: p.Root})
	}
	s.reports.SetChoices(choices, s.reportPick)
}

func (s *shell) addToReport(it ui.Item) {
	if it.Dir || it.Path == "" || virtualRow(it) {
		return
	}
	s.useReports()
	if s.reportRoot == "" {
		return
	}
	if s.book.Open == "" {
		made := s.book.Add()
		if s.reportOpen == nil {
			s.reportOpen = map[string]bool{}
		}
		s.reportOpen[made.ID] = true
	}
	if s.reportOpen == nil {
		s.reportOpen = map[string]bool{}
	}
	s.reportOpen[s.book.Open] = true
	rel := s.reportEntry(it)
	if rel == "" {
		return
	}
	if s.book.AddFile(rel) {
		s.reportChanged(s.book.Open)
		return
	}
	s.saveReports()
	s.refresh()
}

func (s *shell) saveReports() {
	s.invalidateMenus()
	if s.reportRoot == "" {
		return
	}
	if s.remote != nil {
		s.saveRemoteBook()
		return
	}
	if err := project.SaveBook(s.reportRoot, s.book); err != nil {
		log.Printf("reports: %s: %v", s.reportRoot, err)
		if s.line3 != nil {
			s.line3.Set(err.Error())
			s.writeFooter()
		}
	}
}

func (s *shell) onChevron(it ui.Item) {
	if s.histMode && strings.HasPrefix(it.Path, "commit:") {
		s.toggleHist(it.Rel)
		return
	}
	if s.reportMode && it.Dir && strings.HasPrefix(it.Path, "report:") {
		s.toggleReportList(it.Rel)
		return
	}
	if it.Report == ui.ReportFolder {
		s.toggleReportFolder(it.ProjectRoot)
		return
	}
	if it.Dir && it.Path != "" {
		s.toggle(it)
	}
}

func (s *shell) toggleReportList(id string) {
	if s.reportOpen == nil {
		s.reportOpen = map[string]bool{}
	}
	s.reportOpen[id] = !s.reportOpen[id]
	s.refresh()
}

func (s *shell) openReport(id string) {
	s.useReports()
	rep := s.bookReport(id)
	if rep == nil {
		return
	}
	s.openReportIn(s.reportRoot, id)
}

func (s *shell) newReport() {
	s.useReports()
	if s.reportRoot == "" {
		return
	}
	if s.reportOpen == nil {
		s.reportOpen = map[string]bool{}
	}
	made := s.book.Add()
	s.reportOpen[made.ID] = true
	s.saveReports()
	s.refresh()
}

func (s *shell) setSide(mode int) {
	if s.remote != nil && !s.browserSideAvailable(mode) {
		s.showMessage("This command is unavailable in this workspace.")
		return
	}
	wasDiff := s.diff != nil
	if mode != ui.SideHistory {
		s.closeDiff()
	}
	s.reportMode = mode == ui.SideReports
	s.histMode = mode == ui.SideHistory
	if s.pane != nil {
		s.pane.SetMode(mode)
	}
	if s.histMode {
		s.loadHistory()
	} else if wasDiff {
		s.syncAction()
		s.syncCommand()
		s.focusDoc()
	} else {
		s.restoreDoc()
	}
	s.refresh()
}

func (s *shell) restoreDoc() {
	if s.viewing != "" {
		s.applyFocus()
	}
	s.loadPane(s.focus)
	if s.line3 != nil {
		s.line3.Set(s.modeLine())
		s.writeFooter()
	}
}

func (s *shell) afterRemove(it ui.Item) {
	s.dropDocs(it.Path)
	delete(s.cache, it.Path)
	delete(s.expanded, it.Path)
	if it.Path == it.ProjectRoot {
		for i := range s.projects {
			if s.projects[i].Root == it.Path {
				s.projects[i].Absent = true
			}
		}
	} else if parent := filepath.Dir(it.Path); parent != "" && it.ProjectRoot != "" {
		if entries, err := doc.ReadDir(parent, it.ProjectRoot, s.listOf(it.ProjectRoot)); err == nil {
			s.cache[parent] = entries
		}
	}
	s.refresh()
	s.saveSession()
	if s.idx != nil {
		s.idx.Drop(it.Path)
	}
}

func (s *shell) dropDocs(path string) {
	if s.buf != nil && underPath(s.docPath, path) {
		s.buf.MarkSaved()
	}
	for i := len(s.docs) - 1; i >= 0; i-- {
		// A report tab goes with its project.
		if !underPath(s.docs[i].path, path) && !underPath(s.docs[i].reportRoot, path) {
			continue
		}
		if s.docs[i].buf != nil {
			s.docs[i].buf.MarkSaved()
		}
		s.closeDoc(i)
	}
}

func underPath(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	return path == root || strings.HasPrefix(path, root+string(filepath.Separator))
}

// openExport exports the report when a report is the reading or the Reports
// tab shows, and the document otherwise.
func (s *shell) openExport() { s.openExportScope(s.reportMode || s.viewing != "") }

func (s *shell) openExportScope(reportScope bool) {
	if s.sheet == nil {
		return
	}
	if reportScope {
		s.useReports()
		if _, ok := s.book.Current(); !ok {
			if s.line3 != nil {
				s.line3.Set("Open a report")
			}
			s.writeFooter()
			return
		}
	} else if s.docPath == "" || s.buf == nil {
		if s.line3 != nil {
			s.line3.Set("Open a document")
		}
		s.writeFooter()
		return
	}
	var list []ui.ExportFormat
	if s.remote != nil {
		if !reportScope || s.remote.export == nil {
			return
		}
		list = s.remote.formats
	} else {
		for _, b := range report.Outputs() {
			list = append(list, ui.ExportFormat{ID: b.ID, Label: b.Label})
		}
	}
	s.sheet.SetFormats(list)
	anchor := geometry.Rect{}
	if s.exportBtn != nil {
		anchor = s.exportBtn.Slot("Export")
	}
	s.exportRoot, s.exportName = "", ""
	if !reportScope {
		s.loadProject(s.sheet)
	}
	s.sheet.SetTheme(s.workspaceTheme())
	title := filepath.Base(s.docPath)
	if reportScope {
		if rep, ok := s.book.Current(); ok {
			title = rep.Name
			s.exportRoot, s.exportName = s.reportRoot, rep.Name
			template := rep.Template
			if s.remote != nil && template == "" {
				template = "default"
			}
			s.sheet.SetProject(rep.Name, rep.Files, template)
		}
	}
	s.sheet.Show(title, anchor)
	s.sheet.FixScope(reportScope)
	s.sheet.SetDownloadOnly(s.remote != nil)
	if s.wake != nil {
		s.wake()
	}
}

func (s *shell) loadProject(sheet *ui.ExportSheet) {
	root := s.projectRoot()
	name := s.docProject
	if name == "" {
		name = filepath.Base(root)
	}
	var st project.Settings
	if root != "" {
		loaded, err := project.Load(root)
		if err != nil {
			log.Printf("project: %s: %v", root, err)
		} else {
			st = loaded
		}
		files, err := project.Order(root, st.Files)
		if err != nil {
			log.Printf("project: %s: %v", root, err)
		} else {
			st.Files = files
		}
	}
	sheet.SetProject(name, st.Files, st.Template)
	sheet.OnProjectSave(func(files []string, template string) {
		if root == "" {
			return
		}
		if err := project.Save(root, project.Settings{Files: files, Template: template}); err != nil {
			log.Printf("project: %s: %v", root, err)
			if s.line3 != nil {
				s.line3.Set(err.Error())
			}
			s.writeFooter()
		}
	})
}

func (s *shell) commitExport(choice ui.ExportChoice) {
	if s.remote != nil {
		if rep, ok := s.book.Current(); ok && choice.Project && s.remote.export != nil {
			s.remote.export(rep.ID, rep.Name, choice.Brand)
		}
		return
	}
	if !choice.Project && (s.buf == nil || s.docPath == "") {
		return
	}
	root := s.projectRoot()
	var note []byte
	if s.buf != nil {
		note = []byte(s.buf.Text())
	}
	if choice.Project && s.exportRoot != "" {
		root = s.exportRoot
	}
	src, name, current, err := exportBody(root, s.docPath, note, choice)
	if err != nil {
		if s.line3 != nil {
			s.line3.Set(err.Error())
		}
		s.writeFooter()
		return
	}
	if choice.Project && s.exportName != "" {
		name = s.exportName
	}
	dir := ""
	switch choice.Dest {
	case ui.DestCurrent:
		dir = current
	case ui.DestPick:
		picked, err := chooseFolder("Choose a folder for the export")
		if err != nil || picked == "" {
			if s.line3 != nil {
				s.line3.Set("Export cancelled")
			}
			s.writeFooter()
			return
		}
		dir = picked
	}
	res, err := report.Export(report.ExportRequest{
		Root:  root,
		Src:   src,
		Name:  name,
		Brand: choice.Brand,
		Dir:   dir,
		Base:  current,
	})
	if err != nil {
		if s.line3 != nil {
			s.line3.Set(err.Error())
		}
		s.writeFooter()
		return
	}
	if choice.Open {
		if err := report.Open(res.PDF); err != nil {
			if s.line3 != nil {
				s.line3.Set(err.Error())
			}
			s.writeFooter()
			return
		}
	}
	if s.line3 != nil {
		s.line3.Set(res.PDF)
	}
	s.writeFooter()
}

// exportBody is the Markdown a confirmed export writes.
// A project joins its files, names the result after the project folder,
// and treats that folder as the current directory.
// An empty Dir still means a temporary directory. Pick is unchanged.
func exportBody(root, docPath string, note []byte, choice ui.ExportChoice) (src []byte, name, current string, err error) {
	name = strings.TrimSuffix(filepath.Base(docPath), filepath.Ext(docPath))
	current = filepath.Dir(docPath)
	if !choice.Project {
		return note, name, current, nil
	}
	if root == "" {
		root = current
	}
	src, err = project.Join(root, choice.Files)
	if err != nil {
		return nil, "", "", err
	}
	return src, filepath.Base(root), root, nil
}
