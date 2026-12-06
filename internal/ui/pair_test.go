package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/uitest"
	"slices"
	"testing"
)

func TestPaneDragPreviewMoveAndCancel(t *testing.T) {
	p := NewPair(NewPage(), NewPage())
	p.SetSplit(true)
	p.Attach(2, NewPage())
	p.Tree.Find(1).Divide(2, true, false)
	ctx := uitest.NewMockContext()
	layout := func() { uitest.LayoutWidget(p, 800, 420) }
	layout()
	drag := func(toX, toY float32) {
		r := p.boxes[p.Tree.Find(2)]
		p.Event(ctx, uitest.Click(r.Max.X-8, r.Min.Y+10))
		p.Event(ctx, uitest.MouseMove(toX, toY))
	}
	drag(8, 140)
	if p.target == nil || len(uitest.DrawWidget(p).StrokeRoundRects) == 0 {
		t.Fatal("drop target not painted")
	}
	p.Event(ctx, uitest.KeyPress(event.KeyEscape, 0))
	if p.target != nil || !slices.Equal(p.Tree.Leaves(), []int{0, 1, 2}) {
		t.Fatal("Escape changed layout")
	}
	drag(8, 140)
	p.Event(ctx, uitest.Release(8, 140))
	layout()
	if !slices.Equal(p.Tree.Leaves(), []int{2, 0, 1}) || p.boxes[p.Tree.Find(2)].Height() != 420 {
		t.Fatalf("move: %v", p.Tree.Leaves())
	}
	drag(-10, 140)
	p.Event(ctx, uitest.Release(-10, 140))
	if !slices.Equal(p.Tree.Leaves(), []int{2, 0, 1}) {
		t.Fatal("off-target release changed layout")
	}
}

func TestInactiveTabOutline(t *testing.T) {
	tabs := NewTabs(nil, nil, nil)
	tabs.Set([]Tab{{Label: "Draft.md"}, {Label: "Notes.md"}}, 0, -1)
	tabs.ReserveGrip(true)
	uitest.LayoutWidget(tabs, 210, 28)
	paint := uitest.DrawWidget(tabs)
	if len(paint.Rects) < 2 || paint.Rects[0].Bounds != tabs.Bounds() || paint.Rects[0].Color != rgb(tabs.theme.Surface) || paint.Rects[1].Color != rgb(tabs.theme.Canvas) {
		t.Fatal("expected a full-width toolbar surface and document-colored active tab")
	}
	if len(paint.StrokeRoundRects) != 1 {
		t.Fatal("expected one inactive tab outline")
	}
	border := paint.StrokeRoundRects[0]
	if border.Bounds.Min.X < tabs.widths[0] || border.Bounds.Max.X > 190 || border.StrokeWidth != 1 {
		t.Fatalf("inactive outline overlaps active tab or grip: %+v", border)
	}
}

func TestPaneFocusOnEmptyBody(t *testing.T) {
	p := NewPair(NewPage(), NewPage())
	p.SetSplit(true)
	uitest.LayoutWidget(p, 800, 420)
	focus := -1
	p.OnFocus = func(id int) { focus = id }
	ctx := uitest.NewMockContext()
	for _, id := range []int{1, 0} {
		r := p.boxes[p.Tree.Find(id)]
		p.Event(ctx, uitest.Click(r.Min.X+20, r.Max.Y-30))
		if focus != id {
			t.Fatalf("clicked empty body of pane %d, focused %d", id, focus)
		}
	}
}
