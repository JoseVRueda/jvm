package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/JoseVRueda/jvm/internal/winenv"
)

// windowsSettings is what jvm reads and changes outside its own folder.
type windowsSettings struct {
	user, machine winenv.Key
	notify        func()
	policies      winenv.PolicyKeys
}

// Both are replaced by tests.
var (
	windows           = windowsSettings{winenv.User, winenv.Machine, winenv.Notify, winenv.PowerShell51}
	stdin   io.Reader = os.Stdin
)

// variables are the stored values that decide which Java a new program gets.
type variables struct {
	userHome, userPath, machineHome, machinePath winenv.Value
}

func readVariables() (v variables, err error) {
	for _, value := range []struct {
		into *winenv.Value
		key  winenv.Key
		name string
	}{
		{&v.userHome, windows.user, "JAVA_HOME"},
		{&v.userPath, windows.user, "Path"},
		{&v.machineHome, windows.machine, "JAVA_HOME"},
		{&v.machinePath, windows.machine, "Path"},
	} {
		if *value.into, err = value.key.Get(value.name); err != nil {
			return v, err
		}
	}
	return v, nil
}

// expand resolves a PATH entry as a new program would: the JAVA_HOME of this
// terminal may well be another one.
func (v variables) expand(entry string) string {
	home := v.userHome.Data
	if !v.userHome.Exists {
		home = v.machineHome.Data
	}
	const variable = "%JAVA_HOME%"
	if i := strings.Index(strings.ToUpper(entry), variable); i >= 0 && home != "" {
		entry = entry[:i] + home + entry[i+len(variable):]
	}
	return winenv.Expand(strings.Trim(entry, `"`))
}

// otherJava returns the folders of a PATH value that hold a java.exe and are
// searched before bin.
func (v variables) otherJava(path winenv.Value, bin string) []string {
	var found []string
	for _, entry := range winenv.Split(path.Data) {
		dir := v.expand(entry)
		if winenv.SameDir(dir, bin) {
			break
		}
		if info, err := os.Stat(filepath.Join(dir, "java.exe")); err == nil && !info.IsDir() {
			found = append(found, dir)
		}
	}
	return found
}
