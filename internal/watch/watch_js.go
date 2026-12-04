//go:build js && wasm

// Package watch is a no-op stub in the browser build, where documents are
// synced over HTTP by cmd/pairti-lense/startup_js.go.
package watch

type Changes struct {
	Files   map[string]File
	Dirs    map[string]bool
	Entries map[string]EntryChange
	Rescan  bool
}

type EntryChange struct{ Before, After EntryType }

type EntryType uint8

const (
	Absent EntryType = iota
	Document
	Directory
)

type Stats struct {
	DocReads    int64
	TreeScans   int64
	DocBatches  int64
	TreeBatches int64
}

type File struct {
	Text    string
	Missing bool
}

type Watch struct{}

func New(func()) *Watch                      { return &Watch{} }
func (*Watch) Close()                        {}
func (*Watch) Stats() Stats                  { return Stats{} }
func (*Watch) Reconcile()                    {}
func (*Watch) SimulateDroppedEvents()        {}
func (*Watch) Documents(map[string]string)   {}
func (*Watch) Observed(string, File)         {}
func (*Watch) Tree([]string)                 {}
func (*Watch) Take() Changes                 { return Changes{} }
