package store

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"time"
)

const (
	renameWait            = 5 * time.Second
	errorSharingViolation = syscall.Errno(32)
)

// Rename moves a folder, waiting for a moment while something holds one of its
// files open: antivirus and indexer do that right after a JDK is extracted.
func Rename(from, to string) error {
	deadline := time.Now().Add(renameWait)
	for {
		err := os.Rename(from, to)
		busy := errors.Is(err, syscall.ERROR_ACCESS_DENIED) || errors.Is(err, errorSharingViolation)
		if !busy || time.Now().After(deadline) {
			return err
		}
		// Windows also denies access when the target exists, which never passes.
		if _, statErr := os.Lstat(to); !errors.Is(statErr, fs.ErrNotExist) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}
