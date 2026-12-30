package foojay

import (
	"context"
	"testing"
	"time"
)

// A download address can change, so an old one is worse than an error.
func TestDetailsDoesNotUseAnExpiredCache(t *testing.T) {
	f := newFakeAPI(t, `{"result":[{"direct_download_uri":"https://x/jdk.zip"}]}`)
	c, _ := newClient(t, f)
	if _, err := c.Details(context.Background(), "1"); err != nil {
		t.Fatal(err)
	}
	age(t, c.CacheDir, 25*time.Hour)
	f.server.Close()

	if got, err := c.Details(context.Background(), "1"); err == nil {
		t.Errorf("got %+v, want an error", got)
	}
}
