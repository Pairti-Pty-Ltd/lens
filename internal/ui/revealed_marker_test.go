package ui

import (
	"strings"
	"testing"

	"github.com/gogpu/gg/scene"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/theme"
)

const markerSource = "Intro.\n\n1. The effort required to collect the fee\n2. Second item\n   - nested bullet\n\n- [ ] task item\n- [x] done item\n\n> quoted text\n\n> [!NOTE]\n> Alert body\n\nRef[^1].\n\n[^1]: footnote text\n"

// First word of the content on each marked source line of markerSource.
var markerWords = map[int]string{3: "The", 4: "Second", 5: "nested", 7: "task", 8: "done", 10: "quoted", 13: "Alert", 17: "footnote"}

type sceneRun struct {
	text string
	x, y float32
}

// sceneRuns draws p into a desktop scene and returns each text run with the
// x of its first painted glyph.
func sceneRuns(p *Page, w, h float32) []sceneRun {
	uitest.LayoutWidget(p, w, h)
	p.SetBounds(geometry.NewRect(0, 0, w, h))
	sc := scene.NewScene()
	canvas, done := widget.GetSceneRecorderFactory()(sc, int(w), int(h))
	p.Draw(nil, canvas)
	done()
	d := scene.NewDecoder(sc.Encoding())
	var out []sceneRun
	for d.Next() {
		if d.Tag() != scene.TagText {
			continue
		}
		run, glyphs, str, _ := d.Text()
		x := run.OriginX
		if len(glyphs) > 0 {
			x += glyphs[0].X
		}
		out = append(out, sceneRun{str, x, run.OriginY})
	}
	return out
}

func runAt(runs []sceneRun, prefix string) (sceneRun, bool) {
	for _, r := range runs {
		if strings.HasPrefix(r.text, prefix) {
			return r, true
		}
	}
	return sceneRun{}, false
}

// Revealing a list item, nested bullet, task, quote, alert or footnote keeps
// its content where the Formatted view drew it; only the marker appears.
func TestRevealedMarkersKeepContentPosition(t *testing.T) {
	for _, numbers := range []bool{true, false} {
		for _, k := range []float32{0.75, 1, 1.5} {
			p := NewPage()
			p.SetTheme(theme.Pairti().Scale(k))
			p.SetLineNumbers(numbers)
			p.UseBuffer(edit.New(markerSource))
			p.SetBlocks(doc.Blocks([]byte(markerSource)))
			rendered := sceneRuns(p, 1200, 900)
			for line, word := range markerWords {
				want, ok := runAt(rendered, word)
				if !ok {
					t.Fatalf("rendered %q missing", word)
				}
				p.Reopen(line)
				p.wrapWidth = 0
				got, ok := runAt(sceneRuns(p, 1200, 900), word)
				if !ok {
					t.Fatalf("revealed %q missing", word)
				}
				if d := got.x - want.x; d < -0.5 || d > 0.5 {
					t.Errorf("numbers %v zoom %.2f line %d: %q at x %.2f revealed, %.2f rendered", numbers, k, line, word, got.x, want.x)
				}
				// An alert's "> [!NOTE]" line has no rendered row, so revealing
				// the alert adds that row above its body.
				if line != 13 && got.y != want.y {
					t.Errorf("numbers %v zoom %.2f line %d: %q baseline %.2f revealed, %.2f rendered", numbers, k, line, word, got.y, want.y)
				}
				p.Reopen(0)
				p.wrapWidth = 0
			}
		}
	}
}

const wrapSource = "1. The effort required to collect the fee by existing methods is not aligned to its value at all\n"

// Wrapped rows of a revealed list item start at the content column, as the
// rendered rows do.
func TestRevealedWrappedRowsKeepContentColumn(t *testing.T) {
	for _, k := range []float32{0.75, 1, 1.5} {
		p := NewPage()
		p.SetTheme(theme.Pairti().Scale(k))
		p.SetLineNumbers(true)
		p.UseBuffer(edit.New(wrapSource))
		p.SetBlocks(doc.Blocks([]byte(wrapSource)))
		left := func(runs []sceneRun) map[float32]float32 {
			rows := map[float32]float32{}
			for _, r := range runs {
				if strings.TrimSpace(r.text) == "" || r.x < readGutter {
					continue
				}
				if x, ok := rows[r.y]; !ok || r.x < x {
					rows[r.y] = r.x
				}
			}
			return rows
		}
		rendered := left(sceneRuns(p, 420, 400))
		p.Reopen(1)
		p.wrapWidth = 0
		revealed := left(sceneRuns(p, 420, 400))
		if len(rendered) < 2 || len(revealed) != len(rendered) {
			t.Fatalf("zoom %.2f: %d rendered rows, %d revealed rows", k, len(rendered), len(revealed))
		}
		first := float32(0)
		for y := range rendered {
			if first == 0 || y < first {
				first = y
			}
		}
		for y, x := range rendered {
			if y == first {
				continue
			}
			if got, ok := revealed[y]; !ok || got < x-0.5 || got > x+0.5 {
				t.Errorf("zoom %.2f: wrapped row at y %.0f starts at %.2f revealed, %.2f rendered", k, y, got, x)
			}
		}
	}
}

func styledAt(c *uitest.MockCanvas, prefix string) geometry.Rect {
	for _, tx := range c.StyledTexts {
		if strings.HasPrefix(tx.Text, prefix) {
			return tx.Bounds
		}
	}
	return geometry.Rect{Min: geometry.Pt(-1, -1)}
}

func openMarkerPage(t *testing.T, src string, line int, w float32) (*Page, *uitest.MockCanvas) {
	t.Helper()
	p := NewPage()
	p.SetLineNumbers(true)
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	p.buf.Place(line-1, 0)
	p.Reopen(line)
	return p, drawPage(p, w, 400)
}

// The caret, clicks and selection agree with where the hanging marker and the
// content are drawn.
func TestRevealedMarkerCaretAndClicks(t *testing.T) {
	p, c := openMarkerPage(t, wrapSource, 1, 420)
	marker := styledAt(c, "1. ")
	content := styledAt(c, "The effort")
	if marker.Min.X < 0 || content.Min.X <= marker.Min.X {
		t.Fatalf("marker %v content %v", marker, content)
	}
	accent := rgb(p.theme.Accent)
	caretX := func(c *uitest.MockCanvas) float32 {
		for _, r := range c.Rects {
			if r.Color == accent {
				return r.Bounds.Min.X
			}
		}
		return -1
	}
	if x := caretX(c); x != marker.Min.X {
		t.Fatalf("caret at column 0 drawn at %.2f, marker at %.2f", x, marker.Min.X)
	}
	p.buf.Place(0, 3)
	c = drawPage(p, 420, 400)
	if x := caretX(c); x != content.Min.X {
		t.Fatalf("caret at the content's first column drawn at %.2f, content at %.2f", x, content.Min.X)
	}
	ctx := uitest.NewMockContext()
	y := (content.Min.Y + content.Max.Y) / 2
	for _, tc := range []struct {
		x    float32
		want int
	}{
		{marker.Min.X + 1, 0},
		{content.Min.X + 1, 3},
		{content.Min.X - 1, 3},
	} {
		if !p.Event(ctx, uitest.Click(tc.x, y)) {
			t.Fatal("click was not consumed")
		}
		if got := p.buf.CaretCol(); got != tc.want {
			t.Errorf("click at %.2f placed column %d, want %d", tc.x, got, tc.want)
		}
		c = drawPage(p, 420, 400)
	}
	var second rendered
	for _, ln := range p.lines {
		if ln.src == 1 && ln.col > 0 {
			second = ln
			break
		}
	}
	if second.col == 0 {
		t.Fatal("revealed item did not wrap")
	}
	row := styledAt(c, second.pieces[0].text)
	if row.Min.X != content.Min.X {
		t.Fatalf("wrapped row starts at %.2f, content at %.2f", row.Min.X, content.Min.X)
	}
	if !p.Event(ctx, uitest.Click(row.Min.X+1, (row.Min.Y+row.Max.Y)/2)) {
		t.Fatal("click on wrapped row was not consumed")
	}
	if got := p.buf.CaretCol(); got != second.col {
		t.Fatalf("click at wrapped row start placed column %d, want %d", got, second.col)
	}
	c = drawPage(p, 420, 400)
	if x := caretX(c); x != content.Min.X {
		t.Fatalf("caret at wrapped row start drawn at %.2f, want %.2f", x, content.Min.X)
	}
	// gk and gj move between the marker row and the wrapped row by column offset.
	p.buf.Place(0, 4)
	p.SetFocused(true)
	ctx.RequestFocus(p)
	for _, r := range "gj" {
		p.Event(ctx, uitest.KeyType(event.KeyUnknown, r, 0))
	}
	if got := p.buf.CaretCol(); got != second.col+4 {
		t.Fatalf("gj placed column %d, want %d", got, second.col+4)
	}
	// A visual selection of the whole line starts at the marker.
	p.buf.Place(0, 0)
	for _, r := range "v$" {
		p.Event(ctx, uitest.KeyType(event.KeyUnknown, r, 0))
	}
	c = drawPage(p, 420, 400)
	sel := rgba(p.theme.Selection)
	found := false
	for _, r := range c.Rects {
		if r.Color == sel && r.Bounds.Min.Y <= marker.Min.Y+1 && r.Bounds.Max.Y >= marker.Min.Y {
			found = true
			if r.Bounds.Min.X != marker.Min.X {
				t.Fatalf("selection starts at %.2f, marker at %.2f", r.Bounds.Min.X, marker.Min.X)
			}
		}
	}
	if !found {
		t.Fatal("selection not drawn on the marker row")
	}
}
