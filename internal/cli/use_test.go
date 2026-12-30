package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JoseVRueda/jvm/internal/store"
)

const (
	temurin21  = "temurin@21.0.13+9"
	temurin215 = "temurin@21.0.5+11"
	zulu21     = "zulu@21.0.13+9"
)

// terminalAPI is installAPI with three JDKs installed and no Java set up.
func terminalAPI(t *testing.T) (root string) {
	t.Helper()
	root = installAPI(t)
	for _, version := range []string{"21", "21.0.5", "zulu@21"} {
		jvm(t, "install", version)
	}
	t.Setenv("JAVA_HOME", "")
	t.Setenv("JVM_SESSION", "")
	return root
}

func jdkDir(root, name string) string {
	distro, version, _ := strings.Cut(name, "@")
	return filepath.Join(root, "versions", distro, version)
}

// sessions returns the junctions that jvm env created.
func sessions(t *testing.T, root string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(root, "sessions", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// setUp does what the profile of a terminal does.
func setUp(t *testing.T, root string) (session string) {
	t.Helper()
	session, err := store.NewSession(root, os.Getpid(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("JVM_SESSION", session)
	t.Setenv("JAVA_HOME", session)
	return session
}

func leadsTo(t *testing.T, session, want string) {
	t.Helper()
	if got, err := os.Readlink(session); err != nil || got != want {
		t.Errorf("session leads to %q, %v, want %q", got, err, want)
	}
}

func TestEnvStartsOnTheDefault(t *testing.T) {
	root := terminalAPI(t)
	link := filepath.Join(root, "default")
	if err := store.SetJunction(link, jdkDir(root, temurin215)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_HOME", jdkDir(root, zulu21))

	script := jvm(t, "env", "--shell", "powershell")

	found := sessions(t, root)
	if len(found) != 1 || !strings.Contains(script, filepath.Base(found[0])) {
		t.Fatalf("sessions %q, script:\n%s", found, script)
	}
	// The JDK itself, not the default link: changing the default later must not
	// change terminals that are already open.
	leadsTo(t, found[0], jdkDir(root, temurin215))
	if strings.Contains(script, "LocationChangedAction") {
		t.Error("hook without --use-on-cd")
	}
}

func TestEnvWithoutDefaultKeepsJavaHome(t *testing.T) {
	root := terminalAPI(t)
	t.Setenv("JAVA_HOME", jdkDir(root, zulu21))

	script := jvm(t, "env", "--use-on-cd")

	leadsTo(t, sessions(t, root)[0], jdkDir(root, zulu21))
	if !strings.Contains(script, "LocationChangedAction") {
		t.Error("no hook with --use-on-cd")
	}
}

// A shell opened from a terminal inherits its session as JAVA_HOME.
func TestEnvInANestedShell(t *testing.T) {
	root := terminalAPI(t)
	parent := setUp(t, root)
	jvm(t, "use", temurin215)

	jvm(t, "env")

	for _, session := range sessions(t, root) {
		if session != parent {
			leadsTo(t, session, jdkDir(root, temurin215))
		}
	}
	if got := len(sessions(t, root)); got != 2 {
		t.Errorf("%d sessions, want 2", got)
	}
}

func TestEnvWithoutAnyJava(t *testing.T) {
	root := terminalAPI(t)
	t.Setenv("JAVA_HOME", t.TempDir()) // not a JDK

	script := jvm(t, "env")

	if !strings.Contains(script, "$env:JAVA_HOME") {
		t.Errorf("script:\n%s", script)
	}
	if found := sessions(t, root); len(found) != 0 {
		t.Errorf("sessions %q", found)
	}
}

func TestEnvOtherShell(t *testing.T) {
	installAPI(t)
	fails(t, "only powershell", "env", "--shell", "bash")
}

func TestUse(t *testing.T) {
	root := terminalAPI(t)
	session := setUp(t, root)

	for _, step := range []struct{ arg, want string }{
		{"21", temurin21},
		{"21.0.5", temurin215},
		{"zulu@21", zulu21},
		{"lts", temurin21},
	} {
		if got := jvm(t, "use", step.arg); got != "Using "+step.want+"\n" {
			t.Errorf("use %s = %q", step.arg, got)
		}
		leadsTo(t, session, jdkDir(root, step.want))
		if got := jvm(t, "current"); got != step.want+"\n" {
			t.Errorf("current after use %s = %q", step.arg, got)
		}
	}
	want := lines("  "+temurin21+"  LTS", "  "+temurin215+"  LTS", "  zulu@21.0.13+9     LTS")
	want = strings.Replace(want, "  "+temurin21, "* "+temurin21, 1)
	if got := jvm(t, "ls"); got != want {
		t.Errorf("ls = %q, want %q", got, want)
	}

	fails(t, "not installed; run: jvm install 17", "use", "17")
	leadsTo(t, session, jdkDir(root, temurin21))

	// The folder of the sessions may be deleted by hand.
	if err := os.RemoveAll(filepath.Join(root, "sessions")); err != nil {
		t.Fatal(err)
	}
	jvm(t, "use", "21")
}

func TestUseOutsideATerminalThatIsSetUp(t *testing.T) {
	root := terminalAPI(t)
	fails(t, "jvm env", "use", "21")

	// Only junctions that jvm made are ever retargeted.
	t.Setenv("JVM_SESSION", filepath.Join(root, "default"))
	fails(t, "jvm env", "use", "21")
}

func TestUseVersionFile(t *testing.T) {
	root := terminalAPI(t)
	session := setUp(t, root)
	project := t.TempDir()
	sub := filepath.Join(project, "src")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)

	fails(t, ".java-version", "use")
	// The hook runs in every folder, so there it is not an error.
	if got := jvm(t, "use", "--if-version-file"); got != "" {
		t.Errorf("without a file: %q", got)
	}

	write := func(content string) {
		if err := os.WriteFile(filepath.Join(project, ".java-version"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("zulu@21\n")
	if got := jvm(t, "use", "--if-version-file"); got != "Using "+zulu21+"\n" {
		t.Errorf("with a file: %q", got)
	}
	leadsTo(t, session, jdkDir(root, zulu21))
	// Moving around a project must stay quiet.
	if got := jvm(t, "use", "--if-version-file"); got != "" {
		t.Errorf("already in use: %q", got)
	}
	if got := jvm(t, "use"); got != "Using "+zulu21+"\n" {
		t.Errorf("use = %q", got)
	}

	write("17\n")
	fails(t, "not installed; run: jvm install", "use", "--if-version-file")
}

func TestCurrentWithoutAManagedVersion(t *testing.T) {
	terminalAPI(t)
	fails(t, "no active version", "current")

	t.Setenv("JAVA_HOME", t.TempDir())
	fails(t, "does not manage", "current")

	t.Setenv("JAVA_HOME", filepath.Join(t.TempDir(), "gone"))
	fails(t, "does not exist", "current")
}

// Before the first use, a session leads to the Java the terminal already had.
// That folder is what the user knows, not the session.
func TestCurrentNamesWhatASessionLeadsTo(t *testing.T) {
	root := terminalAPI(t)
	outside := t.TempDir()
	session := setUp(t, root)
	if err := os.MkdirAll(filepath.Dir(session), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.SetJunction(session, outside); err != nil {
		t.Fatal(err)
	}
	fails(t, "JAVA_HOME points to "+outside+",", "current")
}
