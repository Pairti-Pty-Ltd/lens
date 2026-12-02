---
title: Typst
type: entity
sources: [doc:///export-plan.md, beads]
related: [entities/lens-toml.md, entities/pairti-lens.md, topics/single-compile-rendering.md, topics/report-brand-packs.md]
updated: 2026-12-02
---

# Typst

Typst lays out PDF reports. The export path supplies ordered content, assets, and the selected design. The resulting PDF owns page size, typography, line wrapping, and pagination.

Desktop preview rasterizes that PDF with `pdftoppm`. Browser library mode presents the PDF returned by the server. Keep compiler diagnostics separate from errors opening or rasterizing an existing PDF. [Publishing design](../../doc/export-plan.md)

## Key Facts
- **Per-table portrait/landscape selection (`lens-ael`)**: `internal/report/tables.typ` (embedded by `internal/report/body.go`) uses Typst `context` + `measure` to evaluate portrait vs `page(flipped: true, ...)` against the active template's paper size, margins (`auto` = `2.5 / 21` of the shorter paper dimension), and typography.
- **Anchor-based flow measurement**: Querying a `#metadata(none)#label("lens-table-start-<id>")` placed before the `context` block measures remaining page height without layout oscillation when a table flips orientation.
- **Preview rasterization (`internal/report/compile.go`)**: `pdftoppm -progress` emits written PNG paths in page order; parsing stdout avoids stale-page globs when a recompiled PDF has fewer pages than a previous run.

## See Also
- [[Single-Compile Rendering]]
- [[Report Brand Packs]]
