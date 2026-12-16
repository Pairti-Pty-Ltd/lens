//go:build !js && !lensperf

// Pairti Lens build 0: several project folders, one rendered Markdown file.
package main

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gogpu/gg"
	_ "github.com/gogpu/gg/gpu"

	"github.com/gogpu/gogpu"
	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/desktop"
	"github.com/gogpu/ui/theme/material3"
	"github.com/gogpu/ui/widget"

	"pairti-lense/internal/agent"
	"pairti-lense/internal/diagram"
	"pairti-lense/internal/diagram/mermaid"
	"pairti-lense/internal/doc"
	"pairti-lense/internal/index"
	"pairti-lense/internal/library"
	"pairti-lense/internal/report"
	"pairti-lense/internal/session"
	"pairti-lense/internal/theme"
	"pairti-lense/internal/ui"
	"pairti-lense/internal/watch"
)

// openSearchIndex opens the per-project cache. A cache failure keeps the process on the memory index.
func openSearchIndex() *index.Index {
	dir, err := index.Dir()
	if err != nil {
		log.Printf("search index: %v", err)
		dir = filepath.Join(os.TempDir(), "pairti-lense", "index")
	}
	idx, err := index.Open(dir)
	if err != nil {
		log.Printf("search index: %v", err)
		return index.New()
	}
	return idx
}

func main() {
	preferLinuxTextMode()
	diagram.Register(mermaid.New())
	if _, err := ui.RegisterShellFace(); err != nil {
		log.Printf("shell font: %v", err)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		log.Printf("config dir: %v", err)
		configDir = os.TempDir()
	}
	standalone := len(os.Args) == 4 && os.Args[1] == "--standalone-document"
	windowID := ""
	if standalone {
		windowID = os.Args[3]
	}
	windowGroup := configDir
	if standalone {
		// Give this window its own library, session and MCP endpoint.
		dir, err := os.MkdirTemp("", "lens-document-*")
		if err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(dir)
		configDir = dir
	}
	libPath := filepath.Join(configDir, "pairti-lense", "library.json")
	lib, err := library.Load(libPath)
	if err != nil {
		log.Printf("library: %v", err)
		quarantine(libPath, err)
		lib = &library.Library{}
	}
	themePath := filepath.Join(windowGroup, "pairti-lense", "theme.json")
	loaded, err := theme.Load(themePath)
	if err != nil {
		log.Printf("theme: %v", err)
		quarantine(themePath, err)
		loaded = theme.Pairti()
	}
	savedZoom, err := theme.ReadZoom(themePath)
	if err != nil {
		log.Printf("zoom: %v", err)
		savedZoom = ""
	}
	savedImgScale, err := theme.ReadImageScale(themePath)
	if err != nil {
		log.Printf("imageScale: %v", err)
		savedImgScale = ""
	}
	imgScaleIndex := theme.ImageScaleIndex(savedImgScale)
	base := loaded
	zoomIndex := theme.ZoomIndex("100%")
	if savedZoom != "" {
		base = theme.WithPairtiType(loaded)
		zoomIndex = theme.ZoomIndex(savedZoom)
	} else {
		zoomIndex = theme.NearestZoom(loaded.Body)
		base = theme.WithPairtiType(loaded)
	}
	k, fit := theme.ZoomScale(zoomIndex)
	if fit {
		k = 1
	}
	look := base.Scale(k)

	s := &shell{
		lib:           lib,
		libPath:       libPath,
		look:          look,
		base:          base,
		zoomIndex:     zoomIndex,
		themePath:     themePath,
		cache:         map[string][]doc.DirEntry{},
		expanded:      map[string]bool{},
		documentPane:  documentPane{active: -1},
		histAt:        -1,
		sessionPath:   filepath.Join(configDir, "pairti-lense", "session.json"),
		idx:           openSearchIndex(),
		imgScaleIndex: imgScaleIndex,
	}
	s.loadReadingTheme(filepath.Join(windowGroup, "pairti-lense", "reading-theme"))
	s.loadReadingWidth(filepath.Join(windowGroup, "pairti-lense", "reading-width"))
	gogpuApp := gogpu.NewApp(gogpu.DefaultConfig().
		WithTitle("Lens").
		WithAppName("Lens").
		WithSize(1200, 800))
	s.wake = gogpuApp.RequestRedraw
	s.rescan()
	if st, err := session.Load(s.sessionPath); err != nil {
		log.Printf("session: %v", err)
		quarantine(s.sessionPath, err)
	} else {
		s.boot = st

	}
	s.console = ui.NewConsole()
	s.initWidgets()
	m3 := material3.NewDark(widget.Hex(s.look.Accent))
	s.watch = watch.New(gogpuApp.RequestRedraw)
	defer s.watch.Close()
	if err := installWakeReconcile(s.watch.Reconcile); err != nil {
		log.Printf("wake observer: %v", err)
	}
	s.syncWatch()
	s.diagramWorker = ui.NewDiagramWorker(s.wake)
	defer s.diagramWorker.Close()
	report.WatchTransfer(s.wake)
	go func() {
		if _, err := report.Bin(); err != nil {
			log.Printf("typst: %v", err)
		}
	}()
	s.agent = agent.NewHub(gogpuApp.RequestRedraw)
	if err := s.listenMCP(filepath.Join(configDir, "pairti-lense", "mcp.json"), standalone); err != nil {
		log.Printf("mcp: %v", err)
		s.mcpErr = err.Error()
	}
	s.noteMCP()
	// One sample. The 4x color and stencil targets are the size of the window
	// and do not antialias the text. This has to be set before the first canvas.
	gg.SetAcceleratorMaxSampleCount(1)
	uiApp := app.New(
		app.WithWindowProvider(gogpuApp),
		app.WithPlatformProvider(gogpuApp),
		app.WithEventSource(s.menuEventSource(gogpuApp.EventSource())),
		app.WithTheme(m3.AsTheme()),
	)
	s.menuContext = uiApp.Window().Context()
	s.clipboard = gogpuApp
	uiApp.SetRoot(ui.NewPulse(s.build(), s.tick))

	s.files = fileActions{pick: gogpuApp.ShowOpenFileDialog, newPath: gogpuApp.ShowSaveFileDialog, reveal: revealPath, confirmClose: confirmFileClose}
	if standalone {
		s.openExternalHere(os.Args[2])
	}
	router, err := newDocumentRouter(windowGroup, windowID, gogpuApp.RequestRedraw)
	if err != nil {
		log.Printf("document routing: %v", err)
	}
	if router != nil {
		defer router.close()
	}
	if err := installFinderOpen(func(path string) {
		s.finderOpens = append(s.finderOpens, path)
		s.redraw()
	}); err != nil {
		log.Printf("Finder open: %v", err)
	}
	s.installMenus(gogpuApp)
	var heapOnce sync.Once
	gogpuApp.OnUpdate(func(dt float64) {
		heapOnce.Do(func() {
			path := os.Getenv("LENS_HEAP")
			if path == "" {
				return
			}
			// The indexer walks every library root after restore. Wait until
			// that walk finishes, or 3 minutes, so the profile is the launch heap.
			go func() {
				deadline := time.Now().Add(3 * time.Minute)
				for s.indexRun.running() && time.Now().Before(deadline) {
					time.Sleep(200 * time.Millisecond)
				}
				if err := writeHeapProfile(path); err != nil {
					log.Printf("heap profile: %v", err)
				}
			}()
		})
		if router != nil {
			router.update(s)
		} else if !s.menuModal() && len(s.finderOpens) > 0 {
			paths := s.finderOpens
			s.finderOpens = nil
			for _, path := range paths {
				s.openExternalHere(path)
			}
		}
		s.updateNativeCommands(dt)
	})
	tray := startTray(gogpuApp, func() {
		s.mcpAsk.Store(true)
		if s.wake != nil {
			s.wake()
		}
	}, func() {
		s.quitAsked.Store(true)
		gogpuApp.RequestRedraw()
	})
	if tray != nil {
		defer tray.Remove()
	}
	defer s.closeDiff()
	defer func() {
		if s.console != nil {
			s.console.Close()
		}
		if s.mcpSrv != nil {
			_ = s.mcpSrv.Close()
		}
	}()

	if err := desktop.Run(gogpuApp, uiApp); err != nil {
		log.Fatal(err)
	}
	_ = s.lib.Save(s.libPath)
	s.saveSession()
}
