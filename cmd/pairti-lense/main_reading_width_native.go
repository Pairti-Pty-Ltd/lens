//go:build !js

package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"pairti-lense/internal/theme"
)

func (s *shell) loadReadingWidth(widthPath string) {
	var label string
	label, s.saveReadingWidth = readingPreference(widthPath)
	s.readingWidth = theme.ParseReadingWidth(label)
}

func (s *shell) loadReadingTheme(path string) {
	var label string
	label, s.saveReadingTheme = readingPreference(path)
	s.readingPreset = theme.ParseReadingPreset(label)
}

func readingPreference(path string) (string, func(string) error) {
	var label string
	if data, err := os.ReadFile(path); err == nil {
		label = strings.TrimSpace(string(data))
	} else if !os.IsNotExist(err) {
		log.Printf("reading preference: %v", err)
	}
	return label, func(label string) error {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.WriteString(label + "\n")
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return os.Rename(f.Name(), path)
	}
}
