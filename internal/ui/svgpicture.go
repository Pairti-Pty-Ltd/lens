package ui

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	mmdg "github.com/bvolpato/mermaid-go-renderer"
)

const (
	// svgMaxDepth refuses a file nested deeper than any drawing tool writes,
	// before a recursive painter meets it.
	svgMaxDepth = 256
	// svgMaxPainted is the most elements one raster paints, counting each
	// copy a use element makes. A few nested uses can ask for billions.
	svgMaxPainted = 1 << 20
)

// svgRenderLimit is how long the pane waits for one raster.
var svgRenderLimit = 10 * time.Second

var (
	errSVGRead   = errors.New("SVG could not be read.")
	errSVGRender = errors.New("SVG could not be drawn.")
	errSVGSlow   = errors.New("SVG took too long to draw.")
	errSVGDeep   = errors.New("SVG is nested too deeply to preview.")
	errSVGDense  = errors.New("SVG has too many shapes to preview.")

	// svgGate lets one raster run at a time, so a file that outlasts
	// svgRenderLimit holds one processor and not one for each try.
	svgGate = make(chan struct{}, 1)
)

// svgPicture is an SVG kept as source, so the pane paints it again at each
// size it shows. The embedded image is the raster at the natural size.
//
// The rasterizer is the one that paints Mermaid diagrams. It reads nothing
// but the markup: scripts do not run, and images and other files the SVG
// names are not fetched. Text is set in the fonts built into the module.
type svgPicture struct {
	image.Image
	markup string
	w, h   int // natural size in CSS pixels
}

// isSVG reports data that starts as XML. No raster format does.
func isSVG(data []byte) bool {
	data = bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), " \t\r\n")
	return len(data) > 0 && data[0] == '<'
}

// loadSVG reads the natural size of the SVG in data and paints it once.
// ok is false when data is XML of another kind.
func loadSVG(data []byte) (img image.Image, ok bool, err error) {
	w, h, ok, err := svgSize(data)
	if !ok || err != nil {
		return nil, ok, err
	}
	if w < 1 || h < 1 {
		return nil, true, errImageEmpty
	}
	if w*h > maxImagePixels {
		return nil, true, errImagePixels
	}
	cw, ch := int(math.Ceil(w)), int(math.Ceil(h))
	// The rasterizer reads the markup as a browser reads SVG inside a page.
	// The rule gives the picture its natural size where the file asks for a
	// share of the page.
	p := &svgPicture{w: cw, h: ch, markup: fmt.Sprintf(
		"<body><style>body>svg{width:%dpx!important;height:%dpx!important;max-width:none!important;max-height:none!important}</style>%s",
		cw, ch, bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))}
	fit := p.bound(fitKey{cw, ch})
	if p.Image, err = p.raster(fit.w, fit.h); err != nil {
		return nil, true, err
	}
	return p, true, nil
}

// bound keeps a raster inside the edge every picture is held to.
func (p *svgPicture) bound(k fitKey) fitKey {
	if edge := max(k.w, k.h); edge > maxImageEdge {
		k.w, k.h = k.w*maxImageEdge/edge, k.h*maxImageEdge/edge
	}
	return fitKey{max(1, k.w), max(1, k.h)}
}

// raster paints the SVG w pixels wide on white, the ground a browser and a
// drawing tool show it on. A file that takes longer than svgRenderLimit is
// given up on.
func (p *svgPicture) raster(w, h int) (image.Image, error) {
	type result struct {
		img image.Image
		err error
	}
	done := make(chan result, 1)
	var gone atomic.Bool
	go func() {
		svgGate <- struct{}{}
		defer func() { <-svgGate }()
		if gone.Load() {
			return
		}
		data, err := mmdg.SVGToPNG(p.markup, mmdg.WithScale(float64(w)/float64(p.w)))
		if err != nil {
			done <- result{err: errSVGRender}
			return
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			err = errSVGRender
		}
		done <- result{img, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return sized(r.img, w, h), nil
	case <-time.After(svgRenderLimit):
		gone.Store(true)
		return nil, errSVGSlow
	}
}

// sized is img at exactly w by h. The rasterizer rounds each edge itself,
// so a raster can come back a pixel off.
func sized(img image.Image, w, h int) image.Image {
	if b := img.Bounds(); b.Dx() == w && b.Dy() == h {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	return dst
}

// svgSize walks the document and returns the natural size of its svg root
// in CSS pixels. ok is false when the root is another element.
func svgSize(data []byte) (w, h float64, ok bool, err error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	// Each open element remembers where its subtree starts in the count of
	// elements and in the list of use targets, both in document order.
	type open struct {
		id          string
		elems, uses int
	}
	var stack []open
	var uses []string
	elems := 0
	parts := map[string]svgPart{}
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, 0, ok, errSVGRead
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) == svgMaxDepth {
				return 0, 0, true, errSVGDeep
			}
			if len(stack) == 0 && !ok {
				if t.Name.Local != "svg" {
					return 0, 0, false, nil
				}
				ok = true
				w, h = svgRootSize(t.Attr)
			}
			o := open{elems: elems, uses: len(uses)}
			elems++
			for _, a := range t.Attr {
				switch {
				case a.Name.Local == "id" && a.Name.Space == "":
					o.id = a.Value
				case a.Name.Local == "href" && t.Name.Local == "use" && strings.HasPrefix(a.Value, "#"):
					uses = append(uses, a.Value[1:])
				}
			}
			stack = append(stack, o)
		case xml.EndElement:
			if len(stack) == 0 {
				return 0, 0, ok, errSVGRead
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			part := svgPart{elems: elems - o.elems, uses: uses[o.uses:len(uses):len(uses)]}
			if o.id != "" {
				parts[o.id] = part
			}
			if len(stack) == 0 && svgPainted(part, parts, map[string]int{}) > svgMaxPainted {
				return 0, 0, true, errSVGDense
			}
		}
	}
	if !ok || len(stack) != 0 {
		return 0, 0, ok, errSVGRead
	}
	return w, h, true, nil
}

// svgPart is an element with its subtree: how many elements it holds and
// which ids its use elements name.
type svgPart struct {
	elems int
	uses  []string
}

// svgPainted counts the elements a painter visits for p, following each use
// to its target. It stops counting past svgMaxPainted. A use that leads
// back to itself paints nothing, as in a browser.
func svgPainted(p svgPart, parts map[string]svgPart, seen map[string]int) int {
	n := p.elems
	for _, id := range p.uses {
		if n > svgMaxPainted {
			break
		}
		cost, ok := seen[id]
		if !ok {
			seen[id] = 0
			cost = svgPainted(parts[id], parts, seen)
			seen[id] = cost
		}
		n += cost
	}
	return min(n, svgMaxPainted+1)
}

// svgRootSize is the size a browser gives the SVG as a picture: its width
// and height, else the viewBox, else 300 by 150.
func svgRootSize(attrs []xml.Attr) (w, h float64) {
	var vw, vh float64
	var hasW, hasH, hasBox bool
	for _, a := range attrs {
		if a.Name.Space != "" {
			continue
		}
		switch a.Name.Local {
		case "width":
			w, hasW = svgLength(a.Value)
		case "height":
			h, hasH = svgLength(a.Value)
		case "viewBox":
			f := strings.FieldsFunc(a.Value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' })
			if len(f) == 4 {
				vw, _ = strconv.ParseFloat(f[2], 64)
				vh, _ = strconv.ParseFloat(f[3], 64)
				hasBox = vw > 0 && vh > 0
			}
		}
	}
	switch {
	case hasW && hasH:
	case hasW && hasBox:
		h = w * vh / vw
	case hasH && hasBox:
		w = h * vw / vh
	case hasBox:
		w, h = vw, vh
	default:
		if !hasW {
			w = 300
		}
		if !hasH {
			h = 150
		}
	}
	return w, h
}

// svgLength reads an absolute length. A percentage has no size of its own.
func svgLength(s string) (float64, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	unit := 1.0
	for suffix, px := range map[string]float64{"px": 1, "pt": 96.0 / 72, "pc": 16, "in": 96, "cm": 96 / 2.54, "mm": 96 / 25.4, "em": 16, "ex": 8} {
		if strings.HasSuffix(s, suffix) {
			s, unit = strings.TrimSpace(strings.TrimSuffix(s, suffix)), px
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}
	return v * unit, true
}
