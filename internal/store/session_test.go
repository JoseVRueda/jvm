package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// deadPID returns the id of a process that has already finished.
func deadPID(t *testing.T) int {
	t.Helper()
	command := exec.Command("cmd", "/c", "exit")
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	return command.Process.Pid
}

func TestNewSession(t *testing.T) {
	root := t.TempDir()
	jdk := folder(t, root, "jdk")

	first, err := NewSession(root, 42, jdk)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewSession(root, 42, "")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Error("two sessions share a link")
	}
	if !IsSession(root, first) || !IsSession(root, second) {
		t.Errorf("not recognized as sessions: %q, %q", first, second)
	}
	if got := readName(t, first); got != "jdk" {
		t.Errorf("first session leads to %q", got)
	}
	// Without a target there is nothing to link to yet.
	if _, err := os.Lstat(second); err == nil {
		t.Error("a session without a target created a link")
	}
}

func TestIsSession(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{
		"",
		root,
		filepath.Join(root, "default"),
		filepath.Join(root, "sessions"),
		filepath.Join(root, "sessions", "1_a", "bin"),
		filepath.Join(root, "sessions", "..", "default"),
		filepath.Join(t.TempDir(), "sessions", "1_a"),
	} {
		if IsSession(root, path) {
			t.Errorf("IsSession(%q) = true", path)
		}
	}
}

func TestCleanSessions(t *testing.T) {
	root := t.TempDir()
	jdk := folder(t, root, "jdk")
	alive, err := NewSession(root, os.Getpid(), jdk)
	if err != nil {
		t.Fatal(err)
	}
	dead, err := NewSession(root, deadPID(t), jdk)
	if err != nil {
		t.Fatal(err)
	}
	// Whatever jvm did not put there stays.
	other := folder(t, root, filepath.Join("sessions", "notes"))

	CleanSessions(root)

	if _, err := os.Lstat(dead); err == nil {
		t.Error("the session of a finished process was kept")
	}
	readName(t, alive)
	readName(t, other)
	readName(t, jdk)
}
