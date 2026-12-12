//go:build lensperf

package main

import (
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/ui"
	"time"
)

// Timings cover the root layout and draw recording. Frame intervals include
// the renderer and presentation pacing up to the next host update.
type timedRoot struct {
	*ui.Pulse
	layout, draw time.Duration
}

func (r *timedRoot) Layout(ctx widget.Context, c geometry.Constraints) geometry.Size {
	begin := time.Now()
	size := r.Pulse.Layout(ctx, c)
	r.layout += time.Since(begin)
	return size
}
func (r *timedRoot) Draw(ctx widget.Context, c widget.Canvas) {
	begin := time.Now()
	r.Pulse.Draw(ctx, c)
	r.draw += time.Since(begin)
}
