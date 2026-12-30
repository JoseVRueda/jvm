package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// installAPI serves a catalog of temurin and zulu builds that can be installed.
// Zulu publishes no checksum.
func installAPI(t *testing.T) (root string) {
	t.Helper()
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	f, err := w.Create("jdk/bin/java.exe")
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("java"))
	w.Close()
	jdk := buffer.Bytes()

	const perMajor = `{"result":[
		{"id":"j27","major_version":27,"java_version":"27.0.1","term_of_support":"sts"},
		{"id":"j21","major_version":21,"java_version":"21.0.13+9","term_of_support":"lts"}
	]}`
	const all = `{"result":[
		{"id":"j27","major_version":27,"java_version":"27.0.1","term_of_support":"sts"},
		{"id":"j21","major_version":21,"java_version":"21.0.13+9","term_of_support":"lts"},
		{"id":"j2105","major_version":21,"java_version":"21.0.5+11","term_of_support":"lts"}
	]}`
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/packages" && r.URL.Query().Get("latest") == "available":
			io.WriteString(w, perMajor)
		case r.URL.Path == "/packages":
			io.WriteString(w, all)
		case strings.HasPrefix(r.URL.Path, "/ids/"):
			checksum := fmt.Sprintf("%x", sha256.Sum256(jdk))
			if strings.HasSuffix(r.URL.Path, "j27") {
				checksum = ""
			}
			fmt.Fprintf(w, `{"result":[{"direct_download_uri":"%s/jdk.zip","checksum":"%s","checksum_type":"sha256"}]}`, server.URL, checksum)
		default:
			w.Write(jdk)
		}
	}))
	t.Cleanup(server.Close)
	root = t.TempDir()
	t.Setenv("JVM_API_URL", server.URL)
	t.Setenv("JVM_DIR", root)
	return root
}

// jvm runs a command that must succeed and returns its standard output.
func jvm(t *testing.T, args ...string) string {
	t.Helper()
	var out, errOut strings.Builder
	if code := Run(args, &out, &errOut); code != 0 {
		t.Fatalf("jvm %s: code %d, stderr %q", strings.Join(args, " "), code, errOut.String())
	}
	return out.String()
}

func fails(t *testing.T, message string, args ...string) {
	t.Helper()
	var out, errOut strings.Builder
	code := Run(args, &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), message) {
		t.Errorf("jvm %s: code %d, stderr %q, want error containing %q", strings.Join(args, " "), code, errOut.String(), message)
	}
}

func TestInstallListUninstall(t *testing.T) {
	root := installAPI(t)

	if got := jvm(t, "ls"); got != "" {
		t.Errorf("empty ls = %q", got)
	}
	if got := jvm(t, "install", "21"); got != "Installed temurin@21.0.13+9\n" {
		t.Errorf("install 21 = %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "versions", "temurin", "21.0.13+9", "bin", "java.exe")); err != nil {
		t.Error(err)
	}
	if got := jvm(t, "install", "lts"); got != "temurin@21.0.13+9 is already installed\n" {
		t.Errorf("install lts = %q", got)
	}
	jvm(t, "install", "21.0.5")
	jvm(t, "install", "zulu@21")

	want := lines("  temurin@21.0.13+9  LTS", "  temurin@21.0.5+11  LTS", "  zulu@21.0.13+9     LTS")
	if got := jvm(t, "ls"); got != want {
		t.Errorf("ls:\n%s\nwant:\n%s", got, want)
	}
	want = lines("  27  27.0.1", "  21  21.0.13+9  LTS (latest)  installed")
	if got := jvm(t, "ls-remote"); got != want {
		t.Errorf("ls-remote:\n%s\nwant:\n%s", got, want)
	}

	fails(t, "temurin@21.0.13+9, temurin@21.0.5+11", "uninstall", "21")
	fails(t, "not installed", "uninstall", "17")
	if got := jvm(t, "uninstall", "21.0.5"); got != "Uninstalled temurin@21.0.5+11\n" {
		t.Errorf("uninstall = %q", got)
	}
	jvm(t, "uninstall", "zulu@lts")
	if got := jvm(t, "ls"); got != lines("  temurin@21.0.13+9  LTS") {
		t.Errorf("ls after uninstall:\n%s", got)
	}
}

func TestUninstallDefaultNeedsForce(t *testing.T) {
	root := installAPI(t)
	jvm(t, "install", "21")
	link := filepath.Join(root, "default")
	target := filepath.Join(root, "versions", "temurin", "21.0.13+9")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}

	fails(t, "--force", "uninstall", "21")
	jvm(t, "uninstall", "21", "--force")

	if _, err := os.Stat(target); err == nil {
		t.Error("the version is still there")
	}
}

func TestInstallUnverified(t *testing.T) {
	root := installAPI(t)

	fails(t, "--allow-unverified", "install", "latest")
	if _, err := os.Stat(filepath.Join(root, "versions", "temurin", "27.0.1")); err == nil {
		t.Error("installed without a checksum")
	}

	var out, errOut strings.Builder
	code := Run([]string{"install", "latest", "--allow-unverified"}, &out, &errOut)
	if code != 0 || !strings.Contains(errOut.String(), "warning: no checksum") {
		t.Errorf("code %d, stderr %q", code, errOut.String())
	}
}

func TestInstallFromVersionFile(t *testing.T) {
	installAPI(t)
	project := t.TempDir()
	t.Chdir(project)
	fails(t, ".java-version", "install")

	os.WriteFile(filepath.Join(project, ".java-version"), []byte("zulu@21\n"), 0o644)

	if got := jvm(t, "install"); got != "Installed zulu@21.0.13+9\n" {
		t.Errorf("install = %q", got)
	}
}
