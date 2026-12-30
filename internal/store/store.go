// Package store knows where jvm keeps its files.
package store

import (
	"errors"
	"os"
	"path/filepath"
)

// Root returns the jvm folder: JVM_DIR if set, else %LOCALAPPDATA%\jvm.
func Root() (string, error) {
	if dir := os.Getenv("JVM_DIR"); dir != "" {
		return dir, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return "", errors.New("LOCALAPPDATA is not set; set JVM_DIR instead")
	}
	return filepath.Join(local, "jvm"), nil
}
