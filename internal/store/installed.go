package store

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/JoseVRueda/jvm/internal/spec"
)

// metadataFile is kept inside each JDK, so that commands that must work offline
// know what the catalog said about it.
const metadataFile = ".jvm.json"

// Installed is a JDK under the versions folder.
type Installed struct {
	Distro  string
	Version spec.Version
	LTS     bool
	Broken  bool // a link to a folder that no longer exists
}

type metadata struct {
	LTS bool `json:"lts"`
}

// Dir returns the folder of a version.
func Dir(root, distro string, version spec.Version) string {
	return filepath.Join(root, "versions", distro, version.String())
}

// WriteMetadata records in a JDK folder what List reports about it.
func WriteMetadata(dir string, lts bool) error {
	data, err := json.Marshal(metadata{LTS: lts})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, metadataFile), data, 0o644)
}

// List returns the installed JDKs, by distribution and then newest first.
func List(root string) ([]Installed, error) {
	var dirs []string
	distros, err := readDirs(filepath.Join(root, "versions"))
	if err != nil {
		return nil, err
	}
	for _, distro := range distros {
		versions, err := readDirs(filepath.Join(root, "versions", distro))
		if err != nil {
			return nil, err
		}
		for _, name := range versions {
			dirs = append(dirs, filepath.Join(root, "versions", distro, name))
		}
	}

	var installed []Installed
	for _, dir := range dirs {
		version, err := spec.ParseVersion(filepath.Base(dir))
		if err != nil {
			continue
		}
		jdk := Installed{Distro: filepath.Base(filepath.Dir(dir)), Version: version}
		_, statErr := os.Stat(dir)
		jdk.Broken = errors.Is(statErr, fs.ErrNotExist)
		var m metadata
		if data, err := os.ReadFile(filepath.Join(dir, metadataFile)); err == nil && json.Unmarshal(data, &m) == nil {
			jdk.LTS = m.LTS
		}
		installed = append(installed, jdk)
	}
	slices.SortFunc(installed, func(a, b Installed) int {
		return cmp.Or(cmp.Compare(a.Distro, b.Distro), b.Version.Compare(a.Version))
	})
	return installed, nil
}

// readDirs returns the names of the folders in dir, none if it does not exist.
func readDirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		isDir := e.IsDir()
		// A junction is not reported as a folder, but it can be a linked JDK.
		if !isDir && !e.Type().IsRegular() {
			info, err := os.Stat(filepath.Join(dir, e.Name()))
			// A link to nothing is listed too, so that it can be removed.
			isDir = err == nil && info.IsDir() || errors.Is(err, fs.ErrNotExist)
		}
		if isDir {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func defaultLink(root string) string { return filepath.Join(root, "default") }

// IsDefault reports whether the default junction points to the JDK.
func IsDefault(root string, jdk Installed) bool {
	target, err := os.Stat(defaultLink(root))
	if err != nil {
		return false
	}
	dir, err := os.Stat(Dir(root, jdk.Distro, jdk.Version))
	return err == nil && os.SameFile(target, dir)
}

// LeftoverError means that the version was removed, but not everything around
// it could be cleaned up.
type LeftoverError struct{ Err error }

func (e *LeftoverError) Error() string { return "cleaning up: " + e.Err.Error() }

func (e *LeftoverError) Unwrap() error { return e.Err }

var removeAll = os.RemoveAll // replaced by tests

// Remove deletes an installed JDK, and the default junction if it pointed to it.
// A *LeftoverError is returned when the JDK is gone despite the error.
func Remove(root string, jdk Installed) error {
	wasDefault := IsDefault(root, jdk)
	dir := Dir(root, jdk.Distro, jdk.Version)
	gone := fmt.Errorf("%s@%s is not installed; was it just removed?", jdk.Distro, jdk.Version)
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return gone
	}

	// The folder is moved away first: Windows refuses that while a program is
	// running from it, and so no version is ever left half deleted. It stays
	// next to where it was, so that it never has to cross disks.
	trash, err := os.MkdirTemp(filepath.Dir(dir), TempPrefix+"remove-*")
	if err != nil {
		return err
	}
	if err := Rename(dir, filepath.Join(trash, "jdk")); err != nil {
		os.Remove(trash)
		if errors.Is(err, fs.ErrNotExist) {
			return gone
		}
		return fmt.Errorf("cannot remove %s@%s, is it in use? %w", jdk.Distro, jdk.Version, err)
	}

	var leftovers []error
	if wasDefault {
		leftovers = append(leftovers, os.Remove(defaultLink(root)))
	}
	leftovers = append(leftovers, removeAll(trash))
	if err := errors.Join(leftovers...); err != nil {
		return &LeftoverError{err}
	}
	return nil
}
