package store

import (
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
			if strings.HasPrefix(e.Name(), TempPrefix) {
				remove(filepath.Join(versions, distro, e.Name()))
			}
		}
	}
}
