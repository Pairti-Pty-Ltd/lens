package report

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBodySkipsFrontMatter(t *testing.T) {
	got := Body([]byte("---\ntitle: Assay\n---\n\n# Assay\n\nNote.\n"))
	if strings.Contains(got, "title:") {
		t.Fatalf("front matter was exported:\n%s", got)
	}
	if !strings.Contains(got, "= Assay") {
		t.Fatalf("heading missing:\n%s", got)
	}
}

func TestBodyCopiesALocalImage(t *testing.T) {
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
	work := t.TempDir()
	got := writeBody(work, dir, []byte("# Note\n\n![plate](figures/shot.png)\n"))
	if !strings.Contains(got, `#block(breakable: false)[#image("img-1.png"`) {
		t.Fatalf("image missing or breakable:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(work, "img-1.png")); err != nil {
		t.Fatal(err)
	}
	missing := writeBody(work, dir, []byte("![gone](missing.png)\n"))
	if strings.Contains(missing, "#image") || !strings.Contains(missing, "gone") {
		t.Fatalf("missing image:\n%s", missing)
	}
}

func TestBodyRendersAMermaidFence(t *testing.T) {
	work := t.TempDir()
	src := []byte("# Note\n\n```mermaid\ngraph TD\nA-->B\n```\n\nAfter.\n\n```mermaid\nthis is not a diagram\n```\n\n```go\nfmt.Println()\n```\n")
	got := writeBody(work, t.TempDir(), src)
	if strings.Contains(got, "A-->B") || strings.Count(got, "```mermaid") != 1 {
		t.Fatalf("fence kept:\n%s", got)
	}
	if !strings.Contains(got, `#image("diag-1.png"`) {
		t.Fatalf("diagram missing:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(work, "diag-1.png")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "After.") || !strings.Contains(got, "this is not a diagram") || !strings.Contains(got, "fmt.Println") {
		t.Fatalf("surrounding text lost:\n%s", got)
	}
}

func TestBodyKeepsATallDiagramWhole(t *testing.T) {
	var b strings.Builder
	b.WriteString("```mermaid\ngraph TD\n")
	for i := 0; i < 36; i++ {
		fmt.Fprintf(&b, "N%d[\"Step %d of the long referral walk\"]\n", i, i)
		if i > 0 {
			fmt.Fprintf(&b, "N%d-->N%d\n", i-1, i)
		}
	}
	b.WriteString("```\n")
	work := t.TempDir()
	got := writeBody(work, t.TempDir(), []byte(b.String()))
	if strings.Contains(got, "Step 0") {
		t.Fatalf("source kept:\n%s", got)
	}
	if strings.Count(got, "#image(") != 1 || !strings.Contains(got, `#block(breakable: false)[#image("diag-1.png", width: `) {
		t.Fatalf("diagram is not one unbreakable picture:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(work, "diag-1-2.png")); !os.IsNotExist(err) {
		t.Fatalf("diagram was split: %v", err)
	}
	w, h, ok := imagePixels(filepath.Join(work, "diag-1.png"))
	if !ok {
		t.Fatal("diag-1.png")
	}
	if hm := float64(h) / diagramDPI * 25.4; hm <= diagramMaxHeightMM {
		t.Fatalf("chart is only %.1fmm tall; the test needs one taller than a page", hm)
	}
	var wm float64
	if _, err := fmt.Sscanf(got[strings.Index(got, "width: ")+len("width: "):], "%fmm", &wm); err != nil {
		t.Fatalf("width: %v\n%s", err, got)
	}
	placedH := wm * float64(h) / float64(w)
	if wm > diagramColumnMM || placedH > diagramMaxHeightMM+0.1 {
		t.Fatalf("placed at %.1fmm by %.1fmm", wm, placedH)
	}
}

func TestBodyKeepsAHeadingAndEscapesMarkup(t *testing.T) {
	src := []byte("# Assay\n\nCost is #1 and uses *stars*.\n\n- one\n- two\n")
	got := Body(src)
	if !strings.Contains(got, "= Assay") {
		t.Fatalf("heading missing:\n%s", got)
	}
	if !strings.Contains(got, `\#1`) {
		t.Fatalf("hash was not escaped:\n%s", got)
	}
	if !strings.Contains(got, "- one") || !strings.Contains(got, "- two") {
		t.Fatalf("list missing:\n%s", got)
	}
}

func TestBodyPreservesMarkedPassages(t *testing.T) {
	src, err := os.ReadFile("../../testdata/lantern-survey.md")
	if err != nil {
		t.Fatal(err)
	}
	got := Body(src)
	for _, want := range []string{
		"- #highlight[Carry the *spare lantern*",
		"before dusk.]",
		"[Still #highlight[bright], then dim.]",
		`North #highlight[#link("https://example.org/amber")[*amber*]], then clear.`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	got = Body([]byte("+------------------+----------+\n| [red]{.mark}, ok | clear    |\n+------------------+----------+\n"))
	if !strings.Contains(got, "[#highlight[red], ok]") {
		t.Errorf("grid rows lost mark:\n%s", got)
	}
}

func TestBodyKeepsAdjacentTablesDistinct(t *testing.T) {
	got := Body([]byte("Table: *Readings*\n\n|A|B|\n|-|-|\n|1|2|\n\n|X|Y|Z|\n|-|-|-|\n|3|4|5|\n"))
	if strings.Count(got, "#lens-tables((") != 1 || strings.Count(got, "header: true, rows:") != 2 ||
		!strings.Contains(got, "caption: [Table: _Readings_]") {
		t.Fatalf("table sequence lost its caption or boundary:\n%s", got)
	}
}
