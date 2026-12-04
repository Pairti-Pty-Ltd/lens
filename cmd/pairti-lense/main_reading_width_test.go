//go:build !js

package main

import (
	"os"
	"path/filepath"
	"testing"

	"pairti-lense/internal/theme"
)

func TestReadingWidthMenuAndRelaunch(t *testing.T) {
	s := testShell()
	path := filepath.Join(t.TempDir(), "settings", "reading-width")
	s.loadReadingWidth(path)
	openNote(t, s, "# A draft\n")
	b := s.buf
	b.InsertText("unsaved")
	b.Place(0, 2)
	before, cursor := b.Text(), b.Cursor()
	cmd := func(title string) menuCommand {
		return reportCommand(t, s, menuGroup("View", "Reading Width"), title)
	}
	if !cmd("Full Width").checked() {
		t.Fatal("missing default")
	}
	for _, width := range []theme.ReadingWidth{theme.StandardWidth, theme.WideWidth, theme.FullWidth} {
		cmd(width.String()).invoke()
		reopened := testShell()
		reopened.loadReadingWidth(path)
		if !cmd(width.String()).checked() || reopened.readingWidth != width || s.buf != b || b.Text() != before || b.Cursor() != cursor || !b.Dirty() {
			t.Fatalf("selecting %v lost preference or edit state", width)
		}
	}
}

func TestReadingThemeMenuAndRelaunch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "reading-theme")
	start := func() *shell {
		s := testShell()
		s.loadReadingTheme(path)
		return s
	}
	s := start()
	group := menuGroup("View", "Reading Theme")
	if !reportCommand(t, s, group, "Configured").checked() {
		t.Fatal("fresh installation must use Configured")
	}
	for _, preset := range []string{"Graphite", "Paper", "High Contrast", "Configured"} {
		reportCommand(t, s, group, preset).invoke()
		s = start()
		if !reportCommand(t, s, group, preset).checked() {
			t.Fatalf("%s was not restored", preset)
		}
	}
	if err := os.WriteFile(path, []byte("retired preset"), 0600); err != nil {
		t.Fatal(err)
	}
	if !reportCommand(t, start(), group, "Configured").checked() {
		t.Fatal("unknown preset must fall back to Configured")
	}
}
