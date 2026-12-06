//go:build !js

package pdfreview

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"pairti-lense/internal/report"
)

type File struct {
	Root *os.Root
	Path string
}

var writes sync.Mutex
var ErrChanged = errors.New("PDF changed on disk; reopen it before saving")

func version(st os.FileInfo) string { return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano()) }

func (f File) open(want string) (*os.File, os.FileInfo, error) {
	r, e := f.Root.Open(f.Path)
	if e != nil {
		return nil, nil, e
	}
	st, e := r.Stat()
	if e == nil && (!st.Mode().IsRegular() || st.Size() > 256<<20) {
		e = errors.New("trial supports regular PDFs up to 256 MiB")
	}
	if e == nil && want != "" && version(st) != want {
		e = ErrChanged
	}
	if e != nil {
		r.Close()
		return nil, nil, e
	}
	return r, st, nil
}

func inspect(ctx context.Context, r *os.File) ([]model.PageBoundaries, *model.Context, error) {
	conf := model.NewDefaultConfiguration()
	conf.Offline = true
	doc, e := api.ReadAndValidate(ctx, r, conf)
	if e != nil {
		return nil, nil, e
	}
	boxes, e := doc.PageBoundaries(ctx, nil)
	return boxes, doc, e
}

func (f File) Inspect(ctx context.Context) (Document, error) {
	r, st, e := f.open("")
	if e != nil {
		return Document{}, e
	}
	defer r.Close()
	boxes, pdf, e := inspect(ctx, r)
	if e != nil {
		return Document{}, e
	}
	d := Document{Version: version(st)}
	bookmarks, _ := pdfcpu.Bookmarks(ctx, pdf)
	var visit func([]pdfcpu.Bookmark, int)
	visit = func(bs []pdfcpu.Bookmark, level int) {
		for _, b := range bs {
			if b.PageFrom > 0 && b.PageFrom <= len(boxes) {
				d.Outline = append(d.Outline, Bookmark{b.Title, b.PageFrom, level})
			}
			visit(b.Kids, level+1)
		}
	}
	visit(bookmarks, 1)
	for i, b := range boxes {
		links := pdf.PageAnnots[i+1][model.AnnLink].Map
		var ids []int
		for id := range links {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			a, ok := links[id].(model.LinkAnnotation)
			if !ok {
				continue
			}
			if u, err := url.Parse(a.URI); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") {
				d.Links = append(d.Links, Link{Page: i + 1, URL: a.URI})
				continue
			}
			ref := types.NewIndirectRef(id, 0)
			obj, err := pdf.DereferenceDict(*ref)
			if err != nil {
				continue
			}
			dest := obj["Dest"]
			if dest == nil {
				action, _ := pdf.DereferenceDict(obj["A"])
				if typ := action.NameEntry("S"); typ != nil && *typ == "GoTo" {
					dest = action["D"]
				}
			}
			if dest != nil {
				target, _ := pdfcpu.PageNrFromDestination(ctx, pdf, dest)
				if target > 0 && target <= len(boxes) {
					d.Links = append(d.Links, Link{Page: i + 1, Target: target})
				}
			}
		}
		rect := b.CropBox()
		p := Page{Width: rect.Width(), Height: rect.Height()}
		if b.Rot%180 != 0 {
			p.Width, p.Height = p.Height, p.Width
		}
		for _, a := range pdf.PageAnnots[i+1][model.AnnText].Map {
			box := a.Rectangle()
			x := (box.LL.X - rect.LL.X) / rect.Width()
			y := (box.LL.Y - rect.LL.Y) / rect.Height()
			x, y = displayPoint(b.Rot, x, y)
			p.Notes = append(p.Notes, Note{Page: i + 1, X: x, Y: y, Text: a.Content()})
		}
		d.Pages = append(d.Pages, p)
	}
	return d, nil
}

func displayPoint(rot int, x, y float64) (float64, float64) {
	switch (rot%360 + 360) % 360 {
	case 90:
		return y, x
	case 180:
		return 1 - x, y
	case 270:
		return 1 - y, 1 - x
	}
	return x, 1 - y
}

func (f File) Raster(ctx context.Context, v string, page, width int) ([]byte, error) {
	if page < 1 || width < 80 || width > 2048 {
		return nil, errors.New("invalid page or size")
	}
	r, _, e := f.open(v)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	bin, e := report.PDFRasterizer()
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	n := fmt.Sprint(page)
	// Use an explicit page box on both axes; the longest side bounds decoded memory.
	cmd := exec.CommandContext(ctx, bin, "-f", n, "-l", n, "-singlefile", "-cropbox", "-scale-to", fmt.Sprint(width), "-png", "-")
	cmd.Stdin = r
	out, e := cmd.Output()
	if e != nil {
		return nil, fmt.Errorf("render PDF page %d: %w", page, e)
	}
	if !bytes.HasPrefix(out, []byte("\x89PNG")) {
		return nil, errors.New("page has no preview")
	}
	return out, nil
}

func (f File) Add(ctx context.Context, v string, n Note) error {
	if v == "" || n.Page < 1 || !(n.X >= 0 && n.X <= 1 && n.Y >= 0 && n.Y <= 1) || strings.TrimSpace(n.Text) == "" || len(n.Text) > 8192 {
		return errors.New("invalid PDF note")
	}
	writes.Lock()
	defer writes.Unlock()
	r, st, e := f.open(v)
	if e != nil {
		return e
	}
	defer r.Close()
	boxes, _, e := inspect(ctx, r)
	if e != nil {
		return e
	}
	if n.Page > len(boxes) {
		return errors.New("unknown page")
	}
	b := boxes[n.Page-1]
	box := b.CropBox()
	// Each display transform (including the Y flip) is its own inverse.
	x, y := displayPoint(b.Rot, n.X, n.Y)
	x = box.LL.X + x*box.Width()
	y = box.LL.Y + y*box.Height()
	size := math.Min(16, math.Min(box.Width(), box.Height()))
	a := model.NewTextAnnotation(*types.NewRectangle(x, y, x+size, y+size), 0, n.Text, rand.Text(), "", 0, nil, "Lens", nil, nil, "", "", 0, 0, 1, false, "Comment")
	tmp := filepath.Join(filepath.Dir(f.Path), ".lens-"+rand.Text()+".pdf")
	w, e := f.Root.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Root.Remove(tmp)
	defer w.Close()
	if _, e = r.Seek(0, 0); e != nil {
		return e
	}
	if _, e = io.Copy(w, r); e != nil {
		return e
	}
	if _, e = w.Seek(0, 0); e != nil {
		return e
	}
	conf := model.NewDefaultConfiguration()
	conf.Offline = true
	if e = api.AddAnnotationsAsIncrement(ctx, w, []string{fmt.Sprint(n.Page)}, a, conf); e != nil {
		return e
	}
	if e = w.Chmod(st.Mode().Perm()); e != nil {
		return e
	}
	if e = w.Sync(); e != nil {
		return e
	}
	if e = w.Close(); e != nil {
		return e
	}
	cur, e := f.Root.Stat(f.Path)
	if e != nil {
		return e
	}
	if version(cur) != v || !os.SameFile(st, cur) {
		return ErrChanged
	}
	return f.Root.Rename(tmp, f.Path)
}
