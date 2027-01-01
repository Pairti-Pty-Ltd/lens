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

func TestBodyLinksAHeadingInTheSameNote(t *testing.T) {
	src := []byte("See [§8.5 Manage shared campaigns](#85-manage-shared-campaigns) and [Decision 3 — Undo](#3-allow-one-click-undo-of-the-latest-change).\n\n### 8.5 Manage shared campaigns\n\n### 3. Allow one-click undo of the latest change\n\nSee [missing](#not-a-heading).\n")
	got := Body(src)
	for _, want := range []string{
		`#link(label("85-manage-shared-campaigns"))`,
		`#link(label("3-allow-one-click-undo-of-the-latest-change"))`,
		`#label("85-manage-shared-campaigns")`,
		`#label("3-allow-one-click-undo-of-the-latest-change")`,
		`#link("#not-a-heading")`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
	if strings.Contains(got, `label("not-a-heading")`) {
		t.Fatalf("missing heading became a label:\n%s", got)
	}
}

func TestStageRewritesTableHTMLImages(t *testing.T) {
	dir := t.TempDir()
	fig := filepath.Join(dir, "broker-delegation")
	if err := os.Mkdir(fig, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"referrals-before.png", "referrals-after.png"} {
		f, err := os.Create(filepath.Join(fig, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 8, 4))); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	src := []byte("| Before | After |\n| --- | --- |\n| <img src=\"broker-delegation/referrals-before.png\" alt=\"Referrals list before delegation\" width=\"320\" /> | <img src=\"broker-delegation/referrals-after.png\" alt=\"Referrals list after delegation\" width=\"320\" /> |\n")
	work := t.TempDir()
	got := string(stageMarkdownImages(work, dir, src, false))
	for _, alt := range []string{"Referrals list before delegation", "Referrals list after delegation"} {
		if !strings.Contains(got, "!["+alt+"](img-") || !strings.Contains(got, "{width=320px}") {
			t.Fatalf("table image not rewritten:\n%s", got)
		}
	}
	if strings.Contains(got, "<img") {
		t.Fatalf("raw tag kept:\n%s", got)
	}
	for _, name := range []string{"img-1.png", "img-2.png"} {
		if _, err := os.Stat(filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	}
	body := writeBody(work, dir, src)
	if strings.Count(body, `#image("img-`) != 2 {
		t.Fatalf("pdf table images:\n%s", body)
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

func chainChart(steps int) string {
	var b strings.Builder
	b.WriteString("```mermaid\ngraph TD\n")
	for i := 0; i < steps; i++ {
		fmt.Fprintf(&b, "N%d[\"Step %d of the long referral walk\"]\n", i, i)
		if i > 0 {
			fmt.Fprintf(&b, "N%d-->N%d\n", i-1, i)
		}
	}
	b.WriteString("```\n")
	return b.String()
}

// placedWidths are the widths, in mm, of the #image calls in body.
func placedWidths(t *testing.T, body string) []float64 {
	t.Helper()
	var out []float64
	for _, part := range strings.Split(body, "width: ")[1:] {
		var w float64
		if _, err := fmt.Sscanf(part, "%fmm", &w); err != nil {
			t.Fatalf("width: %v\n%s", err, body)
		}
		out = append(out, w)
	}
	return out
}

func TestWideImageFillsTheColumn(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, w, h int) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	write("wide.png", 1600, 400)
	write("small.png", 80, 40)
	got := writeBody(t.TempDir(), dir, []byte("![wide](wide.png)\n\n![small](small.png)\n"))
	widths := placedWidths(t, got)
	if len(widths) != 2 || widths[0] < diagramColumnMM-0.2 || widths[0] > diagramColumnMM+0.2 || widths[1] > 30 {
		t.Fatalf("widths %v", widths)
	}
}

func TestBodyKeepsATallDiagramWhole(t *testing.T) {
	work := t.TempDir()
	got := writeBody(work, t.TempDir(), []byte(chainChart(8)))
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
	naturalW := float64(w) / diagramDPI * 25.4
	if naturalH := float64(h) / diagramDPI * 25.4; naturalH <= diagramMaxHeightMM || naturalH*diagramMinScale > diagramMaxHeightMM {
		t.Fatalf("chart is %.1fmm tall; the test needs one that fits only by shrinking above the floor", naturalH)
	}
	wm := placedWidths(t, got)[0]
	if placedH := wm * float64(h) / float64(w); wm < naturalW*diagramMinScale || placedH > diagramMaxHeightMM+0.1 {
		t.Fatalf("placed at %.1fmm by %.1fmm", wm, placedH)
	}
}

func TestBodySplitsAVeryTallDiagramAtGaps(t *testing.T) {
	work := t.TempDir()
	got := writeBody(work, t.TempDir(), []byte(chainChart(36)))
	if strings.Contains(got, "Step 0") {
		t.Fatalf("source kept:\n%s", got)
	}
	widths := placedWidths(t, got)
	if len(widths) < 2 || strings.Count(got, "#block(breakable: false)[#image(") != len(widths) {
		t.Fatalf("diagram was not split into unbreakable pieces:\n%s", got)
	}
	var prev image.Image
	for i, wm := range widths {
		name := "diag-1.png"
		if i > 0 {
			name = fmt.Sprintf("diag-1-%d.png", i+1)
		}
		if !strings.Contains(got, `#image("`+name+`"`) {
			t.Fatalf("%s missing:\n%s", name, got)
		}
		f, err := os.Open(filepath.Join(work, name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(name, err)
		}
		b := img.Bounds()
		naturalW := float64(b.Dx()) / diagramDPI * 25.4
		if scale := wm / naturalW; scale < diagramMinScale-0.01 || scale > diagramMinScale+0.01 {
			t.Fatalf("%s placed at scale %.3f", name, scale)
		}
		if placedH := wm * float64(b.Dy()) / float64(b.Dx()); placedH > diagramMaxHeightMM+0.1 {
			t.Fatalf("%s is %.1fmm tall", name, placedH)
		}
		if prev != nil {
			// Both sides of the cut are blank paper bar the edge line.
			for _, row := range []int{rowInk(prev)[prev.Bounds().Dy()-1], rowInk(img)[0]} {
				if row*20 > b.Dx() {
					t.Fatalf("cut before %s crosses %d of %d px", name, row, b.Dx())
				}
			}
		}
		prev = img
	}
	if _, err := os.Stat(filepath.Join(work, fmt.Sprintf("diag-1-%d.png", len(widths)+1))); !os.IsNotExist(err) {
		t.Fatalf("an unplaced piece was written: %v", err)
	}
	staged := string(stageDiagrams(t.TempDir(), []byte(chainChart(36))))
	if strings.Count(staged, "![](diag-1") != len(widths) || !strings.Contains(staged, "![](diag-1-2.png){width=") {
		t.Fatalf("Word pieces differ from the PDF:\n%s", staged)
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
