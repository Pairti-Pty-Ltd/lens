---
title: Lens Editor
type: entity
sources: [doc:///concept.md, doc:///editor-keymap.md, doc:///viewer-plan.md, beads]
related: [entities/pairti-lens.md, entities/goldmark-and-markdown.md, entities/local-agent-mcp.md, topics/editor-keymap-and-modes.md, topics/viewer-verification-plan.md, topics/browser-wasm-editor.md]
updated: 2026-12-12
---

# Lens Editor

Lens Editor is the custom, app-owned modal text editor in [[Pairti Lens]] (`internal/edit` and `internal/ui`). Both **Raw** and **Formatted** views share one underlying Markdown buffer, cursor, selection, undo history, and editing mode.

## Key Facts
- **Single editing history**: switching between Raw and Formatted preserves the same edit, cursor position, selection, and undo stack; unfamiliar Markdown markup is preserved intact.
- **Two primary modes**: **View** (Vim Normal mode) and **Edit** (Vim Insert mode), plus characterwise and linewise Visual selections and mouse drag selection.
- **Formatted grid-table cell editing (`lens-42v`, `e47e12d`)**: clicking text or padding in a rectangular Pandoc grid-table cell edits its Markdown inline (`Enter` inserts a new line inside the cell, `Tab`/`Shift-Tab` commits and selects the next/previous cell's contents for replacement, `Esc` cancels only the current cell, and a single Undo after leaving restores the cell's original Markdown including table borders and padding).
  - **Live single-undo-group writes (`internal/ui/grid_edit.go`)**: `beginGrid` closes the prior undo group (`p.buf.EndGroup()`) and opens an inline `*edit.Buffer` (`g.field`); each keystroke in `changeGrid` immediately rewrites the grid into the shared buffer via `p.buf.ReplaceSpan(g.start, g.end, text, g.change)` using one coalesced change token `g.change`. As a result, `Esc` cancels the cell via `p.buf.Undo()`, leaving the cell yields one Undo step, and saving or external conflict handling always sees the live draft.
  - **External-change guard & layout stability**: `activeGrid` checks `p.buf.Revision() != p.grid.generation` and closes the cell editor (`FinishGrid`) if an external reload or undo mutates the buffer, preventing stale span overwrites. `beginGrid` snapshots visual column width ratios (`g.columns`) and passes them to `layoutTable(..., locked)` (`internal/ui/page.go`) so columns do not jump horizontally while typing.
  - **Caret, focus & clipboard integration**: initial clicks in `openGridAt` map rendered `pc.text` pieces back into raw cell Markdown (skipping styling delimiters); `Page.GrabsKey` claims `event.KeyTab` while `p.grid != nil` so focus traversal does not intercept cell navigation; `Page.GridField()` and `Page.GridFieldChanged()` expose the active cell buffer to the Edit menu and clipboard.
- **Dirty & conflict protection**:
  - Closing a dirty note protects the unsaved draft; `:q!` discards unsaved changes by reloading from disk.
  - External disk writes reload a clean buffer after the write settles; if the writer has an unsaved draft, Lens surfaces the change and keeps the writer's edits available for reconciliation.
  - **Reload buffer-binding invariant (`lens-7hm`)**: When `shell.publish` (`cmd/pairti-lense/main.go`) publishes an accepted external reload, it must re-bind the formatted page to the accepted buffer via `page.UseBuffer(s.buf)` before redraw or focus callbacks run; otherwise switching from Formatted to Raw can restore an older buffer and overwrite the accepted external change on a subsequent save.
  - **Multi-document reconciliation & stale-save guard (`lens-7vo`)**:
    - `internal/watch/watch.go` reconciles disk state via two polling workers rather than `fsnotify`: a `200ms` open-file scanner (requiring settled reads) and a `750ms` `filepath.WalkDir` project-tree scanner (covering collapsed folders so first/last note changes update filtered ancestors, and preserving prior entries on transient read errors).
    - `watch.Watch.Documents(saved)` subscribes to every open document—including restored tabs on native startup (`cmd/pairti-lense/startup_native.go`, `syncWatch` -> `syncDocuments`)—seeded with `buf.Saved()`. Pending disk conflicts (`openDoc.pending`) and deletion state (`openDoc.missing`) live per tab in `cmd/pairti-lense/main_docs.go` rather than on the shell, surviving focus, split-pane, and report switches; `receiveFile` refreshes unfocused and split-pane copies without stealing keyboard focus.
    - Before saving (`cmd/pairti-lense/main.go:saveDoc`), Lens reads disk, records `watch.Observed`, and if `current != buf.Saved() && current != text`, routes into `receiveFile` (reusing the dirty-buffer conflict flow) instead of overwriting. On macOS, `internal/edit/replace_darwin.go:ReplaceChecked` closes the check-to-write race by staging into a private sibling `.lens-save-*` directory via APFS `unix.Clonefile` (falling back to `/bin/cp -p` to keep Finder metadata, permissions, and ACLs), exchanging atomically with `unix.RenamexNp(..., unix.RENAME_SWAP)`, and verifying the displaced inode matches `expected` (`readerMatches`); on a concurrent write, the displaced revision is preserved at the staged recovery path and surfaced as an error.
  - **Native filesystem notifications replacing idle polling (`lens-i3r`)**:
    - Live sampling on large open projects found the `lens-7vo` `200ms`/`750ms` polling watcher consuming ~87% CPU while idle due to continuous directory traversal.
    - `internal/watch/watch.go` (`//go:build !js`, with a no-op WASM stub in `internal/watch/watch_js.go`) replaces idle polling with pinned `github.com/ironpark/fswatch` (`v0.4.2`): a non-recursive `docWatcher` (`Rescan: -1`, `Settle: 25ms`, `Steady: 50ms`) for path-level open-document notifications, a `treeWatcher` (`fswatch.NewTree`, `Settle: 100ms`, `Ignore: doc.SkipName`) for native macOS project-tree watching, and a non-recursive `missingWatcher` (`Settle: 25ms`, `Steady: 25ms`) to detect absent project roots reappearing.
    - Both `docLoop` and `treeLoop` subscribe (`Set` and wait for `Ready()`) before running initial reconciliation so startup edits are observed. Ordinary batches coalesce bursts and invalidate only affected paths/roots, while dropped-event notifications (`batch.Lost`) and system wake (`Watch.Reconcile()`) trigger full document and root reconciliation (`Changes.Rescan = true`). `Watch.Observed`, the pre-save disk check, and conflict handling remain unchanged.
  - On desktop, [[Local Agent MCP]] (`document` and `apply_edit`) can read unsaved buffer text/selection and apply an edit as one undo step while refusing stale edits and leaving saving to the writer.
  - In browser library mode, saving against a stale server revision (`412 Precondition Failed`) leaves the draft recoverable.
- **Save & creation controls**: `:w`, `Cmd-S`/`Ctrl-S`, or the Save action writes directly to the local file (desktop) or served Git checkout (browser). Editing controls also support creating new notes at a chosen location and inserting structures such as tables.
- **Caret visibility**: moving through blank lines keeps the caret visible; caret bounds are checked via canvas assertions.
- **WASM reuse boundary (`lens-vij`, `lens-ezv`)**: `internal/edit/buffer.go` and `internal/ui/editor.go` stay decoupled from OS filesystem I/O, allowing `cmd/pairti-lense` to run the same editor in desktop and WebAssembly builds.

## How It Works
The editor owns the Markdown buffer in Go (`internal/edit`) and processes modal keyboard and pointer input across Formatted and Raw surfaces (`internal/ui`). Operators (`c`, `d`, `y`) combine with motions, counts, text objects (`iw`/`aw`/`iW`/`aW`), Visual selections (`v`, `V`, `Ctrl-W`, or mouse drag), and Ex line ranges (`:12,18d`, `:'<,'>y`).

## Relationships
- Full keybindings and Vim comparison are documented in [[Editor Keymap and Modes]].
- Edits files parsed by [[Goldmark and Markdown]].
- Verified under Caret and modes, Saving, and Editing controls in [[Viewer Verification Plan]].
- Shared directly with [[Browser WASM Editor]].
