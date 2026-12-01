---
title: Library and Projects
type: entity
sources: [doc:///concept.md, beads]
related: [entities/pairti-lens.md, entities/lens-toml.md, entities/goldmark-and-markdown.md, topics/ui-layout-and-surfaces.md, topics/browser-wasm-editor.md, topics/macos-startup-performance.md]
updated: 2026-12-01
---

# Library and Projects

Add a project folder to keep it alongside other folders in one window. The desktop library stores paths in the user configuration’s `library.json`. Removing an entry leaves its contents on disk. If a folder disappears from disk, Files hides it. Its path stays in the saved library, so the folder returns in its original position when it is available again.

The sidebar reads one directory at a time. It can show Markdown, Typst, and recognised source files. Hidden and Git-ignored entries have separate controls. Generated directories such as `.git` and `node_modules` stay out of the tree. Small listings use a Markdown heading as the row title when available.

Use the tree filter for project names, titles, and relative paths. Use body search when the writer remembers a passage. Browser library mode exposes a narrower set of files from one checkout. [Browser library](../topics/browser-wasm-editor.md)

## Performance Notes
- Sidebar Git-ignore filtering in `internal/doc/list.go` (`readDir`) batches subdirectories and files into a single `dropIgnored(projectRoot, out)` call per directory (`864be61`), halving synchronous Git subprocesses during workspace startup and rescan. See [[macOS Startup Performance]].

## Missing Folder Reconciliation
- **Hidden while absent, restored in place (`lens-pxl.1`, `349e92f`)**: `shell.items()` (`cmd/pairti-lense/main.go`) omits `p.Absent` projects from the sidebar (falling back to `"Open a project folder"` if every configured project is absent) rather than rendering an `"absent"` suffix. The path remains in `library.json`, so the folder returns in its original position when it reappears on disk.
- **Newly subscribed root watch gotcha (`internal/watch/watch.go`)**: `Watch.Tree(roots)` records newly added roots in `w.newRoots`, and `scanTree` seeds its changed `dirs` map from `w.newRoots` on the next poll. Without seeding `newRoots`, a project folder that disappears between the UI listing it and the watcher's first `scanTree` poll would never appear in `previous` and would miss reconciliation.
