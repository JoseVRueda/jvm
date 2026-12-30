package spec

import "testing"

func mustVersion(t *testing.T, s string) Version {
	t.Helper()
	v, err := ParseVersion(s)
	if err != nil {
		t.Fatalf("ParseVersion(%q): %v", s, err)
	}
	return v
}

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"21.0.13.1+2", "21.0.13+9", 1},
		{"21.0.13+9", "21.0.13.1+2", -1},
		{"21.0.10+1", "21.0.9+10", 1},
		{"25.0.5+11", "25.0.5+8", 1},
		{"27+36", "27", 1},
		{"21", "21.0.0", 0},
		{"25.0.5.1+635102", "25.0.5.1+635102", 0},
		{"8.0.514+1", "11.0.33.1+1", -1},
	}
	for _, tt := range tests {
		if got := mustVersion(t, tt.a).Compare(mustVersion(t, tt.b)); got != tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestParseVersionRejectsInvalid(t *testing.T) {
	for _, s := range []string{"", "abc", "21.", ".21", "21..1", "21+", "21+x", "-21", "21.0-ea"} {
		if _, err := ParseVersion(s); err == nil {
			t.Errorf("ParseVersion(%q) accepted invalid input", s)
		}
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		in      string
		distro  string
		alias   Alias
		version string
	}{
		{"21", "", NoAlias, "21"},
		{"21.0.5", "", NoAlias, "21.0.5"},
		{"lts", "", LTS, ""},
		{"LTS", "", LTS, ""},
		{"latest", "", Latest, ""},
		{"zulu@21", "zulu", NoAlias, "21"},
		{"temurin@21.0.5+11", "temurin", NoAlias, "21.0.5+11"},
		{"Zulu@lts", "zulu", LTS, ""},
		{" 17 \r\n", "", NoAlias, "17"},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.in, err)
			continue
		}
		if got.Distro != tt.distro || got.Alias != tt.alias || got.Version.String() != tt.version {
			t.Errorf("Parse(%q) = {%q %v %q}, want {%q %v %q}",
				tt.in, got.Distro, got.Alias, got.Version.String(), tt.distro, tt.alias, tt.version)
		}
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	for _, s := range []string{"", "@21", "zulu@", "zulu@@21", "zu lu@21", `..\x@21`, "zulu", "newest"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) accepted invalid input", s)
		}
	}
}

func TestResolve(t *testing.T) {
	var candidates []Candidate
	for _, c := range []struct {
		v   string
		lts bool
	}{
		{"17.0.21+9", true},
		{"21.0.5+11", true},
		{"21.0.5.1+2", true},
		{"21.0.13+9", true},
		{"25.0.5+11", true},
		{"27.0.1+9", false},
		{"21.0.50+1", true},
	} {
		candidates = append(candidates, Candidate{Version: mustVersion(t, c.v), LTS: c.lts})
	}

	tests := []struct{ spec, want string }{
		{"latest", "27.0.1+9"},
		{"lts", "25.0.5+11"},
		{"21", "21.0.50+1"},
		{"21.0.5", "21.0.5.1+2"},
		{"21.0.5+11", "21.0.5+11"},
		{"19", ""},
		{"21.0.5+99", ""},
	}
	for _, tt := range tests {
		s, err := Parse(tt.spec)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tt.spec, err)
		}
		got := ""
		if i, ok := s.Resolve(candidates); ok {
			got = candidates[i].Version.String()
		}
		if got != tt.want {
			t.Errorf("Resolve(%q) = %q, want %q", tt.spec, got, tt.want)
		}
	}
}
