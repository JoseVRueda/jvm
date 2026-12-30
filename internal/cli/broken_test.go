package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBrokenLinkedVersion(t *testing.T) {
	root := installAPI(t)
	target := t.TempDir()
	link := filepath.Join(root, "versions", "temurin", "21.0.13+9")
	os.MkdirAll(filepath.Dir(link), 0o755)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
	os.Remove(target)

	if got := jvm(t, "ls"); got != lines("  temurin@21.0.13+9  broken link") {
		t.Errorf("ls = %q", got)
	}
	if got := jvm(t, "ls-remote", "21"); got != lines("  21  21.0.13+9  LTS (latest)") {
		t.Errorf("ls-remote = %q", got)
	}
	fails(t, "jvm uninstall temurin@21.0.13+9", "install", "21")
	jvm(t, "uninstall", "21")
	jvm(t, "install", "21")
}
