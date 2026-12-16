# Draft release note

Draft for the next Lens release. Written 2026-12-16. Nothing here is a tagged build.

The search index below is in this tree. The text-drawing pin is `github.com/Pairti-Pty-Ltd/gg` `cf06c61` (`perf/parse-layout-tables-once`, [gogpu/gg#581](https://github.com/gogpu/gg/pull/581)). That pull request is not merged upstream. `cf06c61` compares an OpenType extension offset as `uint32` before slicing.

## Reports

A report is read as one document. Each project that has reports shows a **Reports** folder at the top of that project in the file tree, with its own icon, and each report has a report icon. Choosing a report opens it as a read-only tab. The centre is the report's notes joined in order, in the formatted reading, and the contents panel is built from the joined headings. **New report** is on the project's right-click menu and at the foot of the Reports folder. Right-click a report to rename, delete, or export it.

While the report tab is the active tab, the organiser sits between the file tree and the reading. It lists the report's notes by file name only, cut near the column width, with a drag grip and a remove cross on each row. It does not repeat headings or text. Drag a note from the file tree onto the organiser to insert it at the blue line; a drop below the last row appends it. The same note is not added twice. Drag a row to reorder it. The reading and contents follow, and the order is saved to the project's `.pairti-reports.json`. Up and Down remain on the right-click menu. The name at the top of the organiser switches to the project's other reports. Another tab hides the organiser, and the report tab brings it back.

A note may come from another project in the library. It is stored as that project's root and the path within it. Notes in the owning project stay relative paths, so an existing `.pairti-reports.json` loads and saves unchanged. A listed file that is missing stays in the organiser, marked missing, and shows as a "Missing" line in the reading until it is removed. PDF and Word export, and the PDF preview, follow the saved order.

The side pane is Files and History, on the desktop and in the browser workspace. The Reports tab and its project menu are gone; the Reports menu in the menu bar follows the open report or the focused note's project. Report tabs are not restored with the session. In the browser workspace the library root owns the reports, so the tree shows one Reports folder under Library, and the organiser saves through `lens-library`.

![The Harbour survey report open from the Reports folder in the browser workspace. The organiser lists its four notes by file name, the long name cut near the column width, beside the joined reading and its table of contents.](../docs/images/report-builder-organiser.png)

![field-safety.md being dragged from team-handbook onto the organiser. A blue line between 02-methods.md and 03-findings.md marks where it will go.](../docs/images/report-builder-drag.png)

![The field-safety.md row being dragged above 01-overview.md. The blue line sits above the first row, and the contents already list Field safety third after the first drop.](../docs/images/report-builder-reorder.png)

The pictures are from the browser build on the written fixture from `scripts/website-fixture.sh`, recorded with `scripts/website-report-capture.sh`.

## Search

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

## Text drawing (lens-89e.6)

Shaping no longer reparses OpenType GPOS/GSUB Coverage and ClassDef on every `Shape`. Those tables are parsed once when the font cache is built (`otLookup.ready`).

Warm `Shape("A")` on Inter Regular was 38 allocations and 12,224 bytes. SFNS was 82 allocations and 20,928 bytes. Both drop to 12 allocations and 352 bytes. Go Regular has no class kerning and stayed at 5 allocations and 204 bytes. Glyph ids and advances matched gg v0.52.9 for Inter, Inter Bold, SFNS, Noto Serif, and Go Regular. A second `Shape` of the same string does not re-enter `parseClassDefFormat2` or `parseCoverageFormat2`.

The long-line cost that remains is the glyph list, about 11 KB either way. This change is not in a released gg tag. It reaches Lens only through the replace above.

Review on pull request 581 asked for two fixes. Both are in `cf06c61`:

- `GlyphMaskBatch` is 136 bytes. Loops index the slice instead of copying the value (`rangeValCopy`).
- Merging a multi-face glyph run keeps atlas page changes. A fallback glyph on page 1 is no longer sampled from page 0. `TestMultiFaceLayoutRecordsAtlasPageSpan` expects `pageChanges [{quadIndex:1, page:1}]` for two-face “AB”.

Stencil-then-cover buffers grow and are rewritten in place (`f6c63e3`), also in the pin. Recreating those buffers every frame was where a paint’s GPU flush was spending its time.

The same pin moves wgpu to v0.35.11 and gpucontext to v0.32.3. The menu bridge forwards `gpucontext.KeyEvent`.

`cf06c61` also adds tests for rejected GPOS/GSUB tables, a glyph run that changes atlas page, and the draw split that follows. `51c83b6` changes how those fixtures are allocated, so that `makezero` and `prealloc` accept them. On a 32-bit target, `int(extOffset)` wraps negative when the offset is at least 2^31 and the slice panics. On amd64 and arm64 the old comparison already rejected that offset. Upstream CI for the fork still waits on a maintainer to approve the workflow.

## Sidebar search

Opening a picture or a PDF from the filtered tree left the query in Search and sent the next keys to that pane. Backspace could not clear the query. A picture (PNG, JPEG, GIF, WebP, or SVG) no longer takes keys. A PDF takes Page Up, Page Down, and Escape only while that review has the keyboard. Opening the file still leaves the query in place. A Markdown note already returned the keyboard to Search on a click in the field.
