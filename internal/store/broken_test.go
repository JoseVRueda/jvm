package store

import (
	"os"
	"slices"
	"testing"
)

func TestBrokenLinkedVersion(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	fakeJDK(t, root, "temurin", "17", true)
	link := Dir(root, "temurin", version(t, "21"))
	junction(t, link, target)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}

	got, err := List(root)
	if err != nil || !slices.Equal(names(got), []string{"temurin@21", "temurin@17 LTS"}) {
		t.Fatalf("List = %v, %v", names(got), err)
	}
	if !got[0].Broken || got[1].Broken {
		t.Errorf("Broken = %v, %v", got[0].Broken, got[1].Broken)
	}
	if err := Remove(root, got[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); err == nil {
		t.Error("the link is still there")
	}
}
