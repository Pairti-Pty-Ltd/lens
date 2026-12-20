---
title: UI Layout and Surfaces
type: topic
sources: [doc:///concept.md, doc:///viewer-plan.md, doc:///editor-keymap.md, beads]
related: [entities/gogpu.md, entities/library-and-projects.md, entities/goldmark-and-markdown.md, topics/editor-keymap-and-modes.md, topics/viewer-verification-plan.md, topics/browser-wasm-editor.md, topics/svg-rasterization.md]
updated: 2026-12-20
---

# UI Layout and Surfaces

[[Pairti Lens]] shares one minimalist Go workspace layout across desktop ([[GoGPU]]) and browser ([[Browser WASM Editor]]), designed to keep project context visible, switching cheap, and scrolling/focus predictable. Because `gogpu/ui`'s built-in tree and split widgets failed hit testing and resize behavior, those surfaces are custom-implemented.

## Details
- **Files sidebar**:
  - Keeps multiple project folders open in one window and shows enough project and relative path context to distinguish two notes with the same title.
  - Tree filter matches file names, titles, and paths while preserving project context on matching rows; clearing restores the full tree.
  - Separate toggles control hidden (dot-leading) and gitignored files while keeping generated folders such as `.git` hidden.
  - Supports tagging files and filtering by tag, alongside body search that jumps straight to a matching passage.
- **Document surfaces**:
  - **Raw & Formatted views**: share one buffer, cursor, selection, and undo history; Formatted renders Markdown blocks (headings shown once, wrapped lines, tables, links, local images, Mermaid fences with fallback) or syntax-highlighted source code; Raw shows Markdown source.
  - **Tabs & split panes**: opening a second note or splitting the view (`:sp` down, `:vsp` right) preserves the first draft and its scroll position; commands affect the focused pane while the other pane keeps its place; closing a dirty note protects unsaved edits. Panes can be moved by dragging the grip or empty space in a pane's tab strip to another pane's edge, resized by dragging a divider, focused with `Ctrl-W` + `h`/`j`/`k`/`l` (or cycled with `Ctrl-W Ctrl-W`), and closed without closing their open documents via **View → Close Pane** or a tab's context menu (**Close Pane**).
  - **Outline panel**: right-hand Table of contents panel jumps directly to headings and integrates with back/forward navigation.
- **Footer, scrolling & resize**:
  - Footer fits on a single row from the first frame.
  - Sidebar and document surfaces scroll independently on the targeted surface, and narrower window widths preserve text wrapping and caret visibility without clipping.

## Decisions & Tradeoffs
- **Custom tree and split surfaces**: Replacing `gogpu/ui`'s built-in tree and split widgets fixed hit testing and window resize behavior while keeping the pure-Go stack.
- **Heading navigation lives in the outline rail, not tab strips** (`lens-c8t`): Section breadcrumbs and disclosure controls were removed from both document tab strips (`internal/ui/tabs.go`, `cmd/pairti-lense/main_docs.go`, and `Rail.SectionName` in `internal/ui/rail.go`). Tab strips render only open document tabs; heading navigation belongs exclusively in the right-hand Table of contents panel.
- **Formatted blockquote inset & inline advance parity** (`lens-ckd`, `lens-ry4`): Multi-paragraph blockquotes render as one continuous inset panel keyed by `Block.QuoteLine` (with `quotePad` mirrored in `internal/ui/raw.go` hit-testing and `moveScreen`), and `layoutFlow`/`Draw` in `internal/ui/page.go` preserve source whitespace across inline span boundaries while sharing `p.pieceWidth` for layout and painting. See [[Goldmark and Markdown]].
- **Shaped Inter advances for formatted word spacing** (`lens-4ed`): Desktop [[GoGPU]] scenes draw shaped glyphs, whereas `MeasureStyledText` sums independently rounded glyph widths, which caused adjacent words (such as bold phrases inside highlighted list items) to appear visually joined in Formatted view. In `Page.Draw` (`internal/ui/page.go`), when `canvas` implements `widget.TextCaretPositioner` and the font family is `"Inter"` or `""`, `p.measure` uses the final offset from `positions.CaretOffsets(text, size, bold)` (which uses the default Inter face for the requested weight) instead of `textWidth`. Scene-replay tests (`internal/ui/page_test.go`, registering `_ "github.com/gogpu/ui/app"` and rendering via `widget.GetSceneRecorderFactory()` + `scene.NewGPUSceneRenderer`) verify pixel-level space separation and advance parity across zoom levels and wrapped/unwrapped layouts.
- **Snapshot-first rendering-issue capture design** (`lens-fmm`): To reproduce intermittent text-rendering bugs that disappear on redraw or dialog open, the `Capture Rendering Issue` design (`cmd/pairti-lense/main_menu.go`) snapshots the affected pane *before* any dialog or redraw mutates it—recording build, platform, view mode, viewport, zoom, scroll position, visible source range, and corresponding layout rows from `internal/ui/page.go`—then lets the user preview a local diagnostic bundle and opt in to including visible text or a screenshot.
- **Held-left mouse drag selection in Raw and Formatted views** (`lens-pxl.3`, `ca00182`): Native [[GoGPU]] reports pointer movement during a held-left drag as `event.MouseMove` with `Buttons.IsLeftPressed()` rather than only `event.MouseDrag`. Both `Editor.Event` (`internal/ui/editor.go`) and `Page.Event` (`internal/ui/page.go`) handle `MouseMove` and `MouseDrag` while dragging, cancel dragging if `MouseMove` arrives without `Buttons.IsLeftPressed()`, gate press/release on `ButtonLeft`, and update the shared selection via `buf.Modal.Drag` so selections persist across Raw/Formatted switches and appear in the [[Local Agent MCP]] `document` tool.
- **Arbitrary nested split panes via binary tree and flat widget ownership** (`lens-pxl.9`, `d5b5ea9`, `3c7682b`):
  - `session.Pane` (`internal/session/panes.go`) models splits as a binary tree where each node is either a leaf (`ID`) or a divider (`Down`, `Fraction`, `First`, `Second`). `Remove(id)` promotes the surviving sibling subtree, and `Valid(views map[int]PaneView)` validates persisted trees (`0 < Fraction < 1`, unique non-negative leaf IDs present in `views`) before layout/input.
  - `ui.Pair` (`internal/ui/pair.go`) keeps leaf widgets in a flat `panes map[int]widget.Widget` laid out in `Pair`'s own coordinate space rather than nested widget containers, so drag-rearranging a pane (`Remove` + `Divide` onto a 28% edge drop zone) preserves its viewport and scroll state without rebuilding widgets.
  - **Captured-pointer & browser-bridge gotcha**: While resizing a divider or dragging a pane in `ui.Pair.Event`, captured non-`MouseDrag` events report screen coordinates (`m.Position.Sub(p.ScreenOrigin())`), and the browser bridge may omit button flags on captured moves, so capture terminates on `MouseRelease` (including synthetic release) rather than button-flag checks.
  - **Focus-change command-line refresh**: `shell.applyFocus()` (`cmd/pairti-lense/main_docs.go`, `3c7682b`) defers `s.syncCommand()` so changing pane focus updates the command line.
- **Document-scoped semantic reading themes** (`lens-pxl.12`, `2dcbfa5` on branch `lens-pxl-12-reading-themes`):
  - `theme.ReadingPreset` (`internal/theme/reading.go`) provides `Configured` (zero value), `Paper` (warm light), and `HighContrast` (pure black/white dark) presets. `preset.Apply(t)` overrides only semantic color tokens (`Canvas`, `Surface`, `CodeFill`, `Ink`, `Muted`, `Rule`, `Accent`, `String`, `Number`, `Selection`) while preserving the writer's configured typography and zoom.
  - **Pane-only scoping**: `shell.applyType()`, `shell.initPane()`, and `shell.paneWidget()` (`cmd/pairti-lense/main.go`, `cmd/pairti-lense/main_panes.go`) apply `s.readingPreset.Apply(s.look)` only to document panes (`p.page`, `p.editor`, and `p.body` background), keeping workspace chrome (`s.cmdLine`, `s.diff.view`, `p.tabs`, outer pane container) on `s.look`. Switching via **View → Reading Theme · Configured / Paper / High Contrast** (`cmd/pairti-lense/main_menu.go`) updates `s.readingPreset`, calls `s.applyType()`, and redraws.
  - **Automated contrast verification**: `TestReadingPresetContrast` (`internal/theme/reading_test.go`) enforces WCAG contrast ratios across every `(Ink, Muted, Accent, String, Number)` × `(Canvas, Surface, CodeFill)` pair (`>= 4.5:1` for `Paper`, `>= 7.0:1` for `HighContrast`).
- **Steady split panes and tree reveal on project removal and refocus** (`lens-pxl.15`, `a29278f`):
  - `shell.removeChosen()` (`cmd/pairti-lense/main.go`) previously tore down `s.layout` into a single `&session.Pane{}`, forgot all `s.pair` leaves, and cleared `s.panes`, collapsing multi-pane workspaces whenever any project was removed. It now delegates to `s.dropDocs(root)` so only the removed project's tabs close while other panes retain their split layout and focus.
  - `shell.panels()` (`cmd/pairti-lense/main_docs.go`) records `s.shownPath` and calls `s.showFile(s.docPath)` only when the active document changes, preventing `applyFocus()` from re-expanding folders the writer manually collapsed. See [[Library and Projects]].
- **Desktop SVG preview in the image pane** (`lens-hi2`, `a6b9ac7`): `doc.IsImage` routes `.svg` files to `ImageView` (`internal/ui/imageview.go`, `internal/ui/svgpicture.go`), rasterizing at the current `fitKey` zoom size via pure-Go `mermaid-go-renderer` `SVGToPNG` with computed natural sizing, DoS guards, and in-project tree-watcher reload; `cmd/lens-library/image.go` continues rejecting SVG in browser mode. See [[SVG Rasterization]].

## See Also
- [[SVG Rasterization]]
- [[GoGPU]]
- [[Library and Projects]]
- [[Viewer Verification Plan]]
- [[Browser WASM Editor]]
