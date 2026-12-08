---
title: Library and Projects
type: entity
sources: [doc:///concept.md, beads]
related: [entities/pairti-lens.md, entities/lens-toml.md, entities/goldmark-and-markdown.md, topics/ui-layout-and-surfaces.md, topics/browser-wasm-editor.md, topics/macos-startup-performance.md]
updated: 2026-12-09
---

# Library and Projects

Add a project folder to keep it alongside other folders in one window. The desktop library stores paths in the user configuration’s `library.json`. Removing an entry leaves its contents on disk. If a folder disappears from disk, Files hides it. Its path stays in the saved library, so the folder returns in its original position when it is available again.

The sidebar reads one directory at a time. It can show Markdown, Typst, and recognised source files. Hidden and Git-ignored entries have separate controls. Generated directories such as `.git` and `node_modules` stay out of the tree. Small listings use a Markdown heading as the row title when available.

Use the tree filter for project names, titles, and relative paths. Use body search when the writer remembers a passage. Browser library mode exposes a narrower set of files from one checkout. [Browser library](../topics/browser-wasm-editor.md)

## Performance Notes
- Sidebar Git-ignore filtering in `internal/doc/list.go` (`readDir`) batches subdirectories and files into a single `dropIgnored(projectRoot, out)` call per directory (`864be61`), halving synchronous Git subprocesses during workspace startup and rescan. See [[macOS Startup Performance]].
- **Event-driven project watching (`lens-i3r`)**: Idle `750ms` `filepath.WalkDir` polling (measured at ~87% CPU on large projects) was replaced in `internal/watch/watch.go` with `github.com/ironpark/fswatch` (`v0.4.2`) `NewTree` (`Settle: 100ms`, `Ignore: doc.SkipName`). Ordinary batches invalidate only affected roots and their cached subdirectories in `cmd/pairti-lense/main.go` (`s.cache`), reserving full cache clears (`Changes.Rescan`) for dropped events (`batch.Lost`) or system wake (`Watch.Reconcile()`).

## Missing Folder Reconciliation
- **Hidden while absent, restored in place (`lens-pxl.1`, `349e92f`)**: `shell.items()` (`cmd/pairti-lense/main.go`) omits `p.Absent` projects from the sidebar (falling back to `"Open a project folder"` if every configured project is absent) rather than rendering an `"absent"` suffix. The path remains in `library.json`, so the folder returns in its original position when it reappears on disk.
- **Newly subscribed root watch gotcha (`internal/watch/watch.go`)**: `Watch.Tree(roots)` records newly added roots in `w.newRoots`, and `scanTree` seeds its changed `dirs` map from `w.newRoots` on the next poll. Without seeding `newRoots`, a project folder that disappears between the UI listing it and the watcher's first `scanTree` poll would never appear in `previous` and would miss reconciliation.
- **Absent-root watching without polling (`lens-i3r`)**: Under `fswatch`, `treeLoop` splits subscribed roots into existing roots (watched by `treeWatcher`) and absent roots (watched by a dedicated non-recursive `missingWatcher`). When an absent root reappears, `missingWatcher` triggers `syncWatches`, re-checks the root, and schedules full open-document reconciliation.

## Session Restoration
- **Apply saved folder tree *after* restoring open tabs (`lens-pxl.8`, `9a9ae57`)**: Opening a tab reveals its ancestor directories, so restoring `s.expanded` from `s.boot.Expanded` (when `s.boot.RestoreTree` is set) *before* `s.restoreDocs(s.boot)` caused collapsed folders with open tabs to re-expand on launch. Restoration now runs in `shell.initWidgets()` (`cmd/pairti-lense/main.go`) immediately after `s.restoreDocs(s.boot)` (under `s.holdSave = true` and before `s.side.SetItems(s.items())`) rather than in `cmd/pairti-lense/startup_native.go`.
- **Persist folder collapses immediately (`lens-pxl.8`, `9a9ae57`)**: `shell.toggle` (`cmd/pairti-lense/main.go`) calls `s.saveSession()` on both the collapse and expand branches so collapsing a folder writes to `session.json` right away.

## Preserving Tree State Across Library Changes
- **Incremental project sync instead of `rescan()` (`lens-pxl.13`, `lens-pxl.15`, `39ffc68`, `a29278f`)**: `shell.rescan()` clears `s.cache` and `s.expanded`, resetting all projects to level-1 expansion. `openProjectFolder`, `removeChosen`, and `newDocIn` (`cmd/pairti-lense/main.go`) now call `shell.reloadProjects()`, which uses `syncProjectList()` to retain already-loaded project trees and initialize/expand only newly added or returning roots (mirroring new roots into `s.searchSaved` while a filter scan is active).
- **Scoped `s.cache` invalidation (`lens-pxl.15`, `a29278f`)**: `removeChosen()` deletes only `s.cache` entries matching `underPath(dir, root)`. `newDocIn(dir)` invalidates `s.cache` for `dir` and its ancestor directories up to the project root because folders without documents are hidden, so creating the first note inside a nested directory can surface previously hidden ancestors.
- **One-shot tree reveal on focus change (`lens-pxl.15`, `a29278f`)**: `shell.panels()` (`cmd/pairti-lense/main_docs.go`) tracks `s.shownPath` (the last document revealed in the tree) and calls `s.showFile(s.docPath)` only when `s.docPath != s.shownPath`; refocusing an already-active document only updates `s.side.Select(s.docPath)` so folders collapsed by the writer stay closed.
