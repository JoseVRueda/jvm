// Package winenv reads and changes the environment variables that Windows keeps
// in the registry.
package winenv

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Key is a registry key that holds values.
type Key struct {
	Root registry.Key
	Path string
}

var (
	// User holds the variables of the current user.
	User = Key{registry.CURRENT_USER, "Environment"}
	// Machine holds those of every user. jvm only reads them.
	Machine = Key{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`}
)

// Value is a string value, as it is stored: variables are not expanded.
type Value struct {
	Data   string `json:"data"`
	Type   uint32 `json:"type"` // registry.SZ or registry.EXPAND_SZ
	Exists bool   `json:"exists"`
}

// Get reads a value. A missing value, or key, is not an error.
func (k Key) Get(name string) (Value, error) {
	key, err := registry.OpenKey(k.Root, k.Path, registry.QUERY_VALUE)
	if errors.Is(err, fs.ErrNotExist) {
		return Value{}, nil
	}
	if err != nil {
		return Value{}, err
	}
	defer key.Close()
	data, kind, err := key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return Value{}, nil
	}
	if err != nil {
		return Value{}, fmt.Errorf("cannot read %s: %w", name, err)
	}
	return Value{Data: data, Type: kind, Exists: true}, nil
}

// Set writes a value with the type it has.
func (k Key) Set(name string, v Value) error {
	key, err := registry.OpenKey(k.Root, k.Path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if v.Type == registry.EXPAND_SZ {
		return key.SetExpandStringValue(name, v.Data)
	}
	return key.SetStringValue(name, v.Data)
}

// Expand replaces the %variables% of a string with those of this process.
func Expand(s string) string {
	expanded, err := registry.ExpandString(s)
	if err != nil {
		return s
	}
	return expanded
}

// Split returns the folders of a PATH value, as written.
func Split(path string) []string {
	return slices.DeleteFunc(strings.Split(path, ";"), func(entry string) bool { return entry == "" })
}

// SameDir reports whether two PATH entries name the same folder.
func SameDir(a, b string) bool {
	clean := func(s string) string { return filepath.Clean(Expand(strings.Trim(s, `"`))) }
	return strings.EqualFold(clean(a), clean(b))
}

// Prepend returns path with entry first, and only there. The other entries are
// kept as written.
func Prepend(path, entry string) string {
	var rest []string
	if path != "" {
		rest = slices.DeleteFunc(strings.Split(path, ";"), func(other string) bool {
			return other != "" && SameDir(other, entry)
		})
	}
	return strings.Join(append([]string{entry}, rest...), ";")
}

// Notify tells the running programs, Explorer among them, that the environment
// changed, so that what they start from now on sees it.
func Notify() {
	const (
		broadcast     = 0xffff
		settingChange = 0x001a
		abortIfHung   = 0x0002
	)
	name, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	send.Call(broadcast, settingChange, 0, uintptr(unsafe.Pointer(name)), abortIfHung, 5000, 0)
}
