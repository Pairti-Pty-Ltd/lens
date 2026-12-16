package ui

import (
	"strings"
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
)

func organiserRows() []Item {
	var rows []Item
	for _, name := range []string{"01-sign-in-and-roles.md", "02-how-a-brokerage-joins.md", "04-pause-resume-retire-reinstate.md"} {
		rows = append(rows, Item{Label: OrganiserLabel(name), Note: "report-1"})
	}
	return rows
}

func placedOrganiser() *Organiser {
	o := NewOrganiser()
	o.Set("report-1", "Refer Assure - Office Admin Manual", "refer-assure", nil, organiserRows())
	uitest.LayoutWidget(o, 320, 400)
	o.SetBounds(geometry.NewRect(0, 0, 320, 400))
	return o
}

func rowPoint(i int) geometry.Point {
	return geometry.Pt(60, organiserTop+float32(i)*organiserRow+organiserRow/2)
}

func mouse(kind event.MouseEventType, p geometry.Point) *event.MouseEvent {
	return &event.MouseEvent{MouseType: kind, Button: event.ButtonLeft, Buttons: event.ButtonStateLeft, Position: p}
}

func TestOrganiserLabelCutsALongName(t *testing.T) {
	long := "04-pause-resume-retire-reinstate.md"
	got := OrganiserLabel(long)
	if got == long || !strings.HasSuffix(got, "…") || !strings.HasPrefix(long, strings.TrimSuffix(got, "…")) {
		t.Fatalf("label %q", got)
	}
	if short := "01-sign-in-and-roles.md"; OrganiserLabel(short) != short {
		t.Fatalf("short label %q", OrganiserLabel(short))
	}
	rows := glyphs(uitest.DrawWidget(placedOrganiser()))
	for _, g := range rows {
		if g.text == long {
			t.Fatalf("long name drawn whole")
		}
	}
}

func TestOrganiserRowDragMovesToTheRowUnderThePointer(t *testing.T) {
	o := placedOrganiser()
	from, to := -1, -1
	picked := -1
	o.OnMove(func(f, t int) { from, to = f, t })
	o.OnPick(func(i int) { picked = i })
	o.Event(nil, mouse(event.MousePress, rowPoint(1)))
	o.Event(nil, mouse(event.MouseDrag, rowPoint(0)))
	if o.drop != 0 {
		t.Fatalf("drop line %d", o.drop)
	}
	o.Event(nil, mouse(event.MouseRelease, rowPoint(0)))
	if from != 1 || to != 0 || picked != -1 {
		t.Fatalf("from %d to %d picked %d", from, to, picked)
	}
	o.Event(nil, mouse(event.MousePress, rowPoint(2)))
	o.Event(nil, mouse(event.MouseRelease, rowPoint(2)))
	if picked != 2 {
		t.Fatalf("click picked %d", picked)
	}
}

func TestOrganiserRemoveSitsOnTheRowCentre(t *testing.T) {
	o := placedOrganiser()
	removed := -1
	o.OnRemove(func(i int) { removed = i })
	x := o.control(2)
	o.Event(nil, mouse(event.MousePress, x.Center()))
	if removed != 2 {
		t.Fatalf("removed %d", removed)
	}
	// The cross is drawn about the row's vertical centre, not a text baseline.
	row := o.control(1)
	var ys []float32
	for _, l := range uitest.DrawWidget(o).Lines {
		if row.Contains(l.From) && row.Contains(l.To) {
			ys = append(ys, (l.From.Y+l.To.Y)/2)
		}
	}
	if len(ys) != 2 {
		t.Fatalf("cross lines %v", ys)
	}
	for _, y := range ys {
		if d := y - row.Center().Y; d > 0.5 || d < -0.5 {
			t.Fatalf("cross centre %v, row centre %v", y, row.Center().Y)
		}
	}
}

func TestOrganiserDropBelowTheLastRowAppends(t *testing.T) {
	o := placedOrganiser()
	if i, ok := o.DropIndex(rowPoint(1)); !ok || i != 1 {
		t.Fatalf("row drop %d %v", i, ok)
	}
	if i, ok := o.DropIndex(geometry.Pt(60, 380)); !ok || i != 3 {
		t.Fatalf("end drop %d %v", i, ok)
	}
	if _, ok := o.DropIndex(geometry.Pt(400, 100)); ok {
		t.Fatal("drop outside the organiser was taken")
	}
}

func TestOrganiserNameSwitchesReport(t *testing.T) {
	o := placedOrganiser()
	o.Set("report-1", "Office", "refer-assure", []OrganiserReport{{"report-1", "Office"}, {"report-2", "Broker"}}, organiserRows())
	var got string
	o.OnSwitch(func(id string) { got = id })
	o.Event(nil, mouse(event.MousePress, geometry.Pt(40, 44)))
	if !o.switchOn {
		t.Fatal("switch did not open")
	}
	o.Event(nil, mouse(event.MousePress, rowPoint(1)))
	if got != "report-2" {
		t.Fatalf("switched to %q", got)
	}
}

func TestSidebarDragOutDefersTheClick(t *testing.T) {
	var picked string
	var dropped bool
	s := NewSidebar(func(it Item) { picked = it.Label })
	s.SetItems(sampleItems())
	placeSidebar(s)
	s.OnDrag(func(Item) bool { return true }, func(it Item, _ geometry.Point, drop bool) {
		if drop {
			dropped = it.Label == "Plate map"
		}
	})
	y := s.Bounds().Min.Y + 2*sidebarRow + 8
	s.Event(nil, mouse(event.MousePress, geometry.Pt(60, y)))
	if picked != "" {
		t.Fatal("press opened the file before the drag could start")
	}
	s.Event(nil, mouse(event.MouseDrag, geometry.Pt(200, y+40)))
	s.Event(nil, mouse(event.MouseRelease, geometry.Pt(200, y+40)))
	if !dropped || picked != "" {
		t.Fatalf("dropped %v picked %q", dropped, picked)
	}
	s.Event(nil, mouse(event.MousePress, geometry.Pt(60, y)))
	s.Event(nil, mouse(event.MouseRelease, geometry.Pt(60, y)))
	if picked != "Plate map" {
		t.Fatalf("click picked %q", picked)
	}
}
