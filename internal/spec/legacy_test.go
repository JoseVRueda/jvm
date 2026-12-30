package spec

import "testing"

// Older tools write Java 8 as 1.8.
func TestParseLegacyVersions(t *testing.T) {
	for input, want := range map[string]string{
		"1.8": "8", "1.8.0": "8.0", "zulu@1.7": "7", "1": "1", "11.0.1": "11.0.1",
	} {
		s, err := Parse(input)
		if err != nil || s.Version.String() != want {
			t.Errorf("Parse(%q) = %q, %v, want %q", input, s.Version, err, want)
		}
	}
}
