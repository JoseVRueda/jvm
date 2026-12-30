package store

import (
	"path/filepath"
	"testing"
)

func TestRoot(t *testing.T) {
	t.Setenv("LOCALAPPDATA", `C:\Users\x\AppData\Local`)

	t.Setenv("JVM_DIR", "")
	got, err := Root()
	if want := filepath.Join(`C:\Users\x\AppData\Local`, "jvm"); err != nil || got != want {
		t.Errorf("Root() = %q, %v, want %q", got, err, want)
	}

	t.Setenv("JVM_DIR", `D:\jdks`)
	if got, err := Root(); err != nil || got != `D:\jdks` {
		t.Errorf("Root() with JVM_DIR = %q, %v", got, err)
	}

	t.Setenv("JVM_DIR", "")
	t.Setenv("LOCALAPPDATA", "")
	if got, err := Root(); err == nil {
		t.Errorf("Root() without LOCALAPPDATA = %q, want error", got)
	}
}
