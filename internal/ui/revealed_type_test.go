package ui

import (
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/edit"
	"pairti-lense/internal/theme"
)

type rowFace struct {
	size, before, top float32
	family            string
	text              string
}

// rowsBySource lays out the page and returns the first row of each source line.
func rowsBySource(p *Page) map[int]rowFace {
	uitest.LayoutWidget(p, 900, 700)
	p.SetBounds(geometry.NewRect(0, 0, 900, 700))
	out := map[int]rowFace{}
	for _, ln := range p.lines {
		if _, seen := out[ln.src]; seen || ln.src == 0 {
			continue
		}
		rf := rowFace{before: ln.before, top: ln.top + ln.before}
		for _, pc := range ln.pieces {
			rf.text += pc.text
			if pc.size > 0 && pc.text != "" && rf.size == 0 {
				rf.size, rf.family = pc.size, pc.family
			}
		}
		out[ln.src] = rf
	}
	return out
}

// Moving the caret onto a prose line (list item, quote, paragraph with
// markup, footnote) reveals its Markdown without changing the font size,
// face, or vertical position of the line.
func TestRevealedSourceKeepsBodyType(t *testing.T) {
	src := "Intro paragraph.\n\n1. The effort required to collect the fee\n2. Second item\n   - nested bullet\n\n> quoted text\n\nPara with **bold** words.\n\n[^1]: footnote text\n"
	for _, k := range []float32{0.75, 1, 1.5} {
		p := NewPage()
		p.theme = theme.Pairti().Scale(k)
		p.UseBuffer(edit.New(src))
		p.SetBlocks(doc.Blocks([]byte(src)))
		rendered := rowsBySource(p)
		for _, line := range []int{3, 4, 5, 7, 9} {
			p.openLine = line
			got := rowsBySource(p)[line]
			want := rendered[line]
			if got.size != p.theme.Body || got.family != p.theme.UIFont {
				t.Errorf("zoom %.2f line %d: revealed %q size %.1f %q, want body %.1f %q", k, line, got.text, got.size, got.family, p.theme.Body, p.theme.UIFont)
			}
			if got.size != want.size || got.family != want.family {
				t.Errorf("zoom %.2f line %d: revealed %.1f %q, rendered %.1f %q", k, line, got.size, got.family, want.size, want.family)
			}
			if got.top != want.top {
				t.Errorf("zoom %.2f line %d: revealed top %.1f, rendered top %.1f", k, line, got.top, want.top)
			}
		}
	}
}

// Code blocks, comments and headings keep their own typography when revealed.
func TestRevealedCodeAndHeadingsKeepTheirType(t *testing.T) {
	src := "# Title\n\n" + "~~~" + "\nx := 1\n" + "~~~" + "\n\n## Sub\n"
	p := NewPage()
	p.UseBuffer(edit.New(src))
	p.SetBlocks(doc.Blocks([]byte(src)))
	for line, want := range map[int]struct {
		size   float32
		family string
	}{
		1: {p.theme.H1, p.theme.UIFont},
		4: {p.theme.Code, p.theme.CodeFont},
		7: {p.theme.H2, p.theme.UIFont},
	} {
		p.openLine = line
		got := rowsBySource(p)[line]
		if got.size != want.size || got.family != want.family {
			t.Errorf("line %d: revealed %q %.1f %q, want %.1f %q", line, got.text, got.size, got.family, want.size, want.family)
		}
	}
}
