package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"os"
	"runtime"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
	"pairti-lense/internal/theme"
)

const (
	imageMargin    = float32(24)
	maxImagePixels = 64 << 20
)

var (
	errImageTooLarge = errors.New("Image is larger than 8 MB.")
	errImageEmpty    = errors.New("Image has no pixels.")
	errImagePixels   = errors.New("Image has too many pixels to preview.")
)

// LoadImageFile decodes the picture at path with the decoders the inline
// renderer uses.
func LoadImageFile(path string) (image.Image, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	if st.Size() > maxImageBytes {
		return nil, errImageTooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return LoadImage(f)
}

// LoadImage decodes PNG, JPEG, GIF, WebP, or SVG bytes. The first frame of a
// GIF is the picture. A file over 8 MB or 64 megapixels is refused. An SVG
// comes back as a picture the view paints again at each size it shows.
func LoadImage(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, errImageTooLarge
	}
	if isSVG(data) {
		if img, ok, err := loadSVG(data); ok || err != nil {
			return img, err
		}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 {
		return nil, errImageEmpty
	}
	if cfg.Width*cfg.Height > maxImagePixels {
		return nil, errImagePixels
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return boundPicture(img), nil
}

// ImageView shows one picture in a pane. The whole picture fits the pane at
// 100%. A larger zoom scrolls. A picture is never enlarged to fill the pane
// until the zoom asks for it.
type ImageView struct {
	OnActivate, OnLoad func()
	// Version is the owner's note of which save of the file was loaded.
	Version string
	widget.WidgetBase
	wake    func()
	pending chan func()
	ctx     context.Context
	cancel  context.CancelFunc
	theme   theme.Theme
	load    func(context.Context) (image.Image, error)
	status  string
	src     image.Image
	zoom    float32
	sx, sy  float32 // scroll offset into a picture larger than the pane
	shown   *pdfRaster
	shownAt fitKey
	job     fitKey
}

// NewImageView returns an empty view. wake asks the window for a frame.
func NewImageView(wake func()) *ImageView {
	v := &ImageView{wake: wake, pending: make(chan func(), 4)}
	v.SetVisible(true)
	v.SetEnabled(true)
	return v
}

func (v *ImageView) Open() bool        { return v.ctx != nil }
func (v *ImageView) IsFocusable() bool { return v.Open() }
func (v *ImageView) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	return c.BiggestFinite(800, 600)
}
func (v *ImageView) Children() []widget.Widget { return nil }

// Size is the picture's width and height in pixels once it has loaded.
func (v *ImageView) Size() (w, h int, ok bool) {
	if v.src == nil {
		return 0, 0, false
	}
	b := v.src.Bounds()
	return b.Dx(), b.Dy(), true
}

// Show starts loading a picture. load runs off the window thread.
func (v *ImageView) Show(load func(context.Context) (image.Image, error), t theme.Theme) {
	v.Close()
	v.ctx, v.cancel = context.WithCancel(context.Background())
	v.theme = t
	v.load = load
	v.status = "Opening…"
	v.zoom = 1
	v.read(true)
}

// Reload reads the picture again after its file changed. The picture on
// screen, the zoom and the place stay until the new one has loaded. A file
// that no longer loads shows why.
func (v *ImageView) Reload() {
	if v.Open() && v.load != nil {
		v.read(false)
	}
}

func (v *ImageView) read(first bool) {
	ctx, load := v.ctx, v.load
	go func() {
		img, err := load(ctx)
		v.post(ctx, func() {
			v.shown, v.job = nil, fitKey{}
			if err != nil {
				v.src, v.status = nil, err.Error()
				return
			}
			v.status = ""
			v.src = img
			if first {
				v.center()
			}
			if v.OnLoad != nil {
				v.OnLoad()
			}
		})
	}()
}

// Close stops any load and drops the picture.
func (v *ImageView) Close() {
	if v.cancel != nil {
		v.cancel()
	}
	v.cancel, v.ctx, v.load = nil, nil, nil
	v.src, v.shown, v.job = nil, nil, fitKey{}
	v.SetNeedsRedraw(true)
}

func (v *ImageView) SetTheme(t theme.Theme) {
	v.theme = t
	v.SetNeedsRedraw(true)
}

// SetZoom sets the size relative to the pane. fit is the same as 100%.
func (v *ImageView) SetZoom(scale float32, fit bool) {
	if fit || scale <= 0 {
		scale = 1
	}
	if v.zoom == scale {
		return
	}
	v.zoom = scale
	v.center()
	v.SetNeedsRedraw(true)
}

func (v *ImageView) post(ctx context.Context, fn func()) {
	select {
	case <-ctx.Done():
		return
	case v.pending <- func() {
		if v.ctx == ctx {
			fn()
			v.SetNeedsRedraw(true)
		}
	}:
	}
	if v.wake != nil {
		v.wake()
	}
}

// Pump runs the results of loads and scales on the window thread.
func (v *ImageView) Pump() {
	for {
		select {
		case fn := <-v.pending:
			fn()
		default:
			return
		}
	}
}

// extent is the size the picture is drawn at, in logical pixels.
func (v *ImageView) extent() (w, h float32) {
	b := v.src.Bounds()
	fw, fh := fitPicture(b.Dx(), b.Dy(), max(1, v.Bounds().Width()-2*imageMargin), max(1, v.Bounds().Height()-2*imageMargin))
	return float32(fw) * v.zoom, float32(fh) * v.zoom
}

func (v *ImageView) center() {
	if v.src == nil {
		v.sx, v.sy = 0, 0
		return
	}
	w, h := v.extent()
	v.sx, v.sy = max(0, (w-v.Bounds().Width())/2), max(0, (h-v.Bounds().Height())/2)
}

func (v *ImageView) clamp() {
	w, h := v.extent()
	v.sx = max(0, min(v.sx, w-v.Bounds().Width()))
	v.sy = max(0, min(v.sy, h-v.Bounds().Height()))
}

// raster is the picture cut to the pixels it covers. Until a downscaled copy
// is ready the source is stretched, so resizing never waits on a resample.
// An SVG is painted again at the size shown, so a larger zoom stays sharp.
func (v *ImageView) raster(c widget.Canvas, w, h float32) *pdfRaster {
	scale := rasterScale(c)
	want := fitKey{int(w*scale + 0.5), int(h*scale + 0.5)}
	b := v.src.Bounds()
	first := v.src
	vec, _ := v.src.(*svgPicture)
	if vec != nil {
		want, first = vec.bound(want), vec.Image
	} else if want.w >= b.Dx() || want.h >= b.Dy() {
		want = fitKey{b.Dx(), b.Dy()}
	}
	if v.shown == nil {
		v.shown, v.shownAt = &pdfRaster{image: first}, fitKey{b.Dx(), b.Dy()}
	}
	if want != v.shownAt && want != v.job {
		v.job = want
		src, ctx := v.src, v.ctx
		go func() {
			var img image.Image = src
			switch {
			case vec != nil:
				// A size that fails to paint keeps the raster on screen.
				img, _ = vec.raster(want.w, want.h)
			case want.w != b.Dx() || want.h != b.Dy():
				img = scalePicture(src, want.w, want.h)
			}
			v.post(ctx, func() {
				if v.job != want || v.src != src {
					return
				}
				v.shownAt, v.job = want, fitKey{}
				if img != nil {
					v.shown = &pdfRaster{image: img}
				}
			})
		}()
	}
	return v.shown
}

func (v *ImageView) Draw(_ widget.Context, c widget.Canvas) {
	if !v.Open() {
		return
	}
	b := v.Bounds()
	c.PushClip(b)
	defer c.PopClip()
	w, h := b.Width(), b.Height()
	c.DrawRect(b, rgb(v.theme.CodeFill))
	if v.src == nil {
		c.DrawText(v.status, geometry.NewRect(12, 0, max(0, w-24), h), 14, rgb(v.theme.Ink), false, widget.TextAlignCenter)
		return
	}
	v.clamp()
	dw, dh := v.extent()
	x, y := (w-dw)/2, (h-dh)/2
	if dw > w {
		x = -v.sx
	}
	if dh > h {
		y = -v.sy
	}
	v.raster(c, dw, dh).paintAt(c, geometry.NewRect(x, y, dw, dh))
}

func (v *ImageView) Event(ctx widget.Context, e event.Event) bool {
	if !v.Open() {
		return false
	}
	// A picture has no keys. Consuming them blocks the sidebar Search field.
	if _, ok := e.(*event.KeyEvent); ok {
		return false
	}
	switch m := e.(type) {
	case *event.WheelEvent:
		if v.src != nil {
			mac := runtime.GOOS == "darwin"
			v.sy += WheelScroll(m.DeltaY(), mac)
			v.sx += WheelScroll(m.Delta.X, mac)
			v.clamp()
		}
	case *event.MouseEvent:
		if m.MouseType == event.MousePress && m.Button == event.ButtonLeft && v.OnActivate != nil {
			v.OnActivate()
		}
	}
	v.SetNeedsRedraw(true)
	invalidate(ctx)
	return true
}
