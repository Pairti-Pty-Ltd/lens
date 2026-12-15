package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogpu/ui/state"

	"pairti-lense/internal/session"
	"pairti-lense/internal/ui"
)

func imageShell() *shell {
	return &shell{
		documentPane: documentPane{active: -1},
		line1:        state.NewSignal(""),
		line2:        state.NewSignal(""),
		line3:        state.NewSignal(""),
		words:        state.NewSignal(""),
		chars:        state.NewSignal(""),
		caret:        state.NewSignal(""),
		foot:         state.NewSignal(""),
	}
}

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// loadedImage pumps the focused pane's view until the picture has decoded.
func loadedImage(t *testing.T, s *shell) {
	t.Helper()
	v := s.activeImage()
	if v == nil {
		t.Fatal("no image view in the focused pane")
	}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		v.Pump()
		if _, _, ok := v.Size(); ok {
			return
		}
	}
	t.Fatal("image did not load")
}

func TestImagePaneFooterShowsTypeAndSize(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "brief.md")
	if err := os.WriteFile(md, []byte("# Brief\n\nBody text.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pic := filepath.Join(dir, "plate.png")
	writePNG(t, pic, 1200, 800)

	s := imageShell()
	s.open(ui.Item{Path: md, Rel: "brief.md", ProjectRoot: dir, ProjectName: "proj"})
	s.open(ui.Item{Path: pic, Rel: "plate.png", ProjectRoot: dir, ProjectName: "proj"})
	if len(s.docs) != 2 || s.docs[1].buf != nil {
		t.Fatalf("image should be a second tab with no text buffer: %+v", s.docs)
	}
	s.writeFooter()
	if got := s.foot.Get(); got != "Image" {
		t.Fatalf("footer before the picture decodes = %q", got)
	}
	loadedImage(t, s)
	if got := s.foot.Get(); strings.Contains(got, "words") || strings.Contains(got, "characters") {
		t.Fatalf("image footer counts words: %q", got)
	}
	if got := s.foot.Get(); got != "Image · 1,200 × 800" {
		t.Fatalf("footer after decode = %q", got)
	}

	s.show(s.indexOf(md))
	s.writeFooter()
	if got := s.foot.Get(); !strings.Contains(got, "3 words") {
		t.Fatalf("markdown footer after returning from the image = %q", got)
	}
}

func TestImageOpensOnceAndClosesItsView(t *testing.T) {
	dir := t.TempDir()
	pic := filepath.Join(dir, "plate.PNG")
	writePNG(t, pic, 4, 3)
	s := imageShell()
	it := ui.Item{Path: pic, Rel: "plate.PNG", ProjectRoot: dir, ProjectName: "proj"}
	s.open(it)
	s.openReplacing(it)
	if len(s.docs) != 1 {
		t.Fatalf("opening twice made %d tabs", len(s.docs))
	}
	loadedImage(t, s)
	v := s.activeImage()
	s.closeDoc(0)
	if v.Open() || len(s.docs) != 0 || len(s.paneAt(s.focus).imageViews) != 0 {
		t.Fatalf("view left open after closing the tab: open %v, docs %d", v.Open(), len(s.docs))
	}
}

func TestImageDoesNotReplaceTheFocusedMarkdownTab(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "brief.md")
	if err := os.WriteFile(md, []byte("# Brief\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pic := filepath.Join(dir, "plate.png")
	writePNG(t, pic, 4, 3)
	s := imageShell()
	s.open(ui.Item{Path: md, Rel: "brief.md", ProjectRoot: dir, ProjectName: "proj"})
	s.openReplacing(ui.Item{Path: pic, Rel: "plate.png", ProjectRoot: dir, ProjectName: "proj"})
	if len(s.docs) != 2 || s.indexOf(md) < 0 {
		t.Fatalf("markdown tab was replaced: %+v", s.docs)
	}
	// A note opened from an image tab does not replace the image either.
	s.openReplacing(ui.Item{Path: md, Rel: "brief.md", ProjectRoot: dir, ProjectName: "proj"})
	s.openReplacing(ui.Item{Path: pic, Rel: "plate.png", ProjectRoot: dir, ProjectName: "proj"})
	if len(s.docs) != 2 {
		t.Fatalf("tabs %d", len(s.docs))
	}
}

func TestSavedSessionReopensAnImage(t *testing.T) {
	dir := t.TempDir()
	pic := filepath.Join(dir, "plate.jpeg")
	writePNG(t, pic, 4, 3) // the decoder goes by content, not by name
	s := imageShell()
	s.openSaved(pic, false)
	if len(s.docs) != 1 || s.docs[0].buf != nil {
		t.Fatalf("docs %+v", s.docs)
	}
	s.loadPane(s.focus)
	if s.activeImage() == nil {
		t.Fatal("no image view after restore")
	}
}

func TestImagePaneSplitsAndRestoresWithTheSession(t *testing.T) {
	s := testShell()
	s.initWidgets()
	s.build()
	openNote(t, s, "# Plan\n\nBody.\n")
	s.sessionPath = filepath.Join(t.TempDir(), "session.json")
	menuByTitle(t, s.menuCommands(), "Split Right").invoke()
	if s.focus != 1 {
		t.Fatalf("split focus %d", s.focus)
	}
	dir := t.TempDir()
	pic := filepath.Join(dir, "plate.png")
	writePNG(t, pic, 40, 30)
	s.open(ui.Item{Path: pic, Rel: "plate.png", ProjectRoot: dir, ProjectName: "proj"})
	loadedImage(t, s)
	if !menuByTitle(t, s.menuCommands(), "Split Right").enabled() {
		t.Fatal("an image pane cannot be split")
	}
	menuByTitle(t, s.menuCommands(), "Split Right").invoke()
	loadedImage(t, s)
	if len(s.layout.Leaves()) != 3 || s.activeImage() == nil {
		t.Fatalf("panes %v, image in the new pane %v", s.layout.Leaves(), s.activeImage() != nil)
	}
	s.saveSession()
	saved, err := session.Load(s.sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	restored := testShell()
	restored.restoreDocs(saved)
	n := 0
	for _, id := range restored.layout.Leaves() {
		restored.focus = id
		if v := restored.activeImage(); v != nil {
			n++
			loadedImage(t, restored)
		}
	}
	if n != 2 {
		t.Fatalf("restored %d image panes, want 2", n)
	}
}

const svgPlate = `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d"><rect width="10" height="10" fill="#1f6feb"/></svg>`

func imageSize(t *testing.T, s *shell, w, h int) {
	t.Helper()
	v := s.activeImage()
	if v == nil {
		t.Fatal("no image view in the focused pane")
	}
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		v.Pump()
		if gw, gh, ok := v.Size(); ok && gw == w && gh == h {
			return
		}
	}
	gw, gh, ok := v.Size()
	t.Fatalf("picture is %d x %d (loaded %v), want %d x %d", gw, gh, ok, w, h)
}

func TestSVGOpensAsAPictureNotAsXML(t *testing.T) {
	dir := t.TempDir()
	pic := filepath.Join(dir, "figure.svg")
	write(t, pic, fmt.Sprintf(svgPlate, 320, 240))
	s := imageShell()
	s.openReplacing(ui.Item{Path: pic, Rel: "figure.svg", ProjectRoot: dir, ProjectName: "proj"})
	if len(s.docs) != 1 || s.docs[0].buf != nil {
		t.Fatalf("an SVG should open with no text buffer: %+v", s.docs)
	}
	loadedImage(t, s)
	s.writeFooter()
	if got := s.foot.Get(); got != "Image · 320 × 240" {
		t.Fatalf("footer %q", got)
	}
}

// An agent or a drawing tool saves the SVG while it is open.
func TestWatcherReloadsAnOpenSVG(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "figures"), 0o755); err != nil {
		t.Fatal(err)
	}
	pic := filepath.Join(root, "figures", "figure.svg")
	write(t, pic, fmt.Sprintf(svgPlate, 320, 240))
	s := restored(t, root, []session.Doc{{Path: pic}}, 0)
	s.loadPane(s.focus)
	imageSize(t, s, 320, 240)
	settle := liveWatch(t, s)
	run(t, root, fmt.Sprintf(`printf '%s' > figures/.f && mv figures/.f figures/figure.svg`, fmt.Sprintf(svgPlate, 400, 100)))
	settle(800 * time.Millisecond)
	imageSize(t, s, 400, 100)
	if len(s.docs) != 1 || s.docs[0].buf != nil {
		t.Fatalf("docs %+v", s.docs)
	}
	// A save that is not an SVG yet shows why, and the next good save is the picture again.
	write(t, pic, `<svg xmlns="http://www.w3.org/2000/svg"><g>`)
	settle(800 * time.Millisecond)
	if _, _, ok := s.activeImage().Size(); ok {
		t.Fatal("a broken save still shows as loaded")
	}
	write(t, pic, fmt.Sprintf(svgPlate, 64, 64))
	settle(800 * time.Millisecond)
	imageSize(t, s, 64, 64)
}
