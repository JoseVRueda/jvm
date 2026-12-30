package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindVersionFile(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, VersionFile)
	// BOM, blank lines and CRLF are what Windows editors produce.
	os.WriteFile(file, []byte("\ufeff\r\n zulu@21 \r\n"), 0o644)

	s, path, err := FindVersionFile(child)
	if err != nil || path != file || s.Distro != "zulu" || s.Version.String() != "21" {
		t.Errorf("got %+v, %q, %v", s, path, err)
	}

	os.WriteFile(filepath.Join(child, VersionFile), []byte("nope"), 0o644)
	if _, _, err := FindVersionFile(child); err == nil || !strings.Contains(err.Error(), filepath.Join(child, VersionFile)) {
		t.Errorf("invalid file: %v", err)
	}
}

func TestFindVersionFileMissing(t *testing.T) {
	if _, _, err := FindVersionFile(t.TempDir()); err == nil || !strings.Contains(err.Error(), VersionFile) {
		t.Errorf("err = %v", err)
	}
}

// Windows PowerShell 5.1 writes UTF-16 when redirecting to a file.
func TestFindVersionFileUTF16(t *testing.T) {
	for name, data := range map[string][]byte{
		"little endian": {0xff, 0xfe, '2', 0, '1', 0, '\r', 0, '\n', 0},
		"big endian":    {0xfe, 0xff, 0, '2', 0, '1', 0, '\n'},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, VersionFile), data, 0o644)

		s, _, err := FindVersionFile(dir)
		if err != nil || s.Version.String() != "21" {
			t.Errorf("%s: %+v, %v", name, s, err)
		}
	}
}
