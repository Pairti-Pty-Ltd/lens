package edit

import (
	"io"
	"os"
)

// WriteFile replaces path with text. The bytes on disk are the buffer.
func WriteFile(path, text string) error {
	return os.WriteFile(path, []byte(text), 0o644)
}

func readerMatches(f *os.File, expected string) bool {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(expected)) {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(len(expected))+1))
	return err == nil && string(b) == expected
}
