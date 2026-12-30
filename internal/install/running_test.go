package install

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/JoseVRueda/jvm/internal/store"
)

// A PC can sleep for hours in the middle of an install, and another jvm that
// runs then must not take its work for leftovers.
func TestCleanSparesARunningInstall(t *testing.T) {
	jdk := zipFile(t, "jdk/bin/java.exe", "jdk/release")
	r := request(t, serve(t, map[string][]byte{"/jdk.zip": jdk})+"/jdk.zip")
	r.AllowUnverified = true
	root := filepath.Dir(filepath.Dir(filepath.Dir(r.Dest)))
	r.Finish = func(string) error {
		work, err := filepath.Glob(filepath.Join(filepath.Dir(r.Dest), store.TempPrefix+"*"))
		if err != nil || len(work) != 1 {
			t.Fatalf("work folders: %v, %v", work, err)
		}
		old := time.Now().Add(-2 * time.Hour)
		if err := os.Chtimes(work[0], old, old); err != nil {
			t.Fatal(err)
		}
		store.Clean(root)
		return nil
	}

	if err := Install(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"bin/java.exe", "release"} {
		if _, err := os.Stat(filepath.Join(r.Dest, file)); err != nil {
			t.Error(err)
		}
	}
}
