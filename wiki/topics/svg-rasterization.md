---
title: SVG Rasterization
type: topic
sources: [beads]
related: [topics/ui-layout-and-surfaces.md, topics/browser-wasm-editor.md, entities/gogpu.md]
updated: 2026-12-20
---

# SVG Rasterization

Desktop [[Pairti Lens]] opens `.svg` files in the view-only image pane (`internal/ui/imageview.go`, `internal/ui/svgpicture.go`) as a pure-Go rasterized preview (`lens-hi2`, `a6b9ac7`), staying free of `cgo` and external tools.

## Rasterizer Evaluation (`lens-hi2`)

Two pure-Go rasterizers already in `go.mod` were benchmarked across 15 samples (authored shapes/text/gradients/CSS/clip+use, in-process Mermaid, Figma/Affinity exports, and Inkscape examples) at natural size against headless Chrome on an M-series Mac:

- **`github.com/gogpu/gg/svg`**: **2 correct, 5 degraded, 8 failed** (blank or black on text, gradients, CSS `<style>`, Mermaid, and most Inkscape files). As documented, it is an icon subset.
- **`mermaid-go-renderer` (`mmdg`) `SVGToPNG`**: **12 correct, 3 degraded, 0 failed** (0.5–36 ms per raster; 17 ms on 142 KB Inkscape tiger vs 349 ms for `gg/svg`). Selected with no new module added.

### Known `mmdg` Gaps (Degrade Without Failing)
- `<symbol>` `viewBox` ignored on `<use>` (used symbols draw small).
- `<mask>` and `feColorMatrix`-based drop shadows not applied.
- `<textPath>` text drawn off its path.
- `<image>` elements are never painted (which also prevents external file/URL reads).

## Integration Details & Gotchas

- **Routing**: `doc.IsImage` (`internal/doc/source.go`) includes `.svg` (with `doc.IsSVG` helper) so desktop opens route to the image pane via `IsViewed`. `cmd/lens-library/image.go` explicitly rejects SVG via `rasterImage(p)` (`doc.IsImage(p) && !doc.IsSVG(p)`), keeping browser library mode raster-only.
- **Sizing & `width="100%"` workaround**: `mmdg`'s `SVGToPNG` paints at `natural size × scale` only and resolves `width="100%"` against a 16,000 px page. Lens therefore computes the natural size itself (`width`/`height` attributes, else `viewBox`, else `300×150`), pins it with a CSS style rule ahead of the markup, and passes `WithScale` to rasterize at the pane's current `fitKey` size so zoom stays sharp.
- **No external file reads**: Uses built-in fonts rather than system fonts (so no files are read beyond the SVG) and paints on a white ground.
- **Safety guards**: 8 MB file limit, 64 MP cap, nesting depth 256, 1M painted elements after following `<use>`, 10 s timeout per raster, and one raster at a time.
- **Live reload**: Open pictures inside a project reload in place via the project tree watcher's `size+mtime` check on tree changes (`cmd/pairti-lense/image.go`). An SVG opened from outside any project folder does not auto-reload.
- **Fixtures**: Five authored samples live in `internal/ui/testdata/svg/` (`shapes.svg`, `text.svg`, `gradient.svg`, `clip-use.svg`, `css.svg`).

## See Also
- [[UI Layout and Surfaces]]
- [[Browser WASM Editor]]
- [[GoGPU]]
