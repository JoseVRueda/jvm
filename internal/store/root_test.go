package store

import (
	"path/filepath"
	"testing"
)

// The folder ends up in JAVA_HOME and in junctions, which need full paths.
func TestRootIsAbsolute(t *testing.T) {
	t.Setenv("JVM_DIR", "relative")
	got, err := Root()
	if err != nil || !filepath.IsAbs(got) || filepath.Base(got) != "relative" {
		t.Errorf("Root() = %q, %v", got, err)
	}
}
