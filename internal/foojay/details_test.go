package foojay

import (
	"context"
	"testing"
)

func TestDetails(t *testing.T) {
	f := newFakeAPI(t, `{"result":[{"filename":"jdk.zip","direct_download_uri":"https://x/jdk.zip",
		"checksum":"abc","checksum_type":"sha256","checksum_uri":"https://x/jdk.zip.sha256"}]}`)
	c, _ := newClient(t, f)

	got, err := c.Details(context.Background(), "123")

	want := Download{URL: "https://x/jdk.zip", Checksum: "abc", ChecksumType: "sha256", ChecksumURI: "https://x/jdk.zip.sha256"}
	if err != nil || got != want || f.requests[0].Path != "/ids/123" {
		t.Errorf("got %+v, %v, path %s", got, err, f.requests[0].Path)
	}
}

func TestDetailsWithoutDownload(t *testing.T) {
	f := newFakeAPI(t, `{"result":[]}`)
	c, _ := newClient(t, f)

	if _, err := c.Details(context.Background(), "123"); err == nil {
		t.Error("expected an error")
	}
}
