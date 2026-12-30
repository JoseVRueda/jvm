package install

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stalled serves the start of a file and then nothing until the client leaves.
func stalled(t *testing.T, started func()) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("PK"))
		w.(http.Flusher).Flush()
		started()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestInstallGivesUpOnAStalledDownload(t *testing.T) {
	r := request(t, stalled(t, func() {}))
	r.AllowUnverified = true
	r.IdleTimeout = 200 * time.Millisecond
	start := time.Now()

	err := Install(context.Background(), r)

	if err == nil || !strings.Contains(err.Error(), "no data") || time.Since(start) > 3*time.Second {
		t.Errorf("err = %v after %v", err, time.Since(start))
	}
}

func TestInstallCancelledMidDownloadLeavesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := request(t, stalled(t, func() { time.AfterFunc(100*time.Millisecond, cancel) }))
	r.AllowUnverified = true

	err := Install(ctx, r)

	if !errors.Is(err, context.Canceled) || leftovers(r) != nil {
		t.Errorf("err = %v, left %v", err, leftovers(r))
	}
}

func TestInstallInfersTheChecksumType(t *testing.T) {
	jdk := zipFile(t, "bin/java.exe")
	url := serve(t, map[string][]byte{"/jdk.zip": jdk})
	for _, kind := range []string{"", "SHA256"} {
		r := request(t, url+"/jdk.zip")
		r.Checksum, r.ChecksumType = sha256Hex(jdk), kind
		if err := Install(context.Background(), r); err != nil {
			t.Errorf("type %q: %v", kind, err)
		}

		r = request(t, url+"/jdk.zip")
		r.Checksum, r.ChecksumType = sha256Hex(nil), kind
		r.AllowUnverified = true
		if err := Install(context.Background(), r); err == nil || !strings.Contains(err.Error(), "mismatch") {
			t.Errorf("type %q, wrong value: %v", kind, err)
		}
	}
}

func TestInstallWhenAnotherOneFinishedFirst(t *testing.T) {
	jdk := zipFile(t, "bin/java.exe")
	r := request(t, serve(t, map[string][]byte{"/jdk.zip": jdk})+"/jdk.zip")
	r.AllowUnverified = true
	r.Finish = func(string) error { return os.MkdirAll(filepath.Join(r.Dest, "bin"), 0o755) }

	if err := Install(context.Background(), r); !errors.Is(err, ErrAlreadyInstalled) {
		t.Errorf("err = %v", err)
	}
	if got := leftovers(r); got != nil {
		t.Errorf("left %v", got)
	}
}

func TestInstallLimitsWhatItExtracts(t *testing.T) {
	jdk := zipFile(t, "bin/java.exe", "lib/modules")
	url := serve(t, map[string][]byte{"/jdk.zip": jdk})
	for name, change := range map[string]func(*Request){
		"size":  func(r *Request) { r.MaxSize = 30 },
		"files": func(r *Request) { r.MaxFiles = 1 },
	} {
		r := request(t, url+"/jdk.zip")
		r.AllowUnverified = true
		change(&r)
		err := Install(context.Background(), r)
		if err == nil || !strings.Contains(err.Error(), "too large") || leftovers(r) != nil {
			t.Errorf("%s: err = %v, left %v", name, err, leftovers(r))
		}
	}
}

// Extracting next to the destination keeps the final rename on one disk, even
// when the versions folder is a junction to another one.
func TestInstallExtractsNextToTheDestination(t *testing.T) {
	jdk := zipFile(t, "bin/java.exe")
	r := request(t, serve(t, map[string][]byte{"/jdk.zip": jdk})+"/jdk.zip")
	r.AllowUnverified = true
	var extracted string
	r.Finish = func(dir string) error { extracted = dir; return nil }

	if err := Install(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(extracted) != filepath.Dir(r.Dest) || !strings.HasPrefix(filepath.Base(extracted), ".tmp-") {
		t.Errorf("extracted to %s, dest %s", extracted, r.Dest)
	}
}
