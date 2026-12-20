
## [2026-11-27T23:52:55.076474+00:00] scan
Changed: concept.md, export-plan.md, viewer-plan.md

## [2026-11-28T10:55:00+11:00] maintain
Synced wiki pages with updated `doc/concept.md`, `doc/export-plan.md`, `doc/viewer-plan.md`, and `doc/editor-keymap.md`; removed stale references to deleted `doc/build-0.md`, `doc/build-1.md`, `doc/todo.md`, and `wiki/topics/build-roadmap.md`.
Updated: `wiki/overview.md`, `wiki/index.md`, `wiki/entities/pairti-lens.md`, `wiki/entities/gogpu.md`, `wiki/entities/typst.md`, `wiki/entities/lens-toml.md`, `wiki/entities/library-and-projects.md`, `wiki/entities/goldmark-and-markdown.md`, `wiki/entities/lens-editor.md`, `wiki/entities/embedded-shell.md`, `wiki/topics/single-compile-rendering.md`, `wiki/topics/viewer-verification-plan.md`, `wiki/topics/editor-keymap-and-modes.md`, `wiki/topics/ui-layout-and-surfaces.md`, `wiki/topics/browser-wasm-editor.md`, `wiki/topics/report-brand-packs.md`.

## [2026-11-27T23:58:12.512915+00:00] scan
Changed: concept.md, viewer-plan.md


## [2026-11-28T10:59:00+11:00] maintain
Synced wiki with updated `doc/concept.md` and `doc/viewer-plan.md` (local desktop MCP agent `document`/`apply_edit` flow, external disk-write reload/reconciliation, and 13-surface viewer verification matrix).
Created: `wiki/entities/local-agent-mcp.md`.
Updated: `wiki/overview.md`, `wiki/index.md`, `wiki/entities/lens-editor.md`, `wiki/topics/viewer-verification-plan.md`.


## [2026-11-28T11:01:00+11:00] learn
Reviewed 3 closed beads (`lens-19f`, `lens-3h3`, `lens-zub`).
- Wiki-worthy: `lens-19f` (Spotlight/LaunchServices duplicate bundle pitfall), `lens-3h3` (macOS launch-to-first-frame benchmarks and per-directory Git ignore batching).
- Skipped: `lens-zub` (documentation consolidation with no recorded notes/design insights).
- Git evidence used: commits `864be61` (`internal/doc/list.go`) and `6a9e838` (`Makefile`).
- Created: `wiki/topics/macos-startup-performance.md`.
- Updated: `wiki/topics/macos-native-integration.md`, `wiki/entities/library-and-projects.md`, `wiki/index.md`.


## [2026-11-28T16:02:00+11:00] learn
Reviewed 1 closed bead (`lens-idf`).
- Wiki-worthy: `lens-idf` (custom Goldmark parsers for single-column Pandoc grid cells and `[...]{.mark}` spans, preserving document-relative source positions and Formatted-view highlight/wrap behavior).
- Git evidence used: commit `345e4d1` (`internal/doc/doc.go`, `internal/doc/render.go`, `internal/ui/page.go`, `internal/ui/table.go`).
- Updated: `wiki/entities/goldmark-and-markdown.md`.


## [2026-11-28T16:32:00+11:00] learn
Reviewed 2 closed beads (`lens-ckd`, `lens-ry4`).
- Wiki-worthy: `lens-ckd` (continuous multi-paragraph blockquote panels keyed by `Block.QuoteLine`, plus `quotePad` parity in `pointSource`/`moveScreen`), `lens-ry4` (source-whitespace `word`/`gap` wrapping across inline span boundaries replacing `tightPunct`/`stuckTo`, and unified `pieceWidth` advance measurement between layout and `Draw`).
- Git evidence used: commit `e366827` (`internal/doc/doc.go`, `internal/doc/render.go`, `internal/ui/page.go`, `internal/ui/raw.go`).
- Updated: `wiki/entities/goldmark-and-markdown.md`, `wiki/topics/ui-layout-and-surfaces.md`.


## [2026-11-28T17:02:00+11:00] learn
Reviewed 1 closed bead (`lens-4m9`).
- Wiki-worthy: `lens-4m9` (multi-column Pandoc grid table parsing via `uniseg` display-width column slicing in `gridFields`, `Block.GridRows`, newline-splitting in `wrapTableRuns`, and `r.Line == 0` guards in `layoutTable`/`figureRow`).
- Git evidence used: commit `240b8ff` (`internal/doc/doc.go`, `internal/doc/render.go`, `internal/ui/page.go`, `internal/ui/table.go`).
- Updated: `wiki/entities/goldmark-and-markdown.md`.


## [2026-11-28T17:32:00+11:00] learn
Reviewed 4 closed beads (`lens-1w8.1`, `lens-1w8`, `lens-7hm`, `lens-fmm`).
- Wiki-worthy: `lens-1w8` (bundling SHA-verified Typst/Pandoc/Poppler tools in `Lens.app`, `lipo`/`otool`/`codesign` checks, `locateTool` bundle-relative resolution, and Mach-O `__LINKEDIT` EOF truncation for `unpins/poppler-utils`), `lens-1w8.1` (separating headless arm64 and hosted Intel build/sign verification from native Finder clean-Mac verification), `lens-7hm` (`page.UseBuffer(s.buf)` in `shell.publish` so Formatted-to-Raw switches after external reloads keep the accepted buffer), `lens-fmm` (snapshot-before-dialog/redraw design for capturing intermittent text-rendering failures with `internal/ui/page.go` layout rows).
- Git evidence used: commits `5dc4564` (`Makefile`, `internal/report/bundle.go`, `internal/report/compile.go`) and `0f999f2` (`cmd/pairti-lense/main.go`).
- Updated: `wiki/topics/macos-native-integration.md`, `wiki/topics/single-compile-rendering.md`, `wiki/entities/lens-editor.md`, `wiki/topics/ui-layout-and-surfaces.md`.


## [2026-11-28T18:03:00+11:00] learn
Reviewed 2 closed beads (`lens-bx6`, `lens-7vo`).
- Wiki-worthy: `lens-bx6` (Typst `#highlight[...]` span rendering, table `CellSpans` and `grid` block inline rendering in `internal/report/body.go`, and scoped `<w:highlight w:val="yellow" />` + `HYPERLINK` field rebuilding in `internal/report/brand/docx.lua`), `lens-7vo` (polling-based `internal/watch/watch.go` open-file/tree reconciliation, per-tab `openDoc.pending`/`missing` state across startup/splits/focus switches, pre-save disk check in `saveDoc`, and macOS `unix.Clonefile` + `unix.RenamexNp(RENAME_SWAP)` displaced-inode verification in `internal/edit/replace_darwin.go`).
- Git evidence used: commits `835a25f` (`internal/report/body.go`, `internal/report/brand/docx.lua`) and `e4d5e19` (`internal/watch/watch.go`, `cmd/pairti-lense/startup_native.go`, `cmd/pairti-lense/main.go`, `cmd/pairti-lense/main_docs.go`, `internal/edit/file.go`, `internal/edit/replace_darwin.go`).
- Updated: `wiki/topics/single-compile-rendering.md`, `wiki/topics/report-brand-packs.md`, `wiki/entities/lens-editor.md`.


## [2026-11-29T13:29:00+11:00] learn
Reviewed 1 closed bead (`lens-4ed`).
- Wiki-worthy: `lens-4ed` (desktop GoGPU shaped-glyph advance vs `MeasureStyledText` rounding drift; `Page.Draw` in `internal/ui/page.go` now uses `widget.TextCaretPositioner.CaretOffsets` final offset for `"Inter"`/`""` faces, verified via desktop scene-replay rendering in `internal/ui/page_test.go`).
- Git evidence used: commit `781b892` (`internal/ui/page.go`, `internal/ui/page_test.go`).
- Updated: `wiki/topics/ui-layout-and-surfaces.md`.


## [2026-12-01T14:48:00+11:00] learn
Reviewed 1 closed bead (`lens-bwn`).
- Wiki-worthy: `lens-bwn` (tag-triggered native Intel/arm64 macOS release workflow in `.github/workflows/release-macos.yml`, ephemeral-keychain Developer ID signing/notarization/stapling in `release/sign-macos.sh`, atomic draft-then-publish GitHub Releases, post-publish checksum-verified Homebrew cask updates with downgrade guard, and Developer ID vs App Store/TestFlight credential gap).
- Git evidence used: commits `0a41a8e` and `cb06eee` (`README.md`), plus `.github/workflows/release-macos.yml`, `release/sign-macos.sh`, `release/pairti-lens.rb.in`, and `release/README.md`.
- Updated: `wiki/topics/macos-native-integration.md`.


## [2026-12-01T15:58:00+11:00] learn
Reviewed 5 closed beads (`lens-pxl.1`, `lens-pxl.2`, `lens-pxl.3`, `lens-pxl.4`, `lens-pxl.5`).
- Wiki-worthy: `lens-pxl.1` (hiding absent project folders in `shell.items()` while retaining `library.json` order, plus `Watch.Tree`/`scanTree` `newRoots` seeding in `internal/watch/watch.go` so immediately vanished roots still reconcile), `lens-pxl.3` (native GoGPU held-left `event.MouseMove` with `Buttons.IsLeftPressed()` vs `event.MouseDrag` handling in `internal/ui/editor.go` and `internal/ui/page.go` for Raw/Formatted drag selection and MCP `document` parity).
- Skipped: `lens-pxl.2` (verification task for `lens-pxl.1` with no new architectural findings), `lens-pxl.4` and `lens-pxl.5` (screenshot-only descriptions with no recorded notes/design or commits).
- Git evidence used: commits `349e92f` (`cmd/pairti-lense/main.go`, `internal/watch/watch.go`) and `ca00182` (`internal/ui/editor.go`, `internal/ui/page.go`).
- Updated: `wiki/entities/library-and-projects.md`, `wiki/entities/gogpu.md`, `wiki/topics/ui-layout-and-surfaces.md`.



## [2026-12-02T10:33:00+11:00] learn
Reviewed 1 closed bead (`lens-pxl.6`) and found nothing worth preserving.
- Skipped: `lens-pxl.6` (brief bug report with screenshot attachment only; no recorded notes, design, or related commits).
- Git evidence used: none (no matching commits found).


## [2026-12-02T11:03:00+11:00] learn
Reviewed 1 closed bead (`lens-pxl.7`) and found nothing worth preserving.
- Skipped: `lens-pxl.7` (brief UI feature request for an image scale control with screenshot attachment only; no recorded notes, design, or related commits).
- Git evidence used: none (no matching commits found).



## [2026-12-02T11:34:00+11:00] learn
Reviewed 1 closed bead (`lens-i3r`).
- Wiki-worthy: `lens-i3r` (replacing 200ms/750ms idle polling measured at ~87% CPU with `github.com/ironpark/fswatch` `v0.4.2` in `internal/watch/watch.go` using `docWatcher`, `treeWatcher`, and `missingWatcher`; subscribe-before-reconcile ordering, scoped `s.cache` invalidation, dropped-event `Rescan` recovery, and macOS `NSWorkspaceDidWakeNotification` wake reconciliation via `goffi` in `cmd/pairti-lense/main_wake_darwin.go`).
- Git evidence used: working-tree diffs for `internal/watch/watch.go`, `internal/watch/watch_js.go`, `cmd/pairti-lense/main_wake_darwin.go`, `cmd/pairti-lense/startup_native.go`, `cmd/pairti-lense/main.go`, and `go.mod` (no committed `lens-i3r` commit yet).
- Updated: `wiki/entities/lens-editor.md`, `wiki/entities/library-and-projects.md`, `wiki/topics/macos-native-integration.md`.



## [2026-12-02T12:04:00+11:00] learn
Reviewed 1 closed bead (`lens-pxl.8`).
- Wiki-worthy: `lens-pxl.8` (startup ordering gotcha: restoring `s.expanded` from `s.boot.Expanded` must happen in `shell.initWidgets()` *after* `s.restoreDocs(s.boot)` because reopening tabs reveals ancestor folders; plus calling `s.saveSession()` on the collapse branch of `shell.toggle`).
- Git evidence used: commit `9a9ae57` on branch `lens-pxl-8-session` (`cmd/pairti-lense/main.go`, `cmd/pairti-lense/startup_native.go`, `cmd/pairti-lense/main_boot_test.go`).
- Updated: `wiki/entities/library-and-projects.md`.



## [2026-12-02T17:30:00+11:00] learn
Reviewed 1 closed bead (`lens-ael`).
- Wiki-worthy: `lens-ael` (context-aware per-table PDF portrait/landscape selection in `internal/report/tables.typ` and `internal/report/body.go` using Typst `context`/`measure`, pre-`context` metadata anchor to prevent layout oscillation, word-preserving `min`/`ideal` width measurement, row-boundary replay ranking overflow > splits > page count with transition cost > unused space with portrait tie-break, consecutive landscape table batching, plus `pdftoppm -progress` stdout parsing in `internal/report/compile.go` to avoid stale-page globs on shorter recompiles).
- Git evidence used: working-tree diffs for `internal/report/body.go`, `internal/report/compile.go`, and untracked `internal/report/tables.typ` (no committed `lens-ael` commit yet).
- Updated: `wiki/topics/single-compile-rendering.md`, `wiki/entities/typst.md`.



## [2026-12-03T12:04:00+11:00] learn
Reviewed 1 closed bead (`lens-y89`) and found nothing worth preserving.
- Skipped: `lens-y89` (verification task for `TestRawWrapFitsDesktopScene` after integration; no recorded notes, design, or matching commits).
- Git evidence used: none (no matching commits found).

## [2026-12-03T01:25:16.014209+00:00] scan
Changed: editor-keymap.md

## [2026-12-03T12:26:00+11:00] maintain
Synced wiki with updated `doc/editor-keymap.md` (directional `:sp`/`:vsp` splits, 4-way `Ctrl-W` + `h`/`j`/`k`/`l` pane focus with or without Control on the second key, `Ctrl-W Ctrl-W` pane cycling, `v` requirement for characterwise selections starting with `h`/`j`/`k`/`l`, and tab-strip drag-to-move / divider resize / `Close Pane` controls).
Updated: `wiki/topics/editor-keymap-and-modes.md`, `wiki/topics/ui-layout-and-surfaces.md`, `wiki/index.md`.


## [2026-12-03T12:53:00+11:00] learn
Reviewed 2 closed beads (`lens-l3h`, `lens-pxl.9`).
- Wiki-worthy: `lens-pxl.9` (binary-tree nested pane layout and persisted-tree validation in `internal/session/panes.go`, flat leaf-widget ownership in `internal/ui/pair.go` to preserve viewports across drag rearrangement, captured-pointer screen-origin/browser-bridge release handling in `ui.Pair.Event`, and `defer s.syncCommand()` in `shell.applyFocus()`).
- Skipped: `lens-l3h` (manual Microsoft Word desktop verification task with no recorded notes, design, or matching commits).
- Git evidence used: commits `d5b5ea9` (`internal/session/panes.go`, `internal/ui/pair.go`, `cmd/pairti-lense/main_panes.go`) and `3c7682b` (`cmd/pairti-lense/main_docs.go`).
- Updated: `wiki/topics/ui-layout-and-surfaces.md`.



## [2026-12-04T09:05:00+11:00] learn
Reviewed 1 closed bead (`lens-pxl.11`).
- Wiki-worthy: `lens-pxl.11` (multi-window external `.md` open routing on macOS via per-process Unix sockets in `/tmp/lens-open-<uid>-<hash>/`, `routing.lock` `flock` serialization across discovery/delivery/child startup, ownership ranking for open buffers / longest project root / cold-start windows, `--standalone-document` ephemeral configDir + shared theme/router pool, symlink-aware `externalPath`, `includeExternalFile` ancestor injection, and `Sidebar.RevealSelected(root)` with `revealPending` deferral and `selectedRoot` disambiguation).
- Git evidence used: commit `1ce1338` (`cmd/pairti-lense/main_external_darwin.go`, `cmd/pairti-lense/main_external_open.go`, `cmd/pairti-lense/startup_native.go`, `cmd/pairti-lense/main.go`, `cmd/pairti-lense/main_docs.go`, `internal/ui/sidebar.go`).
- Updated: `wiki/topics/macos-native-integration.md`.



## [2026-12-04T09:35:00+11:00] learn
Reviewed 1 closed bead (`lens-x74`).
- Wiki-worthy: `lens-x74` (duplicate `_cgo_init` link failure on macOS under untagged `CGO_ENABLED=0 go test ./...` caused by `ebitengine/purego/internal/fakecgo` from `fswatch` colliding with `go-webgpu/goffi/internal/fakecgo`; resolved by `-tags nofakecgo` via `Makefile` `GO_TAGS` and directing all builds/tests through `make test`).
- Git evidence used: commit `2e8d537` (`AGENTS.md`, `CLAUDE.md`, `.poe/templates/personas/specialist/pairti-lens/implement.md`) and working-tree diffs for `Makefile`, `AGENTS.md`, and `go.mod`.
- Updated: `wiki/topics/macos-native-integration.md`.



## [2026-12-04T10:53:00+11:00] learn
Reviewed 1 closed bead (`lens-pxl.12`).
- Wiki-worthy: `lens-pxl.12` (document-scoped semantic `theme.ReadingPreset` overlay in `internal/theme/reading.go` with `Configured`, `Paper`, and `HighContrast` presets preserving typography/zoom; pane-only scoping in `cmd/pairti-lense/main.go` and `cmd/pairti-lense/main_panes.go`; View menu wiring in `cmd/pairti-lense/main_menu.go`; and WCAG contrast matrix test `TestReadingPresetContrast` in `internal/theme/reading_test.go`).
- Git evidence used: commit `2dcbfa5` on branch `lens-pxl-12-reading-themes` (`internal/theme/reading.go`, `internal/theme/reading_test.go`, `cmd/pairti-lense/main.go`, `cmd/pairti-lense/main_menu.go`, `cmd/pairti-lense/main_panes.go`).
- Updated: `wiki/topics/ui-layout-and-surfaces.md`.

## [2026-12-04T03:45:47.783742+00:00] scan
New: mcp-setup.md


## [2026-12-04T14:47:00+11:00] maintain
Synced wiki with new `doc/mcp-setup.md` (macOS menu-bar **MCP connection** address/bearer token capture, loopback streamable HTTP `/mcp` setup for Codex CLI, Claude Code, Grok Build CLI, local bots, and cloud/containerized client boundaries for Claude.ai, ChatGPT Secure MCP Tunnel, and hosted bots).
Created: `wiki/topics/mcp-client-setup.md`.
Updated: `wiki/entities/local-agent-mcp.md`, `wiki/overview.md`, `wiki/index.md`.

## [2026-12-04T03:51:05.665456+00:00] scan
Changed: mcp-setup.md

## [2026-12-04T14:52:00+11:00] maintain
Synced wiki with updated `doc/mcp-setup.md` (added Anthropic Claude.ai remote MCP and OpenAI ChatGPT custom MCP documentation URLs, plus local bot MCP-client process check and tool-listing verification).
Updated: `wiki/topics/mcp-client-setup.md`.

## [2026-12-06T00:29:24.529944+00:00] scan
Changed: editor-keymap.md


## [2026-12-06T11:30:00+11:00] maintain
Synced wiki with updated `doc/editor-keymap.md` (Formatted-view inline editing for rectangular Pandoc grid-table cells: click text/padding to edit Markdown, `Enter` newline inside cell, `Tab`/`Shift-Tab` finish and select next/previous cell, `Esc` cancel current cell, and single-step Undo restoring original Markdown, borders, and padding).
Updated: `wiki/topics/editor-keymap-and-modes.md`, `wiki/entities/lens-editor.md`, `wiki/entities/goldmark-and-markdown.md`, `wiki/index.md`.

## [2026-12-06T01:47:03.300683+00:00] scan
Changed: editor-keymap.md

## [2026-12-06T12:48:00+11:00] maintain
Synced wiki with updated `doc/editor-keymap.md` (removed the Formatted-view Pandoc grid-table inline cell editing notes that were removed from `doc/editor-keymap.md`).
Updated: `wiki/topics/editor-keymap-and-modes.md`, `wiki/entities/lens-editor.md`, `wiki/entities/goldmark-and-markdown.md`, `wiki/index.md`.

## [2026-12-06T01:52:18.546770+00:00] scan
Changed: editor-keymap.md

## [2026-12-06T12:52:21+11:00] maintain
Synced wiki with updated `doc/editor-keymap.md` (added Formatted-view rectangular Pandoc grid-table inline cell editing behavior: click text/padding, `Enter`, `Tab`/`Shift-Tab`, `Esc`, and single-step Undo restoring borders/padding).
Updated: `wiki/topics/editor-keymap-and-modes.md`, `wiki/entities/lens-editor.md`, `wiki/entities/goldmark-and-markdown.md`, `wiki/index.md`.


## [2026-12-09T10:38:00+11:00] learn
Reviewed 3 closed beads (`lens-pxl.13`, `lens-pxl.10`, `lens-pxl.15`).
- Wiki-worthy: `lens-pxl.10` (`breakParagraph` priority-189 Goldmark block parser in `internal/doc/render.go` preventing standalone `<br>` lines from triggering HTML block parsing and swallowing following prose, plus empty spacer `piece{size: size}` in `Page.layoutFlow` in `internal/ui/page.go` so consecutive `<br><br>` breaks preserve blank visual rows), `lens-pxl.13` and `lens-pxl.15` (replacing `shell.rescan()` in `openProjectFolder`/`removeChosen`/`newDocIn` with `reloadProjects()` + `syncProjectList()` and scoped `s.cache` invalidation in `cmd/pairti-lense/main.go`, delegating project removal tab cleanup to `s.dropDocs(root)` to preserve split panes, and guarding `s.showFile` with `s.shownPath` in `shell.panels()` in `cmd/pairti-lense/main_docs.go`).
- Git evidence used: commits `e47e12d` (`internal/doc/render.go`, `internal/ui/page.go`, `internal/ui/page_test.go`), `39ffc68` (`cmd/pairti-lense/main.go`), and `a29278f` (`cmd/pairti-lense/main.go`, `cmd/pairti-lense/main_docs.go`).
- Updated: `wiki/entities/goldmark-and-markdown.md`, `wiki/entities/library-and-projects.md`, `wiki/topics/ui-layout-and-surfaces.md`.


## [2026-12-12T15:52:01+11:00] learn
Reviewed 1 closed bead (`lens-42v`).
- Wiki-worthy: `lens-42v` (byte-preserving rectangular Pandoc grid-table editing in `internal/doc/grid_edit.go` with `ParseEditableGrid`/`Rewrite`/`GridCellColumn` using `uniseg` display widths, plus live single-undo-group `ReplaceSpan` editing, `buf.Revision()` external-change invalidation, locked column ratios in `layoutTable`, `GrabsKey(KeyTab)`, and `GridField()` clipboard integration in `internal/ui/grid_edit.go` and `internal/ui/page.go`).
- Git evidence used: commit `e47e12d` (`internal/doc/grid_edit.go`, `internal/ui/grid_edit.go`, `internal/ui/page.go`).
- Updated: `wiki/entities/goldmark-and-markdown.md`, `wiki/entities/lens-editor.md`.

## [2026-12-15T01:53:58.658707+00:00] scan
New: idle-index.md

## [2026-12-15T04:39:42.983521+00:00] scan
New: feature-proposals/report-builder.md

## [2026-12-15T22:22:34.986959+00:00] scan
New: feature-proposals/disk-search-index.md

## [2026-12-15T22:53:42.932191+00:00] scan
New: website-release.md

## [2026-12-15T23:03:04.522052+00:00] scan
Changed: website-release.md

## [2026-12-15T23:08:22.903743+00:00] scan
Changed: website-release.md

## [2026-12-15T23:13:42.300342+00:00] scan
New: release-note.md

## [2026-12-15T23:58:33.125902+00:00] scan
Changed: website-release.md

## [2026-12-16T00:03:49.643039+00:00] scan
Changed: website-release.md

## [2026-12-16T00:09:45.103507+00:00] scan
Changed: website-release.md

## [2026-12-16T00:15:04.904024+00:00] scan
Changed: website-release.md

## [2026-12-16T00:25:31.950746+00:00] scan
Changed: website-release.md

## [2026-12-16T00:36:41.172085+00:00] scan
Changed: release-note.md

## [2026-12-16T00:41:58.787270+00:00] scan
Changed: release-note.md

## [2026-12-16T00:50:33.672584+00:00] scan
Changed: website-release.md

## [2026-12-16T00:55:49.302125+00:00] scan
Changed: website-release.md

## [2026-12-16T01:37:12.804098+00:00] scan
Changed: release-note.md

## [2026-12-16T01:42:28.389670+00:00] scan
Changed: website-release.md

## [2026-12-16T01:53:09.771160+00:00] scan
Changed: website-release.md

## [2026-12-16T01:58:25.298655+00:00] scan
Changed: release-note.md, website-release.md

## [2026-12-16T02:10:09.536283+00:00] scan
Changed: website-release.md

## [2026-12-16T02:15:28.816591+00:00] scan
Changed: release-note.md

## [2026-12-16T02:20:47.368476+00:00] scan
Changed: website-release.md

## [2026-12-16T02:28:56.571275+00:00] scan
Changed: feature-proposals/report-builder.md

## [2026-12-16T02:34:15.740239+00:00] scan
Changed: feature-proposals/report-builder.md

## [2026-12-16T02:39:31.818497+00:00] scan
Changed: website-release.md

## [2026-12-16T02:44:47.613464+00:00] scan
Changed: website-release.md

## [2026-12-16T03:02:33.977075+00:00] scan
Changed: website-release.md

## [2026-12-16T03:07:53.213983+00:00] scan
Changed: website-release.md

## [2026-12-16T03:13:09.166536+00:00] scan
Changed: website-release.md

## [2026-12-16T03:37:40.386782+00:00] scan
Changed: website-release.md

## [2026-12-16T03:44:01.761126+00:00] scan
Changed: feature-proposals/report-builder.md

## [2026-12-16T04:02:30.328669+00:00] scan
Changed: feature-proposals/report-builder.md

## [2026-12-16T04:07:45.843339+00:00] scan
Changed: release-note.md

## [2026-12-16T04:30:02.272252+00:00] scan
Changed: release-note.md, website-release.md

## [2026-12-16T23:38:47.183452+00:00] scan
Changed: release-note.md, website-release.md


## [2026-12-20T11:31:49+11:00] learn
Reviewed 5 closed beads (`lens-hi2`, `lens-8sb.1`, `lens-8sb`, `lens-aer`, `lens-94s`).
- Wiki-worthy:
  - `lens-hi2` (pure-Go SVG rasterizer 15-sample benchmark selecting `mermaid-go-renderer` `SVGToPNG` over `gg/svg`, natural-size CSS pinning for `width="100%"`, DoS guards, project tree-watcher reload, and browser `cmd/lens-library/image.go` exclusion).
  - `lens-8sb`, `lens-8sb.1` (per-project SQLite FTS5 disk search index under `UserCacheDir/pairti-lense/index/<sha256>.sqlite` with `modernc.org/sqlite v1.64.0`, WAL, `mtime`+size skip, per-project corrupt-file rebuild, browser in-memory retention, and physical footprint reduction from ~549 MB to 94 MB).
  - `lens-aer`, `lens-94s` (unbreakable `#block(breakable: false)` exported images/diagrams capped at 166×230 mm in PDF/Word, plus `diagramMinScale = 2/3` readability floor splitting tall Mermaid charts at widest inter-row whitespace gaps into shared-scale unbreakable pieces).
- Git evidence used: commits `a6b9ac7` (`internal/doc/source.go`, `cmd/lens-library/image.go`), `d4e2ee0` (`go.mod`), `eac9ef1`, and `c62c47c` (`internal/report/body.go`, `internal/report/brand/docx.lua`).
- Created: `wiki/topics/svg-rasterization.md`.
- Updated: `wiki/topics/ui-layout-and-surfaces.md`, `wiki/entities/library-and-projects.md`, `wiki/topics/editor-performance.md`, `wiki/topics/single-compile-rendering.md`, `wiki/index.md`.
