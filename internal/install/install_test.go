package install

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipFile(t *testing.T, names ...string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	for _, name := range names {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte("content of " + name))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func serve(t *testing.T, files map[string][]byte) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/cut.zip" {
			w.Header().Set("Content-Length", "100000")
		}
		w.Write(data)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func request(t *testing.T, url string) Request {
	t.Helper()
	root := t.TempDir()
	return Request{
		URL:         url,
		DownloadDir: filepath.Join(root, "cache", "downloads"),
		Dest:        filepath.Join(root, "versions", "temurin", "21"),
	}
}

// leftovers lists the files that a finished install must not leave behind.
func leftovers(r Request) []string {
	var found []string
	for _, dir := range []string{r.DownloadDir, filepath.Dir(r.Dest)} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if dir == r.DownloadDir || strings.HasPrefix(e.Name(), ".tmp-") {
				found = append(found, e.Name())
			}
		}
	}
	return found
}

func TestInstall(t *testing.T) {
	jdk := zipFile(t, "jdk-21/bin/java.exe", "jdk-21/release", "jdk-21/lib/modules")
	sum1 := sha1.Sum(jdk)
	files := map[string][]byte{
		"/jdk.zip": jdk,
		"/jdk.sum": []byte(strings.ToUpper(sha256Hex(jdk)) + "  jdk.zip\r\n"),
	}
	url := serve(t, files)

	for name, change := range map[string]func(*Request){
		"checksum": func(r *Request) { r.Checksum, r.ChecksumType = sha256Hex(jdk), "sha256" },
		"sha1":     func(r *Request) { r.Checksum, r.ChecksumType = hex.EncodeToString(sum1[:]), "sha1" },
		"file":     func(r *Request) { r.ChecksumURI, r.ChecksumType = url+"/jdk.sum", "sha256" },
		"untyped":  func(r *Request) { r.ChecksumURI = url + "/jdk.sum" },
		"allowed":  func(r *Request) { r.AllowUnverified = true },
	} {
		r := request(t, url+"/jdk.zip")
		r.Finish = func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "finished"), nil, 0o644)
		}
		change(&r)
		if err := Install(context.Background(), r); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, file := range []string{"bin/java.exe", "release", "lib/modules", "finished"} {
			if _, err := os.Stat(filepath.Join(r.Dest, file)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		if got := leftovers(r); got != nil {
			t.Errorf("%s: left %v", name, got)
		}
	}
}

func TestInstallFailsCleanly(t *testing.T) {
	jdk := zipFile(t, "jdk-21/bin/java.exe")
	evil := zipFile(t, "jdk-21/bin/java.exe", "../../escaped")
	stream := zipFile(t, "jdk-21/bin/java.exe", "jdk-21/release:hidden")
	noJava := zipFile(t, "jdk-21/release")
	url := serve(t, map[string][]byte{
		"/jdk.zip": jdk, "/evil.zip": evil, "/stream.zip": stream, "/nojava.zip": noJava,
		"/cut.zip": jdk, "/garbage.sum": []byte("<html>"),
	})
	good := func(r *Request, data []byte) { r.Checksum, r.ChecksumType = sha256Hex(data), "sha256" }

	for name, tt := range map[string]struct {
		path    string
		change  func(*Request)
		message string
	}{
		"mismatch": {"/jdk.zip", func(r *Request) { good(r, evil) }, "checksum mismatch"},
		"mismatch even if allowed": {"/jdk.zip", func(r *Request) {
			good(r, evil)
			r.AllowUnverified = true
		}, "checksum mismatch"},
		"no checksum":           {"/jdk.zip", func(*Request) {}, "--allow-unverified"},
		"unknown type":          {"/jdk.zip", func(r *Request) { r.Checksum, r.ChecksumType = "abc", "crc9" }, "--allow-unverified"},
		"checksum file missing": {"/jdk.zip", func(r *Request) { r.ChecksumURI = url + "/nope" }, "404"},
		"checksum file garbage": {"/jdk.zip", func(r *Request) { r.ChecksumURI = url + "/garbage.sum" }, "checksum"},
		"not found":             {"/nope.zip", func(r *Request) { r.AllowUnverified = true }, "404"},
		"interrupted":           {"/cut.zip", func(r *Request) { r.AllowUnverified = true }, "EOF"},
		"zip slip":              {"/evil.zip", func(r *Request) { good(r, evil) }, "unsafe path"},
		"alternate stream":      {"/stream.zip", func(r *Request) { good(r, stream) }, "unsafe path"},
		"no java":               {"/nojava.zip", func(r *Request) { good(r, noJava) }, "java.exe"},
		"finish fails": {"/jdk.zip", func(r *Request) {
			good(r, jdk)
			r.Finish = func(string) error { return errors.New("boom") }
		}, "boom"},
	} {
		r := request(t, url+tt.path)
		tt.change(&r)

		err := Install(context.Background(), r)

		if err == nil || !strings.Contains(err.Error(), tt.message) {
			t.Errorf("%s: err = %v, want %q", name, err, tt.message)
		}
		if _, err := os.Stat(r.Dest); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: a version was left at the destination", name)
		}
		if got := leftovers(r); got != nil {
			t.Errorf("%s: left %v", name, got)
		}
		escaped := filepath.Join(filepath.Dir(r.Dest), "escaped")
		if _, err := os.Stat(escaped); err == nil {
			t.Errorf("%s: wrote outside the destination", name)
		}
	}
}
