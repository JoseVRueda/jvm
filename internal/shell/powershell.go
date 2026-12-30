// Package shell writes the scripts that connect a terminal to jvm.
package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Options describe the environment of one terminal.
type Options struct {
	SessionsDir string // where the sessions of all terminals are
	Session     string // the junction of this terminal
	Executable  string // the full path of jvm.exe
	UseOnCd     bool
}

const environment = `$env:JVM_SESSION = %s
$env:JAVA_HOME = $env:JVM_SESSION
$env:PATH = (@(%s) + @($env:PATH -split ';' | Where-Object { $_ -and -not $_.StartsWith(%s, [StringComparison]::OrdinalIgnoreCase) })) -join ';'
`

// The LocationChangedAction event is new in PowerShell 6. It discards output
// unless it is sent to the host.
const useOnCd = `if ($PSVersionTable.PSVersion.Major -ge 6) {
    function global:__jvm_use_on_cd {
        if ($PWD.Provider.Name -ne 'FileSystem') { return }
        $code = Get-Variable -Name LASTEXITCODE -Scope Global -ValueOnly -ErrorAction Ignore
        & %s use --if-version-file | Out-Host
        $global:LASTEXITCODE = $code
    }
    if (-not (Test-Path variable:global:__jvmHooked)) {
        $global:__jvmHooked = $true
        $ExecutionContext.SessionState.InvokeCommand.LocationChangedAction = [Delegate]::Combine(
            $ExecutionContext.SessionState.InvokeCommand.LocationChangedAction,
            [EventHandler[System.Management.Automation.LocationChangedEventArgs]] { __jvm_use_on_cd })
    }
    __jvm_use_on_cd
}
`

// PowerShell returns the script that sets up a terminal. It runs again safely,
// and in a shell started from a terminal that is already set up.
func PowerShell(o Options) string {
	script := fmt.Sprintf(environment, quote(o.Session), quote(filepath.Join(o.Session, "bin")),
		quote(o.SessionsDir+string(os.PathSeparator)))
	if o.UseOnCd {
		script += fmt.Sprintf(useOnCd, quote(o.Executable))
	}
	return script
}

// quote writes a PowerShell string literal in ASCII only: how the output of a
// program is decoded depends on the code page of the console.
func quote(s string) string {
	var b strings.Builder
	b.WriteString("('")
	for _, unit := range utf16.Encode([]rune(s)) {
		switch {
		case unit == '\'':
			b.WriteString("''")
		case unit > 127:
			fmt.Fprintf(&b, "' + [char]%d + '", unit)
		default:
			b.WriteByte(byte(unit))
		}
	}
	b.WriteString("')")
	return b.String()
}
