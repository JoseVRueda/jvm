package spec

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// VersionFile names the file that pins the version of a project.
const VersionFile = ".java-version"

// ErrNoVersionFile means that no folder has a VersionFile.
var ErrNoVersionFile = errors.New("no version given and no " + VersionFile + " file")

// FindVersionFile reads the VersionFile of dir or of its closest parent that has
// one, and returns the spec and the path of the file.
func FindVersionFile(dir string) (Spec, string, error) {
	for current := dir; ; {
		path := filepath.Join(current, VersionFile)
		data, err := os.ReadFile(path)
		if err == nil {
			line, _, _ := strings.Cut(strings.TrimSpace(decodeText(data)), "\n")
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
			return Spec{}, "", fmt.Errorf("%w in %s or its parents", ErrNoVersionFile, dir)
		}
		current = parent
	}
}

// decodeText reads UTF-8 or, as Windows PowerShell 5.1 writes it, UTF-16. The
// byte order mark is removed.
func decodeText(data []byte) string {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	default:
		return strings.TrimPrefix(string(data), "\ufeff")
	}
	units := make([]uint16, len(data)/2-1)
	for i := range units {
		units[i] = order.Uint16(data[2*i+2:])
	}
	return string(utf16.Decode(units))
}
