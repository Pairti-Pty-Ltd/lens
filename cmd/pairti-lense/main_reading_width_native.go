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
	if data, err := os.ReadFile(widthPath); err == nil {
		s.readingWidth = theme.ParseReadingWidth(strings.TrimSpace(string(data)))
	} else if !os.IsNotExist(err) {
		log.Printf("reading width: %v", err)
	}
	s.saveReadingWidth = func(label string) error {
		if err := os.MkdirAll(filepath.Dir(widthPath), 0o755); err != nil {
			return err
		}
		f, err := os.CreateTemp(filepath.Dir(widthPath), ".reading-width-*")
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
		return os.Rename(f.Name(), widthPath)
	}
}
