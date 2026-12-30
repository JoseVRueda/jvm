package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const latestPerMajor = `{"result":[
	{"distribution":"temurin","major_version":27,"java_version":"27.0.1.1+4","term_of_support":"sts"},
	{"distribution":"temurin","major_version":25,"java_version":"25.0.5.1+2","term_of_support":"lts"},
	{"distribution":"temurin","major_version":21,"java_version":"21.0.13.1+2","term_of_support":"lts"},
	{"distribution":"zulu","major_version":21,"java_version":"21.0.13.1+2","term_of_support":"lts"}
]}`

const allVersions = `{"result":[
	{"major_version":25,"java_version":"25.0.5.1+2","term_of_support":"lts"},
	{"major_version":21,"java_version":"21.0.13.1+2","term_of_support":"lts"},
	{"major_version":21,"java_version":"21.0.13+9","term_of_support":"lts"},
	{"major_version":21,"java_version":"21.0.5+11","term_of_support":"lts"}
]}`

const distributions = `{"result":[
	{"api_parameter":"temurin","name":"Temurin","maintained":true},
	{"api_parameter":"zulu","name":"Zulu","maintained":true}
]}`

// run executes the CLI against a fake API and returns what it printed.
func run(t *testing.T, args ...string) (stdout, stderr string, code int, queries []string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		switch {
		case r.URL.Path == "/distributions":
			io.WriteString(w, distributions)
		case r.URL.Query().Get("latest") == "available":
			io.WriteString(w, latestPerMajor)
		default:
			io.WriteString(w, allVersions)
		}
	}))
	defer server.Close()
	t.Setenv("JVM_API_URL", server.URL)
	t.Setenv("JVM_DIR", t.TempDir())

	var out, errOut strings.Builder
	code = Run(args, &out, &errOut)
	return out.String(), errOut.String(), code, queries
}

func lines(s ...string) string { return strings.Join(s, "\n") + "\n" }

func TestOutput(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{
			[]string{"distros"},
			lines(
				"* temurin  Temurin",
				"  zulu     Zulu",
			),
		},
		{
			[]string{"ls-remote"},
			lines(
				"  27  27.0.1.1+4",
				"  25  25.0.5.1+2   LTS (latest)",
				"  21  21.0.13.1+2  LTS",
			),
		},
		{
			[]string{"ls-remote", "--lts"},
			lines(
				"  25  25.0.5.1+2   LTS (latest)",
				"  21  21.0.13.1+2  LTS",
			),
		},
		{
			[]string{"ls-remote", "lts"},
			lines("  25  25.0.5.1+2  LTS (latest)"),
		},
		{
			[]string{"ls-remote", "latest"},
			lines("  27  27.0.1.1+4"),
		},
		{
			[]string{"ls-remote", "21"},
			lines("  21  21.0.13.1+2  LTS"),
		},
		{
			[]string{"ls-remote", "21", "--all"},
			lines(
				"  21  21.0.13.1+2  LTS",
				"  21  21.0.13+9    LTS",
				"  21  21.0.5+11    LTS",
			),
		},
		{
			// An exact version is rarely the newest of its major.
			[]string{"ls-remote", "21.0.5"},
			lines("  21  21.0.5+11  LTS"),
		},
		{
			[]string{"lts"},
			lines(
				"  25  25.0.5.1+2   LTS (latest)",
				"  21  21.0.13.1+2  LTS",
			),
		},
	}
	for _, tt := range tests {
		stdout, stderr, code, _ := run(t, tt.args...)
		if code != 0 || stdout != tt.want || stderr != "" {
			t.Errorf("jvm %s: code %d, stderr %q, stdout:\n%s\nwant:\n%s",
				strings.Join(tt.args, " "), code, stderr, stdout, tt.want)
		}
	}
}

func TestDistroSelection(t *testing.T) {
	for _, tt := range []struct {
		args   []string
		distro string
	}{
		{[]string{"ls-remote"}, "temurin"},
		{[]string{"ls-remote", "--distro", "zulu"}, "zulu"},
		{[]string{"ls-remote", "zulu@21"}, "zulu"},
		{[]string{"ls-remote", "zulu@21", "--distro", "ZULU"}, "zulu"},
		{[]string{"lts", "--distro", "zulu"}, "zulu"},
	} {
		_, stderr, code, queries := run(t, tt.args...)
		if code != 0 || len(queries) == 0 || !strings.Contains(queries[0], "distribution="+tt.distro) {
			t.Errorf("jvm %s: code %d, queries %v, stderr %q", strings.Join(tt.args, " "), code, queries, stderr)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, tt := range []struct {
		args    []string
		message string
	}{
		{[]string{"ls-remote", "19"}, "no versions"},
		{[]string{"ls-remote", "abc"}, "invalid version"},
		{[]string{"ls-remote", "zulu@21", "--distro", "temurin"}, "two distributions"},
		{[]string{"ls-remote", "--distro", "graalvm_ce17"}, "not supported"},
		{[]string{"ls-remote", "21", "22"}, "arg"},
		{[]string{"nope"}, "unknown command"},
	} {
		stdout, stderr, code, _ := run(t, tt.args...)
		if code != 1 || stdout != "" || !strings.Contains(stderr, tt.message) {
			t.Errorf("jvm %s: code %d, stdout %q, stderr %q, want error containing %q",
				strings.Join(tt.args, " "), code, stdout, stderr, tt.message)
		}
	}
}
