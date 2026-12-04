package main

import (
	"testing"

	"github.com/gogpu/gpucontext"
	"pairti-lense/internal/ui"
)

type wheelSource struct {
	desktopInput
	dispatch func(gpucontext.ScrollEvent)
}

func (src *wheelSource) OnScrollEvent(fn func(gpucontext.ScrollEvent)) { src.dispatch = fn }

func TestWorkspaceWheelDistance(t *testing.T) {
	src := &wheelSource{}
	input := menuInput{desktopInput: src}
	var received gpucontext.ScrollEvent
	input.OnScrollEvent(func(ev gpucontext.ScrollEvent) { received = ev })
	for _, tc := range []struct {
		mode            gpucontext.ScrollDeltaMode
		delta, distance float64
	}{
		{gpucontext.ScrollDeltaPixel, 0.25, 0.25},
		{gpucontext.ScrollDeltaPixel, -4, -4},
		{gpucontext.ScrollDeltaLine, 1, 8},
	} {
		src.dispatch(gpucontext.ScrollEvent{X: 42, Y: 120, DeltaMode: tc.mode, DeltaY: tc.delta})
		if received.X != 42 || received.Y != 120 || received.DeltaY*ui.WheelStep != tc.distance {
			t.Errorf("%v delta %v: received %+v, want distance %v", tc.mode, tc.delta, received, tc.distance)
		}
	}
}
