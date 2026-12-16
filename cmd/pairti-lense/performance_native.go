//go:build darwin && lensperf

package main

import (
	"fmt"
	"image"
	"image/draw"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"syscall"
	"time"

	"github.com/gogpu/gg"
	_ "github.com/gogpu/gg/gpu"
	"github.com/gogpu/gg/scene"
	"github.com/gogpu/gogpu"
	"github.com/gogpu/gputypes"
	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/desktop"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/theme/material3"
	"github.com/gogpu/ui/widget"
	"github.com/gogpu/wgpu"
	"pairti-lense/internal/diagram"
	"pairti-lense/internal/diagram/mermaid"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
	"pairti-lense/internal/watch"
)

// Process-wide CPU includes concurrent renderer and GC work. Scheduler
// samples cover all runnable goroutines, not just the window thread.
type actionStats struct {
	usage syscall.Rusage
	mem   runtime.MemStats
	sched [1]metrics.Sample
}

func (a *actionStats) read() {
	runtime.ReadMemStats(&a.mem)
	a.sched[0].Name = "/sched/latencies:seconds"
	metrics.Read(a.sched[:])
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &a.usage); err != nil {
		log.Fatal(err)
	}
}

func (a *actionStats) cpu() time.Duration {
	return time.Duration(a.usage.Utime.Nano() + a.usage.Stime.Nano())
}

// Report the lower bound of the slowest observed scheduler latency bucket.
func (a *actionStats) schedulerDelay(before *actionStats) (uint64, float64) {
	h := a.sched[0].Value.Float64Histogram()
	prev := before.sched[0].Value.Float64Histogram()
	var count uint64
	var delay float64
	for i, n := range h.Counts {
		if n > prev.Counts[i] {
			count += n - prev.Counts[i]
			delay = max(delay, h.Buckets[i]*1000)
		}
	}
	return count, delay
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected a fixture corpus directory")
	}
	dir := os.Args[1]
	diagram.Register(mermaid.New())
	if _, err := ui.RegisterShellFace(); err != nil {
		log.Fatal(err)
	}
	host := gogpu.NewApp(gogpu.DefaultConfig().WithTitle("Lens performance").WithSize(1200, 800).WithContinuousRender(true))
	look := theme.Pairti()
	s := &shell{
		lib:  &library.Library{Paths: []string{dir}},
		look: look, base: look, zoomIndex: theme.ZoomIndex("100%"),
		imgScaleIndex: theme.ImageScaleIndex("100%"),
		idx:           index.New(), documentPane: documentPane{active: -1},
		cache: map[string][]doc.DirEntry{}, expanded: map[string]bool{},
		wake: host.RequestRedraw,
	}
	s.diagramWorker = ui.NewDiagramWorker(s.wake)
	defer s.diagramWorker.Close()
	s.rescan()
	s.initWidgets()
	gg.SetAcceleratorMaxSampleCount(1)
	window := app.New(app.WithWindowProvider(host), app.WithPlatformProvider(host), app.WithEventSource(host.EventSource()), app.WithTheme(material3.NewDark(widget.Hex(look.Accent)).AsTheme()))
	root := &timedRoot{Pulse: ui.NewPulse(s.build(), s.tick)}
	window.SetRoot(root)
	open := func(name string) {
		path := filepath.Join(dir, name)
		s.open(ui.Item{Path: path, Rel: name, ProjectRoot: dir, ProjectName: "Corpus"})
		if s.docPath != path {
			log.Fatalf("failed to open %s", name)
		}
	}
	type step struct {
		name   string
		action func()
	}
	steps := []step{
		{"open-prose", func() { open("prose.md") }},
		{"scroll", func() { s.scroll.Set(750) }},
		{"zoom", func() { s.zoom(1) }},
		{"resize", func() { host.RequestSize(1080, 760) }},
		{"raw", func() { s.showRaw(true) }},
		{"type", func() {
			ed := s.currentEditor()
			for _, r := range "ix" {
				if !ed.Event(nil, event.NewKeyEvent(event.KeyPress, event.KeyUnknown, r, 0)) {
					log.Fatal("editor refused key")
				}
			}
		}},
		{"open-diagrams", func() { open("diagrams.md") }},
		{"split-right", func() { s.splitDoc(s.focusedIndex()) }},
		{"third-pane", func() { s.divide(s.focusedIndex(), true) }},
		{"pane-resize", func() { s.pair.Tree.Fraction = .63; s.pair.Changed() }},
		{"reload", func() {
			if !s.receiveFile(s.docPath, watch.File{Text: s.buf.Text() + "\nChanged\n"}) {
				log.Fatal("reload did not update document")
			}
		}},
		{"open-images", func() { open("images.md") }},
		{"multi-tab", func() {
			for _, name := range []string{"table.md", "report.md", "diagrams-2.md", "images-2.md"} {
				open(name)
			}
		}},
		{"tab-switch", func() { s.show(1) }},
	}
	var actionTime time.Duration
	var start time.Time
	var before, after actionStats
	var name string
	frame := 0
	fmt.Println("scenario,action_ms,layout_ms,draw_ms,frame_ms,alloc_bytes,allocs,peak_rss_bytes,heap_bytes,cpu_ms,gc_cycles,gc_pause_ms,sched_samples,sched_max_lower_ms")
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	host.OnUpdate(func(float64) {
		if name != "" {
			elapsed := time.Since(start)
			after.read()
			samples, delay := after.schedulerDelay(&before)
			fmt.Printf("%s,%.3f,%.3f,%.3f,%.3f,%d,%d,%d,%d,%.3f,%d,%.3f,%d,%.3f\n",
				name, ms(actionTime), ms(root.layout), ms(root.draw), ms(elapsed),
				after.mem.TotalAlloc-before.mem.TotalAlloc, after.mem.Mallocs-before.mem.Mallocs, after.usage.Maxrss, after.mem.HeapAlloc,
				ms(after.cpu()-before.cpu()), after.mem.NumGC-before.mem.NumGC, ms(time.Duration(after.mem.PauseTotalNs-before.mem.PauseTotalNs)), samples, delay)
			if os.Getenv("LENS_PERF_CAPTURE") != "" && (name == "type" || name == "split-right" || name == "open-images") {
				w, h := host.Size()
				if err := captureCanvas(filepath.Join(filepath.Dir(dir), "checks"), name, s, window.Window().Context(), w, h); err != nil {
					log.Fatal(err)
				}
			}
			name = ""
		}
		// Give deferred redraws and the diagram worker time to complete.
		if frame > 0 && frame%40 == 0 {
			i := frame/40 - 1
			if i == len(steps) {
				if err := measureUpload(host, filepath.Join(dir, "survey.png")); err != nil {
					log.Fatal(err)
				}
				host.Quit()
				return
			}
			name = steps[i].name
			root.layout, root.draw = 0, 0
			before.read()
			start = time.Now()
			steps[i].action()
			actionTime = time.Since(start)
			host.RequestRedraw()
		}
		frame++
	})
	if err := desktop.Run(host, window); err != nil {
		log.Fatal(err)
	}
}

// Record the live widget tree at its current window dimensions for a separate
// visual check. This second draw uses the native scene recorder off screen.
func captureCanvas(dir, name string, s *shell, ctx widget.Context, w, h int) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	sc := scene.NewScene()
	canvas, done := widget.GetSceneRecorderFactory()(sc, w, h)
	defer done()
	canvas.DrawRect(geometry.NewRect(0, 0, float32(w), float32(h)), widget.Hex(s.look.Canvas))
	// The host owns cached chrome textures. Record the live pane contents
	// directly with their stamped viewport and scroll transform.
	for _, id := range s.layoutTree().Leaves() {
		p := s.paneAt(id)
		var content interface {
			widget.Widget
			ScreenBounds() geometry.Rect
			Bounds() geometry.Rect
		} = p.page
		if p.raw {
			content = p.editor
		}
		canvas.PushClip(p.frame.ScreenBounds())
		canvas.PushTransform(content.ScreenBounds().Min.Sub(content.Bounds().Min))
		content.Draw(ctx, canvas)
		canvas.PopTransform()
		canvas.PopClip()
	}
	dc := gg.NewContext(w, h)
	defer dc.Close()
	if err := scene.NewGPUSceneRenderer(dc).RenderScene(sc); err != nil {
		return err
	}
	if err := dc.FlushGPU(); err != nil {
		return err
	}
	return dc.SavePNG(filepath.Join(dir, "native-"+name+".png"))
}

// Exercise the same RGBA8 texture descriptor and queue write as gg's image
// cache. Drain prior work so the completion time excludes earlier frames.
func measureUpload(host *gogpu.App, path string) error {
	src, err := ui.LoadImageFile(path)
	if err != nil {
		return err
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	size := wgpu.Extent3D{Width: uint32(img.Bounds().Dx()), Height: uint32(img.Bounds().Dy()), DepthOrArrayLayers: 1}
	dev := wgpu.DeviceFromHandle(host.GPUContextProvider().Device())
	tex, err := dev.CreateTexture(&wgpu.TextureDescriptor{
		Label: "Lens upload measurement", Size: size, MipLevelCount: 1, SampleCount: 1,
		Dimension: gputypes.TextureDimension2D, Format: gputypes.TextureFormatRGBA8Unorm,
		Usage: gputypes.TextureUsageTextureBinding | gputypes.TextureUsageCopyDst,
	})
	if err != nil {
		return err
	}
	defer tex.Release()
	if err = dev.WaitIdle(); err != nil {
		return err
	}
	start := time.Now()
	err = dev.Queue().WriteTexture(&wgpu.ImageCopyTexture{Texture: tex}, img.Pix,
		&wgpu.ImageDataLayout{BytesPerRow: uint32(img.Stride), RowsPerImage: size.Height}, &size)
	if err != nil {
		return err
	}
	submit := time.Since(start)
	if _, err = dev.Queue().Submit(); err != nil {
		return err
	}
	if err = dev.WaitIdle(); err != nil {
		return err
	}
	fmt.Printf("native-texture %d bytes submitted in %v complete in %v\n", len(img.Pix), submit, time.Since(start))
	return nil
}
