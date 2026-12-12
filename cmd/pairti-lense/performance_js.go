//go:build js && wasm && lensperf

package main

import (
	"path"
	"runtime"
	"syscall/js"
	"time"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/ui"
	"pairti-lense/internal/watch"
)

// The driver waits for the asynchronous library read before sampling frames.
func init() {
	var root *timedRoot
	browserRoot = func(p *ui.Pulse) widget.Widget { root = &timedRoot{Pulse: p}; return root }
	debugHooks = func(s *shell) {
		js.Global().Set("lensPerfStats", js.FuncOf(func(js.Value, []js.Value) any {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			return map[string]any{"layout": float64(root.layout) / float64(time.Millisecond), "draw": float64(root.draw) / float64(time.Millisecond), "alloc": float64(m.TotalAlloc), "allocs": float64(m.Mallocs), "heap": float64(m.HeapAlloc)}
		}))
		js.Global().Set("lensPerfAction", js.FuncOf(func(_ js.Value, args []js.Value) any {
			switch args[0].String() {
			case "open":
				name := args[1].String()
				s.openTab(ui.Item{Path: path.Join(webRoot, name), Rel: name, ProjectRoot: webRoot, ProjectName: "Library"})
			case "scroll":
				s.paneAt(s.focus).scroll.Set(750)
			case "type":
				ed := s.currentEditor()
				for _, r := range "ix" {
					if !ed.Event(nil, event.NewKeyEvent(event.KeyPress, event.KeyUnknown, r, 0)) {
						return false
					}
				}
			case "reload":
				if !s.receiveFile(s.docPath, watch.File{Text: s.buf.Text() + "\nChanged\n"}) {
					return false
				}
			case "pane-resize":
				s.pair.Tree.Fraction = .63
				s.pair.Changed()
			case "tab-switch":
				s.show(1)
			default:
				return false
			}
			s.redraw()
			return true
		}))
	}
}
