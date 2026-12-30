package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The catalog is still worth showing when the installed versions are not readable.
func TestLsRemoteWithUnreadableVersions(t *testing.T) {
	root := installAPI(t)
	versions := filepath.Join(root, "versions")
	os.MkdirAll(versions, 0o755)
	deny := os.Getenv("USERNAME") + ":(RD)"
	if out, err := exec.Command("icacls", versions, "/deny", deny).CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
	t.Cleanup(func() { exec.Command("icacls", versions, "/remove:d", os.Getenv("USERNAME")).Run() })

	var out, errOut strings.Builder
	code := Run([]string{"ls-remote"}, &out, &errOut)

	if code != 0 || !strings.Contains(out.String(), "21.0.13+9") || !strings.Contains(errOut.String(), "warning") {
		t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}
