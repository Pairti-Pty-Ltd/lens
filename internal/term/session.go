// Package term runs the user's shell in a pseudoterminal.
package term

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// Session is one interactive shell. The screen is a cell grid, not a log.
type Session struct {
	mu             sync.Mutex
	f              *os.File
	cmd            *exec.Cmd
	term           *vt.Emulator
	cols           int
	rows           int
	gen            atomic.Uint64
	exited         atomic.Bool
	cwd            string
	mark           string
	wake           func()
	writeMu        sync.Mutex
	bracketedPaste bool
	toPty          chan []byte
	pending        []byte
	hold           *time.Timer
}

// holdDelay is how long a tail that could still join a grapheme cluster waits
// for the next read before it is drawn on its own. It is well under a frame.
const holdDelay = 5 * time.Millisecond

// maxHold bounds the held tail, so a long run of non-ASCII text still flows.
const maxHold = 64

// Start launches $SHELL, or /bin/sh, with its working directory at dir.
func Start(dir string, wake func()) (*Session, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	args := []string{"-i"}
	if runtime.GOOS == "darwin" {
		switch filepath.Base(shell) {
		case "zsh", "bash", "fish":
			args = []string{"-l", "-i"}
		}
	}
	cmd := exec.Command(shell, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = shellEnv(cmd.Environ())
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 24})
	if err != nil {
		return nil, err
	}
	s := &Session{
		f: f, cmd: cmd, wake: wake, cols: 80, rows: 24,
		toPty: make(chan []byte, 64),
	}
	s.attach(newScreen(80, 24))
	// Replies are an unbuffered pipe. The reader only queues them. A second
	// loop writes the pty, so a slow write cannot stall the parser while the
	// screen lock is held. That stall is the beach ball.
	go s.pumpPty()
	go s.reply()
	go s.read()
	go func() {
		_ = cmd.Wait()
		s.exited.Store(true)
	}()
	return s, nil
}

// shellEnv is the environment for the shell. An app opened from Finder or
// Spotlight has no locale set, and a shell in the C locale treats every
// non-ASCII byte as a separate character. A UTF-8 character type is added
// only when no locale variable is set, so a chosen locale is kept.
func shellEnv(environ []string) []string {
	env := append(environ[:len(environ):len(environ)], "TERM=xterm-256color", "COLORTERM=truecolor")
	for _, kv := range environ {
		for _, name := range []string{"LC_ALL=", "LC_CTYPE=", "LANG="} {
			if len(kv) > len(name) && kv[:len(name)] == name {
				return env
			}
		}
	}
	if runtime.GOOS == "darwin" {
		return append(env, "LC_CTYPE=UTF-8")
	}
	return append(env, "LC_CTYPE=C.UTF-8")
}

// Exited reports whether the shell process has finished.
func (s *Session) Exited() bool { return s.exited.Load() }

// Write sends keystrokes to the shell.
func (s *Session) Write(p []byte) {
	s.writePty(p)
}

// Paste writes one PTY message, respecting the mode requested by the foreground program.
func (s *Session) Paste(text string) {
	s.mu.Lock()
	bracketed := s.bracketedPaste
	s.mu.Unlock()
	if bracketed {
		text = ansi.BracketedPasteStart + text + ansi.BracketedPasteEnd
	}
	s.writePty([]byte(text))
}

func (s *Session) writePty(p []byte) {
	if s == nil || s.f == nil || len(p) == 0 {
		return
	}
	s.writeMu.Lock()
	_, _ = s.f.Write(p)
	s.writeMu.Unlock()
}

// Resize tells the emulator and the process the grid size.
func (s *Session) Resize(cols, rows int) {
	if s == nil || s.term == nil {
		return
	}
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cols == s.cols && rows == s.rows {
		return
	}
	s.cols, s.rows = cols, rows
	s.term.Resize(cols, rows)
	if s.f != nil {
		_ = pty.Setsize(s.f, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	}
}

// Close stops the shell.
func (s *Session) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.hold != nil {
		s.hold.Stop()
	}
	s.mu.Unlock()
	if s.term != nil {
		_ = s.term.Close()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	if s.f != nil {
		_ = s.f.Close()
	}
}

func (s *Session) read() {
	tmp := make([]byte, 4096)
	for {
		n, err := s.f.Read(tmp)
		if n > 0 {
			s.mu.Lock()
			s.feed(tmp[:n])
			s.mu.Unlock()
			s.notify()
		}
		if err != nil {
			s.mu.Lock()
			s.emit(s.pending)
			s.pending = nil
			s.mu.Unlock()
			s.notify()
			return
		}
	}
}

func (s *Session) notify() {
	if s.wake != nil {
		s.wake()
	}
}

// feed passes pty output to the emulator. The caller holds s.mu.
//
// The emulator ends a grapheme cluster at the end of every write, so a read
// that stops inside one (e and U+0301, an emoji and its skin tone, VS16 or a
// ZWJ partner) would split it across two cells. The tail that could still
// grow is held back until the next read, or until holdDelay passes.
func (s *Session) feed(p []byte) {
	data := append(s.pending, p...)
	cut := holdFrom(data)
	s.emit(data[:cut])
	s.pending = append([]byte(nil), data[cut:]...)
	if len(s.pending) == 0 {
		return
	}
	if s.hold == nil {
		s.hold = time.AfterFunc(holdDelay, s.release)
	} else {
		s.hold.Reset(holdDelay)
	}
}

// release draws a held tail once no more output has arrived. An unfinished
// UTF-8 sequence stays held: its remaining bytes may still be on the way.
func (s *Session) release() {
	s.mu.Lock()
	p := s.pending
	cut := len(p)
	for i := len(p) - 1; i >= 0 && i >= len(p)-utf8.UTFMax; i-- {
		if utf8.RuneStart(p[i]) {
			if !utf8.FullRune(p[i:]) {
				cut = i
			}
			break
		}
	}
	s.emit(p[:cut])
	s.pending = append([]byte(nil), p[cut:]...)
	s.mu.Unlock()
	s.notify()
}

// emit writes complete output to the emulator. Malformed UTF-8 becomes
// U+FFFD, because the parser otherwise drops the bad byte and swallows the
// character after it, which can be a carriage return. The caller holds s.mu.
func (s *Session) emit(p []byte) {
	if len(p) == 0 {
		return
	}
	if !utf8.Valid(p) {
		p = bytes.ToValidUTF8(p, []byte("\uFFFD"))
	}
	_, _ = s.term.Write(p)
	s.gen.Add(1)
}

// holdFrom is where the tail of p that could still join the next read
// begins. That is the run of non-ASCII bytes at the end with the printable
// ASCII character before it, or a final printable ASCII character, which a
// combining mark could still follow.
func holdFrom(p []byte) int {
	i := len(p)
	for i > 0 && p[i-1] >= utf8.RuneSelf {
		if len(p)-i >= maxHold {
			for i < len(p) && !utf8.RuneStart(p[i]) {
				i++
			}
			return i
		}
		i--
	}
	if i > 0 && p[i-1] >= ' ' && p[i-1] < 0x7f {
		i--
	}
	return i
}

// reply drains terminal answers off the unbuffered pipe. It must not write
// the pty itself: that write can block, and the parser is waiting on this read.
func (s *Session) reply() {
	buf := make([]byte, 4096)
	for {
		n, err := s.term.Read(buf)
		if n > 0 {
			b := append([]byte(nil), buf[:n]...)
			s.toPty <- b
		}
		if err != nil {
			close(s.toPty)
			return
		}
	}
}

func (s *Session) pumpPty() {
	for b := range s.toPty {
		s.writePty(b)
	}
}
