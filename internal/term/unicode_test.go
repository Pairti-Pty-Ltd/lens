package term

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// feedReads sends each chunk as one pty read, through the same path as the
// reader, then lets the held tail go as the idle timer would.
func feedReads(cols int, chunks ...string) *Session {
	s := &Session{}
	s.attach(newScreen(cols, 4))
	for _, c := range chunks {
		s.mu.Lock()
		s.feed([]byte(c))
		s.mu.Unlock()
	}
	if s.hold != nil {
		s.hold.Stop()
	}
	s.release()
	return s
}

type want struct {
	text  string
	width int
}

func checkRow(t *testing.T, s *Session, row int, cells []want) {
	t.Helper()
	x := 0
	for _, w := range cells {
		c := s.term.CellAt(x, row)
		if c == nil || c.Content != w.text || c.Width != w.width {
			t.Fatalf("cell %d,%d = %+v, want %q width %d; screen %q", x, row, c, w.text, w.width, s.Text())
		}
		x += w.width
	}
}

func TestUTF8SplitAtEveryByte(t *testing.T) {
	for _, r := range []string{"é", "€", "中", "😀"} {
		data := "a" + r + "b"
		width := 1
		if r == "中" || r == "😀" {
			width = 2
		}
		for k := 1; k < len(data); k++ {
			s := feedReads(10, data[:k], data[k:])
			checkRow(t, s, 0, []want{{"a", 1}, {r, width}, {"b", 1}})
		}
	}
}

func TestGraphemeClusterSplitAcrossReads(t *testing.T) {
	for _, tc := range []want{
		{"e\u0301", 1},
		{"👍🏽", 2},
		{"❤\ufe0f", 2},
		{"👨\u200d👩\u200d👧", 2},
		{"🇦🇺", 2},
	} {
		data := tc.text + "x"
		for k := 1; k < len(data); k++ {
			if !utf8.RuneStart(data[k]) {
				continue
			}
			s := feedReads(10, data[:k], data[k:])
			checkRow(t, s, 0, []want{tc, {"x", 1}})
		}
	}
}

func TestWideCharactersTakeTwoCells(t *testing.T) {
	s := feedReads(10, "中文x")
	checkRow(t, s, 0, []want{{"中", 2}, {"文", 2}, {"x", 1}})
	if p := s.term.CursorPosition(); p.X != 5 {
		t.Fatalf("cursor at %d", p.X)
	}
	v := s.View()
	if v.Cells[0].Width != 2 || s.Text() != "中文x" {
		t.Fatalf("view width %d text %q", v.Cells[0].Width, s.Text())
	}
}

func TestMalformedUTF8BecomesReplacement(t *testing.T) {
	s := feedReads(10, "a\xffb\xe2\x82c")
	checkRow(t, s, 0, []want{{"a", 1}, {"\uFFFD", 1}, {"b", 1}, {"\uFFFD", 1}, {"c", 1}})
	// A sequence cut short by a line ending must not eat the carriage return.
	s = feedReads(10, "a\xe2\x82", "\r\nz")
	checkRow(t, s, 0, []want{{"a", 1}, {"\uFFFD", 1}})
	checkRow(t, s, 1, []want{{"z", 1}})
}

func TestUnfinishedRuneWaitsForTheRest(t *testing.T) {
	s := feedReads(10, "a\xe2\x82")
	if s.Text() != "a" || string(s.pending) != "\xe2\x82" {
		t.Fatalf("text %q pending %q", s.Text(), s.pending)
	}
	s.mu.Lock()
	s.feed([]byte("\xac"))
	s.mu.Unlock()
	s.hold.Stop()
	s.release()
	if s.Text() != "a€" {
		t.Fatalf("text %q", s.Text())
	}
}

func TestLongNonASCIIRunStillFlows(t *testing.T) {
	run := strings.Repeat("中", 200)
	s := &Session{}
	s.attach(newScreen(20, 4))
	s.mu.Lock()
	s.feed([]byte(run))
	s.mu.Unlock()
	s.hold.Stop()
	if len(s.pending) > maxHold || !utf8.RuneStart(s.pending[0]) {
		t.Fatalf("held %d bytes", len(s.pending))
	}
}

func TestBoxDrawingAndPowerlineAreOneCell(t *testing.T) {
	s := feedReads(10, "┌─┐│\ue0b0\ue0a0")
	checkRow(t, s, 0, []want{{"┌", 1}, {"─", 1}, {"┐", 1}, {"│", 1}, {"\ue0b0", 1}, {"\ue0a0", 1}})
}

func TestShellEnvGivesAUTF8Locale(t *testing.T) {
	has := func(env []string, kv string) bool {
		for _, e := range env {
			if e == kv {
				return true
			}
		}
		return false
	}
	env := shellEnv([]string{"HOME=/tmp"})
	if !has(env, "TERM=xterm-256color") || (!has(env, "LC_CTYPE=UTF-8") && !has(env, "LC_CTYPE=C.UTF-8")) {
		t.Fatalf("env %q", env)
	}
	env = shellEnv([]string{"LANG=en_AU.UTF-8"})
	for _, e := range env {
		if strings.HasPrefix(e, "LC_CTYPE=") {
			t.Fatalf("chosen locale overridden: %q", env)
		}
	}
}
