package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// VersionFile names the file that pins the version of a project.
const VersionFile = ".java-version"

// FindVersionFile reads the VersionFile of dir or of its closest parent that has
// one, and returns the spec and the path of the file.
func FindVersionFile(dir string) (Spec, string, error) {
	for current := dir; ; {
		path := filepath.Join(current, VersionFile)
		data, err := os.ReadFile(path)
		if err == nil {
			line, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff")), "\n")
			s, err := Parse(line)
			if err != nil {
				return Spec{}, "", fmt.Errorf("%s: %w", path, err)
			}
			return s, path, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return Spec{}, "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return Spec{}, "", fmt.Errorf("no version given and no %s file in %s or its parents", VersionFile, dir)
		}
		current = parent
	}
}
