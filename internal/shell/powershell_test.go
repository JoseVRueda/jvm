package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	t       *testing.T
	dir     string
	options Options
	log     string
}

// newFixture uses folder names that break naive quoting, and a stand-in for
// jvm.exe that records how and where it was called.
func newFixture(t *testing.T) fixture {
	t.Helper()
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("PowerShell 7 is not installed")
	}
	dir := filepath.Join(t.TempDir(), "José O'Neil $x ’y")
	for _, sub := range []string{"sessions", "a", "b"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := fixture{t: t, dir: dir, log: filepath.Join(t.TempDir(), "calls.log")}
	fake := filepath.Join(dir, "jvm.cmd")
	// The log holds only the folder's last name, which is plain ASCII.
	script := "@echo off\r\nfor %%I in (.) do echo %* in %%~nxI>>\"%JVM_TEST_LOG%\"\r\necho hooked\r\nexit /b 7\r\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	f.options = Options{
		SessionsDir: filepath.Join(dir, "sessions"),
		Session:     filepath.Join(dir, "sessions", "1_new"),
		Executable:  fake,
	}
	return f
}

// run loads the script as a profile does, then runs the commands.
func (f fixture) run(commands string) (output string, calls []string) {
	f.t.Helper()
	script := PowerShell(f.options)
	for _, r := range script {
		if r > 127 {
			f.t.Fatalf("the script must be ASCII, the console may garble %q", r)
		}
	}
	path := filepath.Join(f.t.TempDir(), "env.ps1")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		f.t.Fatal(err)
	}
	load := "Get-Content -Raw $env:JVM_TEST_SCRIPT | Invoke-Expression\n"
	command := exec.Command("pwsh", "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding = [Text.Encoding]::UTF8\n$ErrorActionPreference = 'Stop'\nSet-StrictMode -Version Latest\n"+
			strings.ReplaceAll(commands, "LOAD\n", load))
	command.Dir = f.dir
	command.Env = append(os.Environ(), "JVM_TEST_SCRIPT="+path, "JVM_TEST_LOG="+f.log,
		"PATH="+filepath.Join(f.options.SessionsDir, "9_old", "bin")+";"+os.Getenv("PATH"))
	out, err := command.CombinedOutput()
	if err != nil {
		f.t.Fatalf("pwsh: %v: %s", err, out)
	}
	data, _ := os.ReadFile(f.log)
	os.Remove(f.log)
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			calls = append(calls, strings.TrimSpace(line))
		}
	}
	return string(out), calls
}

func TestEnvironment(t *testing.T) {
	f := newFixture(t)
	out, calls := f.run("LOAD\nSet-Location a\n$env:JVM_SESSION\n$env:JAVA_HOME\n$env:PATH -split ';'\n")

	got := strings.Split(strings.ReplaceAll(strings.TrimSpace(out), "\r", ""), "\n")
	if len(got) < 3 || got[0] != f.options.Session || got[1] != f.options.Session {
		t.Fatalf("JVM_SESSION and JAVA_HOME: %q", got)
	}
	if want := filepath.Join(f.options.Session, "bin"); got[2] != want {
		t.Errorf("first in PATH = %q, want %q", got[2], want)
	}
	if strings.Contains(out, "9_old") {
		t.Error("the PATH kept the session of the parent shell")
	}
	if len(calls) != 0 {
		t.Errorf("calls without --use-on-cd: %q", calls)
	}
}

func TestUseOnCd(t *testing.T) {
	f := newFixture(t)
	f.options.UseOnCd = true
	// Loading twice, as reloading a profile does, must not hook twice.
	out, calls := f.run(`$global:other = 0
$ExecutionContext.SessionState.InvokeCommand.LocationChangedAction = { $global:other++ }
LOAD
LOAD
'loaded'
cmd /c exit 3
Set-Location a
Push-Location ..\b
Set-Location HKCU:\
"code=$LASTEXITCODE other=$other"
`)

	want := []string{
		"use --if-version-file in " + filepath.Base(f.dir),
		"use --if-version-file in " + filepath.Base(f.dir),
		"use --if-version-file in a",
		"use --if-version-file in b",
	}
	// The folder of the fixture is not ASCII, so only its place is checked.
	if len(calls) != len(want) || calls[2] != want[2] || calls[3] != want[3] {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	// What jvm prints during a cd must reach the screen.
	if got := strings.Count(out, "hooked"); got != 4 {
		t.Errorf("jvm output shown %d times, want 4:\n%s", got, out)
	}
	if !strings.Contains(out, "code=3 other=3") {
		t.Errorf("$LASTEXITCODE or the previous hook were lost:\n%s", out)
	}
}
