package store

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// SetJunction makes link a junction to the folder target, which must be a full
// path. An existing junction is retargeted in place, so it never goes missing.
// Junctions, unlike symbolic links, need no privileges.
func SetJunction(link, target string) error {
	if info, err := os.Stat(target); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", target)
	}
	err := os.Mkdir(link, 0o755)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	created := err == nil
	if err := setReparsePoint(link, filepath.Clean(target)); err != nil {
		if created {
			os.Remove(link)
		}
		return fmt.Errorf("cannot link %s to %s: %w", link, target, err)
	}
	return nil
}

func setReparsePoint(link, target string) error {
	path, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)

	data := mountPoint(target)
	var returned uint32
	return windows.DeviceIoControl(handle, windows.FSCTL_SET_REPARSE_POINT, &data[0], uint32(len(data)), nil, 0, &returned, nil)
}

// mountPoint builds the REPARSE_DATA_BUFFER of a junction: the tag and length,
// then where the two names are, then the names themselves, each ended by a zero.
func mountPoint(target string) []byte {
	substitute := utf16.Encode([]rune(`\??\` + target))
	printed := utf16.Encode([]rune(target))
	substituteBytes, printedBytes := 2*len(substitute), 2*len(printed)

	le := binary.LittleEndian
	data := le.AppendUint32(nil, windows.IO_REPARSE_TAG_MOUNT_POINT)
	data = le.AppendUint16(data, uint16(8+substituteBytes+2+printedBytes+2))
	data = le.AppendUint16(data, 0) // reserved
	data = le.AppendUint16(data, 0) // substitute name offset
	data = le.AppendUint16(data, uint16(substituteBytes))
	data = le.AppendUint16(data, uint16(substituteBytes+2)) // print name offset
	data = le.AppendUint16(data, uint16(printedBytes))
	for _, name := range [][]uint16{substitute, printed} {
		for _, unit := range append(name, 0) {
			data = le.AppendUint16(data, unit)
		}
	}
	return data
}
