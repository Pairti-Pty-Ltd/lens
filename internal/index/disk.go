//go:build !js

package index

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	"pairti-lense/internal/doc"

	_ "modernc.org/sqlite"
)

const schemaVersion = "2"

// Dir is UserCacheDir/pairti-lense/index, where each project keeps one SQLite file.
func Dir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "pairti-lense", "index"), nil
}

// Open stores one SQLite file per project root under dir.
// Closing a project closes the connection and leaves the file.
func Open(dir string) (*Index, error) {
	if dir == "" {
		return nil, fmt.Errorf("search index directory is missing")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Index{disk: &sqliteIndex{dir: dir, dbs: map[string]*projectDB{}}}, nil
}

func cacheFile(dir, root string) string {
	sum := sha256.Sum256([]byte(indexRoot(root)))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".sqlite")
}

type sqliteIndex struct {
	dir string
	mu  sync.Mutex
	dbs map[string]*projectDB
}

type projectDB struct {
	root string
	file string
	db   *sql.DB
}

type stamp struct {
	mtime int64
	size  int64
}

func (s *sqliteIndex) syncFiles(root string, seen map[string]os.FileInfo, read func(string) ([]byte, error), pause func()) {
	root = indexRoot(root)
	s.mu.Lock()
	db := s.openLocked(root)
	var snap map[string]stamp
	if db != nil {
		var err error
		snap, err = loadStamp(db.db)
		if err != nil {
			s.dropLocked(db)
			db = s.openLocked(root)
			snap = map[string]stamp{}
		}
	}
	s.mu.Unlock()
	if db == nil {
		return
	}
	if snap == nil {
		snap = map[string]stamp{}
	}
	// Commit a few notes at a time so a search is not blocked for a whole
	// project, and so term maps are not all live at once. The cap is on
	// postings, not only notes: one huge note must not pin the batch.
	const batchN = 64
	const batchTerms = 80000
	pending := make([]*record, 0, batchN)
	pendingTerms := 0
	wrote := false
	flush := func() {
		if len(pending) == 0 {
			return
		}
		s.mu.Lock()
		if s.dbs[root] == db {
			if err := db.writeBatch(snap, pending); err != nil {
				s.dropLocked(db)
				if fresh := s.openLocked(root); fresh != nil {
					db = fresh
					_ = db.writeBatch(map[string]stamp{}, pending)
				}
			}
			wrote = true
		}
		s.mu.Unlock()
		for i := range pending {
			pending[i] = nil
		}
		pending = pending[:0]
		pendingTerms = 0
	}
	n := 0
	for path, info := range seen {
		if pause != nil {
			n++
			if n%16 == 0 {
				pause()
			}
		}
		if old, ok := snap[path]; ok && old.mtime == info.ModTime().UnixNano() && old.size == info.Size() {
			continue
		}
		src, err := read(path)
		if err != nil {
			delete(seen, path)
			continue
		}
		rec := newRecord(path, root, src, info.ModTime().UnixNano(), info.Size())
		pending = append(pending, rec)
		pendingTerms += len(rec.tf)
		if len(pending) >= batchN || pendingTerms >= batchTerms {
			flush()
		}
	}
	flush()
	s.mu.Lock()
	if s.dbs[root] == db {
		_ = db.finishSync(root, seen, snap, wrote)
	}
	s.mu.Unlock()
}

func (s *sqliteIndex) touch(roots, paths []string) {
	rootSet := make([]string, 0, len(roots))
	for _, root := range roots {
		rootSet = append(rootSet, indexRoot(root))
	}
	type batch struct {
		updates map[string]*record
		drops   []string
	}
	work := map[string]*batch{}
	ensure := func(root string) *batch {
		b := work[root]
		if b == nil {
			b = &batch{updates: map[string]*record{}}
			work[root] = b
		}
		return b
	}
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
			ensure(root).drops = append(ensure(root).drops, path)
			continue
		}
		if info.IsDir() {
			listed := markdownFiles(path, nil)
			s.mu.Lock()
			db := s.openLocked(root)
			var known map[string]stamp
			if db != nil {
				known, _ = loadStamp(db.db)
			}
			s.mu.Unlock()
			prefix := path + string(filepath.Separator)
			b := ensure(root)
			for old := range known {
				if old != path && !strings.HasPrefix(old, prefix) {
					continue
				}
				if _, ok := listed[old]; !ok {
					b.drops = append(b.drops, old)
				}
			}
			for file, fi := range listed {
				if rec, ok := known[file]; ok && rec.mtime == fi.ModTime().UnixNano() && rec.size == fi.Size() {
					continue
				}
				src, err := readIndexed(file)
				if err != nil {
					continue
				}
				b.updates[file] = newRecord(file, root, src, fi.ModTime().UnixNano(), fi.Size())
			}
			continue
		}
		if !doc.IsMarkdown(path) || info.Size() > doc.MaxBytes {
			continue
		}
		s.mu.Lock()
		db := s.openLocked(root)
		var mtime, size int64
		have := false
		if db != nil {
			err := db.db.QueryRow(`SELECT mtime, size FROM notes WHERE path = ?`, path).Scan(&mtime, &size)
			have = err == nil
		}
		s.mu.Unlock()
		if have && mtime == info.ModTime().UnixNano() && size == info.Size() {
			continue
		}
		src, err := readIndexed(path)
		if err != nil {
			continue
		}
		ensure(root).updates[path] = newRecord(path, root, src, info.ModTime().UnixNano(), info.Size())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for root, b := range work {
		if len(b.updates) == 0 && len(b.drops) == 0 {
			continue
		}
		db := s.openLocked(root)
		if db == nil {
			continue
		}
		_ = db.writeNotes(root, b.updates, b.drops)
	}
}

func (s *sqliteIndex) put(path, root string, src []byte) {
	root = indexRoot(root)
	info, err := os.Stat(path)
	mtime, size := int64(0), int64(len(src))
	if err == nil {
		mtime = info.ModTime().UnixNano()
		size = info.Size()
	}
	rec := newRecord(path, root, src, mtime, size)
	s.mu.Lock()
	defer s.mu.Unlock()
	db := s.openLocked(root)
	if db == nil {
		return
	}
	_ = db.writeNotes(root, map[string]*record{rec.path: rec}, nil)
}

func (s *sqliteIndex) drop(path string) {
	path = filepath.Clean(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	for root, db := range s.dbs {
		if path == root {
			_ = db.deleteAll()
			s.dropLocked(db)
			continue
		}
		if path == root || strings.HasPrefix(path, root+string(filepath.Separator)) {
			_ = db.writeNotes(root, nil, []string{path})
		}
	}
}

func (s *sqliteIndex) keep(roots []string) {
	set := map[string]bool{}
	for _, root := range roots {
		set[indexRoot(root)] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for root, db := range s.dbs {
		if set[root] {
			continue
		}
		s.dropLocked(db)
	}
}

func (s *sqliteIndex) search(query string, limit int) []Hit {
	terms := tokens(query)
	if len(terms) == 0 || limit <= 0 {
		return nil
	}
	s.mu.Lock()
	var cands []candidate
	for _, db := range s.dbs {
		cands = append(cands, db.collect(terms, limit)...)
	}
	s.mu.Unlock()
	return finishRank(cands, terms, limit)
}

func (s *sqliteIndex) backlinks(path string) []Mention {
	path = filepath.Clean(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Mention
	for _, db := range s.dbs {
		out = append(out, db.mentionsOf(path)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rel != out[j].Rel {
			return out[i].Rel < out[j].Rel
		}
		return out[i].Line < out[j].Line
	})
	return out
}

func (s *sqliteIndex) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, db := range s.dbs {
		db.db.Close()
	}
	s.dbs = map[string]*projectDB{}
}

func (s *sqliteIndex) dropLocked(db *projectDB) {
	if db == nil || db.db == nil {
		return
	}
	db.db.Close()
	delete(s.dbs, db.root)
}

func (s *sqliteIndex) openLocked(root string) *projectDB {
	root = indexRoot(root)
	if db := s.dbs[root]; db != nil {
		return db
	}
	path := cacheFile(s.dir, root)
	db, err := connect(path)
	if err != nil || !schemaOK(db) {
		if db != nil {
			db.Close()
		}
		removeDB(path)
		db, err = connect(path)
		if err != nil {
			return nil
		}
		if err := createSchema(db); err != nil {
			db.Close()
			removeDB(path)
			return nil
		}
	}
	wrapped := &projectDB{root: root, file: path, db: db}
	s.dbs[root] = wrapped
	return wrapped
}

func connect(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	// The file is a cache. A small page cache and no mmap keep it out of the
	// resident set. WAL lets a batch commit without a full fsync.
	pragmas := []string{
		`PRAGMA busy_timeout = 5000`,
		`PRAGMA journal_mode = WAL`,
		`PRAGMA synchronous = NORMAL`,
		`PRAGMA cache_size = -2048`,
		`PRAGMA mmap_size = 0`,
		`PRAGMA temp_store = FILE`,
		`PRAGMA wal_autocheckpoint = 200`,
	}
	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func sqliteDSN(path string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	return u.String()
}

func removeDB(path string) {
	_ = os.Remove(path)
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")
}

func schemaOK(db *sql.DB) bool {
	if db == nil {
		return false
	}
	var v string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'schema'`).Scan(&v); err != nil || v != schemaVersion {
		return false
	}
	probes := []string{
		`SELECT id, path, rel, title, wiki_title, mtime, size, weight FROM notes LIMIT 0`,
		`SELECT id, term, df FROM words LIMIT 0`,
		`SELECT word, doc, tf, weight FROM terms LIMIT 0`,
		`SELECT doc, target, context, line FROM links LIMIT 0`,
		`SELECT target_path, src, src_rel, context, line FROM mentions LIMIT 0`,
	}
	for _, q := range probes {
		rows, err := db.Query(q)
		if err != nil {
			return false
		}
		rows.Close()
	}
	return true
}

func createSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE notes (
			id INTEGER PRIMARY KEY,
			path TEXT NOT NULL UNIQUE,
			rel TEXT NOT NULL,
			title TEXT NOT NULL,
			wiki_title TEXT NOT NULL,
			mtime INTEGER NOT NULL,
			size INTEGER NOT NULL,
			weight INTEGER NOT NULL
		)`,
		`CREATE TABLE words (
			id INTEGER PRIMARY KEY,
			term TEXT NOT NULL UNIQUE,
			df INTEGER NOT NULL
		)`,
		// Clustered by word so a search reads one contiguous posting list.
		// The path and the term text live once, on notes and words.
		`CREATE TABLE terms (
			word INTEGER NOT NULL,
			doc INTEGER NOT NULL,
			tf INTEGER NOT NULL,
			weight INTEGER NOT NULL,
			PRIMARY KEY (word, doc)
		) WITHOUT ROWID`,
		`CREATE INDEX terms_doc ON terms(doc)`,
		`CREATE TABLE links (
			doc INTEGER NOT NULL,
			target TEXT NOT NULL,
			context TEXT NOT NULL,
			line INTEGER NOT NULL
		)`,
		`CREATE INDEX links_doc ON links(doc)`,
		`CREATE TABLE mentions (
			target_path TEXT NOT NULL,
			src TEXT NOT NULL,
			src_rel TEXT NOT NULL,
			context TEXT NOT NULL,
			line INTEGER NOT NULL
		)`,
		`CREATE INDEX mentions_target ON mentions(target_path)`,
		`INSERT INTO meta(key, value) VALUES ('schema', '` + schemaVersion + `')`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

type rowQuery interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
	Exec(query string, args ...any) (sql.Result, error)
}

func loadStamp(q rowQuery) (map[string]stamp, error) {
	rows, err := q.Query(`SELECT path, mtime, size FROM notes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]stamp{}
	for rows.Next() {
		var path string
		var st stamp
		if err := rows.Scan(&path, &st.mtime, &st.size); err != nil {
			return nil, err
		}
		out[path] = st
	}
	return out, rows.Err()
}

func (p *projectDB) writeBatch(snap map[string]stamp, recs []*record) error {
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	w, err := newNoteWriter(tx)
	if err != nil {
		return err
	}
	defer w.close()
	for _, rec := range recs {
		var live stamp
		err := tx.QueryRow(`SELECT mtime, size FROM notes WHERE path = ?`, rec.path).Scan(&live.mtime, &live.size)
		if err == nil {
			if prev, had := snap[rec.path]; had && live != prev {
				continue
			}
		}
		if err := w.save(rec); err != nil {
			return err
		}
		rec.tf = nil
	}
	return tx.Commit()
}

func (p *projectDB) finishSync(root string, seen map[string]os.FileInfo, snap map[string]stamp, wrote bool) error {
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	live, err := loadStamp(tx)
	if err != nil {
		return err
	}
	deleted := false
	for path, st := range live {
		if seen[path] != nil {
			continue
		}
		if snap[path] != st {
			continue
		}
		if err := deleteNote(tx, path); err != nil {
			return err
		}
		deleted = true
	}
	if !wrote && !deleted {
		return nil
	}
	if err := rebuildMentions(tx, root); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, _ = p.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return nil
}

func (p *projectDB) apply(root string, seen map[string]os.FileInfo, snap map[string]stamp, updates map[string]*record) error {
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	live, err := loadStamp(tx)
	if err != nil {
		return err
	}
	changed := false
	for path, st := range live {
		if seen[path] != nil {
			continue
		}
		if snap[path] != st {
			continue
		}
		if err := deleteNote(tx, path); err != nil {
			return err
		}
		changed = true
	}
	w, err := newNoteWriter(tx)
	if err != nil {
		return err
	}
	defer w.close()
	for path, rec := range updates {
		if st, ok := live[path]; ok {
			if prev, had := snap[path]; had && st != prev {
				continue
			}
		}
		if err := w.save(rec); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := rebuildMentions(tx, root); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *projectDB) writeNotes(root string, updates map[string]*record, drops []string) error {
	if len(updates) == 0 && len(drops) == 0 {
		return nil
	}
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	live, err := loadStamp(tx)
	if err != nil {
		return err
	}
	changed := false
	for path := range live {
		if !pathDropped(drops, path) {
			continue
		}
		if err := deleteNote(tx, path); err != nil {
			return err
		}
		changed = true
	}
	w, err := newNoteWriter(tx)
	if err != nil {
		return err
	}
	defer w.close()
	for _, rec := range updates {
		if pathDropped(drops, rec.path) {
			continue
		}
		if err := w.save(rec); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := rebuildMentions(tx, root); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *projectDB) deleteAll() error {
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM terms`, `DELETE FROM links`, `DELETE FROM mentions`, `DELETE FROM notes`, `DELETE FROM words`} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type noteWriter struct {
	tx                                                                    *sql.Tx
	note, dying, dec, delWords, delTerms, insTerm, delLinks, insLink, inc *sql.Stmt
	selWord, insWord                                                      *sql.Stmt
	words                                                                 map[string]int64
}

func newNoteWriter(tx *sql.Tx) (*noteWriter, error) {
	w := &noteWriter{tx: tx, words: map[string]int64{}}
	var err error
	prepare := func(query string) *sql.Stmt {
		if err != nil {
			return nil
		}
		var stmt *sql.Stmt
		stmt, err = tx.Prepare(query)
		return stmt
	}
	w.note = prepare(`INSERT INTO notes(path, rel, title, wiki_title, mtime, size, weight)
		VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			rel = excluded.rel,
			title = excluded.title,
			wiki_title = excluded.wiki_title,
			mtime = excluded.mtime,
			size = excluded.size,
			weight = excluded.weight
		RETURNING id`)
	w.dying = prepare(`SELECT w.term FROM terms t JOIN words w ON w.id = t.word WHERE t.doc = ? AND w.df = 1`)
	w.dec = prepare(`UPDATE words SET df = df - 1 WHERE id IN (SELECT word FROM terms WHERE doc = ?)`)
	w.delWords = prepare(`DELETE FROM words WHERE df <= 0`)
	w.delTerms = prepare(`DELETE FROM terms WHERE doc = ?`)
	w.insTerm = prepare(`INSERT INTO terms(word, doc, tf, weight) VALUES(?, ?, ?, ?)`)
	w.delLinks = prepare(`DELETE FROM links WHERE doc = ?`)
	w.insLink = prepare(`INSERT INTO links(doc, target, context, line) VALUES(?, ?, ?, ?)`)
	w.selWord = prepare(`SELECT id FROM words WHERE term = ?`)
	w.insWord = prepare(`INSERT INTO words(term, df) VALUES(?, 0) RETURNING id`)
	w.inc = prepare(`UPDATE words SET df = df + 1 WHERE id = ?`)
	if err != nil {
		w.close()
		return nil, err
	}
	return w, nil
}

func (w *noteWriter) close() {
	for _, stmt := range []*sql.Stmt{w.note, w.dying, w.dec, w.delWords, w.delTerms, w.insTerm, w.delLinks, w.insLink, w.selWord, w.insWord, w.inc} {
		if stmt != nil {
			stmt.Close()
		}
	}
}

func (w *noteWriter) dropPostings(doc int64) error {
	rows, err := w.dying.Query(doc)
	if err != nil {
		return err
	}
	for rows.Next() {
		var term string
		if err := rows.Scan(&term); err != nil {
			rows.Close()
			return err
		}
		delete(w.words, term)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if _, err := w.dec.Exec(doc); err != nil {
		return err
	}
	if _, err := w.delWords.Exec(); err != nil {
		return err
	}
	if _, err := w.delTerms.Exec(doc); err != nil {
		return err
	}
	_, err = w.delLinks.Exec(doc)
	return err
}

func (w *noteWriter) wordID(term string) (int64, error) {
	if id, ok := w.words[term]; ok {
		return id, nil
	}
	var id int64
	err := w.selWord.QueryRow(term).Scan(&id)
	if err == sql.ErrNoRows {
		if err := w.insWord.QueryRow(term).Scan(&id); err != nil {
			return 0, err
		}
	} else if err != nil {
		return 0, err
	}
	w.words[term] = id
	return id, nil
}

func (w *noteWriter) save(rec *record) error {
	var doc int64
	err := w.tx.QueryRow(`SELECT id FROM notes WHERE path = ?`, rec.path).Scan(&doc)
	if err == nil {
		if err := w.dropPostings(doc); err != nil {
			return err
		}
	} else if err != sql.ErrNoRows {
		return err
	}
	if err := w.note.QueryRow(rec.path, rec.rel, rec.title, rec.wikiTitle, rec.mtime, rec.size, rec.len).Scan(&doc); err != nil {
		return err
	}
	var termErr error
	rec.eachTerm(func(term string, n int) {
		if termErr != nil {
			return
		}
		word, err := w.wordID(term)
		if err != nil {
			termErr = err
			return
		}
		if _, err := w.insTerm.Exec(word, doc, n, rec.len); err != nil {
			termErr = err
			return
		}
		if _, err := w.inc.Exec(word); err != nil {
			termErr = err
		}
	})
	if termErr != nil {
		return termErr
	}
	for _, m := range rec.mentions {
		if _, err := w.insLink.Exec(doc, m.Target, m.Context, m.Line); err != nil {
			return err
		}
	}
	return nil
}

func deleteNote(tx rowQuery, path string) error {
	var doc int64
	err := tx.QueryRow(`SELECT id FROM notes WHERE path = ?`, path).Scan(&doc)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE words SET df = df - 1 WHERE id IN (SELECT word FROM terms WHERE doc = ?)`, doc); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM words WHERE df <= 0`); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM terms WHERE doc = ?`,
		`DELETE FROM links WHERE doc = ?`,
		`DELETE FROM notes WHERE id = ?`,
	} {
		if _, err := tx.Exec(q, doc); err != nil {
			return err
		}
	}
	return nil
}

func rebuildMentions(tx *sql.Tx, root string) error {
	if _, err := tx.Exec(`DELETE FROM mentions`); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT path, rel, wiki_title, size FROM notes`)
	if err != nil {
		return err
	}
	catalog := new(doc.WikiCatalog)
	relOf := map[string]string{}
	for rows.Next() {
		var path, rel, title string
		var size int64
		if err := rows.Scan(&path, &rel, &title, &size); err != nil {
			rows.Close()
			return err
		}
		relOf[path] = rel
		catalog.Add(path, title, size > 0)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rows, err = tx.Query(`SELECT n.path, l.target, l.context, l.line FROM links l JOIN notes n ON n.id = l.doc`)
	if err != nil {
		return err
	}
	incoming := map[string][]Mention{}
	for rows.Next() {
		var src, target, context string
		var line int
		if err := rows.Scan(&src, &target, &context, &line); err != nil {
			rows.Close()
			return err
		}
		path, ok := catalog.Resolve(root, src, target)
		if !ok {
			continue
		}
		incoming[path] = append(incoming[path], Mention{src, relOf[src], context, line})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for target, refs := range incoming {
		sort.Slice(refs, func(i, j int) bool {
			if refs[i].Rel != refs[j].Rel {
				return refs[i].Rel < refs[j].Rel
			}
			if refs[i].Line != refs[j].Line {
				return refs[i].Line < refs[j].Line
			}
			if refs[i].Path != refs[j].Path {
				return refs[i].Path < refs[j].Path
			}
			return refs[i].Context < refs[j].Context
		})
		refs = slices.Compact(refs)
		for _, ref := range refs {
			if _, err := tx.Exec(`INSERT INTO mentions(target_path, src, src_rel, context, line) VALUES(?, ?, ?, ?, ?)`,
				target, ref.Path, ref.Rel, ref.Context, ref.Line); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *projectDB) collect(terms []string, limit int) []candidate {
	var n int
	var avg float64
	if err := p.db.QueryRow(`SELECT COUNT(*), IFNULL(AVG(weight), 0) FROM notes`).Scan(&n, &avg); err != nil || n == 0 || limit <= 0 {
		return nil
	}
	docs := float64(n)
	type acc struct {
		score float64
		got   int
	}
	score := map[int64]*acc{}
	for i, term := range terms {
		words := []string{term}
		if i == len(terms)-1 && len(term) >= 2 {
			words = p.expand(term)
		}
		seen := map[int64]bool{}
		for _, word := range words {
			var id int64
			var df int
			err := p.db.QueryRow(`SELECT id, df FROM words WHERE term = ? AND df > 0`, word).Scan(&id, &df)
			if err != nil {
				continue
			}
			rows, err := p.db.Query(`SELECT doc, tf, weight FROM terms WHERE word = ?`, id)
			if err != nil {
				continue
			}
			for rows.Next() {
				var doc int64
				var tf, weight int
				if err := rows.Scan(&doc, &tf, &weight); err != nil {
					rows.Close()
					return nil
				}
				if seen[doc] {
					continue
				}
				seen[doc] = true
				a := score[doc]
				if a == nil {
					a = &acc{}
					score[doc] = a
				}
				a.score += bm25(float64(tf), float64(weight), avg, docs, float64(df))
				a.got++
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil
			}
			rows.Close()
		}
	}
	if len(score) == 0 {
		return nil
	}
	rows, err := p.db.Query(`SELECT id, path, title, rel FROM notes`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []candidate
	for rows.Next() {
		var id int64
		var c candidate
		if err := rows.Scan(&id, &c.path, &c.title, &c.rel); err != nil {
			return out
		}
		a := score[id]
		if a == nil {
			continue
		}
		c.root = p.root
		c.score = a.score
		c.got = a.got
		out = append(out, c)
	}
	return out
}

func (p *projectDB) expand(prefix string) []string {
	end, ok := prefixEnd(prefix)
	if !ok {
		return []string{prefix}
	}
	rows, err := p.db.Query(`SELECT term FROM words WHERE term >= ? AND term < ? AND df > 0 ORDER BY term LIMIT 32`, prefix, end)
	if err != nil {
		return []string{prefix}
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var term string
		if err := rows.Scan(&term); err != nil {
			return []string{prefix}
		}
		out = append(out, term)
	}
	if err := rows.Err(); err != nil {
		return []string{prefix}
	}
	if !hasTerm(out, prefix) {
		var one int
		if err := p.db.QueryRow(`SELECT 1 FROM words WHERE term = ? AND df > 0`, prefix).Scan(&one); err == nil {
			out = append(out, prefix)
		}
	}
	if len(out) == 0 {
		return []string{prefix}
	}
	return out
}

func prefixEnd(prefix string) (string, bool) {
	r := []rune(prefix)
	if len(r) == 0 || r[len(r)-1] == unicode.MaxRune {
		return "", false
	}
	r[len(r)-1]++
	return string(r), true
}

func (p *projectDB) mentionsOf(path string) []Mention {
	rows, err := p.db.Query(`SELECT src, src_rel, context, line FROM mentions WHERE target_path = ? ORDER BY src_rel, line`, path)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Mention
	for rows.Next() {
		var m Mention
		if err := rows.Scan(&m.Path, &m.Rel, &m.Context, &m.Line); err != nil {
			return out
		}
		out = append(out, m)
	}
	return out
}
