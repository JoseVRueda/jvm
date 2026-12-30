// Package install downloads a JDK, verifies it and extracts it.
package install

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JoseVRueda/jvm/internal/store"
)

// Request describes one installation.
type Request struct {
	URL string // of the zip

	// The expected checksum, or a file that holds it. Both may be empty.
	Checksum        string
	ChecksumType    string
	ChecksumURI     string
	AllowUnverified bool // install even without a checksum

	DownloadDir string // where the zip is downloaded
	Dest        string // the JDK folder to create; it is extracted next to it

	// Zero means the default of each limit.
	IdleTimeout time.Duration // without receiving data
	MaxSize     int64         // of everything extracted, in bytes
	MaxFiles    int           // entries in the zip

	Finish func(dir string) error // optional, runs before the JDK reaches Dest
}

const (
	defaultIdleTimeout = time.Minute
	defaultMaxSize     = 4 << 30 // a JDK is well under 1 GiB
	defaultMaxFiles    = 100_000
)

// ErrAlreadyInstalled means that Dest appeared while installing.
var ErrAlreadyInstalled = errors.New("already installed")

// inline returns the checksum given in the request, if it can be verified. A
// missing type is told by the length.
func (r Request) inline() (string, func() hash.Hash, bool) {
	value, kind := strings.ToLower(r.Checksum), strings.ToLower(r.ChecksumType)
	if value == "" {
		return "", nil, false
	}
	if kind == "" {
		kind = kindOfLength(len(value))
	}
	newHash, known := hashes[kind]
	return value, newHash, known
}

func kindOfLength(length int) string {
	for name, newHash := range hashes {
		if length == 2*newHash().Size() {
			return name
		}
	}
	return ""
}

// Unverified reports whether there is nothing to check the download against.
func (r Request) Unverified() bool {
	_, _, known := r.inline()
	return r.ChecksumURI == "" && !known
}

var hashes = map[string]func() hash.Hash{
	"md5":    md5.New,
	"sha1":   sha1.New,
	"sha256": sha256.New,
	"sha512": sha512.New,
}

// Install creates r.Dest, or leaves nothing behind when it fails.
func Install(ctx context.Context, r Request) error {
	if r.Unverified() && !r.AllowUnverified {
		return errors.New("the distribution publishes no checksum that jvm can verify for this download; use --allow-unverified to install it anyway")
	}
	expected, newHash, err := checksum(ctx, r)
	if err != nil {
		return err
	}

	for _, dir := range []string{r.DownloadDir, filepath.Dir(r.Dest)} {
		if err := os.MkdirAll(dir, fs.ModePerm); err != nil {
			return err
		}
	}
	archive, err := os.CreateTemp(r.DownloadDir, "*.part")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()

	sum := newHash()
	if err := download(ctx, r.URL, io.MultiWriter(archive, sum), r.idleTimeout()); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); expected != "" && got != expected {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expected, got)
	}

	temp, err := os.MkdirTemp(filepath.Dir(r.Dest), store.TempPrefix+"install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	lock, err := store.Lock(temp)
	if err != nil {
		return err
	}
	defer lock.Close() // before the folder is removed
	// Apart from the lock, which stays open while the JDK is moved.
	files := filepath.Join(temp, "files")
	if err := os.Mkdir(files, 0o755); err != nil {
		return err
	}
	if err := extract(ctx, archive, files, cmp.Or(r.MaxSize, defaultMaxSize), cmp.Or(r.MaxFiles, defaultMaxFiles)); err != nil {
		return err
	}
	home, err := javaHome(files)
	if err != nil {
		return err
	}
	if r.Finish != nil {
		if err := r.Finish(home); err != nil {
			return err
		}
	}
	if err := store.Rename(home, r.Dest); err != nil {
		if _, statErr := os.Stat(r.Dest); statErr == nil {
			return ErrAlreadyInstalled
		}
		return err
	}
	return nil
}

func (r Request) idleTimeout() time.Duration { return cmp.Or(r.IdleTimeout, defaultIdleTimeout) }

// checksum returns the expected checksum, empty when there is none.
func checksum(ctx context.Context, r Request) (string, func() hash.Hash, error) {
	if r.Unverified() {
		return "", sha256.New, nil
	}
	if value, newHash, known := r.inline(); known {
		return value, newHash, nil
	}
	value, kind := "", strings.ToLower(r.ChecksumType)

	var content strings.Builder
	if err := download(ctx, r.ChecksumURI, &limitedWriter{&content, 4096}, r.idleTimeout()); err != nil {
		return "", nil, fmt.Errorf("cannot get the checksum: %w", err)
	}
	// The file holds the checksum, sometimes followed by the file name.
	fields := strings.Fields(content.String())
	if len(fields) > 0 {
		value = strings.ToLower(fields[0])
		if _, err := hex.DecodeString(value); err == nil {
			found := kindOfLength(len(value))
			if found != "" && (kind == "" || kind == found) {
				return value, hashes[found], nil
			}
		}
	}
	return "", nil, fmt.Errorf("%s does not hold a %s checksum", r.ChecksumURI, kind)
}

type limitedWriter struct {
	w    io.Writer
	left int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if len(p) > l.left {
		return 0, errors.New("response too large")
	}
	l.left -= len(p)
	return l.w.Write(p)
}

// idleReader restarts the timer each time data arrives.
type idleReader struct {
	r     io.Reader
	timer *time.Timer
	idle  time.Duration
}

func (i idleReader) Read(p []byte) (int, error) {
	n, err := i.r.Read(p)
	if n > 0 {
		i.timer.Reset(i.idle)
	}
	return n, err
}

// download copies a URL into w. It has no overall limit, as a JDK can take long
// on a slow line, but it gives up when no data arrives for the idle time.
func download(parent context.Context, address string, w io.Writer, idle time.Duration) (err error) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	stalled := fmt.Errorf("no data received for %v", idle)
	timer := time.AfterFunc(idle, func() { cancel(stalled) })
	defer timer.Stop()
	defer func() {
		if err != nil && context.Cause(ctx) == stalled {
			err = fmt.Errorf("download failed: %w", stalled)
		}
	}()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "jvm-cli")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s: %s", address, response.Status)
	}
	if _, err := io.Copy(w, idleReader{response.Body, timer, idle}); err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	return nil
}

// extract unpacks the archive into dir. os.Root keeps every write inside it.
func extract(ctx context.Context, archive *os.File, dir string, maxSize int64, maxFiles int) error {
	info, err := archive.Stat()
	if err != nil {
		return err
	}
	reader, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return fmt.Errorf("invalid zip: %w", err)
	}
	if len(reader.File) > maxFiles {
		return fmt.Errorf("the zip is too large: more than %d files", maxFiles)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.FromSlash(strings.TrimSuffix(entry.Name, "/"))
		// A colon would write to an NTFS alternate data stream.
		mode := entry.Mode()
		if !filepath.IsLocal(name) || strings.Contains(name, ":") || mode&(fs.ModeType&^fs.ModeDir) != 0 {
			return fmt.Errorf("unsafe path in the zip: %q", entry.Name)
		}
		if mode.IsDir() {
			if err := root.MkdirAll(name, 0o755); err != nil {
				return err
			}
			continue
		}
		written, err := extractFile(root, name, entry, maxSize)
		if err != nil {
			return fmt.Errorf("cannot extract %q: %w", entry.Name, err)
		}
		maxSize -= written
	}
	return nil
}

// extractFile writes one entry, of at most limit bytes, and returns its size.
func extractFile(root *os.Root, name string, entry *zip.File, limit int64) (written int64, err error) {
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return 0, err
	}
	source, err := entry.Open()
	if err != nil {
		return 0, err
	}
	defer source.Close()
	target, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, target.Close()) }()
	// One byte more than allowed is enough to know that it does not fit.
	written, err = io.CopyN(target, source, limit+1)
	switch {
	case written > limit:
		return written, errors.New("the zip is too large")
	case errors.Is(err, io.EOF):
		return written, nil
	}
	return written, err
}

// javaHome returns the folder with bin\java.exe: dir or one of its folders.
func javaHome(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	candidates := []string{dir}
	for _, e := range entries {
		if e.IsDir() {
			candidates = append(candidates, filepath.Join(dir, e.Name()))
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "bin", "java.exe")); err == nil {
			return c, nil
		}
	}
	return "", errors.New(`the zip has no bin\java.exe`)
}
