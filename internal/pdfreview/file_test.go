//go:build !js

package pdfreview

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Use a nonzero crop origin and a rotated page, both common in imported PDFs.
func reviewFixture(rot int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 500] /CropBox [20 10 320 410] /Rotate %d /Resources << >> /Contents 4 0 R >>", rot), "<< /Length 0 >>\nstream\n\nendstream"}
	offsets := []int{0}
	for i, obj := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprint(&b, "xref\n0 5\n0000000000 65535 f \n")
	for _, o := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Root 1 0 R /Size 5 >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return b.Bytes()
}

func TestPDFReviewRoundTrip(t *testing.T) {
	for _, rotation := range []int{0, 90, 180, 270} {
		t.Run(fmt.Sprint(rotation), func(t *testing.T) {
			dir := t.TempDir()
			orig := reviewFixture(rotation)
			path := filepath.Join(dir, "review.pdf")
			if err := os.WriteFile(path, orig, 0640); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			f := File{root, "review.pdf"}
			d, err := f.Inspect(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			note := Note{Page: 1, X: .25, Y: .75, Text: "Review this passage"}
			if err = f.Add(t.Context(), d.Version, note); err != nil {
				t.Fatal(err)
			}
			if err = f.Add(t.Context(), d.Version, note); !errors.Is(err, ErrChanged) {
				t.Fatalf("stale save: %v", err)
			}
			data, err := os.ReadFile(path)
			if err != nil || !bytes.HasPrefix(data, orig) {
				t.Fatal("original PDF bytes changed", err)
			}
			updated, err := f.Inspect(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if len(updated.Pages) != 1 || len(updated.Pages[0].Notes) != 1 || updated.Pages[0].Notes[0] != note {
				t.Fatalf("reopened %#v", updated)
			}
			if _, err := exec.LookPath("pdftoppm"); err != nil {
				t.Skip("Poppler unavailable")
			}
			b, err := f.Raster(t.Context(), updated.Version, 1, 400)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(b))
			if err != nil || cfg.Width != int(updated.Pages[0].Width) || cfg.Height != int(updated.Pages[0].Height) {
				t.Fatalf("crop/rotation: %v %v", cfg, err)
			}
		})
	}
}
func TestPDFReviewRejectsInvalidNote(t *testing.T) {
	err := (File{}).Add(t.Context(), "version", Note{Page: 1, Text: strings.Repeat("x", 8193)})
	if err == nil {
		t.Fatal("oversized note accepted")
	}
}
