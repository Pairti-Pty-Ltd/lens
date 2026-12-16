module pairti-lense

go 1.27.5

require (
	github.com/alecthomas/chroma/v2 v2.27.0
	github.com/bvolpato/mermaid-go-renderer v0.16.0
	github.com/charmbracelet/ultraviolet v0.0.0-20261204153200-39a299002c94
	github.com/charmbracelet/x/ansi v0.12.0
	github.com/charmbracelet/x/vt v0.1.2
	github.com/creack/pty v1.1.24
	github.com/go-webgpu/goffi v0.6.9
	github.com/gogpu/gg v0.52.11
	github.com/gogpu/gogpu v0.56.3
	github.com/gogpu/gpucontext v0.32.3
	github.com/gogpu/gputypes v0.9.3
	github.com/gogpu/systray v0.4.0
	// v0.1.58 is not tagged. This commit is the first ui that takes gpucontext.KeyEvent.
	github.com/gogpu/ui v0.1.58-0.20261215200006-12c03e8178c6
	github.com/gogpu/wgpu v0.35.11
	github.com/ironpark/fswatch v0.4.2
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/pdfcpu/pdfcpu v0.16.4
	github.com/rivo/uniseg v0.4.7
	github.com/yuin/goldmark v1.8.7
	golang.org/x/image v0.49.0
	golang.org/x/sys v0.51.0
	modernc.org/sqlite v1.64.0
)

require (
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/x/exp/ordered v0.1.0 // indirect
	github.com/charmbracelet/x/term v0.2.2 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/coregx/signals v0.1.1 // indirect
	github.com/dlclark/regexp2/v2 v2.13.2 // indirect
	github.com/dop251/goja v0.0.0-20261029234554-1329d889cf98 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-sourcemap/sourcemap v2.1.3+incompatible // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/go-webgpu/webgpu v0.6.1 // indirect
	github.com/godbus/dbus/v5 v5.2.4 // indirect
	github.com/gogpu/naga v0.22.9 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/google/pprof v0.0.0-20261016150608-1facf8f91b50 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hhrutter/tiff v1.0.7 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-runewidth v0.0.31 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/xdg-go/stringprep v1.0.4 // indirect
	github.com/xo/terminfo v1.0.0 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.58.0 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

// Upstream gg main, the Coverage/ClassDef cache, and multi-page glyph draws.
// Drop when gogpu/gg#581 is tagged.
replace github.com/gogpu/gg => github.com/Pairti-Pty-Ltd/gg v0.0.0-20261215222636-cf06c61fc1e2

// Tree batches name the changed files. Drop when ironpark/fswatch#1 is tagged.
replace github.com/ironpark/fswatch => github.com/Pairti-Pty-Ltd/fswatch v0.4.3-0.20261215014750-ee88d32f490d
