package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClean(t *testing.T) {
	root := t.TempDir()
	fakeJDK(t, root, "temurin", "21", true)
	old := time.Now().Add(-2 * time.Hour)
	create := func(path string, dir, stale bool) string {
		t.Helper()
		path = filepath.Join(root, path)
		os.MkdirAll(filepath.Dir(path), 0o755)
		var err error
		if dir {
			err = os.MkdirAll(filepath.Join(path, "sub"), 0o755)
		} else {
			err = os.WriteFile(path, nil, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		if stale {
			os.Chtimes(path, old, old)
		}
		return path
	}
	gone := []string{
		create("cache/downloads/a.part", false, true),
		create("versions/temurin/.tmp-install-1", true, true),
	}
	kept := []string{
		create("cache/downloads/b.part", false, false),
		create("versions/temurin/.tmp-install-2", true, false),
		Dir(root, "temurin", version(t, "21")),
	}
	os.Chtimes(kept[2], old, old)

	Clean(root)

	for _, path := range gone {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s was kept", path)
		}
	}
	for _, path := range kept {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s was removed", path)
		}
	}
}

func TestRemoveReportsLeftoversAsSuch(t *testing.T) {
	root := t.TempDir()
	jdk := fakeJDK(t, root, "temurin", "21", true)
	real := removeAll
	removeAll = func(string) error { return errors.New("locked") }
	defer func() { removeAll = real }()

	err := Remove(root, jdk)

	var leftover *LeftoverError
	if !errors.As(err, &leftover) || !strings.Contains(err.Error(), "locked") {
		t.Errorf("err = %v", err)
	}
	if got, _ := List(root); len(got) != 0 {
		t.Errorf("List = %v", names(got))
	}
}

func TestRemoveWhenAlreadyRemoved(t *testing.T) {
	root := t.TempDir()
	jdk := fakeJDK(t, root, "temurin", "21", true)
	if err := Remove(root, jdk); err != nil {
		t.Fatal(err)
	}

	err := Remove(root, jdk)

	if err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("err = %v", err)
	}
}

func TestLinkedVersion(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	os.WriteFile(filepath.Join(elsewhere, "release"), nil, 0o644)
	os.MkdirAll(filepath.Join(root, "versions", "temurin"), 0o755)
	junction(t, Dir(root, "temurin", version(t, "21")), elsewhere)

	got, err := List(root)
	if err != nil || !slices.Equal(names(got), []string{"temurin@21"}) {
		t.Fatalf("List = %v, %v", names(got), err)
	}
	if err := Remove(root, got[0]); err != nil {
		t.Fatal(err)
	}
	if got, _ := List(root); len(got) != 0 {
		t.Errorf("after Remove: %v", names(got))
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "release")); err != nil {
		t.Error("Remove deleted what the junction points to")
	}
}
