# Draft release note

Draft for the next Lens release. Written 2026-12-16. Nothing here is a tagged build.

The search index below is in this tree. The text-drawing pin is `github.com/Pairti-Pty-Ltd/gg` `cf06c61` (`perf/parse-layout-tables-once`, [gogpu/gg#581](https://github.com/gogpu/gg/pull/581)). That pull request is not merged upstream. `cf06c61` compares an OpenType extension offset as `uint32` before slicing.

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

The footprint falls from the 154 MB peak to 94 MB after an ordinary garbage collection, with every project still open. `debug.FreeOSMemory` is not called. This process is the index alone. It does not include the GPU renderer, so it is not a measurement of the windowed app.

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
