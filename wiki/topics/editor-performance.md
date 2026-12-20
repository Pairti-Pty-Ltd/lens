---
title: Editor and publishing performance
type: topic
sources: [beads]
related: [topics/macos-startup-performance.md, topics/viewer-verification-plan.md, entities/library-and-projects.md]
updated: 2026-12-20
---

# Editor and publishing performance

## Baseline for lens-89e

On an Apple M5 Pro running darwin/arm64 and Go 1.27.5, switching a 1 MiB note to Raw took 960 ms and typing took 1,000 ms in the first native window run. Chromium WASM took 6.77 s to switch to Raw. The corpus uses exactly the reader's 1 MiB limit, twelve distinct Mermaid fences in 257 KiB, three 2400 × 1600 image sources, 1,200 table rows and the membrane assay report. The image and SVG work present in the shared checkout at measurement time is included in these results.

Ranked before changing production code:

1. Raw input. Typing and undoing a single character in prose cost 1.91 s and 2.26 GB of cumulative allocations. The CPU profile attributed 81% of samples to Markdown syntax highlighting. The pinned Chroma lexer attempts its regex rules for every ordinary prose character.
2. Formatted layout. Alternating the 1 MiB pane width took 30.95 ms and allocated 184.0 MB per pass before canvas font measurement. Growing each row's text-piece slice accounted for 56.6% of allocated bytes, and growing the document row slice accounted for 28.6%.
3. Diagram and image fitting. The first native diagram split took 96.9 ms and resizing its divider took 88.5 ms. The browser split took 1,249 ms. Scaling one 2400 × 1600 PNG to 720 × 480 cost 31.5 ms and 38.6 MB. A cold page referencing all three image formats took 111 ms through the native window.
4. Publishing. Selected-template PDF took 121 ms, PDF plus all preview pages took 835 ms and DOCX took 114 ms. These run on explicit export and use separate compiler processes.

## Three measured changes

| Round | Action and production change | Same benchmark before → after | Next ranked cost |
|---|---|---|---|
| 1 | Type in Raw. Send ordinary prose lines through Chroma as a single plain token, then restore the exact original text and style. Documents with potentially multiline front matter, links, comments or backticks use the full lexer. | 1 MiB edit + undo, two iterations: 1,908 → 45.5 ms, 2,262 → 54.8 MB/op. Native key action through its frame: 1,000 → 134 ms. | WASM still took 3.22 s through the key action. Goldmark statistics, document layout and repeated fence highlighting remained synchronous. |
| 2 | Resize a pane displaying fence source. Keep the fence's colour spans on the page until its Markdown blocks change. The profile had attributed 44.5% of CPU to tokenising fences, predominantly lexer discovery. | 257 KiB diagram document, 18 alternating-width layouts: 69.8 → 12.4 ms. WASM divider resize: 730 → 184 ms in the single-round trace. | Prose open and edit remained the slowest browser interactions. In the 1 MiB parse profile, counting newlines in successively longer source prefixes accounted for 46.5% of CPU samples. |
| 3 | Open, edit or reload a large document. Index newline byte offsets on the Goldmark document and look up block and table positions in that index. | 1 MiB parse, 40 iterations: 43.9 → 9.9 ms, 16.3 → 16.5 MB/op. WASM open: 3,169 → 353 ms in the single-round trace. | Remaining costs are whole-document highlighting and statistics, full-pane reflow, bitmap fits at new widths, and PDF rasterisation. The renderer and exporters retain their existing quality settings. |

## Reproducing the measurements

Go 1.27.5, Apple M5 Pro, 64 GiB RAM, macOS 26.7.3, Chrome 158.0.8127.108. The desktop harness uses the pinned GoGPU renderer with the repository's glyph-page patch. The browser harness serves an isolated Git checkout through the Lens library server and drives the WASM workspace in Chrome. Both use the generated corpus. The browser driver requires Node 22+, Chrome, Git and an available local port 8081. Set `CHROME` to override its executable path. Set `PATH` to include the Lens app's PDF, raster and Word tools for export measurements.

```sh
export PATH="$HOME/Applications/Lens.app/Contents/MacOS:$PATH"
make fixtures
make bench
make profile BENCH='BenchmarkLens/parse/prose' BENCHTIME=40x
go tool pprof -top -cum build/perf/cpu.pprof
go tool pprof -top -alloc_space build/perf/heap.pprof
make perf-samples RUNS=5
LENS_PERF_CAPTURE=1 make perf-window perf-browser
```

`make perf-window` and `make perf-browser` print individual traces. `perf-samples` saves each run and prints percentiles. A capture run records images separately under `build/perf/checks`. Use capture-free runs for timing.

## Window results

Each row has five fresh-process observations of the same action in the same sequence. The p95 is the slowest of five by nearest rank. These are exploratory measurements. Browser wall time includes the library read when relevant and waits for two animation frames. Its frame column is the longest animation-frame interval observed around the action in each run. Native wall and frame columns both measure from the start of the action to the next update in a continuously rendering Metal window. Native opens include first document paint. The diagram worker can continue after that paint.

Layout and draw are root CPU phase times. Allocation totals are process-wide Go allocations during the action. Native RSS is the process lifetime high-water mark at that step. Browser RSS is the **largest sampled sum of Chrome renderer RSS at the action boundary** across five runs. A transient peak between samples is unknown. Neither figure isolates GPU memory.

The scenario starts in a 1200 × 800 window, scrolls the prose pane, zooms, resizes to 1080 × 760, switches to Raw and enters `i` then `x`. The reload delivers a changed disk revision at the watcher dispatch entry point, excluding filesystem debounce. The multi-tab action opens four additional documents with three panes visible, leaving seven Markdown tabs open. Browser Mermaid uses the existing fence-source fallback. Relative inline image links display alt text in the browser fixture. Standalone browser PNG/JPEG measurements appear below. Native inline images use the raster decoder. The standalone SVG decoder in the shared checkout is measured separately.

### Native baseline

| Action | Wall p50 | Wall p95 | Frame p50 | Frame p95 | Layout p50 | Draw p50 | Alloc MiB | Alloc count | Max RSS MiB |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| open-prose | 178.6 | 188.8 | 178.6 | 188.8 | 55.5 | 3.0 | 243.5 | 566,437 | 280 |
| scroll | 4.2 | 4.4 | 4.2 | 4.4 | 0.0 | 2.1 | 7.0 | 53,907 | 288 |
| zoom | 78.9 | 90.6 | 78.9 | 90.6 | 60.3 | 2.2 | 214.8 | 326,601 | 390 |
| resize | 71.3 | 71.9 | 71.3 | 71.9 | 45.8 | 1.3 | 223.0 | 300,428 | 435 |
| raw | 977.1 | 985.5 | 977.1 | 985.5 | 3.9 | 1.4 | 1120.0 | 12,450,409 | 452 |
| type | 989.8 | 1012.7 | 989.8 | 1012.7 | 0.1 | 0.4 | 1124.6 | 12,446,661 | 466 |
| open-diagrams | 49.3 | 50.7 | 49.3 | 50.7 | 12.5 | 1.1 | 98.6 | 354,774 | 473 |
| split-right | 92.7 | 96.9 | 92.7 | 96.9 | 53.1 | 15.1 | 250.0 | 358,926 | 503 |
| third-pane | 47.5 | 49.3 | 47.5 | 49.3 | 8.9 | 15.4 | 147.0 | 308,199 | 504 |
| pane-resize | 86.7 | 89.2 | 86.7 | 89.2 | 84.2 | 0.9 | 256.9 | 219,672 | 506 |
| reload | 71.6 | 75.0 | 71.6 | 75.0 | 38.5 | 1.0 | 241.9 | 471,987 | 506 |
| open-images | 111.3 | 113.8 | 111.3 | 113.8 | 95.5 | 1.0 | 60.8 | 190,024 | 524 |
| multi-tab | 136.1 | 137.4 | 136.1 | 137.4 | 94.0 | 1.4 | 93.8 | 414,013 | 553 |
| tab-switch | 49.5 | 51.3 | 49.5 | 51.3 | 11.9 | 1.2 | 113.3 | 379,339 | 553 |

### Native final

| Action | Wall p50 | Wall p95 | Frame p50 | Frame p95 | Layout p50 | Draw p50 | Alloc MiB | Alloc count | Max RSS MiB |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| open-prose | 111.4 | 117.9 | 111.4 | 117.9 | 55.9 | 3.0 | 244.0 | 566,508 | 282 |
| scroll | 4.4 | 5.8 | 4.4 | 5.8 | 0.0 | 2.1 | 7.0 | 53,909 | 290 |
| zoom | 82.8 | 85.4 | 82.8 | 85.4 | 61.5 | 2.4 | 214.7 | 326,600 | 392 |
| resize | 70.1 | 76.9 | 70.1 | 76.9 | 47.5 | 1.3 | 223.0 | 300,432 | 469 |
| raw | 50.6 | 52.5 | 50.6 | 52.5 | 4.1 | 1.5 | 70.4 | 485,666 | 472 |
| type | 50.8 | 57.7 | 50.8 | 57.7 | 0.1 | 0.4 | 75.5 | 482,771 | 479 |
| open-diagrams | 40.3 | 44.4 | 40.3 | 44.4 | 11.2 | 1.1 | 97.9 | 354,626 | 482 |
| split-right | 85.6 | 85.8 | 85.6 | 85.8 | 55.0 | 14.9 | 250.2 | 358,972 | 490 |
| third-pane | 41.5 | 42.9 | 41.5 | 42.9 | 10.3 | 15.4 | 147.3 | 308,233 | 490 |
| pane-resize | 88.9 | 89.6 | 88.9 | 89.6 | 86.2 | 1.0 | 256.9 | 219,671 | 491 |
| reload | 62.8 | 63.9 | 62.8 | 63.9 | 39.2 | 1.0 | 244.1 | 472,178 | 491 |
| open-images | 112.6 | 115.2 | 112.6 | 115.2 | 97.6 | 1.0 | 60.8 | 190,010 | 494 |
| multi-tab | 127.1 | 136.1 | 127.1 | 136.1 | 98.4 | 1.4 | 94.1 | 414,088 | 532 |
| tab-switch | 39.5 | 42.1 | 39.5 | 42.1 | 12.3 | 1.1 | 114.4 | 379,378 | 533 |

### Chrome WASM baseline

| Action | Wall p50 | Wall p95 | Frame p50 | Frame p95 | Layout p50 | Draw p50 | Alloc MiB | Alloc count | Max RSS MiB |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| open-prose | 3134.9 | 3585.8 | 3099.9 | 3549.8 | 190.7 | 9.8 | 175.0 | 273,984 | 973 |
| scroll | 29.3 | 34.6 | 16.7 | 16.7 | 0.0 | 7.4 | 0.1 | 10,625 | 975 |
| zoom | 220.8 | 225.2 | 199.9 | 216.7 | 174.3 | 6.6 | 170.7 | 123,558 | 1070 |
| resize | 187.1 | 236.2 | 166.7 | 216.7 | 163.6 | 2.7 | 183.5 | 116,512 | 1145 |
| raw | 6873.7 | 7121.3 | 6849.6 | 7099.7 | 13.9 | 5.0 | 1109.0 | 12,335,454 | 1239 |
| type | 8334.3 | 8692.5 | 8316.3 | 8666.4 | 0.5 | 2.6 | 1116.0 | 12,338,659 | 1256 |
| open-diagrams | 641.7 | 677.0 | 616.7 | 650.0 | 220.4 | 4.8 | 66.5 | 125,878 | 1260 |
| split-right | 1368.8 | 1410.4 | 1133.2 | 1150.0 | 669.9 | 255.4 | 248.7 | 297,850 | 1262 |
| third-pane | 1146.2 | 1155.0 | 866.6 | 933.3 | 455.2 | 239.8 | 190.3 | 245,869 | 1269 |
| pane-resize | 716.1 | 778.5 | 683.2 | 749.9 | 688.1 | 2.0 | 196.8 | 179,154 | 1285 |
| reload | 1150.2 | 1173.2 | 1116.7 | 1149.9 | 724.7 | 4.2 | 212.4 | 263,070 | 1286 |
| open-images | 59.9 | 66.5 | 33.3 | 33.4 | 0.8 | 4.7 | 0.5 | 8,815 | 1287 |
| multi-tab | 776.0 | 819.1 | 633.3 | 666.6 | 275.9 | 18.6 | 115.4 | 402,879 | 1297 |
| tab-switch | 659.9 | 701.3 | 633.4 | 683.4 | 251.0 | 5.1 | 86.9 | 153,255 | 1297 |

### Chrome WASM final

| Action | Wall p50 | Wall p95 | Frame p50 | Frame p95 | Layout p50 | Draw p50 | Alloc MiB | Alloc count | Max RSS MiB |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| open-prose | 353.0 | 368.4 | 316.7 | 333.3 | 204.5 | 10.0 | 175.5 | 274,026 | 972 |
| scroll | 28.0 | 37.0 | 16.7 | 16.7 | 0.0 | 7.5 | 0.1 | 10,625 | 973 |
| zoom | 189.3 | 195.8 | 166.8 | 183.3 | 177.1 | 4.9 | 170.7 | 123,555 | 1069 |
| resize | 236.6 | 241.0 | 216.7 | 216.7 | 203.6 | 3.0 | 183.5 | 116,515 | 1138 |
| raw | 172.8 | 174.0 | 150.0 | 150.1 | 13.8 | 4.9 | 61.4 | 375,547 | 1148 |
| type | 211.0 | 212.8 | 183.3 | 183.4 | 0.5 | 2.5 | 68.6 | 378,798 | 1201 |
| open-diagrams | 278.0 | 279.0 | 233.3 | 250.0 | 210.5 | 4.8 | 66.8 | 125,923 | 1203 |
| split-right | 416.2 | 424.7 | 366.6 | 366.7 | 304.4 | 51.0 | 248.9 | 295,989 | 1206 |
| third-pane | 393.7 | 399.8 | 300.0 | 316.6 | 259.8 | 60.9 | 190.5 | 244,650 | 1206 |
| pane-resize | 173.8 | 185.9 | 150.0 | 166.7 | 131.9 | 2.4 | 196.7 | 177,242 | 1216 |
| reload | 783.4 | 793.9 | 750.0 | 750.0 | 738.9 | 4.0 | 212.6 | 263,131 | 1219 |
| open-images | 61.1 | 61.5 | 33.3 | 33.4 | 0.8 | 4.6 | 0.5 | 8,813 | 1220 |
| multi-tab | 409.2 | 426.7 | 266.7 | 266.7 | 277.7 | 18.4 | 115.7 | 402,947 | 1229 |
| tab-switch | 292.5 | 309.4 | 266.6 | 283.3 | 251.2 | 5.1 | 87.1 | 153,301 | 1230 |

## Graphics, search and publishing

The component comparison uses the same fixtures and three operations per benchmark. The reference rebuild uses the pre-optimisation implementation and the final harness. Export timing includes compiler subprocess wall time. Go allocations exclude compiler and browser engine allocations. Small variations in unchanged components do not establish a regression or a gain.

| Component | Baseline ms/op | Final ms/op | Final MiB/op | Final allocations/op |
|---|---:|---:|---:|---:|
| Render one Mermaid bitmap | 4.10 | 4.39 | 3.31 | 11,633 |
| 12 diagrams, cold source and layout | 56.03 | 58.00 | 100.98 | 62,428 |
| 12 diagrams, cached bitmaps and same width | 7.56 | 8.49 | 42.40 | 34,373 |
| 12 diagrams, alternating widths | 27.94 | 28.82 | 77.93 | 39,029 |
| 12 diagrams, alternating image scales | 26.52 | 26.99 | 71.14 | 34,469 |
| Decode PNG | 15.38 | 16.05 | 15.21 | 778 |
| Decode JPEG | 11.29 | 11.53 | 5.72 | 35 |
| Decode SVG | 22.59 | 24.27 | 25.10 | 334 |
| Catmull–Rom resize | 32.01 | 32.48 | 36.78 | 8 |
| Decode PNG and fit 16 divider widths | 487.49 | 498.52 | 344.33 | 893 |
| Wrap 1,200-row table | 1.48 | 1.58 | 3.80 | 35,343 |
| Build lexical index | 17.64 | 13.04 | 30.76 | 264,975 |
| Rescan unchanged corpus | 0.07 | 0.05 | 0.01 | 88 |
| Search the index | 4.01 | 3.84 | 8.02 | 16 |
| Selected project template → PDF | 57.83 | 89.28 | 2.71 | 2,396 |
| PDF and rasterisation of all preview pages | 823.05 | 872.30 | 2.73 | 2,461 |
| Pandoc DOCX | 45.24 | 116.28 | 4.49 | 2,632 |
| Open exported PDF and rasterise review page 1 at 900 px | 74.78 | 79.55 | 1.35 | 7,071 |

- A 2400 × 1600 RGBA image contains 15,360,000 bytes. On the native Metal device, a direct write to a matching RGBA8 texture took 1.50 ms to submit and 1.57 ms through queue completion in a supplemental run. This excludes decode, rescale and allocation of the destination texture.
- In a standalone browser image pane, PNG took 298 ms and JPEG 297 ms from open through first pixel submission. The first Canvas2D pixel write submitted 15,360,000 bytes in 1.2 and 1.3 ms respectively. Browser GPU completion was unavailable. The browser library serves the tracked PNG and JPEG fixtures. Its standalone image endpoint excludes SVG.
- The native inline cache retained all 16 fitted sizes after 16 distinct divider widths, totalling 7,076,740 bytes beyond the decoded source. The fit map has no per-image eviction policy. Native RSS reached 533 MiB across the final tab scenario. The maximum observed browser renderer RSS across final action boundaries was 1,230 MiB.
- The project-template benchmark reads the generated `lens.toml`, compiles `templates/survey.typ` with the assay body, and rasterises the resulting PDF for preview. DOCX uses the report exporter and Pandoc. The browser trace separately requests both exports from the saved Git-backed report and checks the response signatures.
  - Browser PDF response: 67.7 ms median, 171.2 ms p95, 32,617 bytes.
  - Browser DOCX response: 54.8 ms median, 430.1 ms p95, 11,987 bytes.

## Verification and budgets

| Check | Observed result |
|---|---|
| `prose.md`, Raw, enter Edit and type `x` | Native pane recording and Chromium screenshot show `x## Observation 1` with the caret immediately after `x`. The following paragraph wraps inside the pane. |
| `diagrams.md`, Split Right at 125% text zoom | Both native panes show the same three-node graph with legible labels. Browser panes show the same Mermaid fence source. Both platforms retain the heading and wrap the prose within each pane. |
| `images.md`, open in a third pane | Native shows the coloured survey image below its heading. Browser shows the existing inline alt text. Opening `survey.png` separately shows the image and the 2400 × 1600 footer. |
| Reference comparison | SHA-256 matched before and after for all three native pane PNGs and all three corresponding Chromium screenshots. Native images use the live widget tree and the native scene recorder, with the GPU flushed before reading pixels. A macOS window-server screenshot is pending. System capture and the native UI automation service were unavailable. |
| Saving, reopening and synchronisation | `TestPandocDirectoryRawSaveReopen`, `TestPaneMenuSaveAndRestore`, `TestSwitchToFormattedRendersUnsavedTextAndPreservesPassage` and `TestSplitPanesBothGetTheChange` passed. The save checks use temporary files. |
| Build and suite | `make binary wasm`, focused Makefile tests and `make test` passed with pinned modules. |

The existing 100 ms native Split Right target passed at 85.8 ms p95. The owner-approved wall-time p95 budgets for desktop and WASM on this M5 Pro are 33 ms for scroll and type, 100 ms for split, zoom, resize and tab switch, 250 ms for open, reload and the multi-tab batch, and 2 s for publication with preview. The five samples establish a baseline and make large misses visible. A larger run is needed for a stable tail estimate near a budget.

| Follow-up | Design decision and measured reason |
|---|---|
| lens-89e.1 | Incremental syntax highlighting and statistics. Native typing p95 is 57.7 ms and browser typing p95 is 212.8 ms. |
| lens-89e.2 | Incremental pane layout and source-row sharing. Browser split p95 is 424.7 ms, with 304 ms median root layout. Browser reload p95 is 793.9 ms. |
| lens-89e.3 | Byte-bounded image fits and GPU residency across documents. Sixteen widths retain sixteen bitmaps. Distinguish recoverable cache memory from allocations held by the driver after tabs close. |
| lens-89e.4 | Complete the native window-server visual check. The live native pane recordings and Chromium screenshots already match their reference renders. |

## Desktop Search Index Memory (`lens-8sb`, `lens-8sb.1`, `d4e2ee0`)

- Holding the term dictionary and posting lists in Go memory accounted for ~549 MB after GC on the profiled library, and every single-note save rebuilt all posting lists.
- Moving desktop search and backlinks to one per-project SQLite FTS5 file under `os.UserCacheDir()/pairti-lense/index/` (`modernc.org/sqlite v1.64.0`, WAL, bounded `cache_size`) settled the index process at **94 MB physical footprint**, avoided rereading unchanged notes across restarts (`mtime` + size check), and reduced saves to single-row updates. Browser builds remain on the in-memory index. See [[Library and Projects]].
