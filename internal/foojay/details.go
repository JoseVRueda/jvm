package foojay

import (
	"context"
	"errors"
	"net/url"
)

// Download says where a package is and how to verify it. Some distributions
// give the checksum, some a file that holds it, and some neither.
type Download struct {
	URL          string `json:"direct_download_uri"`
	Checksum     string `json:"checksum"`
	ChecksumType string `json:"checksum_type"`
	ChecksumURI  string `json:"checksum_uri"`
}

// Details returns the download of a package.
func (c *Client) Details(ctx context.Context, id string) (Download, error) {
	result, err := fetch[Download](ctx, c, "/ids/"+url.PathEscape(id), nil, false)
	if err != nil {
		return Download{}, err
	}
	if len(result) == 0 || result[0].URL == "" {
		return Download{}, errors.New("Foojay API: the package has no download")
	}
	return result[0], nil
}
