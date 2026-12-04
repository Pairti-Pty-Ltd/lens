package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
)

func TestRenameFieldSitsInsideTheCard(t *testing.T) {
	r := NewRename(nil)
	r.Show("Report")
	// Layout runs before the window bounds exist, which is what the cover does.
	r.Layout(nil, geometry.Constraints{MaxWidth: 1200, MaxHeight: 800})
	r.SetBounds(geometry.NewRect(0, 0, 1200, 800))
	uitest.DrawWidget(r)
	card := r.card()
	field := r.Field().(interface{ Bounds() geometry.Rect }).Bounds()
	if field.Min.X < card.Min.X+16 || field.Max.X > card.Max.X-16 {
		t.Fatalf("field %v card %v", field, card)
	}
	if field.Min.Y < card.Min.Y+32 || field.Max.Y > card.Max.Y-8 {
		t.Fatalf("field %v card %v", field, card)
	}
}

func TestMCPHelpShowsTheAddressOnce(t *testing.T) {
	const (
		url   = "http://127.0.0.1:47328/mcp"
		token = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	)
	var copied string
	opened := 0
	m := NewMCPHelp(func(s string) error { copied = s; return nil }, func() error { opened++; return nil })
	m.Show(url, token, "")
	m.SetBounds(geometry.NewRect(0, 0, 320, 480))
	var b strings.Builder
	for _, tx := range uitest.DrawWidget(m).StyledTexts {
		b.WriteString(tx.Text)
		b.WriteByte('\n')
	}
	text := b.String()
	if strings.Count(text, url) != 1 || strings.Contains(text, token) {
		t.Fatalf("%s", text)
	}
	click := func(i int) {
		r := m.actionRect(i)
		if !m.Bounds().Contains(r.Min) || !m.Bounds().Contains(r.Max) {
			t.Fatalf("action outside panel: %v", r)
		}
		m.Event(nil, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Position: r.Center()})
	}
	click(0)
	if copied != url {
		t.Fatal("address copy failed")
	}
	click(1)
	if copied != token {
		t.Fatal("token copy failed")
	}
	click(2)
	if opened != 1 || m.Shown() {
		t.Fatal("guide did not open")
	}
	m.Show("", "", "listener unavailable")
	copied = ""
	click(1)
	if copied != "" {
		t.Fatal("copied from unavailable endpoint")
	}
	click(2)
	if opened != 2 {
		t.Fatal("guide unavailable on listener failure")
	}
}

func TestMCPHelpFailedGuideStaysOpen(t *testing.T) {
	m := NewMCPHelp(nil, func() error { return errors.New("missing guide") })
	m.Show("", "", "")
	m.SetBounds(geometry.NewRect(0, 0, 320, 480))
	m.Event(nil, &event.MouseEvent{MouseType: event.MousePress, Button: event.ButtonLeft, Position: m.actionRect(2).Center()})
	if !m.Shown() || !strings.Contains(m.status, "missing guide") {
		t.Fatal("missing guide error was hidden")
	}
}
