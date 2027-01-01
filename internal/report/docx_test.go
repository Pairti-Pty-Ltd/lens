package report

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Test doubles capture Pandoc inputs and return a valid Word package.
func mockWordOutput(t *testing.T) string {
	t.Helper()
	reference, err := filepath.Abs("../../testdata/brands/cedar/reference.docx")
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "pandoc.log")
	t.Setenv("TEST_WORD_REFERENCE", reference)
	t.Setenv("TEST_WORD_LOG", log)
	return log
}

func TestDocxExportRecordsTheBrand(t *testing.T) {
	installExample(t, emptyBrands(t))
	dir := t.TempDir()
	bin := filepath.Join(dir, "pandoc")
	log := mockWordOutput(t)
	script := `#!/bin/sh
out=
filter=
for a in "$@"; do
  case "$a" in
    -o) out=next ;;
    --lua-filter=*) filter=${a#--lua-filter=} ;;
    *) if [ "$out" = next ]; then out=$a; fi ;;
  esac
done
{
  printf '%s\n' "$*"
  printf 'brand=%s\n' "$PAIRTI_BRAND"
  echo '---note---'
  cat note.md
  echo '---filter---'
  cat "$filter"
} > "$TEST_WORD_LOG"
cp "$TEST_WORD_REFERENCE" "$out"
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Export(ExportRequest{
		Src:    []byte("---\ntitle: Coverage\nclient: West\n---\n\n# Assay\n\nA note.\n"),
		Name:   "orchard-survey-coverage",
		Brand:  "cedar.docx",
		Dir:    dir,
		Pandoc: bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.PDF != filepath.Join(dir, "orchard-survey-coverage.docx") {
		t.Fatalf("path %s", res.PDF)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"--reference-doc=", "--lua-filter=", "brand=cedar", "title=Coverage", "client=West", "logo.png"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s\n%s", want, got)
		}
	}
	if strings.Contains(got, "title: Coverage") {
		t.Fatalf("front matter was left in the note\n%s", got)
	}
}

func TestPandocIsFoundOutsideTheAppPath(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "pandoc")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := findPandoc(func(string) (string, error) {
		return "", os.ErrNotExist
	}, []string{bin})
	if err != nil || got != bin {
		t.Fatalf("got %q err %v", got, err)
	}
	_, err = findPandoc(func(string) (string, error) {
		return "", os.ErrNotExist
	}, nil)
	if _, ok := err.(*NotInstalledError); !ok {
		t.Fatalf("err %v", err)
	}
}

func TestDocxStagesAMermaidDiagram(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "pandoc")
	log := mockWordOutput(t)
	script := `#!/bin/sh
out=
for a in "$@"; do
  case "$a" in
    -o) out=next ;;
    *) if [ "$out" = next ]; then out=$a; fi ;;
  esac
done
cat note.md > "$TEST_WORD_LOG"
cp "$TEST_WORD_REFERENCE" "$out"
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Export(ExportRequest{
		Src:    []byte("# Note\n\n```mermaid\ngraph TD\nA-->B\n```\n\nAfter.\n"),
		Name:   "coverage",
		Brand:  "default.docx",
		Dir:    dir,
		Pandoc: bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if strings.Contains(text, "A-->B") || strings.Contains(text, "```mermaid") {
		t.Fatalf("fence kept:\n%s", text)
	}
	if !strings.Contains(text, "![](diag-1.png)") || !strings.Contains(text, "After.") {
		t.Fatalf("diagram missing:\n%s", text)
	}
}

func TestDocxKeepsOneCaptionAndTheGitHubHeading(t *testing.T) {
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "shot.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	src := []byte("See [Notes](#notes) and [Decision 3 — Undo](#3-allow-one-click-undo-of-the-latest-change).\n\n## Notes\n\n### 3. Allow one-click undo of the latest change\n\n![The template editor shows campaign selection alongside the opportunities panel.](shot.png)\n\n*The template editor shows campaign selection alongside the opportunities panel.*\n")
	out := t.TempDir()
	res, err := Export(ExportRequest{
		Src: src, Name: "coverage", Brand: "default.docx", Dir: out, Base: dir, Pandoc: bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var xml string
	for _, f := range z.File {
		if f.Name != "word/document.xml" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		xml = string(b)
	}
	if xml == "" {
		t.Fatal("no document.xml")
	}
	caption := "The template editor shows campaign selection alongside the opportunities panel."
	visible := strings.Join(xmlText(xml), "")
	if strings.Count(visible, caption) != 1 {
		t.Fatalf("caption count %d\n%s", strings.Count(visible, caption), visible)
	}
	if !bookmarkMatchesLink(xml, "allow-one-click-undo-of-the-latest-change") {
		t.Fatalf("a heading link does not land on its heading:\n%s", xml)
	}
}

// bookmarkMatchesLink reports that every internal link points at a bookmark
// in this document. Pandoc renames an anchor that starts with a digit, and
// the link has to follow that name.
func bookmarkMatchesLink(xml, rejected string) bool {
	names := map[string]bool{}
	rest := xml
	for {
		i := strings.Index(rest, `w:name="`)
		if i < 0 {
			break
		}
		rest = rest[i+len(`w:name="`):]
		j := strings.IndexByte(rest, '"')
		if j < 0 {
			break
		}
		names[rest[:j]] = true
		rest = rest[j+1:]
	}
	rest = xml
	saw := false
	for {
		i := strings.Index(rest, `w:anchor="`)
		if i < 0 {
			return saw
		}
		rest = rest[i+len(`w:anchor="`):]
		j := strings.IndexByte(rest, '"')
		if j < 0 {
			return false
		}
		anchor := rest[:j]
		if anchor == rejected || !names[anchor] {
			return false
		}
		saw = true
		rest = rest[j+1:]
	}
}

func xmlText(xml string) []string {
	var out []string
	for {
		i := strings.Index(xml, "<w:t")
		if i < 0 {
			return out
		}
		xml = xml[i:]
		start := strings.Index(xml, ">")
		end := strings.Index(xml, "</w:t>")
		if start < 0 || end < 0 || end < start {
			return out
		}
		out = append(out, xml[start+1:end])
		xml = xml[end+5:]
	}
}

func TestDocxEmbedsALocalImage(t *testing.T) {
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	fig := filepath.Join(dir, "figures")
	if err := os.Mkdir(fig, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(fig, "shot.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	out := t.TempDir()
	res, err := Export(ExportRequest{
		Src:    []byte("# Note\n\n![plate](figures/shot.png)\n"),
		Name:   "coverage",
		Brand:  "default.docx",
		Dir:    out,
		Base:   dir,
		Pandoc: bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var media bool
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "word/media/") && strings.HasSuffix(f.Name, ".png") {
			media = true
		}
	}
	if !media {
		t.Fatal("docx has no embedded image")
	}
}

func TestDocxEmbedsATableHTMLImage(t *testing.T) {
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	fig := filepath.Join(dir, "broker-delegation")
	if err := os.Mkdir(fig, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(fig, "referrals-after.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	src := []byte("| Before | After |\n| --- | --- |\n| plain | <img src=\"broker-delegation/referrals-after.png\" alt=\"Referrals list after delegation\" width=\"320\" /> |\n")
	out := t.TempDir()
	res, err := Export(ExportRequest{
		Src: src, Name: "coverage", Brand: "default.docx", Dir: out, Base: dir, Pandoc: bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var media, alt bool
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "word/media/") && strings.HasSuffix(f.Name, ".png") {
			media = true
		}
		if f.Name != "word/document.xml" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		alt = strings.Contains(string(body), "Referrals list after delegation")
		if strings.Contains(string(body), "&lt;img") || strings.Contains(string(body), "<img") {
			t.Fatalf("raw tag exported:\n%s", body)
		}
	}
	if !media || !alt {
		t.Fatalf("media %v alt %v", media, alt)
	}
}

func TestDocxTableImageFitsTheCell(t *testing.T) {
	installExample(t, emptyBrands(t))
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	wide := filepath.Join(dir, "wide.png")
	small := filepath.Join(dir, "small.png")
	for _, spec := range []struct {
		path string
		w, h int
	}{{wide, 800, 200}, {small, 20, 10}} {
		f, err := os.Create(spec.path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, spec.w, spec.h))); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	src := []byte("| Step | 1440x900 | 390x844 |\n| --- | --- | --- |\n| Typed after save | ![desktop](wide.png) | ![phone](small.png) |\n")
	out := t.TempDir()
	res, err := Export(ExportRequest{
		Src: src, Name: "coverage", Brand: "cedar.docx", Dir: out, Base: dir, Pandoc: bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var doc string
	for _, f := range z.File {
		if f.Name != "word/document.xml" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		doc = string(body)
	}
	table := doc
	if i := strings.Index(doc, "<w:tbl"); i >= 0 {
		table = doc[i:]
		if j := strings.Index(table, "</w:tbl>"); j >= 0 {
			table = table[:j]
		}
	}
	cols := gridCols(table)
	if len(cols) != 3 {
		t.Fatalf("columns %v\n%s", cols, table)
	}
	extents := imageExtents(table)
	if len(extents) != 2 {
		t.Fatalf("extents %v\n%s", extents, doc)
	}
	// Twips to millimetres. Cell margins sit inside the grid column.
	const twipsPerMM = 56.692913
	narrowest := cols[0]
	for _, c := range cols {
		if c < narrowest {
			narrowest = c
		}
	}
	cellMM := float64(narrowest)/twipsPerMM - 3
	for _, ext := range extents {
		got := float64(ext.cx) / 36000
		if got > cellMM {
			t.Fatalf("image %.1fmm wider than cell %.1fmm (cols %v)", got, cellMM, cols)
		}
	}
	smallMM := float64(extents[0].cx) / 36000
	wideMM := float64(extents[1].cx) / 36000
	if smallMM > wideMM {
		smallMM, wideMM = wideMM, smallMM
	}
	if smallMM > 12 {
		t.Fatalf("small picture enlarged to %.1fmm", smallMM)
	}
	if wideMM < 30 {
		t.Fatalf("wide picture shrunk to %.1fmm", wideMM)
	}
}

func gridCols(doc string) []int {
	var cols []int
	rest := doc
	for {
		i := strings.Index(rest, "<w:gridCol")
		if i < 0 {
			return cols
		}
		rest = rest[i:]
		end := strings.Index(rest, "/>")
		if end < 0 {
			return cols
		}
		tag := rest[:end]
		rest = rest[end+2:]
		w := strings.Index(tag, `w:w="`)
		if w < 0 {
			continue
		}
		tag = tag[w+5:]
		n := 0
		for _, c := range tag {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		if n > 0 {
			cols = append(cols, n)
		}
	}
}

type imageExtent struct{ cx, cy int }

func imageExtents(doc string) []imageExtent {
	var out []imageExtent
	rest := doc
	for {
		i := strings.Index(rest, "<wp:extent")
		if i < 0 {
			return out
		}
		rest = rest[i:]
		end := strings.Index(rest, "/>")
		if end < 0 {
			return out
		}
		tag := rest[:end]
		rest = rest[end+2:]
		cx := attrInt(tag, "cx")
		cy := attrInt(tag, "cy")
		if cx > 0 {
			out = append(out, imageExtent{cx, cy})
		}
	}
}

func attrInt(tag, name string) int {
	key := name + `="`
	i := strings.Index(tag, key)
	if i < 0 {
		return 0
	}
	tag = tag[i+len(key):]
	n := 0
	for _, c := range tag {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func TestPandocWritesABrandedDocx(t *testing.T) {
	installExample(t, emptyBrands(t))
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	res, err := Export(ExportRequest{
		Src:    []byte("---\ntitle: Coverage\nclient: West\n---\n\n# Assay\n\nA note.\n"),
		Name:   "coverage",
		Brand:  "cedar.docx",
		Dir:    dir,
		Pandoc: bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	logo, err := os.ReadFile("../../testdata/brands/cedar/logo.png")
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var header, hasLogo bool
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "word/media/") || strings.HasPrefix(f.Name, "word/header") {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
			header = header || strings.Contains(string(data), "Cedar field notes")
			hasLogo = hasLogo || bytes.Equal(logo, data)
		}
		if f.Name != "word/document.xml" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 1<<20)
		n, _ := r.Read(buf)
		r.Close()
		text = string(buf[:n])
	}
	if !header || !hasLogo {
		t.Fatalf("header=%v logo=%v", header, hasLogo)
	}
	for _, want := range []string{"Coverage", "Client: West", "Licence and Disclosure", "CedarCoverTitle", "Prepared from fictional observations."} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s\n%s", want, text)
		}
	}
	if strings.Count(text, `w:type="page"`) < 3 {
		t.Fatalf("contents is not on its own page\n%s", text)
	}
}

func TestDocxPreservesMarkedPassages(t *testing.T) {
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	installExample(t, emptyBrands(t))
	src, err := os.ReadFile("../../testdata/lantern-survey.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, brand := range []string{"default", "cedar"} {
		t.Run(brand, func(t *testing.T) {
			res, err := Export(ExportRequest{Src: src, Brand: brand, Target: "docx", Dir: t.TempDir(), Pandoc: bin})
			if err != nil {
				t.Fatal(err)
			}
			z, err := zip.OpenReader(res.PDF)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			f, err := z.Open("word/document.xml")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			decoder := xml.NewDecoder(f)
			var marked strings.Builder
			var boldLantern, linkedAmber bool
			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				start, ok := token.(xml.StartElement)
				if !ok || start.Name.Local != "r" {
					continue
				}
				var run struct {
					Text      string    `xml:"t"`
					Bold      *struct{} `xml:"rPr>b"`
					Highlight struct {
						Color string `xml:"val,attr"`
					} `xml:"rPr>highlight"`
					Style struct {
						Name string `xml:"val,attr"`
					} `xml:"rPr>rStyle"`
				}
				if err := decoder.DecodeElement(&run, &start); err != nil {
					t.Fatal(err)
				}
				if run.Highlight.Color != "yellow" {
					continue
				}
				marked.WriteString(run.Text)
				switch run.Text {
				case "spare lantern":
					boldLantern = run.Bold != nil
				case "amber":
					linkedAmber = run.Bold != nil && run.Style.Name == "Hyperlink"
				}
			}
			const want = "Carry the spare lantern along the eastern trail, past the old signal tower and over the footbridge until the survey team reaches the shelter before dusk.brightamber"
			if marked.String() != want || !boldLantern || !linkedAmber {
				t.Errorf("marked %q, bold lantern %v, bold linked amber %v", marked.String(), boldLantern, linkedAmber)
			}
		})
	}
}

func TestDocxTableSections(t *testing.T) {
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip(err)
	}
	for _, tool := range []string{"pdftotext", "pdftohtml"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	installExample(t, emptyBrands(t))
	note, err := os.ReadFile("../../testdata/lantern-survey.md")
	if err != nil {
		t.Fatal(err)
	}
	wide := func(name string, rows int) string {
		var b strings.Builder
		b.WriteString("| Station | Baseline | Followup |\n|---|---|---|\n")
		for i := 0; i < rows; i++ {
			fmt.Fprintf(&b, "| %s%03dWWWWWWWWWWW | B%03dWWWWWWWWWWWWWW | F%03dWWWWWWWWWWWWWW |\n", name, i, i, i)
		}
		return b.String() + "\n: " + name + " observations\n\n"
	}
	compact := "|A|B|C|D|E|F|G|H|\n|-|-|-|-|-|-|-|-|\n|1|2|3|4|5|6|7|8|\n\n"
	border := "| Station | Morning | Evening |\n|---|---|---|\n" + strings.Repeat("| Ridge | clear | clear |\n", 12)
	mixed := string(note) + "\n" + compact + wide("Alpha", 2) + wide("Delta", 2) + "Closing prose."
	for _, tc := range []struct{ name, brand, src string }{
		{"mixed-default", "default", mixed}, {"mixed-cedar", "cedar", mixed},
		{"top", "default", "Weather observation.\n\n" + border},
		{"bottom", "default", strings.Repeat("Weather observation.\n\n", 20) + border},
		{"long", "default", "Opening prose.\n\n" + wide("Ridge", 65) + "Closing prose."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			r, err := Export(ExportRequest{Src: []byte(tc.src), Dir: dir, Name: "inspection", Brand: tc.brand + ".docx", Pandoc: bin})
			if err != nil {
				t.Fatal(err)
			}
			profile := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "profile"))}
			ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation="+profile.String(), "--headless", "--convert-to", "pdf", "--outdir", dir, r.PDF)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			pages := readLayout(t, filepath.Join(dir, "inspection.pdf"))
			last := len(pages) - 1
			switch tc.name {
			case "top", "bottom":
				want := 1
				if tc.name == "bottom" {
					want = 2
				}
				if len(pages) != want || (pages[last].Width > pages[last].Height) != (want == 2) || strings.Count(pages[last].text, "Ridge") != 12 {
					t.Fatalf("unexpected placement on %d pages: %s", len(pages), pages[last].text)
				}
			case "long":
				if len(pages) < 4 || !strings.Contains(pages[1].text, "Ridge observations") || !strings.Contains(pages[1].text, "Ridge000") {
					t.Fatal("missing first table page")
				}
				all := ""
				for _, p := range pages[1:last] {
					if p.Width <= p.Height || strings.Count(p.text, "Station") != 1 {
						t.Fatalf("missing header: %s", p.text)
					}
					all += p.text
					for i := 0; i < 65; i++ {
						if strings.Contains(p.text, fmt.Sprintf("Ridge%03d", i)) && !(strings.Contains(p.text, fmt.Sprintf("B%03d", i)) && strings.Contains(p.text, fmt.Sprintf("F%03d", i))) {
							t.Fatalf("split row %d", i)
						}
					}
				}
				for i := 0; i < 65; i++ {
					if strings.Count(all, fmt.Sprintf("Ridge%03d", i)) != 1 {
						t.Fatalf("bad row count %d", i)
					}
				}
			default:
				if len(pages) < 3 || (tc.brand == "default" && len(pages) != 3) {
					t.Fatalf("%d pages", len(pages))
				}
				for i, p := range pages {
					if (p.Width > p.Height) != (i == last-1) || strings.TrimSpace(p.text) == "" {
						t.Fatalf("page %d orientation or empty page", i+1)
					}
					if tc.brand == "cedar" && !strings.Contains(p.text, "Cedar field notes") {
						t.Fatalf("page %d header missing", i+1)
					}
				}
				for i, labels := range [][]string{{"Pier", "8"}, {"Alpha observations", "Alpha000", "Delta observations", "Delta001"}, {"Closing prose"}} {
					for _, label := range labels {
						if !strings.Contains(pages[last-2+i].text, label) {
							t.Fatalf("missing %q on page %d", label, last-1+i)
						}
					}
				}
			}
		})
	}
}

func TestDocxTableRetainsReferenceSection(t *testing.T) {
	const section = `<w:sectPr><w:headerReference w:type="default" r:id="rId4"/><w:footerReference w:type="default" r:id="rId6"/><w:pgSz w:w="10000" w:h="17000"/><w:pgMar w:left="900" w:right="1100"/><w:pgNumType w:fmt="roman" w:start="7"/><w:titlePg/></w:sectPr>`
	tree, err := wordTree(section)
	if err != nil {
		t.Fatal(err)
	}
	s := tree.child("sectPr")
	wide := wordSection(section, s, wordGeometry(s), true, true)
	for _, want := range []string{`w:w="17000" w:h="10000" w:orient="landscape"`, `r:id="rId4"`, `r:id="rId6"`, `w:left="900" w:right="1100"`, `w:fmt="roman"`} {
		if !strings.Contains(wide, want) {
			t.Fatalf("lost %s: %s", want, wide)
		}
	}
	if strings.Contains(wide, `w:start=`) || strings.Contains(wide, "titlePg") {
		t.Fatal("continuation restarted first-page settings")
	}
}

func TestDocxKeepsInlineLineBreaks(t *testing.T) {
	bin, err := exec.LookPath("pandoc")
	if err != nil {
		t.Skip(err)
	}
	installExample(t, emptyBrands(t))
	src := []byte("| Need | Notes |\n|---|---|\n| health features:<br>- Information extraction | x<br/>y<BR />z |\n\nAfter a<br>b.\n")
	for _, brand := range []string{"default", "cedar"} {
		t.Run(brand, func(t *testing.T) {
			res, err := Export(ExportRequest{Src: src, Brand: brand, Target: "docx", Dir: t.TempDir(), Pandoc: bin})
			if err != nil {
				t.Fatal(err)
			}
			z, err := zip.OpenReader(res.PDF)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			f, err := z.Open("word/document.xml")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			// Text runs with each plain <w:br/> rendered as a newline.
			var text strings.Builder
			decoder := xml.NewDecoder(f)
			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				start, ok := token.(xml.StartElement)
				if !ok {
					continue
				}
				switch start.Name.Local {
				case "t":
					var s string
					if err := decoder.DecodeElement(&s, &start); err != nil {
						t.Fatal(err)
					}
					text.WriteString(s)
				case "br":
					if len(start.Attr) == 0 {
						text.WriteString("\n")
					}
				case "p":
					text.WriteString("|")
				}
			}
			got := text.String()
			for _, want := range []string{"health features:\n- Information extraction", "x\ny\nz", "After a\nb."} {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in %q", want, got)
				}
			}
			if strings.Contains(strings.ToLower(got), "<br") {
				t.Errorf("literal <br> in %q", got)
			}
		})
	}
}

func TestGridWidthsWithoutAGrid(t *testing.T) {
	// The branded Lua filter rebuilds a table as raw OpenXML with no tblGrid.
	root, err := wordTree(`<w:document><w:body><w:tbl><w:tblPr><w:tblStyle w:val="Table" /></w:tblPr><w:tr><w:tc><w:p /></w:tc></w:tr></w:tbl></w:body></w:document>`)
	if err != nil {
		t.Fatal(err)
	}
	table := root.child("document").child("body").child("tbl")
	if table == nil {
		t.Fatal("no table")
	}
	if cols := gridWidths(table); len(cols) != 0 {
		t.Fatalf("columns %v", cols)
	}
}

func TestStageMarkdownImagesCopiesATablePicture(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "small.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	src := []byte("| Step | Shot |\n| --- | --- |\n| Saved | ![phone](small.png) |\n")
	got := string(stageMarkdownImages(work, base, src, false))
	if !strings.Contains(got, "![phone](img-1.png)") {
		t.Fatalf("table picture was not staged:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(work, "img-1.png")); err != nil {
		t.Fatal(err)
	}
}

// A rebuilt text table has rows and no tblGrid. Reading the grid must not crash the export.
func TestLayoutWordAllowsATableWithoutAGrid(t *testing.T) {
	const doc = `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:tbl>
      <w:tblPr><w:tblW w:w="5000" w:type="pct"/></w:tblPr>
      <w:tr><w:tc><w:p><w:r><w:t>Step</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Result</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1418" w:right="1247" w:bottom="1418" w:left="1247" w:header="709" w:footer="709" w:gutter="0"/>
    </w:sectPr>
  </w:body>
</w:document>`
	const styles = `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="22"/></w:rPr></w:rPrDefault></w:docDefaults></w:styles>`
	got, err := layoutWord(doc, styles)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Step") || !strings.Contains(got, "Result") {
		t.Fatalf("table text dropped: %s", got)
	}
}
