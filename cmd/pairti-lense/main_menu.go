package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/gogpu/gogpu"
	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
)

// Values used by NSMenuItem.keyEquivalentModifierMask.
const (
	menuShift      = 1 << 17
	menuControl    = 1 << 18
	menuCommandKey = 1 << 20
)

type menuCommand struct {
	group, title, key string
	mods              uintptr
	run               func()
	enabled, checked  func() bool
}

func (c menuCommand) invoke() {
	if c.enabled == nil || c.enabled() {
		c.run()
	}
}

func (s *shell) showingLineNumbers() bool {
	return s.buf != nil && ((s.editing && !s.hideRawNumbers) || (!s.editing && s.formattedNumbers))
}

func (s *shell) menuModal() bool {
	return (s.sheet != nil && s.sheet.Shown()) || (s.rename != nil && s.rename.Shown()) ||
		(s.palette != nil && s.palette.Shown()) || (s.mcpHelp != nil && s.mcpHelp.Shown()) ||
		(s.menu != nil && s.menu.Shown()) || (s.tabMenu != nil && s.tabMenu.Shown())
}

func (s *shell) menuCommands() []menuCommand {
	document := s.editableDocument
	canSplit := func() bool { return document() || s.activePDF() != nil || s.activeImage() != nil }
	split := func() bool { return s.pair != nil && s.pair.Split() }
	tabs := func() bool { return len(s.docs) > 1 }
	tool := func(group, title, name, key string, mods uintptr, checked func() bool) menuCommand {
		return menuCommand{group, title, key, mods, func() { s.onTool(name) }, func() bool { return s.toolAvailable(name) }, checked}
	}
	commands := []menuCommand{
		tool("Lens", "Open Documents in Raw", "Settings", ",", menuCommandKey, func() bool { return s.lib != nil && s.lib.OpenRaw }),
		{"View", "Formatted", "1", menuCommandKey, func() { s.pick("Formatted") }, document, func() bool { return document() && !s.editing }},
		{"View", "Raw", "2", menuCommandKey, func() { s.pick("Raw") }, document, func() bool { return document() && s.editing }},
		tool("View", "Show Line Numbers", "Line numbers", "", 0, s.showingLineNumbers),
		tool("View", "Show Sidebar", "Files", "s", menuCommandKey|menuControl, func() bool { return s.split != nil && s.split.Shown() }),
		tool("View", "Show Outline", "Outline", "", 0, func() bool { return s.railSplit != nil && s.railSplit.Shown() }),
		{"View", "Split Right", "", 0, func() { s.divide(s.focusedIndex(), false) }, canSplit, nil},
		{"View", "Split Down", "", 0, func() { s.divide(s.focusedIndex(), true) }, canSplit, nil},
		{"View", "Close Pane", "", 0, s.closePane, split, nil},
		tool("View", "Show Shell", "Shell", "", 0, func() bool { return s.console != nil && s.console.Open() }),
		{"View", "Link Pane Zoom", "", 0, s.togglePaneZoom, nil, func() bool { return s.paneAt(s.focus).zoom == "" }},
		{"View", "Zoom In", "=", menuCommandKey, func() { s.zoom(1) }, func() bool { return s.paneZoom(s.focus) < theme.ZoomCount()-1 }, nil},
		{"View", "Zoom Out", "-", menuCommandKey, func() { s.zoom(-1) }, func() bool { return s.paneZoom(s.focus) > 0 }, nil},
		{"View", "Larger Images", "", 0, func() { s.scaleImages(1) }, func() bool { return s.imgScaleIndex < theme.ImageScaleCount()-1 }, nil},
		{"View", "Smaller Images", "", 0, func() { s.scaleImages(-1) }, func() bool { return s.imgScaleIndex > 0 }, nil},
		tool("Go", "Back", "Back", "[", menuCommandKey, nil),
		tool("Go", "Forward", "Forward", "]", menuCommandKey, nil),
		{"Go", "Previous Tab", "\t", menuControl | menuShift, func() { s.cycleTab(-1) }, tabs, nil},
		{"Go", "Next Tab", "\t", menuControl, func() { s.cycleTab(1) }, tabs, nil},
		{"Go", "Focus Other Pane", "`", menuControl, func() { s.winCmd('w') }, split, nil},
		{"Go", "Project Files", "", 0, func() { s.goToSidebar(ui.SideFiles) }, nil, nil},
		{"Go", "History", "", 0, func() { s.goToSidebar(ui.SideHistory) }, nil, nil},
	}
	for _, preset := range []theme.ReadingPreset{theme.Configured, theme.Graphite, theme.Paper, theme.HighContrast} {
		label := string(preset)
		if preset == theme.Configured {
			label = "Configured"
		}
		commands = append(commands, menuCommand{group: menuGroup("View", "Reading Theme"), title: label,
			run: func() {
				s.readingPreset = preset
				if s.applyChrome != nil {
					s.applyChrome(s.workspaceTheme())
				}
				s.applyType()
				if s.saveReadingTheme != nil {
					if err := s.saveReadingTheme(label); err != nil {
						s.showMessage("Could not save reading theme: " + err.Error())
					}
				}
				s.redraw()
			},
			checked: func() bool { return s.readingPreset == preset },
		})
	}
	for _, width := range []theme.ReadingWidth{theme.FullWidth, theme.StandardWidth, theme.WideWidth} {
		commands = append(commands, menuCommand{group: menuGroup("View", "Reading Width"), title: width.String(),
			run: func() { s.setReadingWidth(width) }, checked: func() bool { return s.readingWidth == width },
		})
	}
	files := s.fileMenuCommands()
	commands = append(files, commands...)
	commands = append(commands, s.reportMenuCommands()...)
	commands = append(commands, menuCommand{"Help", "Editor Keymap", "", 0, s.openKeymap, nil, nil})
	for i := range commands {
		enabled := commands[i].enabled
		commands[i].enabled = func() bool { return !s.menuModal() && (enabled == nil || enabled()) }
	}
	// Edit commands validate the focused field even while Rename is open.
	return slices.Insert(commands, len(files), s.editMenuCommands()...)
}

func (s *shell) goToSidebar(mode int) {
	if s.split != nil {
		s.split.SetShown(true)
	}
	s.setSide(mode)
	s.saveSession()
}

func (s *shell) cycleTab(step int) {
	if n := len(s.docs); n > 1 {
		s.show((s.focusedIndex() + step + n) % n)
	}
}

func (s *shell) openKeymap() {
	err := openHelpFile("editor-keymap.md")
	if err != nil {
		s.line3.Set("Editor keymap: " + err.Error())
		s.writeFooter()
	}
}

func openHelpFile(name string) error {
	path, err := helpFilePath(name)
	if err != nil {
		return err
	}
	return exec.Command("open", "-a", "TextEdit", path).Run()
}

func helpFilePath(name string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(exe), "..", "Resources", name)
	if !isFile(path) {
		path = filepath.Join("doc", name)
	}
	return filepath.Abs(path)
}

func (s *shell) openMCPGuide() error {
	source, err := helpFilePath("mcp-setup.md")
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	return s.openGuideTab(source, filepath.Join(cache, "pairti-lense", "guides"))
}

// Keep edits outside the signed bundle. A new edition gets its own working copy.
func (s *shell) openGuideTab(source, cache string) error {
	body, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, fmt.Sprintf("%x", sha256.Sum256(body)))
	name := filepath.Base(source)
	path := filepath.Join(dir, name)
	if !isFile(path) {
		if err := os.MkdirAll(cache, 0700); err != nil {
			return err
		}
		tmp, err := os.MkdirTemp(cache, ".guide-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		if err := os.WriteFile(filepath.Join(tmp, name), body, 0600); err != nil {
			return err
		}
		if err := os.Rename(tmp, dir); err != nil && !isFile(path) {
			return err
		}
	}
	s.openPath(path)
	if s.docPath != path {
		return fmt.Errorf("could not open %s", name)
	}
	s.focusDoc()
	return nil
}

// Keep all tabs open when a writer cancels closing an unsaved document.
func (s *shell) canCloseWindow() bool {
	for i := range s.docs {
		if !s.canCloseFile(i) {
			return false
		}
	}
	return true
}

// GoGPU runs OnUpdate on the platform event thread, before OnDraw dispatches
// the UI frame to the render thread. All AppKit menu work belongs here.
func (s *shell) updateNativeCommands(_ float64) {
	if s.quitAsked.Swap(false) && s.quit != nil {
		s.quit()
	}
	if s.refreshMenu != nil {
		s.refreshMenu()
	}
}

func (s *shell) installMenus(app *gogpu.App) {
	s.quit = func() {
		if s.canCloseWindow() {
			app.Quit()
		}
	}
	if runtime.GOOS != "darwin" {
		return
	}
	commands := s.menuCommands()
	app.SetMenu(s.buildNativeMenu(commands))
	var refresh func()
	s.menusDirty = false
	s.refreshMenu = func() {
		if app.PrimaryWindow() == nil {
			return
		}
		if s.menusDirty {
			commands = s.menuCommands()
			app.SetMenu(s.buildNativeMenu(commands))
			refresh = nil
			s.menusDirty = false
		}
		if refresh == nil {
			app.PrimaryWindow().SetOnClose(s.canCloseWindow)
			var err error
			refresh, err = bindMenuItems(commands, func() bool { return s.workspaceTheme().Light() })
			if err != nil {
				log.Printf("menu state: %v", err)
				return
			}
		}
		refresh()
	}
}

// A path component is a native menu title. NUL cannot occur in a file path.
func menuGroup(titles ...string) string { return strings.Join(titles, "\x00") }

func (s *shell) invalidateMenus() {
	s.menusDirty = true
	// A change discovered during a demand-driven draw needs another main
	// loop turn to install the native menu, even when there is no more input.
	s.redraw()
}

func (s *shell) buildNativeMenu(commands []menuCommand) *gogpu.Menu {
	menu := gogpu.NewMenu()
	menu.AddItem(gogpu.MenuItem{Title: "About Lens", Role: gogpu.RoleAbout}).AddSeparator()
	for _, command := range commands {
		if command.group == "Lens" {
			menu.AddItem(gogpu.MenuItem{Title: command.title, Role: gogpu.RolePreferences, Action: func() {
				command.invoke()
				s.redraw()
			}})
		}
	}
	menu.AddSeparator()
	for _, item := range []gogpu.MenuItem{
		{Title: "Services", Role: gogpu.RoleServices}, gogpu.NewSeparator(),
		{Title: "Hide Lens", Role: gogpu.RoleHide}, {Title: "Hide Others", Role: gogpu.RoleHideOthers},
		{Title: "Show All", Role: gogpu.RoleShowAll}, gogpu.NewSeparator(),
		{Title: "Quit Lens", Role: gogpu.RoleQuit, Action: s.quit},
	} {
		menu.AddItem(item)
	}
	groups := map[string]*gogpu.Menu{"": menu}
	for _, command := range commands {
		if command.group == "Lens" {
			continue
		}
		parent := menu
		parts := strings.Split(command.group, "\x00")
		for i, title := range parts {
			path := menuGroup(parts[:i+1]...)
			group := groups[path]
			if group == nil {
				group = gogpu.NewMenuWithTitle(title)
				parent.AddItem(gogpu.MenuItem{Title: title, Submenu: group})
				groups[path] = group
			}
			parent = group
		}
		parent.AddItem(gogpu.MenuItem{Title: command.title, Action: func() {
			command.invoke()
			s.redraw()
		}})
	}
	return menu
}
