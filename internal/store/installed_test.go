package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JoseVRueda/jvm/internal/spec"
)

func version(t *testing.T, s string) spec.Version {
	t.Helper()
	v, err := spec.ParseVersion(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func fakeJDK(t *testing.T, root, distro, v string, lts bool) Installed {
	t.Helper()
	jdk := Installed{Distro: distro, Version: version(t, v), LTS: lts}
	dir := Dir(root, distro, jdk.Version)
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteMetadata(dir, lts); err != nil {
		t.Fatal(err)
	}
	return jdk
}

func names(jdks []Installed) []string {
	var out []string
	for _, j := range jdks {
		s := j.Distro + "@" + j.Version.String()
		if j.LTS {
			s += " LTS"
		}
		out = append(out, s)
	}
	return out
}

func TestList(t *testing.T) {
	root := t.TempDir()
	if got, err := List(root); err != nil || len(got) != 0 {
		t.Fatalf("empty root: %v, %v", got, err)
	}

	fakeJDK(t, root, "zulu", "17.0.2", true)
	fakeJDK(t, root, "temurin", "21.0.5+11", true)
	fakeJDK(t, root, "temurin", "27", false)
	// Neither a folder that is not a version nor a stray file is a JDK.
	os.MkdirAll(filepath.Join(root, "versions", "temurin", "junk"), 0o755)
	os.WriteFile(filepath.Join(root, "versions", "notes.txt"), nil, 0o644)

	got, err := List(root)
	want := []string{"temurin@27", "temurin@21.0.5+11 LTS", "zulu@17.0.2 LTS"}
	if err != nil || !slices.Equal(names(got), want) {
		t.Errorf("List = %v, %v, want %v", names(got), err, want)
	}
}

// junction creates a directory junction, which needs no privileges.
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

func TestDefaultAndRemove(t *testing.T) {
	root := t.TempDir()
	old := fakeJDK(t, root, "temurin", "17", true)
	current := fakeJDK(t, root, "temurin", "21", true)
	if IsDefault(root, current) {
		t.Error("default without a junction")
	}
	junction(t, filepath.Join(root, "default"), Dir(root, "temurin", current.Version))

	if !IsDefault(root, current) || IsDefault(root, old) {
		t.Errorf("IsDefault: current %v, old %v", IsDefault(root, current), IsDefault(root, old))
	}

	if err := Remove(root, old); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, "default")); err != nil {
		t.Error("removing another version removed the default junction")
	}
	if err := Remove(root, current); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, "default")); err == nil {
		t.Error("the default junction was left dangling")
	}
	if got, err := List(root); err != nil || len(got) != 0 {
		t.Errorf("after Remove: %v, %v", names(got), err)
	}
}

func TestRemoveInUseKeepsTheVersionWhole(t *testing.T) {
	root := t.TempDir()
	jdk := fakeJDK(t, root, "temurin", "21", true)
	open, err := os.Create(filepath.Join(Dir(root, "temurin", jdk.Version), "bin", "java.exe"))
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()

	if err := Remove(root, jdk); err == nil {
		t.Fatal("expected an error")
	}
	if got, _ := List(root); len(got) != 1 {
		t.Errorf("List = %v", names(got))
	}
}
