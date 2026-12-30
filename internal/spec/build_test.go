package spec

import "testing"

// A build number belongs to one exact release.
func TestMatchesWithBuildNeedsTheSameNumbers(t *testing.T) {
	for _, tt := range []struct {
		spec, version string
		want          bool
	}{
		{"21.0.5+11", "21.0.5+11", true},
		{"21.0.5+11", "21.0.5.1+11", false},
		{"21+35", "21.0.1+35", false},
		{"21.0.0+35", "21+35", true},
		{"21.0.5", "21.0.5.1+11", true},
	} {
		s, err := Parse(tt.spec)
		if err != nil {
			t.Fatal(err)
		}
		v, err := ParseVersion(tt.version)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Matches(Candidate{Version: v}); got != tt.want {
			t.Errorf("%s matches %s = %v, want %v", tt.spec, tt.version, got, tt.want)
		}
	}
}
