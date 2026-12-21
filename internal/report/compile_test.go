package report

import (
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileWritesThePDF(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "typst")
	script := "#!/bin/sh\nout=\nfor a in \"$@\"; do\n  case \"$a\" in *.pdf) out=$a ;; esac\ndone\nprintf '%%PDF-1.1 report\\n' > \"$out\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Compile(root, []byte("# Assay\n\nA note.\n"), bin)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "report") {
		t.Fatalf("pdf %q", b)
	}
	if _, err := os.Stat(filepath.Join(root, "out", "report.pdf")); err != nil {
		t.Fatal(err)
	}
}

func TestCompileEmbedsAMermaidDiagram(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "typst")
	script := "#!/bin/sh\nout=\nfor a in \"$@\"; do\n  case \"$a\" in *.pdf) out=$a ;; esac\ndone\ncat body.typ > \"$out\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := CompileJob(Job{
		Root: root, Src: []byte("# Note\n\n```mermaid\ngraph TD\nA-->B\n```\n\nAfter.\n"),
		Bin: bin, Out: filepath.Join(root, "out.pdf"), Template: "default",
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if strings.Contains(got, "A-->B") {
		t.Fatalf("fence kept:\n%s", got)
	}
	if !strings.Contains(got, `#image("diag-1.png"`) || !strings.Contains(got, "After.") {
		t.Fatalf("diagram missing:\n%s", got)
	}
}

func TestCompileNamesAMissingCompiler(t *testing.T) {
	_, err := Compile(t.TempDir(), []byte("# A\n"), filepath.Join(t.TempDir(), "missing-typst"))
	if err == nil {
		t.Fatal("expected an error")
	}
	if _, ok := err.(*NotInstalledError); !ok {
		t.Fatalf("err %v", err)
	}
}

func TestSwapTemplateChangesTheCompile(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "brief.typ"), []byte("#set text(size: 9pt)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "memo.typ"), []byte("#set text(size: 14pt)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "lens.toml"), []byte("title = \"Assay\"\nauthor = \"Pairti\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "typst")
	script := "#!/bin/sh\nmain=\nout=\nfor a in \"$@\"; do\n  case \"$a\" in *.typ) main=$a ;; *.pdf) out=$a ;; esac\ndone\n{\n  printf '%s\\n' \"$*\"\n  cat \"$main\"\n} > \"$out\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SetTemplate(root, "brief.typ"); err != nil {
		t.Fatal(err)
	}
	res, err := CompileJob(Job{
		Root: root, Src: []byte("# Assay\n\nA note.\n"), Bin: bin,
		Title: "Assay", Author: "Pairti", Date: "2026-11-22", Template: "brief.typ",
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, "9pt") || !strings.Contains(got, "title=Assay") || !strings.Contains(got, "author=Pairti") || !strings.Contains(got, "date=2026-11-22") {
		t.Fatalf("brief compile:\n%s", got)
	}
	if res.Template != "brief.typ" {
		t.Fatalf("template %q", res.Template)
	}
	if err := SetTemplate(root, "memo.typ"); err != nil {
		t.Fatal(err)
	}
	res, err = Compile(root, []byte("# Assay\n\nA note.\n"), bin)
	if err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "14pt") || strings.Contains(string(b), "9pt") {
		t.Fatalf("memo compile:\n%s", b)
	}
}

func TestProjectTemplateIsUsed(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "lens.toml"), []byte("template = \"brief.typ\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "brief.typ"), []byte("#set text(size: 10pt)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "typst")
	script := "#!/bin/sh\nmain=\nout=\nfor a in \"$@\"; do\n  case \"$a\" in *.typ) main=$a ;; *.pdf) out=$a ;; esac\ndone\ncp \"$main\" \"$out\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Compile(root, []byte("# Title\n"), bin)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(res.PDF)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "10pt") || !strings.Contains(string(b), "body.typ") {
		t.Fatalf("template was not the job:\n%s", b)
	}
}

func pinnedLayoutCompiler(t *testing.T) string {
	t.Helper()
	bin, err := locateTypst(bundledDirs(), exec.LookPath)
	if err != nil {
		t.Skip("requires installed Typst", typstVersion)
	}
	version, err := exec.Command(bin, "--version").Output()
	if err != nil || !strings.HasPrefix(string(version), "typst "+typstVersion+" ") {
		t.Skipf("requires Typst %s, found %s", typstVersion, version)
	}
	for _, tool := range []string{"pdftohtml", "pdftotext", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires", tool)
		}
	}
	return bin
}

type layoutPage struct {
	Width  int `xml:"width,attr"`
	Height int `xml:"height,attr"`
	Fonts  []struct {
		ID   string `xml:"id,attr"`
		Size int    `xml:"size,attr"`
	} `xml:"fontspec"`
	Lines []struct {
		Left  int    `xml:"left,attr"`
		Width int    `xml:"width,attr"`
		Font  string `xml:"font,attr"`
		Text  string `xml:",innerxml"`
	} `xml:"text"`
	text string
}

func readLayout(t *testing.T, pdf string) []layoutPage {
	t.Helper()
	xmlData, err := exec.Command("pdftohtml", "-xml", "-i", "-zoom", "2", "-stdout", pdf).Output()
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Pages []layoutPage `xml:"page"`
	}
	if err := xml.Unmarshal(xmlData, &document); err != nil {
		t.Fatal(err)
	}
	data, err := exec.Command("pdftotext", "-layout", pdf, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Split(strings.TrimSuffix(string(data), "\f"), "\f")
	if len(text) != len(document.Pages) {
		t.Fatal("page count mismatch")
	}
	for i := range document.Pages {
		document.Pages[i].text = text[i]
	}
	return document.Pages
}

func comparisonTable(name string, count int) string {
	var s strings.Builder
	fmt.Fprintf(&s, "Table: %s\n\n| Station | Baseline | Followup |\n|---|---|---|\n", name)
	for i := 0; i < count; i++ {
		fmt.Fprintf(&s, "| %s%03dWWWWWWWWWWWWW | B%03dWWWWWWWWWWWWWWWW | F%03dWWWWWWWWWWWWWWWW |\n", name, i, i, i)
	}
	return s.String() + "\n"
}

func TestPDFTableTransitions(t *testing.T) {
	bin := pinnedLayoutCompiler(t)
	installExample(t, emptyBrands(t))
	note, err := os.ReadFile("../../testdata/lantern-survey.md")
	if err != nil {
		t.Fatal(err)
	}
	compact := "| A | B | C | D | E | F | G | H |\n|-|-|-|-|-|-|-|-|\n| 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 |\n"
	src := "---\nauthor: Survey crew\n---\n\n" + string(note) + "\n\n" + compact + "\n" + comparisonTable("Alpha", 2) + comparisonTable("Delta", 2) + "Closing prose.\n"
	for _, brand := range []string{"default", "cedar"} {
		t.Run(brand, func(t *testing.T) {
			root := t.TempDir()
			res, err := Export(ExportRequest{Root: root, Dir: root, Src: []byte(src), Name: "survey", Bin: bin, Brand: brand})
			if err != nil {
				t.Fatal(err)
			}
			pages := readLayout(t, res.PDF)
			n := len(pages)
			want := 3
			if brand == "cedar" {
				want = 6
			}
			if n != want {
				t.Fatalf("got %d pages, want %d", n, want)
			}
			previewDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(previewDir, "page-99.png"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			preview, err := raster(res.PDF, previewDir)
			if err != nil || len(preview) != n {
				t.Fatalf("preview %d pages: %v", len(preview), err)
			}
			fonts := map[string]int{}
			for i, p := range pages {
				for _, f := range p.Fonts {
					fonts[f.ID] = f.Size
				}
				wide := i == n-2
				if (p.Width > p.Height) != wide {
					t.Fatalf("page %d: %dx%d", i+1, p.Width, p.Height)
				}
				w, h, ok := imagePixels(preview[i])
				if !ok || (w > h) != wide {
					t.Fatalf("preview page %d: %dx%d", i+1, w, h)
				}
				if brand == "default" && !strings.Contains(p.text, "Survey crew") {
					t.Fatalf("missing author header on page %d", i+1)
				}
				if brand == "cedar" && i > 0 && (!strings.Contains(p.text, "Cedar field notes") || !strings.Contains(p.text, fmt.Sprintf("Page %d of %d", i+1, n))) {
					t.Fatalf("page furniture:\n%s", p.text)
				}
				wantSize := 22
				if brand == "cedar" {
					wantSize = 21
				}
				for _, line := range p.Lines {
					if line.Left < 122 || line.Left+line.Width > p.Width-122 {
						t.Fatalf("page %d outside 22mm margin: %s", i+1, line.Text)
					}
					if strings.Contains(line.Text, "Alpha000") || strings.Contains(line.Text, "Closing prose") {
						if fonts[line.Font] != wantSize {
							t.Fatalf("%s size %d at zoom 2", line.Text, fonts[line.Font])
						}
					}
				}
			}
			for offset, labels := range [][]string{{"Lantern survey", "Pier", "8"}, {"Alpha000", "Delta001"}, {"Closing prose"}} {
				for _, label := range labels {
					if !strings.Contains(pages[n-3+offset].text, label) {
						t.Fatalf("missing %s on page %d: %s", label, n-2+offset, pages[n-3+offset].text)
					}
				}
			}
		})
	}
}

func TestPDFWideTableStaysInsideThePage(t *testing.T) {
	bin := pinnedLayoutCompiler(t)
	src := "| Capability | Status | Substantiating Source Files |\n|---|---|---|\n| Immutable v2 Content-Addressed Backups | Built and emulator-verified | app/lib/core/backup/backup_crypto.dart, backup_generation.dart, app/functions/src/backupGenerations.ts, app/storage/prune.ts |\n| End-to-End Sharing | Architected on built crypto primitives | Native crypto engine built in DeviceCryptoPlugin; application-layer sharing workflow architected on top of those primitives |\n"
	res, err := Compile(t.TempDir(), []byte(src), bin)
	if err != nil {
		t.Fatal(err)
	}
	pages := readLayout(t, res.PDF)
	joined := ""
	for _, p := range pages {
		joined += p.text
	}
	for _, want := range []string{"Substantiating", "backup", "primitives"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s:\n%s", want, joined)
		}
	}
	for _, p := range pages {
		for _, line := range p.Lines {
			if strings.TrimSpace(line.Text) == "" {
				continue
			}
			if line.Left < 110 || line.Left+line.Width > p.Width-110 {
				t.Fatalf("outside the page (%d): %q at %d+%d", p.Width, line.Text, line.Left, line.Width)
			}
		}
	}
}

func TestPDFTablePlacement(t *testing.T) {
	bin := pinnedLayoutCompiler(t)
	border := "| Station | Morning | Evening |\n|---|---|---|\n" + strings.Repeat("| Ridge | clear | clear |\n", 12)
	for _, tc := range []struct {
		name              string
		paragraphs, pages int
		wide              bool
	}{{"top", 1, 1, false}, {"bottom", 25, 2, true}} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Repeat("Weather observation.\n\n", tc.paragraphs) + border
			res, err := Compile(t.TempDir(), []byte(src), bin)
			if err != nil {
				t.Fatal(err)
			}
			pages := readLayout(t, res.PDF)
			last := pages[len(pages)-1]
			if len(pages) != tc.pages || (last.Width > last.Height) != tc.wide || strings.Count(last.text, "Ridge") != 12 {
				t.Fatalf("pages=%d last %dx%d:\n%s", len(pages), last.Width, last.Height, last.text)
			}
			if tc.wide {
				// Same physical portrait paper and margins, with rotation
				// fixed by the template. Compare page count and row split.
				root := t.TempDir()
				control := strings.Replace(defaultTemplate, `paper: "a4"`, `width: 297mm, height: 210mm, flipped: true`, 1)
				if err := os.WriteFile(filepath.Join(root, "template.typ"), []byte(control), 0600); err != nil {
					t.Fatal(err)
				}
				fixed, err := CompileJob(Job{Root: root, Src: []byte(src), Bin: bin, Template: "template.typ", Out: filepath.Join(root, "control.pdf")})
				if err != nil {
					t.Fatal(err)
				}
				split := readLayout(t, fixed.PDF)
				if len(split) != len(pages) {
					t.Fatalf("portrait control: %d pages", len(split))
				}
				for _, p := range split {
					if p.Width >= p.Height || !strings.Contains(p.text, "Ridge") {
						t.Fatal("expected split portrait table", p.text)
					}
				}
			}
		})
	}
}

func TestPDFTableContinuation(t *testing.T) {
	bin := pinnedLayoutCompiler(t)
	res, err := Compile(t.TempDir(), []byte("Before.\n\n"+comparisonTable("Ridge", 75)+"After.\n"), bin)
	if err != nil {
		t.Fatal(err)
	}
	pages := readLayout(t, res.PDF)
	if len(pages) < 4 {
		t.Fatal("missing continuation")
	}
	if !strings.Contains(pages[1].text, "Table: Ridge") || !strings.Contains(pages[1].text, "Ridge000") {
		t.Fatal("detached caption or first row")
	}
	all := ""
	for _, p := range pages[1 : len(pages)-1] {
		if p.Width < p.Height || strings.Count(p.text, "Station") != 1 {
			t.Fatalf("continuation header or orientation:\n%s", p.text)
		}
		all += p.text
		for i := 0; i < 75; i++ {
			if strings.Contains(p.text, fmt.Sprintf("Ridge%03d", i)) && (!strings.Contains(p.text, fmt.Sprintf("B%03d", i)) || !strings.Contains(p.text, fmt.Sprintf("F%03d", i))) {
				t.Fatalf("split row %d", i)
			}
		}
	}
	for i := 0; i < 75; i++ {
		if strings.Count(all, fmt.Sprintf("Ridge%03d", i)) != 1 {
			t.Fatalf("row count %d", i)
		}
	}
}

func TestCommentExcludedFromPDF(t *testing.T) {
	src := []byte("<!--\nEDITORIALSECRET\n--> PUBLICSUFFIX\n\n# Public title\n\nVisible <!-- HIDDENINLINE -->words.\n\n`<!-- literal -->`")
	body := writeBody("", "", src)
	if strings.Contains(body, "EDITORIALSECRET") || strings.Contains(body, "HIDDENINLINE") || !strings.Contains(body, "literal") || !strings.Contains(body, "PUBLICSUFFIX") {
		t.Fatalf("unexpected Typst body %q", body)
	}
	bin := pinnedLayoutCompiler(t)
	res, err := Compile(t.TempDir(), src, bin)
	if err != nil {
		t.Fatal(err)
	}
	data, err := exec.Command("pdftotext", res.PDF, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "Visible") || !strings.Contains(content, "words") || strings.Contains(content, "EDITORIALSECRET") || strings.Contains(content, "HIDDENINLINE") {
		t.Fatalf("unexpected PDF text %q", content)
	}
}
