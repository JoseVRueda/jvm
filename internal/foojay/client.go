// Package foojay is a client for the Foojay Disco API v3, with an on-disk cache.
package foojay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// DefaultBaseURL is the public Foojay endpoint.
const DefaultBaseURL = "https://api.foojay.io/disco/v3.0"

const (
	cacheTTL    = 24 * time.Hour
	timeout     = 30 * time.Second
	maxResponse = 32 << 20
)

// Client queries the API. BaseURL and CacheDir are required.
type Client struct {
	BaseURL  string
	CacheDir string
	Warn     func(message string) // optional
}

// apiError is a response that the server rejected on purpose, so a cached copy
// must not hide it.
type apiError struct{ message string }

func (e apiError) Error() string { return "Foojay API: " + e.message }

// get returns the "result" array of an endpoint. A cached copy is used while
// it is fresh, and also when the server cannot be reached.
func get[T any](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	return fetch[T](ctx, c, path, query, true)
}

// fetch is get with the choice of whether an expired copy may be used.
func fetch[T any](ctx context.Context, c *Client, path string, query url.Values, useExpired bool) ([]T, error) {
	address := c.BaseURL + path + "?" + query.Encode()
	sum := sha256.Sum256([]byte(address))
	file := filepath.Join(c.CacheDir, hex.EncodeToString(sum[:])+".json")

	cached, modified, cacheErr := readCache[T](file)
	if cacheErr == nil && time.Since(modified) < cacheTTL {
		return cached, nil
	}

	data, err := download(ctx, address)
	var result []T
	if err == nil {
		result, err = decode[T](data)
	}
	if err != nil {
		var rejected apiError
		if !useExpired || cacheErr != nil || errors.As(err, &rejected) || ctx.Err() != nil {
			return nil, err
		}
		c.warn(fmt.Sprintf("using the catalog cached on %s: %v", modified.Format("2006-01-02 15:04"), err))
		return cached, nil
	}

	if err := writeCache(file, data); err != nil {
		c.warn(fmt.Sprintf("could not cache the catalog: %v", err))
	}
	return result, nil
}

func (c *Client) warn(message string) {
	if c.Warn != nil {
		c.Warn(message)
	}
}

func download(ctx context.Context, address string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "jvm-cli")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		// url.Error repeats the whole request URL, which is noise for the user.
		var request *url.Error
		if errors.As(err, &request) {
			err = request.Err
		}
		return nil, fmt.Errorf("cannot reach the Foojay API: %w", err)
	}
	defer response.Body.Close()

	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse))
	if err != nil {
		return nil, fmt.Errorf("cannot read the Foojay API response: %w", err)
	}
	status := response.StatusCode
	switch {
	case status == http.StatusOK:
		return data, nil
	case status >= 500 || status == http.StatusTooManyRequests:
		return nil, fmt.Errorf("Foojay API: %s", response.Status)
	}
	var failure struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &failure) != nil || failure.Message == "" {
		failure.Message = response.Status
	}
	return nil, apiError{failure.Message}
}

func decode[T any](data []byte) ([]T, error) {
	var body struct {
		Result []T `json:"result"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("invalid Foojay API response: %w", err)
	}
	return body.Result, nil
}

func readCache[T any](file string) ([]T, time.Time, error) {
	info, err := os.Stat(file)
	if err != nil {
		return nil, time.Time{}, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, time.Time{}, err
	}
	result, err := decode[T](data)
	return result, info.ModTime(), err
}

// writeCache replaces the file in one step, so a concurrent reader never sees
// half of it.
func writeCache(file string, data []byte) (err error) {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, fs.ModePerm); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(temp.Name())
		}
	}()
	_, err = temp.Write(data)
	if err := errors.Join(err, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), file)
}
