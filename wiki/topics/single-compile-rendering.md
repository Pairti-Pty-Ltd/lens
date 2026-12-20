---
title: Single-Compile Rendering
type: topic
sources: [doc:///concept.md, doc:///export-plan.md, doc:///viewer-plan.md, beads]
related: [entities/typst.md, entities/lens-toml.md, entities/pairti-lens.md, topics/report-brand-packs.md, topics/browser-wasm-editor.md]
updated: 2026-12-20
---

# Single-Compile Rendering

Publishing in [[Pairti Lens]] is built on a single-compile guarantee: the project, report, ordered sources, and chosen template determine the publication, and PDF preview and PDF download come from the exact same [[Typst]]-compiled PDF so every page break, table, and image matches.

## Details
- **Ownership matrix** (`doc/export-plan.md`):
  - **Document selection & order**: owned by the project's saved report in `.pairti-reports.json`, which includes listed files in sequence. Because two projects may share report names, `(project path, report ID)` stay paired from menu selection through export.
  - **PDF page design**: owned by the [[Typst]] template (type, margins, headings, page breaks).
  - **Branding**: a neutral `default` ships with Lens; user-installed [[Report Brand Packs]] supply shared identity, assets, and Word reference styles.
  - **PDF preview**: derived from the exact PDF produced by that export—desktop rasterizes pages with `pdftoppm`, and browser library mode previews and downloads the same HTTP response.
  - **Editable Word file (`.docx`)**: produced by the Pandoc DOCX exporter using the selected brand's Word styles (check pagination in Word when pagination matters).
- **Project Typst templates**:
  - Place a custom design in `templates/brief.typ` (selected in [[lens.toml]]) or root `template.typ`; `default` selects the built-in design.
  - Lens converts the note to `body.typ`, passes `title`, `author`, and `date` via `sys.inputs`, and writes `out/report.pdf`.
  - The export dialog also supports named output files and installed brand packs.
- **Checking a publication** (`doc/export-plan.md`, `doc/viewer-plan.md`):
  - Export two notes with visibly different headings in a chosen order, then compare section order, images, and page breaks between preview and saved PDF; repeat after changing the template.
  - In browser library mode, save edits before exporting because the server reads the saved checkout.
  - Distinguish preview generation failure from PDF compile failure.
- **Browser library server-side publishing (`lens-77q.2`)**: `cmd/lens-library` (`POST /api/report/export`) reuses `internal/report` on saved tracked files inside a confined per-job directory (`LibrarySnapshot`), serving one PDF blob to both the browser `<dialog>` `<iframe>` preview and download link, and running Pandoc with `--sandbox` + `snapshot-media.lua` for `.docx` exports. See [[Browser WASM Editor]].
- **Self-contained macOS app tool resolution (`lens-1w8`)**: `Lens.app` bundles SHA-verified `typst` (`0.15.1`), `pandoc` (`3.14`), and `pdftoppm` (`26.06.0-1`) inside `Contents/MacOS/`. `internal/report/{typst,pandoc,compile}.go` resolve bundled tools relative to the running executable (`locateTool`/`executableDirs`) so offline Macs can export PDF, preview pages, and export `.docx` with no external tools installed, while standalone development builds still fall back to `PATH`. See [[macOS Native Integration]].
- **Preserving Markdown highlights in PDF and Word (`lens-bx6`)**:
  - In `internal/report/body.go`, `typer.inline` wraps contiguous `doc.Span.Marked` runs in Typst `#highlight[...]` (closing cleanly before unmarked punctuation). `typer.writeTable` renders `r.CellSpans[i]` through `t.inline` instead of plain text escaping, and `renderBody` handles `bl.Kind == "grid"` via `t.writeTable(bl.GridRows)` (multi-column) or `#table(columns: 1, [...])` iterating `bl.GridParagraphs` through `t.inline`.
  - Word exports keep Pandoc's default DOCX highlight behavior for body text, while `internal/report/brand/docx.lua` preserves `<w:highlight w:val="yellow" />` when rebuilding branded OpenXML table cells. See [[Report Brand Packs]].
- **Context-aware PDF table orientation (`lens-ael`)**:
  - `internal/report/body.go` embeds `internal/report/tables.typ` (once on the first table) and groups consecutive tables—including preceding `Table:` or `: ` caption paragraphs detected by `startsTable`—into `#lens-tables((...), following: <bool>)` (scoped to PDF export and preview, not `.docx`).
  - Inside a Typst `context` block, `lens-tables` compares portrait and landscape using the active template's font size, paper size, and margins (`lens-area` handles `auto` margins as `2.5 / 21` of the shorter paper dimension plus `inside`/`outside` fallbacks), bypassing rotation when the template already supplies landscape or unbounded paper (`page.flipped`, non-length dimensions, or `page.width >= page.height`).
  - **Ranking & deterministic tie-break**: `lens-widths` measures styled cells with whitespace linebreaks for word-preserving `min` widths vs unbroken `ideal` widths; `lens-candidate` replays row boundaries (with `table.cell(breakable: false)`, sticky captions, and repeated `table.header` height on continuations) and ranks candidates by: (1) smaller horizontal `overflow`, (2) fewer `splits`, (3) fewer total pages including `enter` (starting landscape mid-page) and `leave` (returning to portrait for following prose/tables) transitions, and (4) less fractional unused space on multi-page tables; ties stay in portrait.
  - Consecutive qualifying tables share landscape pages inside a single `page(flipped: true, wide.join())` call (tracking remaining landscape height `land-left`), then return to portrait for subsequent prose.
  - **Oscillation guard**: Placing `#metadata(none)#label("lens-table-start-<id>")` *before* the `context` block anchors remaining-height measurement to the end of the preceding flow so rotating a table onto a new page does not feed back into its own layout decision.
- **Preview rasterization stale-page pitfall (`lens-ael`)**: `raster` in `internal/report/compile.go` invokes `pdftoppm -progress -png -r 144` and parses the reported output paths in page order rather than `filepath.Glob(prefix + "-*.png")`, which previously returned leftover PNGs from earlier renders after recompiling a shorter report.
- **Unbreakable figures & readability-floor diagram splitting (`lens-aer`, `lens-94s`, `eac9ef1`, `c62c47c`)**:
  - Every exported photo and Mermaid diagram in `internal/report/body.go` is wrapped in `#block(breakable: false)[#image("…", width: Nmm)]` (`unbreakableImage`) so Typst moves whole figures to the next page instead of breaking them across a page edge.
  - Diagrams are sized at `192 dpi` (`diagramDPI`, matching `PaperPNG` scale 2) up to `166 mm` wide (`diagramColumnMM`) and `230 mm` tall (`diagramMaxHeightMM` — leaving 21 mm for paragraph spacing inside `brand.typ`'s 251 mm A4 content box: 297 mm minus 24 mm top and 22 mm bottom margins) and never upscaled above 1×; photos keep the 96 dpi / 116.2 × 172.9 mm cap. `internal/report/brand/docx.lua` mirrors the 166 × 230 mm cap for Word.
  - **Pitfall — shrinking tall charts into illegibility (`lens-94s`)**: Forcing a 36-step Mermaid chart onto one page shrank it to 7.9 mm wide. `internal/report/body.go` enforces `diagramMinScale = 2.0 / 3` (keeping 16 px / 12 pt Mermaid labels ≥ 8 pt). When fitting one page would drop below that floor, `splitDiagram` cuts the chart into page-height pieces (`diag-N.png`, `diag-N-2.png`, …) at the widest whitespace gap between node rows, placing all pieces at one shared scale inside individual unbreakable blocks (and passing the same pieces/width to Word).

## Decisions & Tradeoffs
- **Single PDF for preview and download**: Avoids HTML/web-view reflow divergence between what the writer previews and what they publish.
- **Separate Word exporter**: Typst owns PDF layout; Pandoc owns `.docx` export with brand reference styles rather than trying to force Word pagination through Typst.
- **Externalized brand packs (`lens-c9n`)**: Organisation-specific branding lives in `os.UserConfigDir()/pairti-lense/brands/<id>/` rather than inside the binary, keeping clean installs neutral. See [[Report Brand Packs]].

## See Also
- [[Typst]]
- [[lens.toml]]
- [[Report Brand Packs]]
- [[Browser WASM Editor]]
- [[Viewer Verification Plan]]
