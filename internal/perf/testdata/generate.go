// Generate the deterministic workspace used by make bench and manual window runs.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	dir := os.Args[1]
	check(os.MkdirAll(dir, 0755))
	write := func(name, body string) { check(os.WriteFile(filepath.Join(dir, name), []byte(body), 0644)) }
	const para = "The team recorded the morning reading, checked the instrument, and compared the result with the previous sample. "
	var prose, diagrams, table, pictures strings.Builder
	for i := 1; prose.Len() < 1<<20; i++ {
		fmt.Fprintf(&prose, "## Observation %d\n\n%s\n\n", i, strings.Repeat(para, 4))
	}
	write("prose.md", prose.String()[:1<<20])
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&diagrams, "## Series %d\n\n```mermaid\nflowchart LR\n A[Sample %d] --> B[Measure] --> C[Review]\n```\n\n", i, i)
		diagrams.WriteString(strings.Repeat(para+"\n\n", 190))
	}
	write("diagrams.md", diagrams.String())
	table.WriteString("# Survey\n\n| Station | Reading | Description |\n|---|---|---|\n")
	for i := 0; i < 1200; i++ {
		fmt.Fprintf(&table, "| S-%04d | %d | Checked against the previous reading. |\n", i, i%17)
	}
	write("table.md", table.String())
	img := image.NewNRGBA(image.Rect(0, 0, 2400, 1600))
	for y := 0; y < 1600; y++ {
		for x := 0; x < 2400; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x / 10), uint8(y / 8), uint8((x ^ y) / 6), 255})
		}
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, img))
	check(os.WriteFile(filepath.Join(dir, "survey.png"), buf.Bytes(), 0644))
	buf.Reset()
	check(jpeg.Encode(&buf, img, nil))
	check(os.WriteFile(filepath.Join(dir, "survey.jpg"), buf.Bytes(), 0644))
	write("survey.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="2400" height="1600"><circle cx="1200" cy="800" r="700" fill="#3a6"/></svg>`)
	for i := 0; i < 8; i++ {
		for _, ext := range []string{"png", "jpg", "svg"} {
			fmt.Fprintf(&pictures, "## Plate %d\n\n![Survey](survey.%s)\n\n", i+1, ext)
		}
	}
	write("images.md", pictures.String())
	write("images-2.md", "# Comparison plates\n\n"+pictures.String())
	write("diagrams-2.md", "# Comparison series\n\n"+diagrams.String())
	src, err := os.ReadFile("testdata/membrane-assay.md")
	check(err)
	write("report.md", string(src))
	write(".pairti-reports.json", `{"open":"assay","reports":[{"id":"assay","name":"Assay","template":"default","files":["report.md"]}]}`)
	write("lens.toml", "template = \"survey.typ\"\ntitle = \"Survey report\"\n")
	check(os.MkdirAll(filepath.Join(dir, "templates"), 0755))
	write("templates/survey.typ", "#set page(paper: \"a4\")\n#include \"body.typ\"\n")
}
