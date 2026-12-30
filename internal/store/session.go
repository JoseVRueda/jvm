package store

import (
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

// A session is the junction that the JAVA_HOME of one terminal points to. Its
// name starts with the process id of the shell, so that it can be removed after
// the terminal is gone.
var sessionPattern = regexp.MustCompile(`^([0-9]+)_[0-9a-z]+$`)

func sessionsDir(root string) string { return filepath.Join(root, "sessions") }

// NewSession reserves a session for the shell with the given process id and
// returns the path of its junction. It links it to target, unless that is empty.
func NewSession(root string, pid int, target string) (string, error) {
	if err := os.MkdirAll(sessionsDir(root), 0o755); err != nil {
		return "", err
	}
	link := filepath.Join(sessionsDir(root), strconv.Itoa(pid)+"_"+strconv.FormatUint(rand.Uint64(), 36))
	if target == "" {
		return link, nil
	}
	return link, SetJunction(link, target)
}

// IsSession reports whether path is where a session junction of root would be.
func IsSession(root, path string) bool {
	return path != "" && strings.EqualFold(filepath.Dir(filepath.Clean(path)), sessionsDir(root)) &&
		sessionPattern.MatchString(filepath.Base(path))
}

// CleanSessions removes the sessions of terminals that no longer exist. It does
// its best, like Clean.
func CleanSessions(root string) {
	entries, _ := os.ReadDir(sessionsDir(root))
	for _, e := range entries {
		match := sessionPattern.FindStringSubmatch(e.Name())
		if match == nil {
			continue
		}
		if pid, err := strconv.Atoi(match[1]); err == nil && !running(pid) {
			// Removing a junction leaves what it points to alone.
			os.Remove(filepath.Join(sessionsDir(root), e.Name()))
		}
	}
}

// running reports whether a process exists. When in doubt, it does.
func running(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER) // no such process
	}
	defer windows.CloseHandle(handle)
	const stillActive = 259
	var code uint32
	return windows.GetExitCodeProcess(handle, &code) != nil || code == stillActive
}
