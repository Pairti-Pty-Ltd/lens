//go:build js && wasm && lensdebug

package main

import (
	"strings"
	"syscall/js"
	"time"

	"pairti-lense/internal/watch"
)

// Debug hooks for capturing the live merge in the browser build, which has
// no file watcher. Built only with -tags lensdebug; release builds omit them.
//
//	lensDebugDisk(name, text)  delivers text as the new disk revision of the
//	                           open document whose path ends in name
//	lensDebugClock(ms)         freezes the glow clock at ms after an epoch;
//	                           a negative value returns to the wall clock
//	lensDebugStatus()          the footer status line
func init() {
	debugHooks = func(s *shell) {
		epoch := time.Unix(1_800_000_000, 0)
		frozen := -1.0
		s.now = func() time.Time {
			if frozen < 0 {
				return time.Now()
			}
			return epoch.Add(time.Duration(frozen * float64(time.Millisecond)))
		}
		js.Global().Set("lensDebugDisk", js.FuncOf(func(_ js.Value, args []js.Value) any {
			name, text := args[0].String(), args[1].String()
			for _, d := range s.docs {
				if strings.HasSuffix(d.path, "/"+name) {
					return s.receiveFile(d.path, watch.File{Text: text})
				}
			}
			return false
		}))
		js.Global().Set("lensDebugClock", js.FuncOf(func(_ js.Value, args []js.Value) any {
			frozen = args[0].Float()
			s.pumpGlows(nil)
			s.redraw()
			return nil
		}))
		js.Global().Set("lensDebugStatus", js.FuncOf(func(js.Value, []js.Value) any {
			if s.line3 == nil {
				return ""
			}
			return s.line3.Get()
		}))
	}
}
