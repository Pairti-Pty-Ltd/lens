package edit

import (
	"strings"
	"testing"
)

func liveApply(t *testing.T, b *Buffer, theirs string) (External, bool) {
	t.Helper()
	sp, ok := LiveMerge(b.Saved(), b.Text(), theirs)
	if !ok {
		return External{}, false
	}
	x := b.ApplyExternal(sp)
	b.SetSaved(theirs)
	return x, true
}

func TestLiveMergeCleanReloadIsTheirs(t *testing.T) {
	for _, c := range [][2]string{
		{"a\nb\nc\n", "a\nB\nc\n"},
		{"a\nb\nc\n", "a\nc\n"},
		{"a\nb", "a\nb\nc\n"},
		{"", "new\n"},
		{"a\n", ""},
		{"x\ny\n", "0\nx\n1\ny\n2"},
	} {
		b := New(c[0])
		if _, ok := liveApply(t, b, c[1]); !ok || b.Text() != c[1] || b.Dirty() {
			t.Fatalf("%q -> %q: got %q ok %v dirty %v", c[0], c[1], b.Text(), ok, b.Dirty())
		}
	}
}

func TestLiveMergeKeepsDraftAndCaret(t *testing.T) {
	base := "one\ntwo\nthree\nfour\nfive\n"
	b := New(base)
	b.Place(3, 2) // "four", after "fo"
	b.InsertText("X")
	caretBefore := b.Cursor()
	theirs := "zero\none\ntwo\nTHREE\nfour\nfive\nsix\n"
	x, ok := liveApply(t, b, theirs)
	if !ok {
		t.Fatal("non-overlapping change fell back")
	}
	want := "zero\none\ntwo\nTHREE\nfoXur\nfive\nsix\n"
	if b.Text() != want {
		t.Fatalf("merged %q", b.Text())
	}
	if !b.Dirty() || b.Saved() != theirs {
		t.Fatalf("dirty %v saved %q", b.Dirty(), b.Saved())
	}
	if b.CaretLine() != 4 || b.CaretCol() != 3 || b.Cursor() != caretBefore+5 {
		t.Fatalf("caret line %d col %d", b.CaretLine(), b.CaretCol())
	}
	if got := x.Touches; len(got) != 3 || got[0] != (Touch{0, 1}) || got[1] != (Touch{3, 1}) || got[2] != (Touch{6, 1}) {
		t.Fatalf("touches %+v", got)
	}
	if x.MapLine(3) != 4 || x.MapLine(0) != 1 {
		t.Fatalf("map %d %d", x.MapLine(3), x.MapLine(0))
	}
	// One undo step removes the outside change and keeps the writer's edit.
	if !b.Undo() || b.Text() != "one\ntwo\nthree\nfoXur\nfive\n" {
		t.Fatalf("undo %q", b.Text())
	}
	if !b.Undo() || b.Text() != base {
		t.Fatalf("second undo %q", b.Text())
	}
}

func TestLiveMergeOverlapFallsBack(t *testing.T) {
	b := New("a\nb\nc\n")
	b.Place(1, 1)
	b.InsertText("!")
	draft := b.Text()
	if _, ok := LiveMerge(b.Saved(), draft, "a\nB\nc\n"); ok {
		t.Fatal("overlapping change merged")
	}
	if b.Text() != draft {
		t.Fatal("draft changed")
	}
	// Both inserting at the same place is also an overlap.
	if _, ok := LiveMerge("a\nc\n", "a\nmine\nc\n", "a\ntheirs\nc\n"); ok {
		t.Fatal("same-point inserts merged")
	}
	// Edits on neighbouring lines are not.
	if _, ok := LiveMerge("a\nb\nc\n", "a\nB\nc\n", "a\nb\nC\n"); !ok {
		t.Fatal("adjacent lines fell back")
	}
}

func TestLiveMergeDeletionMarker(t *testing.T) {
	b := New("a\nb\nc\nd\n")
	b.Place(3, 0)
	x, ok := liveApply(t, b, "a\nd\n")
	if !ok || b.Text() != "a\nd\n" || b.CaretLine() != 1 {
		t.Fatalf("text %q caret %d", b.Text(), b.CaretLine())
	}
	if len(x.Touches) != 1 || x.Touches[0] != (Touch{1, 0}) {
		t.Fatalf("touches %+v", x.Touches)
	}
}

func TestLiveMergeInsertSessionStaysGrouped(t *testing.T) {
	b := New("a\nb\n")
	b.Place(1, 1)
	b.BeginGroup()
	b.Insert('x')
	liveApply(t, b, "top\na\nb\n")
	b.Insert('y')
	b.Insert('z')
	b.EndGroup()
	if b.Text() != "top\na\nbxyz\n" {
		t.Fatalf("%q", b.Text())
	}
	b.Undo()
	if b.Text() != "top\na\nbx\n" {
		t.Fatalf("typing after the merge is one step: %q", b.Text())
	}
}

func TestLiveMergeSelectionFollowsText(t *testing.T) {
	b := New("keep\nsel\n")
	from := strings.Index(b.Text(), "sel")
	b.Select(from, from+3)
	liveApply(t, b, "new\nkeep\nsel\n")
	lo, hi, ok := b.Selection()
	if !ok || b.Text()[lo:hi] != "sel" {
		t.Fatalf("selection %d %d %v", lo, hi, ok)
	}
}
