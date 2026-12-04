package main

import (
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
)

func TestChromeLayersFollowMenuAndSidebar(t *testing.T) {
	s := testShell()
	s.build()
	if !s.syncChromeLayers() || !s.toolbar.IsRepaintBoundary() || !s.pane.IsRepaintBoundary() || s.syncChromeLayers() {
		t.Fatal("expected stable toolbar and sidebar layers")
	}
	size := s.tools.Layout(nil, geometry.Constraints{})
	s.tools.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	s.tools.Event(nil, uitest.MouseMove(8, 10))
	if !s.syncChromeLayers() || s.toolbar.IsRepaintBoundary() || s.pane.IsRepaintBoundary() {
		t.Fatal("chrome layers cover the tooltip")
	}
	s.tools.Event(nil, &event.MouseEvent{MouseType: event.MouseLeave})
	s.syncChromeLayers()
	s.split.SetShown(false)
	if !s.syncChromeLayers() || s.pane.IsRepaintBoundary() || !s.toolbar.IsRepaintBoundary() {
		t.Fatal("hidden sidebar retained a texture")
	}
	s.rename.Show("Report")
	if !s.syncChromeLayers() || s.toolbar.IsRepaintBoundary() {
		t.Fatal("toolbar texture over open dialog")
	}
	s.rename.Hide()
	s.split.SetShown(true)
	if !s.syncChromeLayers() || !s.pane.IsRepaintBoundary() || !s.toolbar.IsRepaintBoundary() {
		t.Fatal("layers did not return after closing dialog")
	}
}
