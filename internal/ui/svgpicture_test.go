package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogpu/ui/geometry"
	"pairti-lense/internal/theme"
)

func loadSample(t *testing.T, name string) image.Image {
	t.Helper()
	img, err := LoadImageFile(filepath.Join("testdata", "svg", name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return img
}

func near(c color.Color, r, g, b uint8) bool {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	d := func(a, b uint8) bool { return int(a)-int(b) < 8 && int(b)-int(a) < 8 }
	return n.A == 255 && d(n.R, r) && d(n.G, g) && d(n.B, b)
}

func wantPixel(t *testing.T, name string, img image.Image, x, y int, r, g, b uint8) {
	t.Helper()
	if !near(img.At(x, y), r, g, b) {
		t.Errorf("%s at %d,%d = %v, want #%02x%02x%02x", name, x, y, img.At(x, y), r, g, b)
	}
}

func wantSize(t *testing.T, name string, img image.Image, w, h int) {
	t.Helper()
	if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("%s is %dx%d, want %dx%d", name, b.Dx(), b.Dy(), w, h)
	}
}

func TestLoadImageDrawsSampleSVGs(t *testing.T) {
	shapes := loadSample(t, "shapes.svg")
	wantSize(t, "shapes", shapes, 320, 240)
	wantPixel(t, "shapes ground", shapes, 5, 5, 0xf6, 0xf8, 0xfa)
	wantPixel(t, "shapes square", shapes, 43, 83, 0x1f, 0x6f, 0xeb)
	// The skewed purple box: matrix(1 0 0.5 1 180 40) moves its middle here.
	wantPixel(t, "shapes skewed box", shapes, 232, 65, 0x82, 0x50, 0xdf)

	text := loadSample(t, "text.svg")
	wantSize(t, "text", text, 360, 200)
	ink := 0
	for y := 20; y < 46; y++ {
		for x := 20; x < 230; x++ {
			if r, g, b, _ := text.At(x, y).RGBA(); r+g+b < 3*0x6000 {
				ink++
			}
		}
	}
	if ink < 200 {
		t.Errorf("text.svg heading has %d dark pixels: the text was not drawn", ink)
	}
	wantPixel(t, "text ground", text, 300, 20, 0xff, 0xff, 0xff)

	grad := loadSample(t, "gradient.svg")
	wantSize(t, "gradient", grad, 320, 200)
	a := color.NRGBAModel.Convert(grad.At(30, 35)).(color.NRGBA)
	z := color.NRGBAModel.Convert(grad.At(140, 120)).(color.NRGBA)
	if !(a.B > a.R+80 && z.R > z.B+80) {
		t.Errorf("gradient runs %v to %v, want blue to red", a, z)
	}
	if c := color.NRGBAModel.Convert(grad.At(215, 55)).(color.NRGBA); c.R < 200 {
		t.Errorf("radial highlight %v, want near white", c)
	}

	clip := loadSample(t, "clip-use.svg")
	wantPixel(t, "clip inside", clip, 80, 60, 0x1f, 0x6f, 0xeb)
	wantPixel(t, "clip outside", clip, 8, 8, 0xff, 0xff, 0xff)
	wantPixel(t, "use dot", clip, 197, 140, 0x1a, 0x7f, 0x37)

	css := loadSample(t, "css.svg")
	wantPixel(t, "css class", css, 60, 100, 0x1f, 0x6f, 0xeb)
	wantPixel(t, "css two classes", css, 120, 60, 0xd1, 0x24, 0x2f)
	wantPixel(t, "css inline style", css, 240, 115, 0x1a, 0x7f, 0x37)
}

func TestSVGNaturalSize(t *testing.T) {
	for _, c := range []struct {
		root string
		w, h int
	}{
		{`width="120" height="80"`, 120, 80},
		{`viewBox="0 0 64 32"`, 64, 32},
		{`width="100%" height="100%" viewBox="0 0 200 100"`, 200, 100},
		{`width="50" viewBox="0 0 200 100"`, 50, 25},
		{`width="1in" height="25.4mm"`, 96, 96},
		{``, 300, 150},
		{`width="8192" height="100"`, maxImageEdge, 50},
	} {
		src := fmt.Sprintf(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" %s><rect width="10" height="10"/></svg>`, c.root)
		img, err := LoadImage(strings.NewReader(src))
		if err != nil {
			t.Errorf("%s: %v", c.root, err)
			continue
		}
		if b := img.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("%s is %dx%d, want %dx%d", c.root, b.Dx(), b.Dy(), c.w, c.h)
		}
	}
}

func TestSVGFailuresAreOneLine(t *testing.T) {
	deep := strings.Repeat("<g>", 400) + strings.Repeat("</g>", 400)
	for name, c := range map[string]struct {
		src  string
		want error
	}{
		"truncated":  {`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="5"`, errSVGRead},
		"unclosed":   {`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><g>`, errSVGRead},
		"not xml":    {`<<<`, errSVGRead},
		"no pixels":  {`<svg xmlns="http://www.w3.org/2000/svg" width="0" height="10"/>`, errImageEmpty},
		"too big":    {`<svg xmlns="http://www.w3.org/2000/svg" width="100000" height="100000"/>`, errImagePixels},
		"too deep":   {`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">` + deep + `</svg>`, errSVGDeep},
		"use bomb":   {useBomb(), errSVGDense},
		"other root": {`<html><body>hello</body></html>`, nil},
	} {
		_, err := LoadImage(strings.NewReader(c.src))
		if err == nil || c.want != nil && err != c.want {
			t.Errorf("%s: err %v, want %v", name, err, c.want)
			continue
		}
		if strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: message has more than one line: %q", name, err)
		}
	}
	if _, err := LoadImage(io8MB()); err != errImageTooLarge {
		t.Errorf("an SVG over 8 MB: %v", err)
	}
}

// useBomb is ten shapes on the page and a billion once each use is followed.
func useBomb() string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="200" height="200"><defs><g id="a0"><rect width="5" height="5"/></g>`)
	for i := 1; i < 10; i++ {
		fmt.Fprintf(&b, `<g id="a%d">%s</g>`, i, strings.Repeat(fmt.Sprintf(`<use xlink:href="#a%d"/>`, i-1), 10))
	}
	b.WriteString(`</defs><use href="#a9"/></svg>`)
	return b.String()
}

func TestSVGUseLoopsAndRepeatsStillDraw(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="20">
  <g id="a"><rect width="10" height="10" fill="#1f6feb"/><use href="#a"/></g>
  <g id="b"><use href="#a" x="20"/><use href="#b"/><use href="#missing"/></g>` + strings.Repeat(`<use href="#a" x="40"/>`, 500) + `</svg>`
	img, err := LoadImage(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []int{5, 25, 45} {
		wantPixel(t, "used square", img, x, 5, 0x1f, 0x6f, 0xeb)
	}
}

func io8MB() *bytes.Reader {
	return bytes.NewReader(append([]byte(`<svg xmlns="http://www.w3.org/2000/svg">`), bytes.Repeat([]byte("<g/>"), maxImageBytes/4+1)...))
}

func TestSVGRenderTimeIsBounded(t *testing.T) {
	old := svgRenderLimit
	svgRenderLimit = time.Nanosecond
	defer func() { svgRenderLimit = old }()
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="2000" height="2000">` + strings.Repeat(`<circle cx="1000" cy="1000" r="900" fill="none" stroke="red"/>`, 2000) + `</svg>`
	if _, err := LoadImage(strings.NewReader(src)); err != errSVGSlow {
		t.Fatalf("err %v, want %v", err, errSVGSlow)
	}
}

// A picture the SVG names is not read, from disk or from the network, and a
// script does not stop the rest being drawn.
func TestSVGReadsNothingButItself(t *testing.T) {
	var hits atomic.Int32
	red := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(red.Pix); i += 4 {
		red.Pix[i], red.Pix[i+3] = 255, 255
	}
	var data bytes.Buffer
	if err := png.Encode(&data, red); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		w.Write(data.Bytes())
	}))
	defer srv.Close()
	local := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(local, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	src := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="100" height="40">
  <style>@import url("%[1]s/a.css"); @font-face { font-family: X; src: url("%[1]s/x.woff2"); } text { font-family: X; }</style>
  <script href="%[1]s/a.js">document.documentElement.remove()</script>
  <image href="%[1]s/a.png" x="0" y="0" width="20" height="20"/>
  <image xlink:href="file://%[2]s" x="20" y="0" width="20" height="20"/>
  <image href="%[2]s" x="40" y="0" width="20" height="20"/>
  <use href="%[1]s/shapes.svg#a" x="60"/>
  <rect x="80" y="0" width="20" height="20" fill="#1f6feb" onload="fetch('%[1]s/x')"/>
  <text x="2" y="35" font-size="10">label</text>
</svg>`, srv.URL, local)
	img, err := LoadImage(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []int{10, 30, 50, 70} {
		wantPixel(t, "named picture", img, x, 10, 0xff, 0xff, 0xff)
	}
	wantPixel(t, "own shape", img, 90, 10, 0x1f, 0x6f, 0xeb)
	if n := hits.Load(); n != 0 {
		t.Fatalf("the SVG made %d network requests", n)
	}
}

const iconSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="#1f6feb"/></svg>`

func svgView(t *testing.T, src *string, bounds geometry.Rect) *ImageView {
	t.Helper()
	v := NewImageView(nil)
	v.SetBounds(bounds)
	v.Show(func(context.Context) (image.Image, error) { return LoadImage(strings.NewReader(*src)) }, theme.Pairti())
	waitFor(t, v, func() bool { return v.src != nil })
	return v
}

func TestSVGIsDrawnAgainAtTheZoomedSize(t *testing.T) {
	src := iconSVG
	v := svgView(t, &src, geometry.NewRect(0, 0, 700, 500))
	if w, h, ok := v.Size(); !ok || w != 24 || h != 24 {
		t.Fatalf("size %d x %d", w, h)
	}
	c := &rectCanvas{}
	v.Draw(nil, c)
	if v.shownAt != (fitKey{24, 24}) || v.job != (fitKey{}) {
		t.Fatalf("at 100%% the natural raster is the picture: %v, job %v", v.shownAt, v.job)
	}
	v.SetZoom(8, false)
	v.Draw(nil, c)
	waitFor(t, v, func() bool { return v.shownAt == fitKey{192, 192} })
	img := v.shown.image
	wantSize(t, "zoomed raster", img, 192, 192)
	// A bitmap stretched from 24 pixels has a soft edge several pixels wide.
	// A fresh raster goes from ground to fill within two.
	soft := 0
	for x := 0; x < 96; x++ {
		if !near(img.At(x, 96), 0xff, 0xff, 0xff) && !near(img.At(x, 96), 0x1f, 0x6f, 0xeb) {
			soft++
		}
	}
	if soft > 2 {
		t.Fatalf("edge is %d pixels wide: the picture was stretched, not drawn again", soft)
	}
	v.Draw(nil, c)
	if got := c.rects[len(c.rects)-1]; got != geometry.NewRect(254, 154, 192, 192) {
		t.Fatalf("drawn at %v", got)
	}
}

func TestImageViewReloadKeepsZoomAndShowsAFailure(t *testing.T) {
	src := iconSVG
	v := svgView(t, &src, geometry.NewRect(0, 0, 700, 500))
	loads := 0
	v.OnLoad = func() { loads++ }
	v.SetZoom(4, false)
	src = strings.Replace(iconSVG, `width="24" height="24"`, `width="48" height="36"`, 1)
	v.Reload()
	waitFor(t, v, func() bool { w, _, _ := v.Size(); return w == 48 })
	if _, h, _ := v.Size(); h != 36 || v.zoom != 4 || loads != 1 {
		t.Fatalf("after reload: height %d zoom %v loads %d", h, v.zoom, loads)
	}
	src = `<svg xmlns="http://www.w3.org/2000/svg"><g>`
	v.Reload()
	waitFor(t, v, func() bool { return v.src == nil })
	if v.status != errSVGRead.Error() {
		t.Fatalf("status %q", v.status)
	}
	c := &rectCanvas{}
	v.Draw(nil, c)
	src = iconSVG
	v.Reload()
	waitFor(t, v, func() bool { return v.src != nil })
	v.Close()
	v.Reload()
	if v.Open() {
		t.Fatal("reload opened a closed view")
	}
}
