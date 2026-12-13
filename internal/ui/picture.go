package ui

import (
	"bytes"
	"encoding/base64"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

const (
	maxImageBytes = 8 << 20
	maxImageEdge  = 4096
	maxRemote     = 8
)

var imageClient = &http.Client{Timeout: time.Second}

type fitKey struct{ w, h int }

// Keep dimensions for the document lifetime, independently of resident pixels.
// A row refers to this entry so eviction also releases offscreen bitmaps.
type cachedPic struct {
	path        string
	w, h        int
	src, fit    image.Image
	fail        bool
	used, bytes int
}

const localPictureBudget = 64 << 20 // per page, including the latest fit

func (p *Page) pictureInfo(raw string) *cachedPic {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if p.pics == nil {
		p.pics = make(map[string]*cachedPic)
	}
	c := p.pics[raw]
	if c == nil {
		c = &cachedPic{}
		p.pics[raw] = c
		mode, loc := resolvePicture(p.dir, raw)
		if mode == "file" {
			c.path = loc
			f, err := openPicture(loc)
			if err == nil {
				cfg, _, err := image.DecodeConfig(io.LimitReader(f, maxImageBytes))
				f.Close()
				if err == nil {
					c.w, c.h = boundedSize(cfg.Width, cfg.Height)
				}
			}
		} else {
			// Never fetch a URL twice to measure and then draw it.
			var img image.Image
			var err error
			switch mode {
			case "data":
				img, err = decodeData(loc)
			case "http":
				if p.remoteLeft > 0 {
					p.remoteLeft--
					img, err = fetchPicture(loc)
				}
			}
			if err == nil && img != nil {
				c.src = boundPicture(img)
				c.w, c.h = c.src.Bounds().Dx(), c.src.Bounds().Dy()
			}
		}
		c.fail = c.w < 1 || c.h < 1
	}
	if c.fail {
		return nil
	}
	return c
}

// Called only for rows in the viewport. Retain one scale per image across
// divider drags and evict cold local pixels without dropping their geometry.
func (p *Page) picturePixels(c *cachedPic, w, h int) image.Image {
	if c.fail {
		return nil
	}
	p.picClock++
	c.used = p.picClock
	if c.fit != nil && c.fit.Bounds().Dx() == w && c.fit.Bounds().Dy() == h {
		return c.fit
	}
	if c.src == nil {
		img, err := decodeFile(c.path)
		if err != nil {
			// A truncated image may have a valid header. Reflow as alt text.
			c.fail = true
			p.MarkNeedsLayout()
			p.SetNeedsRedraw(true)
			return nil
		}
		c.src = boundPicture(img)
	}
	out := c.src
	if out.Bounds().Dx() != w || out.Bounds().Dy() != h {
		c.fit = scalePicture(out, w, h)
		out = c.fit
	}
	if c.path != "" {
		p.picBytes -= c.bytes
		c.bytes = pictureBytes(c.src) + pictureBytes(c.fit)
		// A full-size 4096² source can consume the whole budget. Keep
		// the visible fit so the next frame need not decode it again.
		if c.bytes > localPictureBudget && c.fit != nil {
			c.src = nil
			c.bytes = pictureBytes(c.fit)
		}
		p.picBytes += c.bytes
		p.trimPictures(localPictureBudget)
	}
	return out
}

func pictureBytes(img image.Image) int {
	if img == nil {
		return 0
	}
	// Decoders may return 16-bit channels. Budget other formats as RGBA.
	bpp := 4
	switch img.(type) {
	case *image.RGBA64, *image.NRGBA64:
		bpp = 8
	}
	return img.Bounds().Dx() * img.Bounds().Dy() * bpp
}

func (p *Page) trimPictures(limit int) {
	for p.picBytes > limit {
		var oldest *cachedPic
		for _, c := range p.pics {
			if c.bytes > 0 && (oldest == nil || c.used < oldest.used) {
				oldest = c
			}
		}
		p.picBytes -= oldest.bytes
		oldest.src, oldest.fit, oldest.bytes = nil, nil, 0
	}
}

func resolvePicture(dir, raw string) (mode, loc string) {
	raw = strings.TrimSpace(raw)
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "data:image/"):
		return "data", raw
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return "http", raw
	case strings.HasPrefix(lower, "file:"):
		u, err := url.Parse(raw)
		if err != nil {
			return "file", ""
		}
		return "file", u.Path
	}
	u := raw
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	if dec, err := url.PathUnescape(u); err == nil {
		u = dec
	}
	u = filepath.FromSlash(u)
	if filepath.IsAbs(u) {
		return "file", u
	}
	if dir == "" {
		return "file", ""
	}
	return "file", filepath.Clean(filepath.Join(dir, u))
}

func openPicture(path string) (*os.File, error) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxImageBytes {
		if err == nil {
			err = os.ErrInvalid
		}
		return nil, err
	}
	return os.Open(path)
}

func decodeFile(path string) (image.Image, error) {
	f, err := openPicture(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(io.LimitReader(f, maxImageBytes))
	return img, err
}

func fetchPicture(raw string) (image.Image, error) {
	resp, err := imageClient.Get(raw)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, os.ErrInvalid
	}
	img, _, err := image.Decode(io.LimitReader(resp.Body, maxImageBytes))
	return img, err
}

func decodeData(raw string) (image.Image, error) {
	comma := strings.Index(raw, ",")
	if comma < 0 {
		return nil, os.ErrInvalid
	}
	meta, payload := raw[:comma], raw[comma+1:]
	var r io.Reader
	if strings.Contains(strings.ToLower(meta), ";base64") {
		b, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			b, err = base64.RawStdEncoding.DecodeString(payload)
			if err != nil {
				return nil, err
			}
		}
		r = bytes.NewReader(b)
	} else {
		s, err := url.PathUnescape(payload)
		if err != nil {
			return nil, err
		}
		r = strings.NewReader(s)
	}
	img, _, err := image.Decode(r)
	return img, err
}

func boundPicture(img image.Image) image.Image {
	b := img.Bounds()
	w, h := boundedSize(b.Dx(), b.Dy())
	if w == b.Dx() && h == b.Dy() {
		return img
	}
	return scalePicture(img, w, h)
}

func boundedSize(w, h int) (int, int) {
	edge := max(w, h)
	if edge <= maxImageEdge {
		return w, h
	}
	s := float64(maxImageEdge) / float64(edge)
	return max(1, int(float64(w)*s)), max(1, int(float64(h)*s))
}

func scalePicture(src image.Image, w, h int) image.Image {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func fitPicture(nw, nh int, maxW, maxH float32) (int, int) {
	w := float32(nw)
	h := float32(nh)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > maxW {
		h = h * maxW / w
		w = maxW
	}
	if h > maxH {
		w = w * maxH / h
		h = maxH
	}
	dw := int(w + 0.5)
	dh := int(h + 0.5)
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	return dw, dh
}

func fitScaledPicture(nw, nh int, maxW, maxH, scale float32) (int, int) {
	if scale <= 0 {
		scale = 1
	}
	if scale < 1 {
		bw, bh := fitPicture(nw, nh, maxW, maxH)
		w := int(float32(bw)*scale + 0.5)
		h := int(float32(bh)*scale + 0.5)
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
		return w, h
	}
	sw := int(float32(nw)*scale + 0.5)
	sh := int(float32(nh)*scale + 0.5)
	return fitPicture(sw, sh, maxW, maxH)
}

func imageLabel(alt, raw string) string {
	alt = strings.TrimSpace(alt)
	if alt != "" {
		return alt
	}
	return imageName(raw)
}

func imageName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(strings.ToLower(raw), "data:") {
		return "Image"
	}
	u := raw
	if strings.Contains(u, "://") {
		if parsed, err := url.Parse(u); err == nil && parsed.Path != "" {
			u = parsed.Path
		}
	}
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	if dec, err := url.PathUnescape(u); err == nil {
		u = dec
	}
	base := filepath.Base(filepath.FromSlash(u))
	if base == "" || base == "." || base == "/" || base == string(filepath.Separator) {
		return "Image"
	}
	return base
}
