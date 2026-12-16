# Changelog

All notable changes to Lens. Each version links to its GitHub compare view.

## 0.4.8

- Search now keeps its index on disk, in SQLite, so a large library uses much less memory. There is one file per project in the application cache folder (`~/Library/Caches/pairti-lense/index/` on macOS), and nothing is written inside a project. The driver is `modernc.org/sqlite`, so the build still needs no cgo. If a cache file can't be opened, Lens falls back to the in-memory index. The browser build keeps the in-memory index.
- The Search field can be cleared again after you open a picture or a PDF from the filtered tree.
- Window drawing now uses one sample, and cached diagram rasters are kept only up to 4096 pixels wide and 4800 pixels tall, which saves memory.
- Reports now open from a **Reports** folder at the top of each project in the file tree. Each report has its own row, and **New report** sits at the foot of the folder and on the project's right-click menu. Right-click a report to rename, delete or export it. The side pane is now Files and History, on the desktop and in the browser workspace, and the Reports tab is gone.
- Choosing a report opens it as a read-only tab that shows the report's notes joined in order, with the contents panel built from their headings. While that tab is active, the organiser sits between the file tree and the reading and lists the report's notes by file name. Choosing another tab hides the organiser, and the report tab brings it back.
- In the organiser, drag a note from the file tree onto a row to insert it at the blue line, or drop it below the last row to add it at the end. A note can come from any project in the library, and the same note is not added twice. Drag a row to reorder it, and remove a note with its remove cross. Rows no longer show up and down arrows; Up and Down stay on the right-click menu. The reading and contents follow each change, and the order is saved to the project's `.pairti-reports.json`.
- A listed file that is missing stays in the organiser, marked missing, and shows as a "Missing" line in the reading until you remove it. PDF and Word export, and the PDF preview, follow the saved order.
- In the browser workspace, the library shows one Reports folder under Library, and changes to a report are saved through `lens-library`.
- Report tabs are not restored when Lens reopens; open a report again from its Reports folder.

![The Harbour survey report open from the Reports folder in the browser workspace. The organiser lists its four notes by file name, the long name cut near the column width, beside the joined reading and its table of contents.](docs/images/report-builder-organiser.png)

![field-safety.md being dragged from team-handbook onto the organiser. A blue line between 02-methods.md and 03-findings.md marks where it will go.](docs/images/report-builder-drag.png)

![The field-safety.md row being dragged above 01-overview.md. The blue line sits above the first row, and the contents already list Field safety third after the first drop.](docs/images/report-builder-reorder.png)

- gg is pinned to Pairti's fork at `cf06c61`, which parses OpenType layout tables once and fixes the two issues raised in the review of [gogpu/gg#581](https://github.com/gogpu/gg/pull/581). gogpu moves to v0.56.3, gpucontext to v0.32.3, wgpu to v0.35.11, and ui to the v0.1.58 commit that accepts `gpucontext.KeyEvent`.
- CI now builds Lens on macOS, Linux and Windows, tests it on macOS and Linux, and runs the shared packages under js/wasm.
- Lens has a new website at [lens.pairti.com.au](https://lens.pairti.com.au/).

### Measured

Measured on macOS on the open library of 19,266 Markdown files, 16 December 2026. Each figure is its own process, and size is the physical footprint that Activity Monitor reports as Memory.

| | In-memory index | Disk index |
|---|---:|---:|
| First sync | 8.7 s | 52.6 s |
| Search "assay coverage" | 3 ms | 28 ms |
| Physical footprint after GC | 1304 MB | 94 MB |
| Footprint peak | 1304 MB | 154 MB |
| Cache files | — | 354 MB |

- Memory falls a long way: the index process settles at 94 MB, against 1304 MB with the in-memory index.
- The trade-off is speed on the first build and on each search. The first sync takes 52.6 s, against 8.7 s. A search takes 28 ms, against 3 ms, which is still well under a tenth of a second.
- After the first sync, opening the same cache and syncing again took 1.4 s and reread 1 of 19,266 files. Search then took 10 ms.
- In the installed app, during the first index build, the largest project's write-ahead log grew from 16 MB to 30 MB.

### Engineering detail

The text-drawing pin is `github.com/Pairti-Pty-Ltd/gg` `cf06c61` (`perf/parse-layout-tables-once`, [gogpu/gg#581](https://github.com/gogpu/gg/pull/581)). That pull request is not merged upstream. `cf06c61` compares an OpenType extension offset as `uint32` before slicing.

#### Search

Desktop search keeps one SQLite file per open project under the application cache (`~/Library/Caches/pairti-lense/index/<sha256 of the project root>.sqlite` on macOS). Nothing is written inside a project. Closing a project closes the database and leaves the file. The browser build and `lens-library` still search in memory.

A note whose modification time and size are unchanged is not read again. Saving one note rewrites that note’s row. A missing, unreadable, or wrong-schema file for one project is rebuilt from that project’s Markdown and does not replace another project’s file. The palette still returns at most eight hits: the note title, one shortened path, and one snippet read from the file. The mentions rail reads the same cache file.

Postings are integers. Each path is stored once, each word is stored once, and a posting is a word id, a document id, a count, and the note’s weight, clustered by word. Ranking is the same BM25 weights as the memory index (k1 1.2, b 0.75). The driver is `modernc.org/sqlite` v1.64.0. `mattn/go-sqlite3` is not used. `CGO_ENABLED=0`.

Measured on the open library, 19,266 Markdown files, 16 December 2026. Each figure is its own process. Size is `footprint` physical footprint, which is the figure Activity Monitor reports as Memory. RSS is higher and is not the size.

| | In-memory index | Disk index |
|---|---:|---:|
| First sync | 8.7 s | 52.6 s |
| Search “assay coverage” | 3 ms | 28 ms |
| Search again | 4 ms | 19 ms |
| Common word “project” | 4 ms | 15 ms |
| Heap still live after GC | 617 MB allocated, 745 MB in use | 4 MB in use |
| Physical footprint after GC | 1304 MB | 94 MB |
| Footprint peak | 1304 MB | 154 MB |
| Max RSS | 1310 MB | 173 MB |
| Cache files | — | 354 MB |

After that first sync, opening the same cache and syncing again took 1.4 s and reread 1 of 19,266 files. Search then took 10 ms.

An earlier disk layout stored the full path on every posting. The same library produced 2.4 GB of cache files, and search took about 600 ms. The largest project file in that layout was 1.7 GB. It is 226 MB with integer postings.

The footprint falls from the 154 MB peak to 94 MB after an ordinary garbage collection, with every project still open. `debug.FreeOSMemory` is not called. That process is the index alone.

The installed app uses the same cache. `~/Applications/Lens.app` (pid 63838, started 11:36 on 16 December 2026) had 14 SQLite files open under `~/Library/Caches/pairti-lense/index/`, written at 11:37–11:38. Three and a half minutes later the largest project’s write-ahead log was still growing, from 16 MB to 30 MB, and the cache directory was 305 MB. The app’s physical footprint was 911 MB, with a peak of 2.0 GB. About 166 MB of that was `IOSurface`, the window. The rest of the spike is the first index. RSS was about 796 MB.

After that index had finished, the same window sat near 1,239 MB. The posting lists were not in the heap. The Go heap was 436 MB. The window kept three 3920×3656 frames, 166 MB. Another 520 MB was the 4× multisample color buffer and the 4× depth/stencil buffer, one full-window set. gg already had `SetAcceleratorMaxSampleCount`. Desktop startup now calls it with 1 before `app.New`. Text, rounded controls, and scrolling do not use that buffer. Strokes and non-convex paths, such as diagram outlines, lose that smoothing. At one sample the unmapped graphics memory fell to 8 MB. The three window frames stayed.

A large Mermaid diagram then took the heap from that range to 1,184 MB, and the footprint to 1,561 MB. The page fitted the picture to the column and at most 2400 pixels tall, and kept the full raster as well. Image scale stops at 200%, so the cache now keeps a source only up to a 4096-pixel edge and 4800 pixels tall. The fitted copy is separate. Ordinary pictures already had the 4096 edge and a 64 MB budget.

Relaunched at 12:46 without that diagram (pid 79369), the app was 353 MB physical footprint and 274 MB RSS. The Go heap was 119 MB. Unmapped graphics stayed at 8 MB. The window held two frames, 111 MB, and the GPU driver held 78 MB. The cache was unchanged: 19,267 notes and no write-ahead log. The in-memory index process, with no window, was 1,304 MB.

That same process then opened the diagram again. It had started before the raster cap was on disk, so it still built the full image. The footprint peaked at 1,665 MB and settled at 724 MB. Dirty heap was 330 MB, with another 616 MB reclaimable, and RSS was 1,131 MB. A third window frame came back, 166 MB. Text, scrolling, and the diagram still looked right at one sample. The next launch is the one that keeps the stored raster to the 4096 by 4800 cap, about 75 MB.

#### Text drawing (lens-89e.6)

Shaping no longer reparses OpenType GPOS/GSUB Coverage and ClassDef on every `Shape`. Those tables are parsed once when the font cache is built (`otLookup.ready`).

Warm `Shape("A")` on Inter Regular was 38 allocations and 12,224 bytes. SFNS was 82 allocations and 20,928 bytes. Both drop to 12 allocations and 352 bytes. Go Regular has no class kerning and stayed at 5 allocations and 204 bytes. Glyph ids and advances matched gg v0.52.9 for Inter, Inter Bold, SFNS, Noto Serif, and Go Regular. A second `Shape` of the same string does not re-enter `parseClassDefFormat2` or `parseCoverageFormat2`.

The long-line cost that remains is the glyph list, about 11 KB either way. This change is not in a released gg tag. It reaches Lens only through the replace above.

Review on pull request 581 asked for two fixes. Both are in `cf06c61`:

- `GlyphMaskBatch` is 136 bytes. Loops index the slice instead of copying the value (`rangeValCopy`).
- Merging a multi-face glyph run keeps atlas page changes. A fallback glyph on page 1 is no longer sampled from page 0. `TestMultiFaceLayoutRecordsAtlasPageSpan` expects `pageChanges [{quadIndex:1, page:1}]` for two-face “AB”.

Stencil-then-cover buffers grow and are rewritten in place (`f6c63e3`), also in the pin. Recreating those buffers every frame was where a paint’s GPU flush was spending its time.

The same pin moves wgpu to v0.35.11 and gpucontext to v0.32.3. The menu bridge forwards `gpucontext.KeyEvent`.

`cf06c61` also adds tests for rejected GPOS/GSUB tables, a glyph run that changes atlas page, and the draw split that follows. `51c83b6` changes how those fixtures are allocated, so that `makezero` and `prealloc` accept them. On a 32-bit target, `int(extOffset)` wraps negative when the offset is at least 2^31 and the slice panics. On amd64 and arm64 the old comparison already rejected that offset. Upstream CI for the fork still waits on a maintainer to approve the workflow.

#### Sidebar search

Opening a picture or a PDF from the filtered tree left the query in Search and sent the next keys to that pane. Backspace could not clear the query. A picture (PNG, JPEG, GIF, WebP, or SVG) no longer takes keys. A PDF takes Page Up, Page Down, and Escape only while that review has the keyboard. Opening the file still leaves the query in place. A Markdown note already returned the keyboard to Search on a click in the field.

## 0.4.7

### Performance

- The search index no longer keeps a second copy of every note. On macOS, the memory that survived garbage collection fell from 1.03 GB to 549 MB.
- On a synthetic library on Linux, settled memory was 510 MB, against 826 MB before.
- A watch event rereads only the file that changed, and full walks are paced so they stay near a quarter of a core.

### Linux

Lens now builds and runs on Linux. This is a source build; the signed app and Homebrew cask are still macOS only.

- `make` works on Linux with no extra settings. The Makefile adds the macOS-only `nofakecgo` build tag only on macOS.
- Text renders cleanly under Mesa software rendering (llvmpipe). Lens picks aliased text mode on Linux unless `GOGPU_TEXT_MODE` is already set.
- The shell font falls back to DejaVu Sans Mono or Liberation Mono when the macOS fonts aren't there.
- Tested on Linux amd64 under Xvfb: `gofmt`, `go vet`, `make test`, `make binary` and `make wasm` pass. Lens picks up outside edits and new files, and opens SVGs in the image pane.

### Images

- SVG files open in the image pane.

[Full changelog](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.4.6...v0.4.7)

## Earlier versions

- [0.4.6](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.4.5...v0.4.6)
- [0.4.5](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.4.4...v0.4.5)
- [0.4.4](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.4.3...v0.4.4)
- [0.4.3](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.4.2...v0.4.3)
- [0.4.2](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.4.1...v0.4.2)
- [0.4.1](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.4.0...v0.4.1)
- [0.4.0](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.3.0...v0.4.0)
- [0.3.0](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.2.2...v0.3.0)
- [0.2.2](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.2.1...v0.2.2)
- [0.2.1](https://github.com/Pairti-Pty-Ltd/lens/compare/v0.2.0...v0.2.1)
- [0.2.0](https://github.com/Pairti-Pty-Ltd/lens/releases/tag/v0.2.0)
