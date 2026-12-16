# Pairti Lens

Read and publish the Markdown that you, your editors, and your agents maintain in Git. Open several project folders in Lens, give a local agent the passage you are editing, and preview the exact PDF your report template produces.

Website: [lens.pairti.com.au](https://lens.pairti.com.au/)

![Pairti Lens with a project library, a Markdown note, and a Typst PDF preview](docs/images/lens-screenshot.png)

[Project north stars](doc/concept.md) · [Editor keymap](doc/editor-keymap.md) · [Publishing design](doc/export-plan.md)

## Features

- Project library. Several folders stay open in one window
- The file tree lists one folder at a time and does not open generated trees such as `node_modules` and `.git`. Gitignored names are hidden by default, and a large folder is capped.
- Markdown editing with an outline
- A handy terminal built in, so a shell sits next to the note
- Git history for a document or its project
- Typst PDF preview and export
- Pandoc export to `.docx`
- A lexical search index over open projects
- File watching with reloads after writes settle
- MCP on loopback (`127.0.0.1:47328`) with a bearer token
- MCP tools `document` and `apply_edit`, bound to the focused note

## Requirements

macOS is the documented platform. A build from source needs Go 1.27.5 or later and Make.

The macOS app bundles all three tools below. Packaging verifies the downloaded archives. Installed apps can export and preview offline, including after you move Lens.app. Standalone development builds can download Typst and Pandoc and require a locally available pdftoppm for preview.

| Tool | Used for |
| --- | --- |
| Typst 0.15.1 | Compile PDF reports |
| Poppler 26.06.0 (`pdftoppm`) | Render PDF pages for preview |
| Pandoc 3.14 | Export Word documents |

## Install with Homebrew on macOS

Lens is published as a signed, notarised Homebrew cask in the [Pairti tap](https://github.com/Pairti-Pty-Ltd/homebrew-tap). Run this command to install it.

```sh
brew install --cask pairti-pty-ltd/tap/pairti-lens
```

Open **Lens** from Spotlight. To upgrade to the latest release, run this command.

```sh
brew upgrade --cask pairti-pty-ltd/tap/pairti-lens
```

If Homebrew prompts for tap trust, run `brew trust --cask pairti-pty-ltd/tap/pairti-lens` and retry the install.

## Build and run on macOS

From the repository root, with Go 1.27.5 or later and Make installed:

```sh
make binary
./build/pairti-lense
```

Use `make binary` for native builds and `make test` for Go tests. These targets use Python 3 and patch to prepare a private copy of the pinned renderer with the multi-page glyph fix.

Add a project folder to the library, then select a Markdown file to start reading or editing.

To install the application bundle in `~/Applications/Lens.app`, run `make app`. You can then launch **Lens** from Spotlight.

## Open Markdown files from Finder or Terminal

To make Lens the default app for `.md` files on macOS, install Lens, then follow these steps.

1. In Finder, select any `.md` file.
2. Hold **Command** and press the letter **i** to open **Get Info**. You can also choose **File → Get Info**.
3. Expand **Open with** and choose **Lens**.
4. Click **Change All…** and confirm.

Double-click a Markdown file in Finder or run `open draft.md` in Terminal. To use Lens for a single file with any default app, run `open -a Lens draft.md`.

| File you open | What Lens does |
| --- | --- |
| Already open in Lens | Brings its window and tab forward. Your unsaved edits, cursor position, selection, and undo history are preserved. |
| Inside an open project | Opens a new tab in the project window, expands the folders, selects the file in the sidebar, and focuses the editor. If open project folders are nested, the deepest matching project wins. |
| Outside every open project | Opens a standalone window with no project selected. Its parent folder stays out of the library until you add it. |

## Add a project folder from Terminal

On macOS, run `open -a Lens .` to add the current folder as a project, or use a path such as `open -a Lens ~/writing`. Lens launches if needed. In a running window, the folder appears selected in the Files sidebar and your document tabs stay open.

If a standalone document window receives the request, it adds the folder to its temporary library. To keep the project across launches, choose **File → Open Project Folder** in the main project window.

## Serve Lens in a browser

From the repository root, with Go 1.27.5, Make and Git installed, run:

```sh
make wasm-serve
```

Open `http://localhost:8081/library/` in a WebGPU-capable browser. By default Lens serves tracked Markdown in the current checkout. To serve another checkout, run `make wasm-serve LIBRARY=/srv/writing`. Ctrl-C stops the server. For a build only, run `make wasm`; the browser assets are in `build/wasm/`.

![Lens in a browser, with the project library, menus, and a formatted Markdown document](docs/images/lens-wasm-screenshot.png)

For local import/download, open `http://localhost:8081/local/` and use **File → Import Markdown…**. Edits live in the tab until you download them. This uses the same editor and layout.

On a remote host, forward its loopback port over SSH and open the same URL locally:

```sh
ssh -N -L 127.0.0.1:8081:127.0.0.1:8081 writer@library-host
```

Expand **Library** in the Files sidebar and click a tracked Markdown file. Use the toolbar or **View** menu to switch between Formatted and Raw, split panes or show the outline. Edit the note and choose **File → Save** or use `:w`. A successful save replaces the file in the server checkout. Review the change with `git diff`; commit, pull and push using the repository's normal workflow. Reload the page to refresh the document list.

If two writers open the same revision, the first save succeeds. The second writer sees a conflict and keeps their edits. **File → Download Markdown** keeps a local copy of the draft. Close the tab with **File → Close Tab**, confirm the discard, then reopen the file from the sidebar to load the server revision. Changes already on disk from an external editor or Git operation also invalidate the old revision. Coordinate Git operations with saves: external processes do not share the server's write lock.

Run one Lens server per checkout. It listens on loopback; use SSH accounts with forwarding access for trusted writers. Anyone with access to this port can read and edit the whole exposed library. The server exposes tracked regular UTF-8 Markdown files up to 1 MiB. Untracked documents, symlinks and unresolved index conflicts are excluded. Desktop and WASM both build `./cmd/pairti-lense`. They share the Go shell, project tree, search, tabs, document toolbar, Raw and Formatted editors, split panes, outline, footer and menu command definitions. The browser launcher renders the menu bar and supplies HTTP or import/download storage. Go → History shows the history of the current Markdown file or all currently served Markdown paths on the checked-out branch. Select a commit or changed file to open its read-only diff.

In library mode, choose a saved report under **Reports → Open Report**, then **Reports → Export Report…**. Select a server-installed template and output format. PDF opens in a preview with a download of the same file. Word downloads as DOCX. Exports read saved files from the checkout in report order, so save any edits you want included. The terminal, system file actions, editor loading of relative image assets and per-document permissions still need browser or server support.

## Status

Lens is early. The current version is 0.4.8. WASM support is in progress.

## Licence

Lens is released under the MIT Licence. See [LICENSE](LICENSE).

## Report brand packs

A clean installation offers **Default (pdf)** and **Default (docx)**. Install a pack by copying its directory under the Lens user configuration. On macOS, try the fictional Cedar Studio example from the repository root:

```sh
mkdir -p "$HOME/Library/Application Support/pairti-lense/brands"
cp -Rf testdata/brands/cedar "$HOME/Library/Application Support/pairti-lense/brands/"
```

On Linux the parent is `$XDG_CONFIG_HOME/pairti-lense/brands` (normally `~/.config/pairti-lense/brands`). On Windows it is `%AppData%\pairti-lense\brands`. Reopen the export sheet to see both formats.

The folder name is the saved template ID. Use lowercase letters, digits, hyphens or underscores; `default` is reserved. Keep this name when updating the pack. In `brand.json`, set `version` to 1, a display `label`, a PNG `logo` and a Word `reference` document. Asset paths are relative to the pack. The Word reference supplies its running header and styles; set the matching PDF header in `header`. The manifest supplies the disclosure and licence for both formats. Optional `stylePrefix` selects Word style names, `logoWidth` is in millimetres, and `fonts/` holds optional Typst fonts with their redistribution notices. See the [example manifest](testdata/brands/cedar/brand.json).
