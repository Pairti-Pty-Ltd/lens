//go:build !js

// The console is a desktop PTY. This file stays out of the js/wasm test binary.
package ui

import (
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/gogpu/gg/scene"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/term"
)

type fakeShell struct {
	view term.View
	got  []byte
}

func (f *fakeShell) Exited() bool         { return false }
func (f *fakeShell) Generation() uint64   { return f.view.Gen }
func (f *fakeShell) ViewAt(int) term.View { return f.view }
func (f *fakeShell) Resize(int, int)      {}
func (f *fakeShell) Write(p []byte)       { f.got = append(f.got, p...) }
func (f *fakeShell) Paste(text string)    { f.got = append(f.got, text...) }
func (f *fakeShell) Close()               {}

func cells(text string) term.View {
	v := term.View{Cols: len(text), Rows: 1, Gen: 1, CurOn: true}
	v.Cells = make([]term.Cell, len(text))
	for i, r := range text {
		v.Cells[i] = term.Cell{Text: string(r), Width: 1}
	}
	return v
}

func TestConsolePaintsCommandOutput(t *testing.T) {
	c := NewConsole()
	sh := &fakeShell{view: cells("PAIRTI_OUT")}
	c.sess = sh
	c.open = true
	if !c.Pump() || !c.NeedsRedraw() {
		t.Fatal("new text did not ask for a redraw")
	}
	if c.Pump() {
		t.Fatal("unchanged text redrawn")
	}
	c.SetBounds(geometry.NewRect(0, 40, 400, consoleH))
	canvas := uitest.DrawWidget(c)
	var saw bool
	for _, g := range glyphs(canvas) {
		if g.text == "PAIRTI_OUT" {
			saw = true
		}
	}
	if !saw {
		t.Fatal("output line was not drawn")
	}
	for _, tx := range canvas.StyledTexts {
		if tx.Text == "PAIRTI_OUT" && tx.Style.FontFamily != ShellFace() {
			t.Fatalf("shell face %q", tx.Style.FontFamily)
		}
	}
	sh.view.Gen = 2
	if !c.Pump() {
		t.Fatal("later output was ignored")
	}
}

func TestConsoleCursorUsesTheSettledCell(t *testing.T) {
	c := NewConsole()
	c.open = true
	text := "abcdef"
	v := cells(text)
	v.CurX, v.CurY, v.CurOn = 3, 0, true
	c.sess = &fakeShell{view: v}
	c.SetBounds(geometry.NewRect(0.4, 0, 400, consoleH))
	sc := scene.NewScene()
	canvas, closeRecorder := widget.GetSceneRecorderFactory()(sc, 400, int(consoleH))
	defer closeRecorder()
	c.Draw(nil, canvas)
	cw, _ := c.cellSize(canvas)
	cols := c.cols
	c.Draw(nil, canvas)
	if c.cols != cols {
		t.Fatalf("second paint changed columns %d to %d", cols, c.cols)
	}
	dec := scene.NewDecoder(sc.Encoding())
	var found bool
	for dec.Next() {
		if dec.Tag() != scene.TagText {
			continue
		}
		_, glyphs, line, _ := dec.Text()
		if line != text || len(glyphs) < 4 {
			continue
		}
		found = true
		for i := range glyphs {
			want := float32(i) * cw
			if math.Abs(float64(glyphs[i].X-want)) > 0.05 {
				t.Fatalf("glyph %d at %.3f, cell %.3f", i, glyphs[i].X, want)
			}
		}
	}
	if !found {
		t.Fatal("shell text was not drawn on the grid")
	}
}

func TestEnterSendsAReturn(t *testing.T) {
	c := NewConsole()
	c.open = true
	c.SetFocused(true)
	sh := &fakeShell{}
	c.sess = sh
	ev := event.NewKeyEvent(event.KeyPress, event.KeyEnter, 0, 0)
	if !c.Event(nil, ev) || string(sh.got) != "\r" {
		t.Fatalf("enter %q", sh.got)
	}
}

func TestConsoleWheelScrollsBack(t *testing.T) {
	c := NewConsole()
	c.open = true
	c.sess = &fakeShell{view: term.View{Cols: 4, Rows: 2, Hist: 20, Gen: 1}}
	c.SetBounds(geometry.NewRect(0, 0, 200, consoleH))
	upY, downY := float32(-3), float32(30)
	if runtime.GOOS != "darwin" {
		upY, downY = -upY, -downY // non-natural wheels: positive delta scrolls back
	}
	up := event.NewWheelEvent(geometry.Pt(0, upY), geometry.Pt(20, 40), geometry.Pt(20, 40), 0)
	if !c.Event(nil, up) || c.back < 1 {
		t.Fatalf("back %d", c.back)
	}
	down := event.NewWheelEvent(geometry.Pt(0, downY), geometry.Pt(20, 40), geometry.Pt(20, 40), 0)
	if !c.Event(nil, down) || c.back != 0 {
		t.Fatalf("back after down %d", c.back)
	}
}

func TestFocusedShellKeepsSlash(t *testing.T) {
	c := NewConsole()
	c.open = true
	c.SetFocused(true)
	sh := &fakeShell{}
	c.sess = sh
	slash := event.NewKeyEvent(event.KeyPress, event.KeySlash, 0, 0)
	if !c.Event(nil, slash) || len(sh.got) != 0 {
		t.Fatalf("slash key wrote %q", sh.got)
	}
	text := event.NewKeyEvent(event.KeyPress, event.KeyUnknown, '/', 0)
	if !c.Event(nil, text) || string(sh.got) != "/" {
		t.Fatalf("slash text %q", sh.got)
	}
	if !c.GrabsKey(event.KeyTab) {
		t.Fatal("focused shell does not keep tab")
	}
	c.SetFocused(false)
	if c.Event(nil, slash) {
		t.Fatal("unfocused shell kept the slash")
	}
	if c.GrabsKey(event.KeyTab) {
		t.Fatal("unfocused shell kept tab")
	}
	c.SetFocused(true)
	ctrl := event.NewKeyEvent(event.KeyPress, event.KeyC, 0, event.ModCtrl)
	sh.got = nil
	if !c.Event(nil, ctrl) || string(sh.got) != "\x03" {
		t.Fatalf("ctrl-c %q", sh.got)
	}
}

func TestConsoleDragGrowsThePane(t *testing.T) {
	c := NewConsole()
	c.open = true
	c.sess = &fakeShell{}
	c.SetBounds(geometry.NewRect(0, 300, 400, consoleH))
	ctx := uitest.NewMockContext()
	press := event.NewMouseEvent(event.MousePress, event.ButtonLeft, event.ButtonStateLeft,
		geometry.Pt(20, 302), geometry.Pt(20, 302), 0)
	if !c.Event(ctx, press) {
		t.Fatal("edge press was not consumed")
	}
	if ctx.Cursor() != widget.CursorResizeNS {
		t.Fatalf("cursor %v", ctx.Cursor())
	}
	drag := event.NewMouseEvent(event.MouseDrag, event.ButtonLeft, event.ButtonStateLeft,
		geometry.Pt(20, 202), geometry.Pt(20, 202), 0)
	if !c.Event(ctx, drag) {
		t.Fatal("drag was not consumed")
	}
	size := c.Layout(nil, geometry.Constraints{MaxWidth: 400, MaxHeight: 800})
	if size.Height < 240 {
		t.Fatalf("height %v", size.Height)
	}
}

func TestConsolePasteWritesClipboardToTerminal(t *testing.T) {
	c := NewConsole()
	sh := &fakeShell{}
	c.sess = sh
	c.SetOpen(true)
	c.Paste("café\nsecond line")
	if string(sh.got) != "café\nsecond line" {
		t.Fatalf("shell input %q", sh.got)
	}
}

func TestWideCellsDrawOnTheirGridColumns(t *testing.T) {
	c := NewConsole()
	v := term.View{Cols: 8, Rows: 1, Gen: 1}
	v.Cells = []term.Cell{
		{Text: "a", Width: 1}, {Text: "中", Width: 2}, {Text: " ", Width: 1},
		{Text: "é", Width: 1}, {Text: "b", Width: 1}, {Text: "c", Width: 1}, {Text: " ", Width: 1}, {Text: " ", Width: 1},
	}
	c.sess = &fakeShell{view: v}
	c.open = true
	c.SetBounds(geometry.NewRect(0, 0, 400, consoleH))
	canvas := uitest.DrawWidget(c)
	at := map[string]float32{}
	for _, tx := range canvas.StyledTexts {
		at[tx.Text] = tx.Bounds.Min.X
	}
	for _, tx := range canvas.Texts {
		at[tx.Text] = tx.Bounds.Min.X
	}
	cw := at["中"] - at["a"]
	if cw <= 0 {
		t.Fatalf("runs %v", at)
	}
	if at["é"] != at["a"]+3*cw || at["bc"] != at["a"]+4*cw {
		t.Fatalf("cells off the grid: %v (cell %v)", at, cw)
	}
}

func TestTypedNonASCIIReachesTheShellAsUTF8(t *testing.T) {
	c := NewConsole()
	c.open = true
	c.SetFocused(true)
	sh := &fakeShell{}
	c.sess = sh
	for _, r := range "é中😀" {
		c.Event(nil, event.NewKeyEvent(event.KeyPress, event.KeyUnknown, r, event.ModNone))
	}
	if string(sh.got) != "é中😀" {
		t.Fatalf("shell input %q", sh.got)
	}
}

func TestFolderShellSwitch(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	a, b := t.TempDir(), t.TempDir()
	c := NewConsole()
	defer c.Close()
	if err := c.Start(a, nil); err != nil {
		t.Fatal(err)
	}
	first := c.sess
	if err := c.StartInFolder(b, nil); err != nil {
		t.Fatal(err)
	}
	second := c.sess
	if second == first {
		t.Fatal("folder reused unrelated shell")
	}
	c.SetOpen(false)
	if err := c.Start(a, nil); err != nil || c.sess != second || !c.Open() {
		t.Fatal("toggle lost current shell", err)
	}
	if err := c.StartInFolder(a, nil); err != nil || c.sess != first {
		t.Fatal("folder lost original shell", err)
	}
}

func BenchmarkConsoleIdlePump(b *testing.B) {
	b.Setenv("SHELL", "/bin/sh")
	c := NewConsole()
	if err := c.Start(b.TempDir(), nil); err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	c.sess.Resize(160, 50)
	c.Pump()
	b.ReportAllocs()
	for b.Loop() {
		c.Pump()
	}
}

func BenchmarkConsoleDenseRow(b *testing.B) {
	c := NewConsole()
	v := cells(strings.Repeat("a", 160))
	canvas := &uitest.MockCanvas{}
	b.ReportAllocs()
	for b.Loop() {
		c.drawRow(canvas, v, 0, 0, 0, 8, 18, ShellFace(), widget.Color{})
		canvas.StyledTexts = canvas.StyledTexts[:0]
		canvas.Texts = canvas.Texts[:0]
	}
}
