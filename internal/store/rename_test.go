package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An antivirus keeps the files of a new folder open for a moment.
func TestRenameWaitsForAFileToBeReleased(t *testing.T) {
	root := t.TempDir()
	from, to := filepath.Join(root, "from"), filepath.Join(root, "to")
	if err := os.Mkdir(from, 0o755); err != nil {
		t.Fatal(err)
	}
	open, err := os.Create(filepath.Join(from, "java.exe"))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(500*time.Millisecond, func() { open.Close() })

	if err := Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

func TestRenameDoesNotWaitWhenItCannotSucceed(t *testing.T) {
	root := t.TempDir()
	from, to := filepath.Join(root, "from"), filepath.Join(root, "to")
	os.Mkdir(from, 0o755)
	os.Mkdir(to, 0o755)

	for name, source := range map[string]string{"taken": from, "missing": filepath.Join(root, "nope")} {
		start := time.Now()
		if err := Rename(source, to); err == nil || time.Since(start) > time.Second {
			t.Errorf("%s: err = %v after %v", name, err, time.Since(start))
		}
	}
}
