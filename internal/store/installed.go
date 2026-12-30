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
		if e.IsDir() {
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

// Remove deletes an installed JDK, and the default junction if it pointed to it.
func Remove(root string, jdk Installed) error {
	wasDefault := IsDefault(root, jdk)

	// The folder is moved away first: Windows refuses that while a program is
	// running from it, and so no version is ever left half deleted.
	tmp := filepath.Join(root, "tmp")
	if err := os.MkdirAll(tmp, fs.ModePerm); err != nil {
		return err
	}
	trash, err := os.MkdirTemp(tmp, "remove-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(trash)
	if err := os.Rename(Dir(root, jdk.Distro, jdk.Version), filepath.Join(trash, "jdk")); err != nil {
		return fmt.Errorf("cannot remove %s@%s, is it in use? %w", jdk.Distro, jdk.Version, err)
	}

	if wasDefault {
		if err := os.Remove(defaultLink(root)); err != nil {
			return err
		}
	}
	return os.RemoveAll(trash)
}
