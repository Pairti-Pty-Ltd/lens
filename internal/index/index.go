// Package index is the lexical note index. Markdown on disk stays the source.
// A query ranks title, headings, and body and returns one snippet.
package index

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	"pairti-lense/internal/doc"
)

const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

// Hit is one ranked note. Score stays off the palette row.
type Hit struct {
	Path    string
	Root    string
	Rel     string
	Title   string
	Snippet string
}

// Mention is one source passage that links to a note.
type Mention struct {
	Path, Rel, Context string
	Line               int
}

type posting struct {
	doc int
	tf  int
}

// termCount is one note's term frequency after the map is dropped.
// A map per note is most of the launch heap; the slice is the same pairs.
type termCount struct {
	term string
	n    int
}

type record struct {
	path, root, rel string
	title           string
	wikiTitle       string
	mentions        []doc.WikiMention
	mtime           int64
	size            int64
	len             int
	// tf is set only on a note just read. reindexLocked copies it into the
	// postings and into terms, then drops the map. Note text stays on disk.
	tf    map[string]int
	terms []termCount
}

// Index answers keyword queries over the open projects.
// disk is set for the desktop cache. The browser index leaves it nil.
type Index struct {
	mu       sync.RWMutex
	docs     []*record
	post     map[string][]posting
	df       map[string]int
	avg      float64
	incoming map[string][]Mention
	disk     diskStore
}

// diskStore is the per-project SQLite index. It is nil for the memory index.
type diskStore interface {
	syncFiles(root string, seen map[string]os.FileInfo, read func(string) ([]byte, error), pause func())
	touch(roots, paths []string)
	put(path, root string, src []byte)
	drop(path string)
	keep(roots []string)
	search(query string, limit int) []Hit
	backlinks(path string) []Mention
	close()
}

// readIndexed reads a note while building the disk index. Tests count these
// calls. A search snippet reads the file on its own, through os.ReadFile.
var readIndexed = os.ReadFile

// New returns an empty index. The browser build uses this. It does not open a cache file.
func New() *Index {
	return &Index{post: map[string][]posting{}, df: map[string]int{}}
}

// indexRoot is the cleaned absolute project root. The cache file name is its SHA-256.
func indexRoot(root string) string {
	root = filepath.Clean(root)
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}

// Sync reads Markdown under root. Unchanged files stay. Cache directories
// such as node_modules are not opened.
func (x *Index) Sync(root string) {
	x.SyncPaced(root, nil)
}

// SyncPaced is Sync, calling pause between directories and between batches
// of files. A launch walk passes pause so it does not hold a core. pause
// may be nil.
func (x *Index) SyncPaced(root string, pause func()) {
	if x.disk != nil {
		root = indexRoot(root)
		x.disk.syncFiles(root, markdownFiles(root, pause), readIndexed, pause)
		return
	}
	root = filepath.Clean(root)
	x.syncFiles(root, x.projectSnapshot(root), markdownFiles(root, pause), os.ReadFile, pause)
}

func markdownFiles(root string, pause func()) map[string]os.FileInfo {
	seen := map[string]os.FileInfo{}
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if pause != nil {
				pause()
			}
			if path != root && (doc.SkipName(name) || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || !doc.IsMarkdown(name) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > doc.MaxBytes {
			return nil
		}
		seen[path] = info
		return nil
	})

	return seen
}

// SyncFiles indexes only caller-supplied files through the caller's storage boundary.
func (x *Index) SyncFiles(root string, seen map[string]os.FileInfo, read func(string) ([]byte, error)) {
	if x.disk != nil {
		x.disk.syncFiles(root, seen, read, nil)
		return
	}
	x.syncFiles(root, x.projectSnapshot(root), seen, read, nil)
}

func (x *Index) projectSnapshot(root string) map[string]*record {
	before := make(map[string]*record)
	x.mu.RLock()
	for _, r := range x.docs {
		if r.root == root {
			before[r.path] = r
		}
	}
	x.mu.RUnlock()
	return before
}

func (x *Index) syncFiles(root string, before map[string]*record, seen map[string]os.FileInfo, read func(string) ([]byte, error), pause func()) {
	updates := make(map[string]*record)
	n := 0
	for path, info := range seen {
		if pause != nil {
			n++
			if n%16 == 0 {
				pause()
			}
		}
		old := before[path]
		if old != nil && old.mtime == info.ModTime().UnixNano() && old.size == info.Size() {
			continue
		}
		if src, err := read(path); err == nil {
			updates[path] = newRecord(path, root, src, info.ModTime().UnixNano(), info.Size())
		} else {
			delete(seen, path)
		}
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	changed := false
	fresh := x.docs[:0]
	for _, current := range x.docs {
		path := current.path
		update := updates[path]
		delete(updates, path)
		// A save that finished during the scan is newer than this snapshot.
		if current == before[path] {
			if seen[path] == nil {
				changed = true
				continue
			}
			if update != nil {
				current = update
				changed = true
			}
		}
		fresh = append(fresh, current)
	}
	x.docs = fresh
	for path, update := range updates {
		if before[path] == nil {
			x.docs = append(x.docs, update)
			changed = true
		}
	}
	if changed {
		x.reindexLocked()
	}

}

// Touch updates only the named paths. A missing path drops that note and
// anything under it. A directory is listed on its own, not by walking the
// project. roots are the open projects; a path outside them is ignored.
func (x *Index) Touch(roots, paths []string) {
	if x.disk != nil {
		x.disk.touch(roots, paths)
		return
	}
	rootSet := make([]string, 0, len(roots))
	for _, root := range roots {
		rootSet = append(rootSet, filepath.Clean(root))
	}
	known := map[string]*record{}
	x.mu.RLock()
	for _, rec := range x.docs {
		known[rec.path] = rec
	}
	x.mu.RUnlock()

	updates := map[string]*record{}
	var drops []string
	seenDir := map[string]bool{}
	for _, path := range paths {
		path = filepath.Clean(path)
		if path == "" || skipIndexPath(path) {
			continue
		}
		root := enclosingRoot(rootSet, path)
		if root == "" {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			drops = append(drops, path)
			continue
		}
		if info.IsDir() {
			listed := markdownFiles(path, nil)
			prefix := path + string(filepath.Separator)
			for old := range known {
				if old != path && !strings.HasPrefix(old, prefix) {
					continue
				}
				if _, ok := listed[old]; !ok {
					drops = append(drops, old)
				}
			}
			for file, fi := range listed {
				seenDir[file] = true
				if rec := known[file]; rec != nil && rec.mtime == fi.ModTime().UnixNano() && rec.size == fi.Size() {
					continue
				}
				if src, err := os.ReadFile(file); err == nil {
					updates[file] = newRecord(file, root, src, fi.ModTime().UnixNano(), fi.Size())
				}
			}
			continue
		}
		if !doc.IsMarkdown(path) || info.Size() > doc.MaxBytes || seenDir[path] {
			continue
		}
		if src, err := os.ReadFile(path); err == nil {
			updates[path] = newRecord(path, root, src, info.ModTime().UnixNano(), info.Size())
		}
	}
	if len(updates) == 0 && len(drops) == 0 {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	changed := false
	fresh := x.docs[:0]
	for _, current := range x.docs {
		if pathDropped(drops, current.path) {
			changed = true
			continue
		}
		if rec, ok := updates[current.path]; ok {
			current = rec
			delete(updates, current.path)
			changed = true
		}
		fresh = append(fresh, current)
	}
	x.docs = fresh
	for _, rec := range updates {
		x.docs = append(x.docs, rec)
		changed = true
	}
	if changed {
		x.reindexLocked()
	}
}

func enclosingRoot(roots []string, path string) string {
	best := ""
	for _, root := range roots {
		if path == root || strings.HasPrefix(path, root+string(filepath.Separator)) {
			if len(root) > len(best) {
				best = root
			}
		}
	}
	return best
}

func skipIndexPath(path string) bool {
	if strings.HasPrefix(path, virtualReport) {
		return true
	}
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		if strings.HasPrefix(part, ".") || doc.SkipName(part) {
			return true
		}
	}
	return false
}

func pathDropped(drops []string, path string) bool {
	for _, drop := range drops {
		if path == drop || strings.HasPrefix(path, drop+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// virtualReport starts the path of a report row in the file tree. A report
// is a list of notes, not a note, so it is never indexed.
const virtualReport = "report:"

// Put replaces one note, usually after a save. A report row's virtual path
// is refused.
func (x *Index) Put(path, root string, src []byte) {
	if strings.HasPrefix(path, virtualReport) {
		return
	}
	if x.disk != nil {
		x.disk.put(path, root, src)
		return
	}
	info, err := os.Stat(path)
	mtime, size := int64(0), int64(len(src))
	if err == nil {
		mtime = info.ModTime().UnixNano()
		size = info.Size()
	}
	rec := newRecord(path, root, src, mtime, size)
	x.mu.Lock()
	defer x.mu.Unlock()
	for i, old := range x.docs {
		if old.path == rec.path {
			x.docs[i] = rec
			x.reindexLocked()
			return
		}
	}
	x.docs = append(x.docs, rec)
	x.reindexLocked()
}

// Drop removes one path and any note under it.
func (x *Index) Drop(path string) {
	if x.disk != nil {
		x.disk.drop(path)
		return
	}
	path = filepath.Clean(path)
	x.mu.Lock()
	fresh := x.docs[:0]
	prefix := path + string(filepath.Separator)
	for _, rec := range x.docs {
		if rec.path == path || strings.HasPrefix(rec.path, prefix) {
			continue
		}
		fresh = append(fresh, rec)
	}
	if len(fresh) != len(x.docs) {
		x.docs = fresh
		x.reindexLocked()
	}
	x.mu.Unlock()
}

// Keep drops notes whose project is no longer open.
func (x *Index) Keep(roots []string) {
	if x.disk != nil {
		x.disk.keep(roots)
		return
	}
	set := map[string]bool{}
	for _, r := range roots {
		set[filepath.Clean(r)] = true
	}
	x.mu.Lock()
	fresh := x.docs[:0]
	for _, rec := range x.docs {
		if set[rec.root] {
			fresh = append(fresh, rec)
		}
	}
	if len(fresh) != len(x.docs) {
		x.docs = fresh
		x.reindexLocked()
	}
	x.mu.Unlock()
}

func newRecord(path, root string, src []byte, mtime, size int64) *record {
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = filepath.Base(path)
	}
	title, heads, body := splitNote(src, filepath.Base(path))
	rec := &record{
		path: path, root: root, rel: filepath.ToSlash(rel),
		title:     title,
		wikiTitle: doc.WikiTitle(src), mentions: doc.WikiMentions(src),
		mtime: mtime, size: size,
	}
	rec.tf, rec.len = weighted(title, heads, body)
	return rec
}

func (x *Index) reindexLocked() {
	x.incoming = make(map[string][]Mention)
	catalogs := make(map[string]*doc.WikiCatalog)
	for _, r := range x.docs {
		if catalogs[r.root] == nil {
			catalogs[r.root] = new(doc.WikiCatalog)
		}
		catalogs[r.root].Add(r.path, r.wikiTitle, r.size > 0)
	}
	for _, r := range x.docs {
		for _, ref := range r.mentions {
			if path, ok := catalogs[r.root].Resolve(r.root, r.path, ref.Target); ok {
				x.incoming[path] = append(x.incoming[path], Mention{r.path, r.rel, ref.Context, ref.Line})
			}
		}
	}
	for path, refs := range x.incoming {
		sort.Slice(refs, func(i, j int) bool {
			if refs[i].Rel != refs[j].Rel {
				return refs[i].Rel < refs[j].Rel
			}
			return refs[i].Line < refs[j].Line
		})
		x.incoming[path] = slices.Compact(refs)
	}
	x.post = map[string][]posting{}
	x.df = map[string]int{}
	var total int
	for id, rec := range x.docs {
		total += rec.len
		rec.eachTerm(func(term string, tf int) {
			x.post[term] = append(x.post[term], posting{doc: id, tf: tf})
			x.df[term]++
		})
	}
	if len(x.docs) == 0 {
		x.avg = 0
		return
	}
	x.avg = float64(total) / float64(len(x.docs))
	for _, rec := range x.docs {
		rec.foldTerms()
	}
}

func (rec *record) eachTerm(fn func(term string, n int)) {
	if rec.tf != nil {
		for term, n := range rec.tf {
			fn(term, n)
		}
		return
	}
	for _, c := range rec.terms {
		fn(c.term, c.n)
	}
}

// foldTerms replaces the per-note map with a slice so the next reindex
// still has counts. Unchanged notes keep this slice across Sync and Put.
func (rec *record) foldTerms() {
	if rec.tf == nil {
		return
	}
	terms := make([]termCount, 0, len(rec.tf))
	for term, n := range rec.tf {
		terms = append(terms, termCount{term, n})
	}
	rec.terms = terms
	rec.tf = nil
}

// Search ranks notes for a keyword query. The last word matches a prefix
// so a half-typed word still hits. At most limit hits come back.
func (x *Index) Search(query string, limit int) []Hit {
	if x.disk != nil {
		return x.disk.search(query, limit)
	}
	terms := tokens(query)
	if len(terms) == 0 || limit <= 0 {
		return nil
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	if len(x.docs) == 0 {
		return nil
	}
	n := float64(len(x.docs))
	type acc struct {
		score float64
		got   int
	}
	score := map[int]*acc{}
	for i, term := range terms {
		words := []string{term}
		if i == len(terms)-1 && len(term) >= 2 {
			words = x.expand(term)
		}
		seenDoc := map[int]bool{}
		for _, word := range words {
			df := float64(x.df[word])
			if df == 0 {
				continue
			}
			for _, p := range x.post[word] {
				if seenDoc[p.doc] {
					continue
				}
				seenDoc[p.doc] = true
				a := score[p.doc]
				if a == nil {
					a = &acc{}
					score[p.doc] = a
				}
				a.score += bm25(float64(p.tf), float64(x.docs[p.doc].len), x.avg, n, df)
				a.got++
			}
		}
	}
	cands := make([]candidate, 0, len(score))
	for id, a := range score {
		rec := x.docs[id]
		cands = append(cands, candidate{
			path: rec.path, root: rec.root, rel: rec.rel, title: rec.title,
			score: a.score, got: a.got,
		})
	}
	return finishRank(cands, terms, limit)
}

type candidate struct {
	path, root, rel, title string
	score                  float64
	got                    int
}

func bm25(tf, dl, avg, docs, df float64) float64 {
	if dl < 1 {
		dl = 1
	}
	if avg < 1 {
		avg = dl
	}
	idf := math.Log(1 + (docs-df+0.5)/(df+0.5))
	denom := tf + bm25K1*(1-bm25B+bm25B*dl/avg)
	return idf * (tf * (bm25K1 + 1)) / denom
}

// finishRank keeps notes that contain every term when any note does, then
// returns at most limit hits. The snippet is read from the file.
func finishRank(cands []candidate, terms []string, limit int) []Hit {
	if len(cands) == 0 || limit <= 0 {
		return nil
	}
	all := 0
	for _, c := range cands {
		if c.got == len(terms) {
			all++
		}
	}
	rows := make([]candidate, 0, len(cands))
	for _, c := range cands {
		if all > 0 && c.got != len(terms) {
			continue
		}
		c.score += float64(c.got)
		rows = append(rows, c)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score == rows[j].score {
			return rows[i].title < rows[j].title
		}
		return rows[i].score > rows[j].score
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	out := make([]Hit, len(rows))
	for i, row := range rows {
		body, head := passageAt(row.path)
		out[i] = Hit{
			Path: row.path, Root: row.root, Rel: row.rel, Title: row.title,
			Snippet: snippet(body, head, terms),
		}
	}
	return out
}

func (x *Index) expand(prefix string) []string {
	exact := false
	var out []string
	for term := range x.post {
		if term == prefix {
			exact = true
		}
		if strings.HasPrefix(term, prefix) {
			out = append(out, term)
		}
	}
	sort.Strings(out)
	if len(out) > 32 {
		out = out[:32]
	}
	if exact && !hasTerm(out, prefix) {
		out = append(out, prefix)
	}
	if len(out) == 0 {
		return []string{prefix}
	}
	return out
}

func hasTerm(list []string, term string) bool {
	for _, s := range list {
		if s == term {
			return true
		}
	}
	return false
}

// passageAt rereads one note for a search snippet. The index does not keep
// a copy of every body.
func passageAt(path string) (body, head string) {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > doc.MaxBytes {
		return "", ""
	}
	_, head, body = splitNote(b, filepath.Base(path))
	return body, head
}

func splitNote(src []byte, name string) (title, heads, body string) {
	text := string(src)
	if meta := doc.Meta(src); meta["title"] != "" {
		title = strings.TrimSpace(meta["title"])
	}
	var b strings.Builder
	var h strings.Builder
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		trim := strings.TrimSpace(line)
		if n, rest, ok := heading(trim); ok {
			if title == "" && n == 1 {
				title = rest
			}
			if h.Len() > 0 {
				h.WriteByte('\n')
			}
			h.WriteString(rest)
			continue
		}
		if trim == "---" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	if title == "" {
		title = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return title, h.String(), strings.TrimSpace(b.String())
}

func heading(line string) (int, string, bool) {
	i := 0
	for i < len(line) && line[i] == '#' {
		i++
	}
	if i == 0 || i > 6 || i == len(line) || line[i] != ' ' {
		return 0, "", false
	}
	return i, strings.TrimSpace(line[i:]), true
}

func weighted(title, heads, body string) (map[string]int, int) {
	tf := map[string]int{}
	add := func(text string, w int) {
		for _, tok := range tokens(text) {
			tf[tok] += w
		}
	}
	add(title, 4)
	add(heads, 2)
	add(body, 1)
	n := 0
	for _, c := range tf {
		n += c
	}
	return tf, n
}

func tokens(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		tok := b.String()
		b.Reset()
		if len(tok) < 2 || stop(tok) {
			return
		}
		out = append(out, tok)
	}
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func stop(s string) bool {
	switch s {
	case "the", "a", "an", "of", "and", "to", "in", "for", "on", "at":
		return true
	default:
		return false
	}
}

func snippet(body, heads string, terms []string) string {
	text := strings.Join(strings.Fields(body), " ")
	if text == "" {
		text = strings.Join(strings.Fields(heads), " ")
	}
	if text == "" {
		return ""
	}
	lower := strings.ToLower(text)
	at := -1
	for _, term := range terms {
		if i := strings.Index(lower, term); i >= 0 && (at < 0 || i < at) {
			at = i
		}
	}
	runes := []rune(text)
	focus := 0
	if at > 0 && at <= len(text) {
		focus = len([]rune(text[:at]))
	}
	start := focus - 40
	if start < 0 {
		start = 0
	}
	end := start + 90
	if end > len(runes) {
		end = len(runes)
	}
	s := string(runes[start:end])
	if start > 0 {
		s = "…" + s
	}
	if end < len(runes) {
		s += "…"
	}
	return s
}

// Backlinks returns saved referring passages in project path and line order.
func (x *Index) Backlinks(path string) []Mention {
	if x.disk != nil {
		return x.disk.backlinks(path)
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	return slices.Clone(x.incoming[path])
}

// Close releases desktop cache connections and leaves the files in place.
func (x *Index) Close() {
	if x == nil || x.disk == nil {
		return
	}
	x.disk.close()
	x.disk = nil
}
