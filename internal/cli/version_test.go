package cli

import "testing"

func TestVersionFlag(t *testing.T) {
	tests := []struct {
		name, release, want string
	}{
		{"release build", "v1.2.3", "jvm version v1.2.3\n"},
		{"build without a version", "", "jvm version dev\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			previous := Version
			t.Cleanup(func() { Version = previous })
			Version = test.release

			stdout, stderr, code, _ := run(t, "--version")

			if code != 0 || stdout != test.want {
				t.Errorf("code %d, stdout %q, stderr %q; want %q", code, stdout, stderr, test.want)
			}
		})
	}
}
