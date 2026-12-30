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
