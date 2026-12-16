package ui

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"pairti-lense/internal/theme"
)

type rectCanvas struct {
	uitest.MockCanvas
	rects []geometry.Rect
}

func (c *rectCanvas) PDFScale() float32 { return 1 }
func (c *rectCanvas) PreparePDFPage(image.Image) func(geometry.Rect) {
	return func(r geometry.Rect) { c.rects = append(c.rects, r) }
}

func solid(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+3] = 200, 80, 255
	}
	return img
}

func loaded(t *testing.T, w, h int, bounds geometry.Rect) *ImageView {
	t.Helper()
	v := NewImageView(nil)
	v.SetBounds(bounds)
	v.Show(func(context.Context) (image.Image, error) { return solid(w, h), nil }, theme.Pairti())
	waitFor(t, v, func() bool { return v.src != nil })
	return v
}

func waitFor(t *testing.T, v *ImageView, done func() bool) {
	t.Helper()
	waitForWithin(t, v, 2*time.Second, done)
}

func waitForWithin(t *testing.T, v *ImageView, d time.Duration, done func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(time.Millisecond) {
		v.Pump()
		if done() {
			return
		}
	}
	t.Fatal("timed out")
}

func TestLoadImageReadsEachFormat(t *testing.T) {
	var p, j, g bytes.Buffer
	img := solid(7, 5)
	if err := png.Encode(&p, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&g, img, nil); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"png": p.Bytes(), "jpeg": j.Bytes(), "gif": g.Bytes()} {
		got, err := LoadImage(bytes.NewReader(data))
		if err != nil || got.Bounds().Dx() != 7 || got.Bounds().Dy() != 5 {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if _, err := LoadImage(bytes.NewReader([]byte("not an image"))); err == nil {
		t.Error("garbage decoded")
	}
}

func TestLoadImageRefusesTooLarge(t *testing.T) {
	if _, err := LoadImage(bytes.NewReader(make([]byte, maxImageBytes+1))); err != errImageTooLarge {
		t.Fatalf("bytes: %v", err)
	}
	// A header that claims 20,000 × 20,000 pixels is refused before any pixel is allocated.
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 20000)
	binary.BigEndian.PutUint32(ihdr[4:], 20000)
	ihdr[8], ihdr[9] = 8, 2
	chunk := append([]byte("IHDR"), ihdr...)
	binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	if _, err := LoadImage(&b); err == nil || err == errImageEmpty {
		t.Fatalf("pixels: %v", err)
	}
}

func TestLoadImageFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.png")
	var p bytes.Buffer
	png.Encode(&p, solid(3, 2))
	if err := os.WriteFile(path, p.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if img, err := LoadImageFile(path); err != nil || img.Bounds().Dx() != 3 {
		t.Fatalf("%v %v", img, err)
	}
	if _, err := LoadImageFile(dir); err == nil {
		t.Fatal("directory loaded")
	}
	if _, err := LoadImageFile(filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("missing file loaded")
	}
}

func TestImageViewFitsAndNeverEnlarges(t *testing.T) {
	v := loaded(t, 2000, 1000, geometry.NewRect(0, 0, 1000, 600))
	if w, h := v.extent(); w != 952 || h != 476 {
		t.Fatalf("fit %v × %v", w, h)
	}
	v.SetZoom(2, false)
	if w, h := v.extent(); w != 1904 || h != 952 {
		t.Fatalf("zoom 2: %v × %v", w, h)
	}
	v.SetZoom(0, true)
	if w, _ := v.extent(); w != 952 {
		t.Fatalf("fit: %v", w)
	}
	small := loaded(t, 100, 50, geometry.NewRect(0, 0, 1000, 600))
	if w, h := small.extent(); w != 100 || h != 50 {
		t.Fatalf("small picture enlarged to %v × %v", w, h)
	}
	if w, h, ok := small.Size(); !ok || w != 100 || h != 50 {
		t.Fatalf("size %d × %d %v", w, h, ok)
	}
}

func TestImageViewDrawsCentredThenScrolls(t *testing.T) {
	v := loaded(t, 2000, 1000, geometry.NewRect(0, 0, 1000, 600))
	c := &rectCanvas{}
	v.Draw(nil, c)
	if len(c.rects) != 1 || c.rects[0] != geometry.NewRect(24, 62, 952, 476) {
		t.Fatalf("fit rect %v", c.rects)
	}
	v.Event(nil, &event.WheelEvent{})
	v.SetZoom(2, false)
	c.rects = nil
	v.Draw(nil, c)
	r := c.rects[0]
	if r.Width() != 1904 || r.Min.X != -452 || r.Min.Y != -176 {
		t.Fatalf("zoomed rect %v", r)
	}
	v.sx, v.sy = 1e6, 1e6
	v.clamp()
	if v.sx != 904 || v.sy != 352 {
		t.Fatalf("scroll limit %v %v", v.sx, v.sy)
	}
}

func TestImageViewLeavesKeysForSearch(t *testing.T) {
	v := loaded(t, 40, 20, geometry.NewRect(0, 0, 200, 100))
	v.SetFocused(true)
	if v.Event(nil, event.NewKeyEvent(event.KeyPress, event.KeyBackspace, 0, 0)) {
		t.Fatal("picture consumed a key")
	}
}

func TestImageViewShowsAFailure(t *testing.T) {
	v := NewImageView(nil)
	v.Show(func(context.Context) (image.Image, error) { return nil, errImageTooLarge }, theme.Pairti())
	waitFor(t, v, func() bool { return v.status == errImageTooLarge.Error() })
	if v.src != nil {
		t.Fatal("picture shown after a failure")
	}
	v.Close()
	if v.Open() {
		t.Fatal("open after close")
	}
}

func TestImageViewScalesOffTheWindowThread(t *testing.T) {
	v := loaded(t, 3000, 2000, geometry.NewRect(0, 0, 700, 500))
	c := &rectCanvas{}
	v.Draw(nil, c)
	first := v.shown
	if first == nil || v.shownAt != (fitKey{3000, 2000}) {
		t.Fatal("first frame should stretch the source")
	}
	// CatmullRom of a 3000×2000 source can outlast the usual wait on a loaded runner.
	waitForWithin(t, v, 30*time.Second, func() bool { return v.shown != first })
	if b := v.shown.image.Bounds(); b.Dx() != 652 || b.Dy() != 435 {
		t.Fatalf("scaled copy %v", b)
	}
}
