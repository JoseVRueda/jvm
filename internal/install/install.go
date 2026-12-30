// Package install downloads a JDK, verifies it and extracts it.
package install

import (
	"archive/zip"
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
	TempDir     string // where it is extracted; same disk as Dest
	Dest        string // the JDK folder to create

	Finish func(dir string) error // optional, runs before the JDK reaches Dest
}

// Unverified reports whether there is nothing to check the download against.
func (r Request) Unverified() bool {
	_, known := hashes[r.ChecksumType]
	return r.ChecksumURI == "" && (r.Checksum == "" || !known)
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
		return errors.New("the distribution publishes no checksum for this download; use --allow-unverified to install it anyway")
	}
	expected, newHash, err := checksum(ctx, r)
	if err != nil {
		return err
	}

	for _, dir := range []string{r.DownloadDir, r.TempDir, filepath.Dir(r.Dest)} {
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
	if err := download(ctx, r.URL, io.MultiWriter(archive, sum)); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); expected != "" && got != expected {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expected, got)
	}

	temp, err := os.MkdirTemp(r.TempDir, "install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	if err := extract(ctx, archive, temp); err != nil {
		return err
	}
	home, err := javaHome(temp)
	if err != nil {
		return err
	}
	if r.Finish != nil {
		if err := r.Finish(home); err != nil {
			return err
		}
	}
	return store.Rename(home, r.Dest)
}

// checksum returns the expected checksum, empty when there is none.
func checksum(ctx context.Context, r Request) (string, func() hash.Hash, error) {
	if r.Unverified() {
		return "", sha256.New, nil
	}
	value, kind := r.Checksum, r.ChecksumType
	if newHash, known := hashes[kind]; known && value != "" {
		return strings.ToLower(value), newHash, nil
	}

	var content strings.Builder
	if err := download(ctx, r.ChecksumURI, &limitedWriter{&content, 4096}); err != nil {
		return "", nil, fmt.Errorf("cannot get the checksum: %w", err)
	}
	// The file holds the checksum, sometimes followed by the file name.
	fields := strings.Fields(content.String())
	if len(fields) > 0 {
		value = strings.ToLower(fields[0])
		if _, err := hex.DecodeString(value); err == nil {
			for name, newHash := range hashes {
				if (kind == name || kind == "") && len(value) == 2*newHash().Size() {
					return value, newHash, nil
				}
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

func download(ctx context.Context, address string, w io.Writer) error {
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
	if _, err := io.Copy(w, response.Body); err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	return nil
}

// extract unpacks the archive into dir. os.Root keeps every write inside it.
func extract(ctx context.Context, archive *os.File, dir string) error {
	info, err := archive.Stat()
	if err != nil {
		return err
	}
	reader, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return fmt.Errorf("invalid zip: %w", err)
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
		if err := extractFile(root, name, entry); err != nil {
			return fmt.Errorf("cannot extract %q: %w", entry.Name, err)
		}
	}
	return nil
}

func extractFile(root *os.Root, name string, entry *zip.File) (err error) {
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, target.Close()) }()
	_, err = io.Copy(target, source)
	return err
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
