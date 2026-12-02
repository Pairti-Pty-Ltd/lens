---
title: macOS Native Integration
type: topic
sources: [doc:///concept.md, doc:///viewer-plan.md, beads]
related: [entities/pairti-lens.md, entities/gogpu.md, entities/library-and-projects.md, entities/lens-editor.md, topics/macos-startup-performance.md]
updated: 2026-12-02
---

# macOS Native Integration

[[Pairti Lens]] integrates with the macOS system menu bar, Finder `Open With`, and AppKit keyboard shortcuts while preserving a pure-Go `CGO_ENABLED=0` build.

## Details

- **Pure-Go AppKit binding**: Native menus (`Lens`, `File`, `Edit`, `Insert`, `View`, `Go`, `Reports`, `Window`, `Help`) combine [[GoGPU]] menu callbacks with AppKit menu state and key equivalents via pinned `goffi` (`cmd/pairti-lense/main_menu*.go`). Command handlers and enabled/checked state are shared with toolbar actions in `main.go`, `main_docs.go`, `main_files.go`, and `main_tray.go`. `doc/editor-keymap.md` is bundled via `Makefile` and opened from `Help > Editor Keymap`.
- **Platform event thread ownership**:
  - GoGPU runs `OnUpdate` on the platform event thread before `OnDraw` dispatches the UI frame to the render thread.
  - All AppKit menu rebuilds/refreshes, Finder open draining (`finderOpens`), and quit handling run in `gogpuApp.OnUpdate(s.updateNativeCommands)` (`cmd/pairti-lense/main_menu.go`), never inside a `ui.NewPulse` render tick.
  - Calling `invalidateMenus()` sets `s.menusDirty = true` and triggers `s.redraw()` so menu changes discovered during a demand-driven draw schedule another main-loop turn even without further user input.
- **Exactly-once shortcut dispatch & focus routing**:
  - `menuInput` (`cmd/pairti-lense/main_menu_input.go`) wraps `gogpuApp.EventSource()` to suppress registered native menu key equivalents (and their accompanying printable text via `skipText`) from the `gogpu/ui` widget event bridge.
  - Edit and clipboard commands (`cmd/pairti-lense/main_menu_edit.go`) route to the focused editor, text field, or PTY terminal, and remain enabled for the focused field even when modal overlays like Rename are open (while other menu groups disable when `s.menuModal()` is true).
- **Finder `Open With` & recent items**:
  - Markdown document types are registered in `Makefile` bundle metadata, and `cmd/pairti-lense/main_finder_darwin.go` registers an Apple Event handler via `goffi`.
  - Cold and warm LaunchServices opens deliver paths on AppKit's main thread into `s.finderOpens`, which `updateNativeCommands` drains through the same `openPath` path used by menu opens. Recent files and project folders persist newest-first in `internal/session/session.go`, disambiguating same-named files by full path and separating project removal from file deletion.
- **Hierarchical Reports menu**:
  - `Reports > Open Report > <project folder> > <report>` is built from `internal/library/library.go` and `internal/project/reports.go` (`cmd/pairti-lense/main_menu_reports.go`).
  - Entries are keyed by `(project path, report ID)` so duplicate report IDs or names across open projects remain distinct. Dynamic submenu paths use NUL (`\x00`) as a group separator (`menuGroup`) because NUL cannot appear in file paths.
- **Bundled offline report tools (`lens-1w8`, `lens-1w8.1`)**:
  - `make app` invokes `cmd/lens-bundle-tools` (`internal/report/bundle.go:StageMacTools`) to download and SHA-verify pinned per-architecture releases of Typst (`0.15.1`), Pandoc (`3.14`), and Poppler `pdftoppm` (`unpins/poppler-utils` `26.06.0-1`) into `Lens.app/Contents/MacOS/` alongside redistribution notices in `Contents/Resources/licenses/`.
  - Before signing `Lens.app`, `Makefile` validates each nested binary with `lipo -verify_arch`, asserts `otool -L` references only `/usr/lib/` or `/System/Library/`, signs each nested binary first, and verifies the final bundle with `codesign --verify --strict --deep`.
  - Runtime tool resolution in `internal/report/{typst,pandoc,compile}.go` checks executable-adjacent bundle directories (`locateTool` / `executableDirs`) before falling back to standalone development `PATH` lookup.
  - Headless arm64 offline/relocated verification (restricted `PATH`, denied network and user config reads) is tracked separately from native Finder verification on clean Macs; native Intel Finder verification remains untestable without Intel hardware and must be kept distinct from hosted Intel build/signing checks.
- **Signed GitHub Releases and Homebrew Cask pipeline (`lens-bwn`)**:
  - `.github/workflows/release-macos.yml` triggers on `vMAJOR.MINOR.PATCH` tags and builds native `arm64` (`macos-15`) and `x86_64` (`macos-15-intel`) bundles with `make app VERSION=... DEST=...`.
  - `release/sign-macos.sh` imports `MACOS_CERT_P12_BASE64` into an ephemeral keychain (`apple-tool:,apple:` partition list), signs nested report tools (`typst`, `pandoc`, `pdftoppm`) before `Lens.app` with `--options runtime --timestamp`, verifies with `codesign --verify --deep --strict`, submits a `ditto -c -k --keepParent` archive via `xcrun notarytool submit --wait`, staples/validates with `xcrun stapler`, and runs `spctl --assess --type execute` before packaging `Lens-<tag>-<arch>.zip`.
  - The `publish` job uploads both architecture ZIPs and `SHA256SUMS` to a draft GitHub Release before flipping `--draft=false` so partial failures never expose half-published assets and failed jobs can be safely rerun for the same tag.
  - The `update-cask` job (`concurrency: lens-homebrew-tap`) downloads the published release assets, verifies `SHA256SUMS`, blocks version downgrades via `Gem::Version`, renders `release/pairti-lens.rb.in` into `Casks/pairti-lens.rb` in `Pairti-Pty-Ltd/homebrew-tap`, checks syntax with `ruby -c`, and pushes.
- **System sleep/wake watcher reconciliation (`lens-i3r`)**:
  - `installWakeReconcile` (`cmd/pairti-lense/main_wake_darwin.go`, wired from `cmd/pairti-lense/startup_native.go`) allocates a `LensWakeObserver` Objective-C class via `goffi` and subscribes to `NSWorkspaceDidWakeNotification` on `[NSWorkspace sharedWorkspace].notificationCenter`, calling `s.watch.Reconcile()` after system sleep so missed filesystem notifications are reconciled without idle polling.

## Pitfalls

- **Rebuilding AppKit menus during render crashes the signed app**: Running `refreshMenu()` inside `Pulse.tick` (render thread) throws an AppKit main-thread exception on cold open in the production bundle, even though standalone tests that drive `OnUpdate` directly pass. Always verify menu refreshes under an actual `Pulse` render frame (`TestReportMenuRefreshAfterRender`) and keep AppKit calls in `OnUpdate`.
- **Double-handled macOS shortcuts**: GoGPU's Darwin event loop queues both a physical key event and printable text before forwarding the same `NSEvent` to AppKit. Any native menu key equivalent not filtered by `menuInput` will fire twice (once in AppKit, once in `gogpu/ui`).
- **Demand-driven redraw starvation**: Marking `menusDirty = true` during a draw without requesting a redraw leaves the native menu stale until the next unrelated input event.
- **Duplicate Spotlight and LaunchServices app bundles**: Copying `build/Lens.app` to `~/Applications/Lens.app` (`cp -R`) during `make app` leaves both bundles discoverable by Spotlight (`mdfind`) and `NSWorkspace`. Moving the signed bundle into place (`mv -f "$(APP)" "$(DEST)"`, tested in `6a9e838`) ensures only `~/Applications/Lens.app` is registered and passes `codesign --verify --deep --strict` across first and repeat installs.
- **Mach-O trailing ZIP payload breaks `codesign` on `pdftoppm` (`lens-1w8`)**: The `unpins/poppler-utils` macOS binary appends a ZIP of man pages and aliases after `__LINKEDIT`, which causes `codesign` to reject the binary because `__LINKEDIT` must end at EOF. `stageMacTool` (`internal/report/bundle.go`) parses the Mach-O header and truncates the binary to `linkedit.Offset + linkedit.Filesz` before staging and signing (rendering data lives inside the Mach-O image).
- **Developer ID credentials differ from App Store/TestFlight setups (`lens-bwn`)**: Other Pairti apps (Knox, Become, Refer Assure) use App Store/TestFlight Fastlane distribution rather than Developer ID Application certificates, so local keychains may lack a Developer ID Application identity. Repository Actions secrets (`MACOS_CERT_P12_BASE64`, `MACOS_CERT_PASSWORD`, `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD`, `HOMEBREW_TAP_TOKEN`) and an initialized default branch on `Pairti-Pty-Ltd/homebrew-tap` must be provisioned before tagging a release; Gatekeeper launch, clean installs, and two-version upgrades remain unverified until the first signed release is published.
