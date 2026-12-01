---
title: GoGPU
type: entity
sources: [doc:///concept.md, beads]
related: [entities/pairti-lens.md, topics/ui-layout-and-surfaces.md, topics/macos-native-integration.md, topics/browser-wasm-editor.md]
updated: 2026-12-01
---

# GoGPU

Lens uses GoGPU for the native window, events, and widget rendering. The desktop and browser builds share the Go widget layout. Consult the versions pinned in [go.mod](../../go.mod) and a Lens widget with the same interaction before changing layout, painting, focus, or input.

On macOS, AppKit menu work belongs on the platform event thread. In the browser, the shared widgets paint to Canvas2D. Measure from input to the presented result when investigating responsiveness. [macOS integration](../topics/macos-native-integration.md) · [Browser rendering](../topics/browser-wasm-editor.md)

## Input Quirks
- **Held-left mouse dragging (`lens-pxl.3`, `ca00182`)**: Native GoGPU delivers pointer movement while the left mouse button is held as `event.MouseMove` with `Buttons.IsLeftPressed()` (and `Button` not necessarily `ButtonLeft`), rather than exclusively `event.MouseDrag`. Drag handlers (`Editor.Event` in `internal/ui/editor.go`, `Page.Event` in `internal/ui/page.go`) must accept both `event.MouseMove` and `event.MouseDrag` while dragging, clear drag state when `event.MouseMove` arrives with `!Buttons.IsLeftPressed()`, and gate `MousePress`/`MouseRelease` on `Button == event.ButtonLeft`.
