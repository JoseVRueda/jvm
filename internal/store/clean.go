package store

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TempPrefix starts the name of the work folders inside a distribution folder.
// They are not versions, so List skips them.
const TempPrefix = ".tmp-"

// staleAge is far longer than extracting or deleting a JDK takes.
const staleAge = time.Hour

// lockName is the file that marks a work folder as being in use.
const lockName = ".lock"

// Lock marks a work folder as in use until the result is closed. Windows does
// not let an open file be removed, so Clean can tell, and the mark goes away by
// itself if the process dies.
func Lock(dir string) (io.Closer, error) {
	return os.Create(filepath.Join(dir, lockName))
}

// abandoned reports whether nothing holds the lock of a work folder.
func abandoned(dir string) bool {
	err := os.Remove(filepath.Join(dir, lockName))
	return err == nil || errors.Is(err, fs.ErrNotExist)
}

// Clean removes what a killed process left behind. It does its best: whatever
// cannot be removed now is tried again the next time.
func Clean(root string) {
	remove := func(path string) {
		// A download in progress keeps writing, so it never looks stale.
		if info, err := os.Lstat(path); err == nil && time.Since(info.ModTime()) > staleAge {
			os.RemoveAll(path)
		}
	}

	downloads := filepath.Join(root, "cache", "downloads")
	entries, _ := os.ReadDir(downloads)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			remove(filepath.Join(downloads, e.Name()))
		}
	}

	versions := filepath.Join(root, "versions")
	distros, _ := readDirs(versions)
	for _, distro := range distros {
		entries, _ := os.ReadDir(filepath.Join(versions, distro))
		for _, e := range entries {
			// The age alone is not enough for an install: the PC may have
			// been asleep in the middle of it.
			if strings.HasPrefix(e.Name(), TempPrefix) && (!e.IsDir() || abandoned(filepath.Join(versions, distro, e.Name()))) {
				remove(filepath.Join(versions, distro, e.Name()))
			}
		}
	}
}
