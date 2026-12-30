package store

import (
	"os"
	"path/filepath"
	"testing"
)

// folder creates a folder that holds one file with its own name.
func folder(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "name"), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func readName(t *testing.T, link string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(link, "name"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSetJunction(t *testing.T) {
	root := t.TempDir()
	// Spaces and non-ASCII letters are common in user folders.
	first, second := folder(t, root, "José Pérez"), folder(t, root, "second")
	link := filepath.Join(root, "link")

	for _, target := range []string{first, second, second} {
		if err := SetJunction(link, target); err != nil {
			t.Fatal(err)
		}
		if got := readName(t, link); got != filepath.Base(target) {
			t.Errorf("link leads to %q, want %q", got, filepath.Base(target))
		}
		if got, err := os.Readlink(link); err != nil || got != target {
			t.Errorf("Readlink = %q, %v, want %q", got, err, target)
		}
	}
	// Retargeting must never delete what the junction used to point to.
	readName(t, first)
}

func TestSetJunctionKeepsRealFolders(t *testing.T) {
	root := t.TempDir()
	target, real := folder(t, root, "target"), folder(t, root, "real")

	if err := SetJunction(real, target); err == nil {
		t.Error("a folder with files was turned into a junction")
	}
	if got := readName(t, real); got != "real" {
		t.Errorf("real folder holds %q", got)
	}
}

func TestSetJunctionNeedsATarget(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "link")

	if err := SetJunction(link, filepath.Join(root, "missing")); err == nil {
		t.Error("junction to a missing folder")
	}
	if _, err := os.Lstat(link); err == nil {
		t.Error("a link was left behind")
	}
}
