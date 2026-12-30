package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/JoseVRueda/jvm/internal/winenv"
	"github.com/JoseVRueda/jvm/internal/winenv/winenvtest"
)

// TestMain keeps every test away from the real environment of this PC.
func TestMain(m *testing.M) {
	nowhere := winenv.Key{Root: registry.CURRENT_USER, Path: `Software\jvm-test-nowhere`}
	windows = windowsSettings{
		user: nowhere, machine: nowhere, notify: func() {},
		policies: winenv.PolicyKeys{MachinePolicy: nowhere, UserPolicy: nowhere, CurrentUser: nowhere, LocalMachine: nowhere},
	}
	os.Exit(m.Run())
}

type fakeWindows struct {
	root     string
	settings windowsSettings
	notified int
}

// fakePC is terminalAPI on a PC with registry keys of its own.
func fakePC(t *testing.T) *fakeWindows {
	t.Helper()
	pc := &fakeWindows{root: terminalAPI(t)}
	pc.settings = windowsSettings{
		user: winenvtest.Key(t), machine: winenvtest.Key(t),
		notify: func() { pc.notified++ },
		policies: winenv.PolicyKeys{
			MachinePolicy: winenvtest.Key(t), UserPolicy: winenvtest.Key(t),
			CurrentUser: winenvtest.Key(t), LocalMachine: winenvtest.Key(t),
		},
	}
	set(t, pc.settings.policies.CurrentUser, "ExecutionPolicy", "RemoteSigned", registry.SZ)
	previous := windows
	windows = pc.settings
	t.Cleanup(func() { windows = previous })
	return pc
}

func set(t *testing.T, key winenv.Key, name, data string, kind uint32) {
	t.Helper()
	if err := key.Set(name, winenv.Value{Data: data, Type: kind, Exists: true}); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, key winenv.Key, name string) winenv.Value {
	t.Helper()
	v, err := key.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// answer is what the user types at the next question.
func answer(t *testing.T, text string) {
	t.Helper()
	previous := stdin
	stdin = strings.NewReader(text)
	t.Cleanup(func() { stdin = previous })
}

func backups(t *testing.T, root string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(root, "backups", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// jdkFolder is a folder outside jvm that holds a java.exe.
func jdkFolder(t *testing.T) (bin string) {
	t.Helper()
	bin = filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "java.exe"), []byte("java"), 0o644); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestDefault(t *testing.T) {
	pc := fakePC(t)
	link := filepath.Join(pc.root, "default")
	session := setUp(t, pc.root)
	jvm(t, "use", zulu21)

	got := jvm(t, "default", "21")

	if !strings.HasPrefix(got, "Default is now "+temurin21+"\n") || !strings.Contains(got, "jvm setup") {
		t.Errorf("default = %q", got)
	}
	leadsTo(t, link, jdkDir(pc.root, temurin21))
	leadsTo(t, session, jdkDir(pc.root, zulu21)) // only new terminals

	set(t, pc.settings.user, "JAVA_HOME", link, registry.SZ)
	if got := jvm(t, "default", "21.0.5"); got != "Default is now "+temurin215+"\n" {
		t.Errorf("default after setup = %q", got)
	}
	leadsTo(t, link, jdkDir(pc.root, temurin215))

	fails(t, "not installed; run: jvm install 17", "default", "17")
	fails(t, "arg", "default")
	leadsTo(t, link, jdkDir(pc.root, temurin215))
}

func TestSetupNeedsADefault(t *testing.T) {
	pc := fakePC(t)
	answer(t, "y\n")
	fails(t, "jvm default", "setup")
	if v := get(t, pc.settings.user, "JAVA_HOME"); v.Exists || pc.notified != 0 {
		t.Errorf("JAVA_HOME %+v, notified %d", v, pc.notified)
	}
}

func TestSetup(t *testing.T) {
	pc := fakePC(t)
	link := filepath.Join(pc.root, "default")
	jvm(t, "default", "21")
	oldHome := winenv.Value{Data: `C:\Program Files\Java\jdk-25`, Type: registry.SZ, Exists: true}
	oldPath := winenv.Value{Data: `%USERPROFILE%\bin;C:\tools`, Type: registry.EXPAND_SZ, Exists: true}
	set(t, pc.settings.user, "JAVA_HOME", oldHome.Data, oldHome.Type)
	set(t, pc.settings.user, "Path", oldPath.Data, oldPath.Type)

	for _, no := range []string{"n\n", "\n", ""} {
		answer(t, no)
		fails(t, "nothing was changed", "setup")
	}
	if get(t, pc.settings.user, "JAVA_HOME") != oldHome || get(t, pc.settings.user, "Path") != oldPath ||
		len(backups(t, pc.root)) != 0 || pc.notified != 0 {
		t.Fatal("changed without confirmation")
	}

	answer(t, "y\n")
	got := jvm(t, "setup")

	for _, want := range []string{oldHome.Data, link, "[y/N]"} {
		if !strings.Contains(got, want) {
			t.Errorf("setup does not show %q:\n%s", want, got)
		}
	}
	if v := get(t, pc.settings.user, "JAVA_HOME"); v.Data != link || v.Type != registry.SZ {
		t.Errorf("JAVA_HOME = %+v", v)
	}
	want := winenv.Value{Data: filepath.Join(link, "bin") + ";" + oldPath.Data, Type: registry.EXPAND_SZ, Exists: true}
	if v := get(t, pc.settings.user, "Path"); v != want {
		t.Errorf("Path = %+v, want %+v", v, want)
	}
	if pc.notified != 1 {
		t.Errorf("notified %d times", pc.notified)
	}

	found := backups(t, pc.root)
	if len(found) != 1 {
		t.Fatalf("backups %q", found)
	}
	data, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]winenv.Value
	if err := json.Unmarshal(data, &saved); err != nil || saved["JAVA_HOME"] != oldHome || saved["Path"] != oldPath {
		t.Errorf("saved %s, %v", data, err)
	}

	answer(t, "")
	if got := jvm(t, "setup"); !strings.Contains(got, "Already set up") {
		t.Errorf("second setup = %q", got)
	}
	if len(backups(t, pc.root)) != 1 || pc.notified != 1 {
		t.Error("the second setup changed something")
	}
}

func TestSetupWithoutUserVariables(t *testing.T) {
	pc := fakePC(t)
	jvm(t, "default", "21")
	answer(t, "yes\n")
	jvm(t, "setup")

	link := filepath.Join(pc.root, "default")
	want := winenv.Value{Data: filepath.Join(link, "bin"), Type: registry.EXPAND_SZ, Exists: true}
	if v := get(t, pc.settings.user, "Path"); v != want {
		t.Errorf("Path = %+v, want %+v", v, want)
	}
	if v := get(t, pc.settings.user, "JAVA_HOME"); v.Data != link {
		t.Errorf("JAVA_HOME = %+v", v)
	}
}

// The system PATH goes before that of the user, and jvm never changes it.
func TestSetupWarnsAboutJavaInTheSystemPath(t *testing.T) {
	pc := fakePC(t)
	other := jdkFolder(t)
	set(t, pc.settings.machine, "Path", other, registry.EXPAND_SZ)
	jvm(t, "default", "21")
	answer(t, "y\n")

	var out, errOut strings.Builder
	code := Run([]string{"setup"}, &out, &errOut)

	if got := errOut.String(); code != 0 || !strings.Contains(got, other) || !strings.Contains(got, "jvm doctor") {
		t.Errorf("setup: code %d, stderr %q", code, got)
	}
	if v := get(t, pc.settings.machine, "Path"); v.Data != other {
		t.Errorf("system Path = %q", v.Data)
	}
}

// doctor runs jvm doctor, which fails when it finds a problem.
func doctor(t *testing.T, wantCode int, want ...string) string {
	t.Helper()
	var out, errOut strings.Builder
	code := Run([]string{"doctor"}, &out, &errOut)
	got := out.String()
	if code != wantCode {
		t.Errorf("doctor: code %d, want %d, stderr %q\n%s", code, wantCode, errOut.String(), got)
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("doctor does not say %q:\n%s", w, got)
		}
	}
	return got
}

// healthyPC is a fakePC after jvm setup.
func healthyPC(t *testing.T) *fakeWindows {
	t.Helper()
	pc := fakePC(t)
	jvm(t, "default", "21")
	answer(t, "y\n")
	jvm(t, "setup")
	return pc
}

func TestDoctorBeforeSetup(t *testing.T) {
	fakePC(t)
	doctor(t, 1, "fix: jvm default", "fix: jvm setup")
}

func TestDoctorAllGood(t *testing.T) {
	pc := healthyPC(t)
	// Written like this it follows the default version too.
	set(t, pc.settings.machine, "Path", `C:\Windows;%JAVA_HOME%\bin`, registry.EXPAND_SZ)
	setUp(t, pc.root)

	got := doctor(t, 0, temurin21)

	if strings.Contains(got, "problem") || strings.Contains(got, "note") {
		t.Errorf("doctor:\n%s", got)
	}
}

func TestDoctorNotes(t *testing.T) {
	pc := healthyPC(t)
	set(t, pc.settings.policies.CurrentUser, "ExecutionPolicy", "Restricted", registry.SZ)

	doctor(t, 0, "note", "Windows PowerShell 5.1", "Restricted", "jvm env")
}

func TestDoctorJavaInTheSystemPath(t *testing.T) {
	pc := healthyPC(t)
	other := jdkFolder(t)
	set(t, pc.settings.machine, "Path", `C:\Windows;`+other, registry.EXPAND_SZ)

	doctor(t, 1, other, "system PATH", "administrator")
}

func TestDoctorJavaBeforeTheDefaultInTheUserPath(t *testing.T) {
	pc := healthyPC(t)
	other := jdkFolder(t)
	bin := filepath.Join(pc.root, "default", "bin")

	set(t, pc.settings.user, "Path", bin+";"+other, registry.EXPAND_SZ)
	doctor(t, 0)

	set(t, pc.settings.user, "Path", other+";"+bin, registry.EXPAND_SZ)
	doctor(t, 1, other, "fix: jvm setup")
}

func TestDoctorDefaultThatIsGone(t *testing.T) {
	healthyPC(t)
	jvm(t, "uninstall", "21.0.13", "--force")

	doctor(t, 1, "no default version", "fix: jvm default")
}
