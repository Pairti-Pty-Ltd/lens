package ui

import (
	"strings"
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
)

func TestTreeMenuListsTheFileActions(t *testing.T) {
	var got string
	menu := NewTreeMenu(func(_ Item, action string) { got = action })
	menu.Show(Item{Label: "Morning, 23 Nov", Path: "/notes/morning.md", Rel: "morning.md"}, geometry.Pt(40, 40))
	menu.SetBounds(geometry.NewRect(0, 0, 800, 600))
	text := painted(uitest.DrawWidget(menu))
	for _, want := range []string{"Morning, 23 Nov", "Copy Path", "Copy Relative Path", "Reveal in Finder", "Open in App", "Move to Bin", "Delete"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s\n%s", want, text)
		}
	}
	if strings.Contains(text, "Delete forever") || strings.Contains(text, "/notes/morning.md") {
		t.Fatalf("menu repeated the path or armed delete:\n%s", text)
	}
	clickMenu(t, menu, MenuCopyPath)
	if got != MenuCopyPath {
		t.Fatalf("action %s", got)
	}
	if menu.Shown() {
		t.Fatal("menu stayed open")
	}
}

func TestTreeMenuDeleteAsksAgain(t *testing.T) {
	var got string
	menu := NewTreeMenu(func(_ Item, action string) { got = action })
	menu.Show(Item{Label: "note.md", Path: "/tmp/note.md"}, geometry.Pt(40, 40))
	menu.SetBounds(geometry.NewRect(0, 0, 800, 600))
	clickMenu(t, menu, MenuDelete)
	if got != "" || !menu.Shown() {
		t.Fatalf("first delete fired %q open %v", got, menu.Shown())
	}
	text := painted(uitest.DrawWidget(menu))
	if !strings.Contains(text, "Delete forever") {
		t.Fatalf("no confirmation\n%s", text)
	}
	clickMenu(t, menu, MenuDelete)
	if got != MenuDelete {
		t.Fatalf("second delete %q", got)
	}
}

func TestTreeMenuCutsALongName(t *testing.T) {
	const name = "Autumn field notes: trees already measured and plots still to visit on the north orchard survey"
	menu := NewTreeMenu(nil)
	menu.Show(Item{Label: name, Path: "/tmp/morning.md"}, geometry.Pt(20, 20))
	menu.SetBounds(geometry.NewRect(0, 0, 800, 600))
	text := painted(uitest.DrawWidget(menu))
	if strings.Contains(text, name) {
		t.Fatal("long name was painted whole")
	}
	if !strings.Contains(text, "…") {
		t.Fatalf("name was not cut\n%s", text)
	}
}

func TestSidebarRightClickOpensTheMenu(t *testing.T) {
	var got Item
	s := NewSidebar(nil)
	s.OnMenu(func(it Item, _ geometry.Point) { got = it })
	s.SetItems([]Item{{Label: "Morning", Path: "/notes/morning.md", Rel: "morning.md"}})
	s.SetBounds(geometry.NewRect(0, 0, 240, 200))
	if !s.Event(nil, uitest.RightClick(20, 8)) {
		t.Fatal("right click was not consumed")
	}
	if got.Path != "/notes/morning.md" || got.Rel != "morning.md" {
		t.Fatalf("%+v", got)
	}
}

func clickMenu(t *testing.T, menu *TreeMenu, id string) {
	t.Helper()
	p, ok := menu.Spot(id)
	if !ok {
		t.Fatalf("no row %s", id)
	}
	if !uitest.SimulateClick(menu, p.X, p.Y) {
		t.Fatalf("click missed %s", id)
	}
}

func TestFolderShellMenu(t *testing.T) {
	var path string
	menu := NewTreeMenu(func(item Item, action string) {
		if action == MenuShellHere {
			path = item.Path
		}
	})
	menu.SetBounds(geometry.NewRect(0, 0, 800, 600))
	folder := Item{Dir: true, Path: "/project/first draft", Label: "first draft"}
	menu.Show(folder, geometry.Pt(20, 20))
	if _, ok := menu.Spot(MenuShellHere); ok {
		t.Fatal("shell visible without desktop console")
	}
	menu.AllowShell(true)
	if !strings.Contains(painted(uitest.DrawWidget(menu)), "Open Shell Here") {
		t.Fatal("missing folder command")
	}
	clickMenu(t, menu, MenuShellHere)
	if path != folder.Path {
		t.Fatal(path)
	}
	menu.Show(Item{Path: "/project/note.md"}, geometry.Pt(20, 20))
	if _, ok := menu.Spot(MenuShellHere); ok {
		t.Fatal("shell visible on a file")
	}
}

func TestTreeMenuReportRows(t *testing.T) {
	menu := NewTreeMenu(nil)
	menu.SetBounds(geometry.NewRect(0, 0, 800, 600))
	menu.AllowNewReport(true)
	has := func(it Item, want ...string) {
		t.Helper()
		menu.Show(it, geometry.Pt(40, 40))
		var got []string
		for _, id := range []string{MenuReportNew, MenuReportRename, MenuReportDelete, MenuReportExport, MenuReportAdd, MenuCopyPath, MenuCopyRel, MenuReveal, MenuOpen, MenuTrash, MenuDelete} {
			if _, ok := menu.Spot(id); ok {
				got = append(got, id)
			}
		}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("%s: %v, want %v", it.Label, got, want)
		}
	}
	has(Item{Label: "pairti-lense", Path: "/p", ProjectRoot: "/p", Dir: true}, MenuReportNew, MenuCopyPath, MenuCopyRel, MenuReveal, MenuOpen, MenuTrash, MenuDelete)
	has(Item{Label: "doc", Path: "/p/doc", ProjectRoot: "/p", Dir: true}, MenuCopyPath, MenuCopyRel, MenuReveal, MenuOpen, MenuTrash, MenuDelete)
	has(Item{Label: "Reports", Path: "report:/p", ProjectRoot: "/p", Dir: true, Report: ReportFolder}, MenuReportNew)
	has(Item{Label: "Broker", Path: "report:/p#report-2", Rel: "report-2", ProjectRoot: "/p", Report: ReportRow}, MenuReportRename, MenuReportDelete, MenuReportExport)
	text := painted(uitest.DrawWidget(menu))
	for _, want := range []string{"Rename", "Delete report", "Export…"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s in\n%s", want, text)
		}
	}
}
