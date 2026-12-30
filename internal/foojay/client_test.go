package foojay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeAPI struct {
	server   *httptest.Server
	requests []*url.URL
	status   int
	body     string
}

func newFakeAPI(t *testing.T, body string) *fakeAPI {
	t.Helper()
	f := &fakeAPI{status: http.StatusOK, body: body}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, r.URL)
		w.WriteHeader(f.status)
		io.WriteString(w, f.body)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func newClient(t *testing.T, f *fakeAPI) (*Client, *[]string) {
	t.Helper()
	warnings := &[]string{}
	return &Client{
		BaseURL:  f.server.URL,
		CacheDir: t.TempDir(),
		Warn:     func(msg string) { *warnings = append(*warnings, msg) },
	}, warnings
}

type pkg struct {
	ID      string   `json:"id"`
	Distro  string   `json:"distribution"`
	Major   int      `json:"major_version"`
	Java    string   `json:"java_version"`
	Term    string   `json:"term_of_support"`
	Feature []string `json:"feature"`
}

func body(t *testing.T, items ...any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"result": items})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func summary(packages []Package) []string {
	var out []string
	for _, p := range packages {
		s := p.ID + " " + p.Version.String()
		if p.LTS {
			s += " LTS"
		}
		out = append(out, s)
	}
	return out
}

func TestPackagesSendsWindowsFilters(t *testing.T) {
	f := newFakeAPI(t, body(t))
	c, _ := newClient(t, f)

	if _, err := c.Packages(context.Background(), "zulu", false); err != nil {
		t.Fatal(err)
	}

	if got := f.requests[0].Path; got != "/packages" {
		t.Errorf("path = %q", got)
	}
	q := f.requests[0].Query()
	for key, want := range map[string]string{
		"distribution":          "zulu",
		"operating_system":      "windows",
		"architecture":          "x64",
		"archive_type":          "zip",
		"package_type":          "jdk",
		"release_status":        "ga",
		"latest":                "available",
		"javafx_bundled":        "false",
		"directly_downloadable": "true",
	} {
		if got := q.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestPackagesAllVersionsOmitsLatestFilter(t *testing.T) {
	f := newFakeAPI(t, body(t))
	c, _ := newClient(t, f)

	if _, err := c.Packages(context.Background(), "temurin", true); err != nil {
		t.Fatal(err)
	}

	if f.requests[0].Query().Has("latest") {
		t.Errorf("query = %s", f.requests[0].RawQuery)
	}
}

func TestPackagesKeepsHighestPerMajor(t *testing.T) {
	f := newFakeAPI(t, body(t,
		pkg{ID: "a", Major: 17, Java: "17.0.21+9", Term: "lts"},
		pkg{ID: "b", Major: 27, Java: "27.0.1", Term: "sts"},
		pkg{ID: "c", Major: 27, Java: "27.0.1.1", Term: "sts"},
		pkg{ID: "d", Major: 21, Java: "not-a-version", Term: "lts"},
	))
	c, _ := newClient(t, f)

	got, err := c.Packages(context.Background(), "oracle", false)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"c 27.0.1.1", "a 17.0.21+9 LTS"}
	if !slices.Equal(summary(got), want) {
		t.Errorf("got %v, want %v", summary(got), want)
	}
}

func TestPackagesAllVersionsSortsAndPrefersPlainBuild(t *testing.T) {
	f := newFakeAPI(t, body(t,
		pkg{ID: "old", Major: 21, Java: "21.0.13+9", Term: "lts"},
		pkg{ID: "crac", Major: 21, Java: "21.0.13.1+2", Term: "lts", Feature: []string{"crac"}},
		pkg{ID: "plain", Major: 21, Java: "21.0.13.1+2", Term: "lts"},
		pkg{ID: "crac2", Major: 21, Java: "21.0.13.1+2", Term: "lts", Feature: []string{"crac"}},
	))
	c, _ := newClient(t, f)

	got, err := c.Packages(context.Background(), "zulu", true)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"plain 21.0.13.1+2 LTS", "old 21.0.13+9 LTS"}
	if !slices.Equal(summary(got), want) {
		t.Errorf("got %v, want %v", summary(got), want)
	}
}

func TestPackagesRejectsExcludedDistro(t *testing.T) {
	f := newFakeAPI(t, body(t))
	c, _ := newClient(t, f)

	for _, distro := range []string{"graalvm_ce8", "graalvm_ce17", "gluon_graalvm"} {
		if _, err := c.Packages(context.Background(), distro, false); err == nil {
			t.Errorf("%s was accepted", distro)
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("made %d requests", len(f.requests))
	}
}

func TestPackagesReportsAPIError(t *testing.T) {
	f := newFakeAPI(t, `{"result":[],"message":"nope is an unsupported distribution"}`)
	f.status = http.StatusBadRequest
	c, _ := newClient(t, f)

	_, err := c.Packages(context.Background(), "nope", false)

	if err == nil || !strings.Contains(err.Error(), "unsupported distribution") {
		t.Errorf("err = %v", err)
	}
}

func TestDistributionsListsOnlyUsableOnes(t *testing.T) {
	f := newFakeAPI(t, "")
	f.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/packages" {
			io.WriteString(w, body(t,
				pkg{Distro: "zulu"}, pkg{Distro: "temurin"}, pkg{Distro: "zulu"},
				pkg{Distro: "graalvm_ce8"}, pkg{Distro: "aoj"},
			))
			return
		}
		io.WriteString(w, `{"result":[
			{"api_parameter":"zulu","name":"Zulu","maintained":true},
			{"api_parameter":"temurin","name":"Temurin","maintained":true},
			{"api_parameter":"graalvm_ce8","name":"GraalVM CE 8","maintained":false},
			{"api_parameter":"aoj","name":"AOJ","maintained":false},
			{"api_parameter":"bisheng","name":"Bi Sheng","maintained":true}
		]}`)
	})
	c, _ := newClient(t, f)

	got, err := c.Distributions(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := []Distribution{{ID: "temurin", Name: "Temurin"}, {ID: "zulu", Name: "Zulu"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func age(t *testing.T, dir string, d time.Duration) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no cache files in %s: %v", dir, err)
	}
	then := time.Now().Add(-d)
	for _, f := range files {
		if err := os.Chtimes(f, then, then); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCache(t *testing.T) {
	f := newFakeAPI(t, body(t, pkg{ID: "a", Major: 21, Java: "21"}))
	c, warnings := newClient(t, f)
	fetch := func() []string {
		t.Helper()
		got, err := c.Packages(context.Background(), "temurin", false)
		if err != nil {
			t.Fatal(err)
		}
		return summary(got)
	}

	fetch()
	age(t, c.CacheDir, 23*time.Hour)
	fetch()
	if len(f.requests) != 1 {
		t.Fatalf("fresh cache: %d requests, want 1", len(f.requests))
	}

	age(t, c.CacheDir, 25*time.Hour)
	f.body = body(t, pkg{ID: "b", Major: 21, Java: "21.0.1"})
	if got := fetch(); !slices.Equal(got, []string{"b 21.0.1"}) || len(f.requests) != 2 {
		t.Fatalf("expired cache: got %v after %d requests", got, len(f.requests))
	}

	age(t, c.CacheDir, 25*time.Hour)
	f.status = http.StatusServiceUnavailable
	if got := fetch(); !slices.Equal(got, []string{"b 21.0.1"}) {
		t.Errorf("server error: got %v", got)
	}
	f.server.Close()
	if got := fetch(); !slices.Equal(got, []string{"b 21.0.1"}) {
		t.Errorf("offline: got %v", got)
	}
	if len(*warnings) != 2 {
		t.Errorf("warnings = %v, want 2", *warnings)
	}
	for _, w := range *warnings {
		if strings.Contains(w, "/packages?") {
			t.Errorf("warning shows the request URL: %s", w)
		}
	}
}

func TestOfflineWithoutCacheFails(t *testing.T) {
	f := newFakeAPI(t, "")
	c, _ := newClient(t, f)
	f.server.Close()

	if _, err := c.Packages(context.Background(), "temurin", false); err == nil {
		t.Error("expected an error")
	}
}

func TestInvalidResponseIsNotCached(t *testing.T) {
	f := newFakeAPI(t, "<html>captive portal</html>")
	c, _ := newClient(t, f)

	if _, err := c.Packages(context.Background(), "temurin", false); err == nil {
		t.Fatal("expected an error")
	}

	f.body = body(t, pkg{ID: "a", Major: 21, Java: "21"})
	got, err := c.Packages(context.Background(), "temurin", false)
	if err != nil || len(got) != 1 {
		t.Errorf("got %v, %v", got, err)
	}
}
