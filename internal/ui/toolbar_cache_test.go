package ui

import (
	"testing"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

func TestToolbarLayerInvalidation(t *testing.T) {
	enabled := false
	bar := NewToolBar([]Tool{{Name: "Back"}}, nil)
	bar.SetAvailable(func(string) bool { return enabled })
	zoom := NewZoom(nil)
	layer := primitives.Box(bar, zoom)
	layer.SetRepaintBoundary(true)
	bar.Layout(nil, geometry.Constraints{})
	clean := func() { widget.ClearRedrawInTree(layer); layer.ClearSceneDirty() }
	clean()
	bar.TickAnimation(nil)
	if layer.IsSceneDirty() {
		t.Fatal("unchanged actions invalidated toolbar")
	}
	enabled = true
	bar.TickAnimation(nil)
	if !layer.IsSceneDirty() {
		t.Fatal("enabling Back did not invalidate toolbar")
	}
	clean()
	zoom.SetLabel("125%")
	if !layer.IsSceneDirty() {
		t.Fatal("zoom change did not invalidate toolbar")
	}
}
