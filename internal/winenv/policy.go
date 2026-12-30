package winenv

import "golang.org/x/sys/windows/registry"

// PolicyKeys are where Windows PowerShell 5.1 keeps its execution policy, from
// the one that wins to the one that counts last.
type PolicyKeys struct {
	MachinePolicy, UserPolicy, CurrentUser, LocalMachine Key
}

const (
	groupPolicy = `SOFTWARE\Policies\Microsoft\Windows\PowerShell`
	shellPolicy = `SOFTWARE\Microsoft\PowerShell\1\ShellIds\Microsoft.PowerShell`
)

// PowerShell51 is read from the registry: asking PowerShell itself would also
// report the policy that this process passes on to it.
var PowerShell51 = PolicyKeys{
	MachinePolicy: Key{registry.LOCAL_MACHINE, groupPolicy},
	UserPolicy:    Key{registry.CURRENT_USER, groupPolicy},
	CurrentUser:   Key{registry.CURRENT_USER, shellPolicy},
	LocalMachine:  Key{registry.LOCAL_MACHINE, shellPolicy},
}

// Effective returns the policy that applies to a new terminal.
func (p PolicyKeys) Effective() string {
	for _, key := range []Key{p.MachinePolicy, p.UserPolicy} {
		if key.scriptsOff() {
			return "Restricted"
		}
	}
	for _, key := range []Key{p.MachinePolicy, p.UserPolicy, p.CurrentUser, p.LocalMachine} {
		if v, err := key.Get("ExecutionPolicy"); err == nil && v.Data != "" && v.Data != "Undefined" {
			return v.Data
		}
	}
	return "Restricted" // what Windows does when nothing is set
}

// scriptsOff reports whether a group policy forbids running scripts.
func (k Key) scriptsOff() bool {
	key, err := registry.OpenKey(k.Root, k.Path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	enabled, _, err := key.GetIntegerValue("EnableScripts")
	return err == nil && enabled == 0
}
