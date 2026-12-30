// Package winenvtest gives tests registry keys of their own, so that they never
// touch the real environment.
package winenvtest

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/JoseVRueda/jvm/internal/winenv"
)

// Key returns an empty key that is removed when the test ends.
func Key(t *testing.T) winenv.Key {
	t.Helper()
	path := fmt.Sprintf(`Software\jvm-test-%x`, rand.Uint64())
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	key.Close()
	t.Cleanup(func() {
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
			t.Error(err)
		}
	})
	return winenv.Key{Root: registry.CURRENT_USER, Path: path}
}
