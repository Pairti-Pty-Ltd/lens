//go:build !darwin

package edit

import (
	"fmt"
	"os"
)

// ReplaceChecked checks the opened file and never recreates a removed path.
func ReplaceChecked(path, expected, text string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if !readerMatches(f, expected) {
		return fmt.Errorf("%s changed during save", path)
	}
	if _, err := f.WriteAt([]byte(text), 0); err != nil {
		return err
	}
	return f.Truncate(int64(len(text)))
}
