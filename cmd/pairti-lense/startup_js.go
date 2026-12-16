//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"syscall/js"

	"github.com/gogpu/gogpu"
	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"unicode/utf8"

	"github.com/gogpu/ui/theme/material3"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
	"pairti-lense/internal/project"
	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
)

// debugHooks is set by the lensdebug build tag; release builds leave it nil.
var debugHooks func(*shell)

var browserRoot = func(p *ui.Pulse) widget.Widget { return p }

func main() {
	page := js.Global()
	look := theme.Pairti()
	s := &shell{
		lib:  &library.Library{Paths: []string{webRoot}},
		look: look, base: look, zoomIndex: theme.ZoomIndex("100%"), imgScaleIndex: theme.ImageScaleIndex("100%"),
		documentPane: documentPane{active: -1}, histAt: -1,
		idx:        index.New(),
		expanded:   map[string]bool{webRoot: true},
		cache:      map[string][]doc.DirEntry{},
		projects:   []doc.Project{{Name: path.Base(webRoot), Root: webRoot}},
		reportRoot: webRoot,
		remote:     &browserFiles{},
	}
	s.platformChrome = func(t theme.Theme) {
		style := page.Get("document").Get("documentElement").Get("style")
		for name, color := range map[string]uint32{"canvas": t.Canvas, "surface": t.Surface, "ink": t.Ink, "muted": t.Muted, "rule": t.Rule, "accent": t.Accent, "well": t.CodeFill} {
			style.Call("setProperty", "--"+name, fmt.Sprintf("#%06x", color))
		}
		scheme := "dark"
		if t.Light() {
			scheme = "light"
		}
		style.Set("colorScheme", scheme)
	}
	savePreference := func(key string) func(string) error {
		return func(label string) error {
			if msg := page.Call("saveReadingPreference", key, label).String(); msg != "" {
				return fmt.Errorf("%s", msg)
			}
			return nil
		}
	}
	s.readingPreset = theme.ParseReadingPreset(page.Call("loadReadingPreference", "lens.readingTheme").String())
	s.saveReadingTheme = savePreference("lens.readingTheme")
	s.readingWidth = theme.ParseReadingWidth(page.Call("loadReadingPreference", "lens.readingWidth").String())
	s.saveReadingWidth = savePreference("lens.readingWidth")
	libraryMode := page.Get("libraryMode").Bool()
	s.lib.OpenRaw = !libraryMode
	if libraryMode {
		s.remote.history = &libraryHistory{base: page.Get("location").Get("origin").String(), pending: make(chan func(), 8)}
	}
	host := gogpu.NewApp(gogpu.DefaultConfig().WithTitle("Lens"))
	window := app.New(app.WithWindowProvider(host), app.WithPlatformProvider(host), app.WithEventSource(s.menuEventSource(host.EventSource())), app.WithTheme(material3.NewDark(widget.Hex(look.Accent)).AsTheme()))
	s.wake = host.RequestRedraw
	s.menuContext = window.Window().Context()
	s.clipboard = host
	s.files.confirmClose = func(name string) closeChoice {
		if page.Call("confirm", "Discard unsaved changes to "+path.Base(name)+"?").Bool() {
			return discardClose
		}
		return cancelClose
	}
	s.initWidgets()
	if debugHooks != nil {
		debugHooks(s)
	}
	window.SetRoot(browserRoot(ui.NewPulse(s.build(), s.tick)))

	var names []string
	s.remote.list = func() { s.populateBrowserTree(names) }
	s.remote.load = func(it ui.Item, open func(ui.Item)) {
		request := s.remote.request
		browserResult(page.Call("readMarkdown", it.Rel), func(result js.Value) {
			if request != s.remote.request {
				return
			}
			s.remote.readyPath = it.Path
			s.remote.data = []byte(result.Get("text").String())
			s.remoteNoteChanged(it.Path, s.remote.data)
			open(it)
			s.remote.readyPath = ""
			s.remote.data = nil
			page.Call("openedMarkdown", it.Rel, result.Get("revision"))
			host.RequestRedraw()
		}, func(msg string) {
			if request == s.remote.request {
				s.showMessage(msg)
				host.RequestRedraw()
			}
		})
	}
	s.remote.save = func(name string, b *edit.Buffer) {
		text := b.Text()
		browserResult(page.Call("writeMarkdown", strings.TrimPrefix(name, webRoot+"/"), text), func(js.Value) {
			s.remoteNoteChanged(name, []byte(text))
			s.documentSaved(name, b, text)
			host.RequestRedraw()
		}, func(msg string) { s.showMessage(msg); host.RequestRedraw() })
	}
	if libraryMode {
		s.remote.reports.save = func(book project.Book, version string, done func(string), failed func(string)) {
			data, err := json.Marshal(book)
			if err != nil {
				failed(err.Error())
				return
			}
			browserResult(page.Call("writeReports", string(data), version), func(v js.Value) {
				done(v.String())
				host.RequestRedraw()
			}, func(msg string) { failed(msg); host.RequestRedraw() })
		}
		s.remote.reports.load = func(done func(project.Book, string), failed func(string)) {
			browserResult(page.Call("readReports"), func(v js.Value) {
				var catalog struct {
					Book    project.Book
					Version string
				}
				if err := json.Unmarshal([]byte(v.String()), &catalog); err != nil {
					failed("Invalid report catalogue.")
				} else {
					done(catalog.Book, catalog.Version)
				}
				host.RequestRedraw()
			}, func(msg string) { failed(msg); host.RequestRedraw() })
		}
		s.remote.reports.read = func(paths []string, done func(map[string][]byte)) {
			rels := make([]any, len(paths))
			for i, p := range paths {
				rels[i] = strings.TrimPrefix(p, webRoot+"/")
			}
			browserResult(page.Call("readNotes", js.ValueOf(rels)), func(v js.Value) {
				texts := map[string][]byte{}
				for i, p := range paths {
					if t := v.Index(i); t.Type() == js.TypeString {
						texts[p] = []byte(t.String())
					}
				}
				done(texts)
				host.RequestRedraw()
			}, func(string) { done(nil); host.RequestRedraw() })
		}
	}
	expose := func(name string, fn func([]js.Value) any) {
		page.Set(name, js.FuncOf(func(_ js.Value, args []js.Value) any { return fn(args) }))
	}
	// DOM clipboard events are synchronous. Dispatch cell keystrokes in the
	// same queue so a paste following Enter cannot overtake the newline.
	gridKeys := map[string]event.Key{"Tab": event.KeyTab, "Escape": event.KeyEscape, "Enter": event.KeyEnter, "ArrowLeft": event.KeyLeft, "ArrowRight": event.KeyRight, "ArrowUp": event.KeyUp, "ArrowDown": event.KeyDown, "Home": event.KeyHome, "End": event.KeyEnd, "Backspace": event.KeyBackspace, "Delete": event.KeyDelete}
	expose("gridKeyDown", func(args []js.Value) any {
		p := s.currentPage()
		if s.editing || p == nil || !p.IsFocused() || p.GridField() == nil {
			return ""
		}
		e := args[0]
		name := e.Get("key").String()
		if e.Get("isComposing").Bool() || name == "Dead" {
			return "native"
		}
		mods := event.ModNone
		if e.Get("shiftKey").Bool() {
			mods |= event.ModShift
		}
		key := gridKeys[name]
		var ch rune
		if utf8.RuneCountInString(name) == 1 {
			ch, _ = utf8.DecodeRuneInString(name)
		}
		if e.Get("metaKey").Bool() || e.Get("ctrlKey").Bool() {
			switch strings.ToLower(name) {
			case "c", "x", "v":
				return "native"
			case "a":
				key = event.KeyA
			case "z":
				key = event.KeyZ
			case "s":
				key = event.KeyS
			default:
				return ""
			}
			if e.Get("metaKey").Bool() {
				mods |= event.ModSuper
			} else {
				mods |= event.ModCtrl
			}
		}
		if key == event.KeyUnknown && ch == 0 {
			return ""
		}
		if p.Event(s.menuContext, event.NewKeyEvent(event.KeyPress, key, ch, mods)) {
			host.RequestRedraw()
			return "handled"
		}
		return ""
	})
	expose("gridClipboard", func(a []js.Value) any {
		p := s.currentPage()
		if s.editing || p == nil || !p.IsFocused() || p.GridField() == nil {
			return nil
		}
		f := p.GridField()
		switch a[0].String() {
		case "paste":
			value := strings.ReplaceAll(a[1].String(), "\r\n", "\n")
			if value != "" {
				f.DeleteSelection()
				f.InsertText(value)
				p.GridFieldChanged()
			}
			return ""
		case "copy", "cut":
			from, to, ok := f.Selection()
			if !ok {
				return ""
			}
			value := string([]rune(f.Text())[from:to])
			if a[0].String() == "cut" {
				f.DeleteSelection()
				p.GridFieldChanged()
			}
			return value
		}
		return nil
	})
	expose("setMentions", func(a []js.Value) any {
		var mentions map[string][]index.Mention
		if err := json.Unmarshal([]byte(a[0].String()), &mentions); err != nil {
			return false
		}
		s.remote.mentions = mentions
		s.fillMentions()
		host.RequestRedraw()
		return true
	})
	expose("setReportCatalog", func(a []js.Value) any {
		var catalog struct {
			Book    project.Book
			Version string
			Outputs []ui.ExportFormat
		}
		if err := json.Unmarshal([]byte(a[0].String()), &catalog); err != nil {
			return false
		}
		s.useRemoteBook(catalog.Book, catalog.Version)
		s.remote.formats = catalog.Outputs
		s.remote.export = func(id, name, output string) { page.Call("exportReport", id, name, output) }
		s.refresh()
		host.RequestRedraw()
		return true
	})
	expose("setDocuments", func(a []js.Value) any {
		names = nil
		for i := 0; i < a[0].Length(); i++ {
			names = append(names, a[0].Index(i).String())
		}
		s.remote.list()
		return nil
	})
	expose("openImported", func(a []js.Value) any {
		name := a[0].String()
		it := ui.Item{Path: path.Join(webRoot, name), Rel: name, ProjectRoot: webRoot, ProjectName: "Library"}
		if i := s.indexOf(it.Path); i >= 0 {
			if !s.canCloseFile(i) {
				return false
			}
			s.dropDoc(i)
		}
		s.openReplacing(it)
		return true
	})
	expose("activePath", func([]js.Value) any { return strings.TrimPrefix(s.docPath, webRoot+"/") })
	expose("markdownText", func([]js.Value) any {
		if s.buf == nil {
			return ""
		}
		return s.buf.Text()
	})
	expose("hasEdits", func([]js.Value) any {
		for _, d := range s.docs {
			if d.buf != nil && d.buf.Dirty() {
				return true
			}
		}
		return false
	})
	expose("menuItems", func([]js.Value) any {
		var items []any
		for _, c := range s.menuCommands() {
			items = append(items, map[string]any{"group": c.group, "title": c.title, "enabled": s.browserCommand(c) && (c.enabled == nil || c.enabled()), "checked": c.checked != nil && c.checked()})
		}
		return items
	})
	expose("invokeMenu", func(a []js.Value) any {
		for _, c := range s.menuCommands() {
			if c.group == a[0].String() && c.title == a[1].String() && s.browserCommand(c) {
				c.invoke()
				host.RequestRedraw()
				break
			}
		}
		return nil
	})
	if err := runBrowser(host, window); err != nil {
		page.Call("showError", err.Error())
	}
}

// Release the per-request callbacks on both resolution and rejection.
func browserResult(promise js.Value, done func(js.Value), failed func(string)) {
	var ok, bad js.Func
	release := func() { ok.Release(); bad.Release() }
	ok = js.FuncOf(func(_ js.Value, args []js.Value) any { defer release(); done(args[0]); return nil })
	bad = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer release()
		failed(args[0].Get("message").String())
		return nil
	})
	promise.Call("then", ok, bad)
}

func (s *shell) browserCommand(c menuCommand) bool {
	if c.group == "Reports" || strings.HasPrefix(c.group, "Reports\x00") {
		return s.browserReportCommand(c)
	}
	switch c.group {
	case "File":
		return c.title == "Save" || c.title == "Close Tab"
	case "View", menuGroup("View", "Reading Theme"), menuGroup("View", "Reading Width"), "Insert", "Lens":
		return true
	case "Edit":
		return c.title != "Cut" && c.title != "Copy" && c.title != "Paste"
	case "Go":
		return c.title != "History" || s.remote.history != nil
	}
	return false
}
