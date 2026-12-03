package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"pairti-lense/internal/doc"
)

// desktop.Run drives one Lens widget tree per process. Every window answers
// ownership queries on its AppKit thread, including after its opener quits.
type documentRouter struct {
	dir         string
	socket      *net.UnixListener
	batches     chan []string
	deferred    []string
	firstUpdate bool
	coldPath    string
	requests    chan windowRequest
	failures    chan error
	done        chan struct{}
	wake        func()
	runtime     *menuRuntime
}

type windowMessage struct {
	Path string
	Open bool
}
type windowRequest struct {
	windowMessage
	reply chan int
}

const windowTimeout = 15 * time.Second

func newDocumentRouter(config, windowID string, wake func()) (*documentRouter, error) {
	// sockaddr_un has a short path limit. Scope the directory to this
	// user's Lens configuration, even when HOME is redirected in tests.
	hash := sha256.Sum256([]byte(config))
	dir := fmt.Sprintf("/tmp/lens-open-%d-%x", os.Getuid(), hash[:8])
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return nil, fmt.Errorf("unsafe Lens window directory %s", dir)
	}
	r, err := newMenuRuntime()
	if err != nil {
		return nil, err
	}
	if windowID == "" {
		windowID = rand.Text()
	}
	if !filepath.IsLocal(windowID) || filepath.Base(windowID) != windowID {
		return nil, fmt.Errorf("invalid window identifier")
	}
	path := filepath.Join(dir, windowID+".sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	w := &documentRouter{
		dir: dir, socket: listener, wake: wake, runtime: r, firstUpdate: true,
		batches: make(chan []string, 1), requests: make(chan windowRequest, 16),
		failures: make(chan error, 1), done: make(chan struct{}),
	}
	go w.dispatch()
	go w.serve()
	return w, nil
}

func (w *documentRouter) close() {
	close(w.done)
	w.socket.Close()
}

func (w *documentRouter) serve() {
	for {
		c, err := w.socket.Accept()
		if err != nil {
			return
		}
		go w.handle(c)
	}
}

func (w *documentRouter) handle(c net.Conn) {
	defer c.Close()
	deadline := time.Now().Add(windowTimeout)
	c.SetDeadline(deadline)
	var msg windowMessage
	if err := json.NewDecoder(c).Decode(&msg); err != nil {
		return
	}
	req := windowRequest{msg, make(chan int, 1)}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case w.requests <- req:
		w.wake()
	case <-timer.C:
		return
	case <-w.done:
		return
	}
	select {
	case rank := <-req.reply:
		_ = json.NewEncoder(c).Encode(rank)
	case <-timer.C:
	case <-w.done:
	}
}

func (w *documentRouter) update(s *shell) {
	if w.firstUpdate {
		w.firstUpdate = false
		if len(s.finderOpens) > 0 && len(s.docs) == 0 && len(s.projects) == 0 {
			w.coldPath = s.finderOpens[0]
		}
	}
	if !s.menuModal() {
		for _, path := range w.deferred {
			s.openExternalHere(path)
			w.activate()
		}
		w.deferred = nil
		if len(s.finderOpens) > 0 {
			select {
			case w.batches <- s.finderOpens:
				s.finderOpens = nil
			default: // The worker wakes the platform thread when it takes a batch.
			}
		}
	}
	for {
		select {
		case req := <-w.requests:
			if req.Open {
				if s.menuModal() {
					w.deferred = append(w.deferred, req.Path)
				} else {
					s.openExternalHere(req.Path)
					w.activate()
				}
				req.reply <- 0
			} else {
				req.reply <- w.rank(s, req.Path)
			}
		case err := <-w.failures:
			s.fileError(err)
		default:
			return
		}
	}
}

func (w *documentRouter) rank(s *shell, path string) int {
	path, open := s.externalPath(path)
	if open || slices.Contains(w.deferred, path) {
		return 1 << 30
	}
	if root, _, _ := s.placeOf(path); root != "" {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
		return 2 + len(root)
	}
	if path == w.coldPath && len(s.docs) == 0 && len(s.projects) == 0 {
		w.coldPath = ""
		return 1
	}
	return 0
}

func (w *documentRouter) dispatch() {
	for {
		select {
		case <-w.done:
			return
		case paths := <-w.batches:
			w.wake()
			for _, path := range paths {
				if err := w.route(path); err != nil {
					select {
					case w.failures <- err:
						w.wake()
					case <-w.done:
						return
					}
				}
			}
		}
	}
}

func (w *documentRouter) activate() {
	r := w.runtime
	app := r.send(r.class("NSApplication"), "sharedApplication")
	windows := r.send(app, "windows")
	for i, n := uintptr(0), r.send(windows, "count"); i < n; i++ {
		win := r.send(windows, "objectAtIndex:", i)
		if r.send(win, "canBecomeMainWindow")&1 == 0 || r.send(win, "level") != 0 {
			continue
		}
		if r.send(win, "isMiniaturized")&1 != 0 {
			r.send(win, "deminiaturize:", app)
		}
		r.send(win, "makeKeyAndOrderFront:", app)
		break
	}
	r.send(app, "activateIgnoringOtherApps:", 1)
}

func askWindow(socket string, msg windowMessage) (int, error) {
	c, err := net.DialTimeout("unix", socket, windowTimeout)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(windowTimeout))
	if err = json.NewEncoder(c).Encode(msg); err != nil {
		return 0, err
	}
	var rank int
	err = json.NewDecoder(c).Decode(&rank)
	return rank, err
}

func (w *documentRouter) route(path string) error {
	own := w.socket.Addr().String()
	if !doc.IsMarkdown(path) {
		_, err := askWindow(own, windowMessage{path, true})
		return err
	}
	// Serialize discovery, delivery and child startup across windows. Two
	// simultaneous opens must discover the first window's live buffer.
	lock, err := os.OpenFile(filepath.Join(w.dir, "routing.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	peers, err := filepath.Glob(filepath.Join(w.dir, "*.sock"))
	if err != nil {
		return err
	}
	target := ""
	best := 0
	for _, peer := range peers {
		rank, err := askWindow(peer, windowMessage{Path: path})
		if errors.Is(err, syscall.ECONNREFUSED) {
			// Window IDs are unique. A refused socket belongs to an exited process.
			_ = os.Remove(peer)
			continue
		}
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if rank > best || (rank > 0 && rank == best && peer == own) {
			target, best = peer, rank
		}
	}
	if target != "" {
		_, err = askWindow(target, windowMessage{path, true})
		return err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		_, err = askWindow(own, windowMessage{path, true})
		return err
	}
	return w.launch(path)
}

func (w *documentRouter) launch(path string) error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	windowID := rand.Text()
	args := []string{"--standalone-document", path, windowID}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(bin)))
	cmd := exec.Command(bin, args...)
	if strings.HasSuffix(bundle, ".app") {
		// Let LaunchServices launch and activate the new app instance.
		openArgs := []string{"-n", "-a", bundle}
		if home := os.Getenv("HOME"); home != "" {
			openArgs = append(openArgs, "--env", "HOME="+home)
		}
		cmd = exec.Command("/usr/bin/open", append(append(openArgs, "--args"), args...)...)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func(ch chan<- error) { ch <- cmd.Wait() }(exited)
	socket := filepath.Join(w.dir, windowID+".sock")
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(windowTimeout)
	defer timeout.Stop()
	for {
		select {
		case <-ticker.C:
			if _, err := os.Stat(socket); err == nil {
				_, err = askWindow(socket, windowMessage{path, true})
				return err
			}
		case err := <-exited:
			if err != nil {
				return fmt.Errorf("launch Lens: %w", err)
			}
			exited = nil
		case <-timeout.C:
			return fmt.Errorf("timed out opening %s", path)
		case <-w.done:
			return nil
		}
	}
}
