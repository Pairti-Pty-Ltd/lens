package edit

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// ReplaceChecked exchanges a staged draft with the actual destination. Checking
// the displaced inode closes the gap between the shell's check and the rename.
// A competing revision stays in a private recovery folder beside the document.
func ReplaceChecked(path, expected, text string) error {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(target), ".lens-save-")
	if err != nil {
		return err
	}
	defer os.Remove(dir) // Only remove an empty directory.
	stage := filepath.Join(dir, filepath.Base(target))
	// Preserve Finder metadata, permissions and ACLs. Clone on APFS and
	// fall back to a metadata-preserving copy on other volumes.
	if err := unix.Clonefile(target, stage, 0); err != nil {
		if !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.EXDEV) {
			return err
		}
		if out, err := exec.Command("/bin/cp", "-p", target, stage).CombinedOutput(); err != nil {
			os.Remove(stage)
			return fmt.Errorf("stage %s: %w (%s)", path, err, out)
		}
	}
	staged, err := os.OpenFile(stage, os.O_WRONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err == nil {
		var info os.FileInfo
		info, err = staged.Stat()
		if err == nil && !info.Mode().IsRegular() {
			err = fmt.Errorf("%s is no longer a regular file", path)
		}
		if err == nil {
			err = staged.Truncate(0)
		}
		if err == nil {
			_, err = staged.WriteString(text)
		}
		err = errors.Join(err, staged.Close())
	}
	if err != nil {
		os.Remove(stage)
		return err
	}
	if err := unix.RenamexNp(stage, target, unix.RENAME_SWAP); err != nil {
		os.Remove(stage)
		return fmt.Errorf("exchange %s: %w", path, err)
	}
	// Read only enough bytes to compare with the expected revision.
	f, err := os.OpenFile(stage, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	matches := false
	if err == nil {
		matches = readerMatches(f, expected)
		f.Close()
	}
	if !matches {
		return fmt.Errorf("concurrent save: draft written to %s; recover the displaced file at %s", path, stage)
	}
	return os.Remove(stage)
}
