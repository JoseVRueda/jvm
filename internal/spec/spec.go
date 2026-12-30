package spec

import (
	"fmt"
	"regexp"
	"strings"
)

// DefaultDistro is used when a spec does not name a distribution.
const DefaultDistro = "temurin"

// Alias is a symbolic version.
type Alias int

const (
	NoAlias Alias = iota
	LTS
	Latest
)

// Spec is what the user asks for: an optional distribution plus either an alias
// or a (possibly partial) version.
type Spec struct {
	Distro  string // empty when not given
	Alias   Alias
	Version Version // zero when Alias is set
}

var (
	distroPattern = regexp.MustCompile(`^[a-z0-9_]+$`)
	legacyPattern = regexp.MustCompile(`^1\.[2-9]([.+]|$)`)
)

// Parse parses "[distro@](version|lts|latest)".
func Parse(input string) (Spec, error) {
	invalid := fmt.Errorf("invalid version %q: expected something like 21, 21.0.5, lts, latest or zulu@21", input)

	var s Spec
	rest := strings.ToLower(strings.TrimSpace(input))
	if distro, version, found := strings.Cut(rest, "@"); found {
		if !distroPattern.MatchString(distro) {
			return Spec{}, invalid
		}
		s.Distro, rest = distro, version
	}

	// Older tools write Java 8 as 1.8.
	if legacyPattern.MatchString(rest) {
		rest = strings.TrimPrefix(rest, "1.")
	}

	switch rest {
	case "lts":
		s.Alias = LTS
	case "latest":
		s.Alias = Latest
	default:
		v, err := ParseVersion(rest)
		if err != nil {
			return Spec{}, invalid
		}
		s.Version = v
	}
	return s, nil
}

// Candidate is a version a spec can resolve to.
type Candidate struct {
	Version Version
	LTS     bool
}

// Matches reports whether c satisfies the spec, ignoring the distribution.
// A partial version matches every version that starts with it.
func (s Spec) Matches(c Candidate) bool {
	switch s.Alias {
	case Latest:
		return true
	case LTS:
		return c.LTS
	}
	// A build belongs to one release, so with it no number is left open.
	length := len(s.Version.numbers)
	if s.Version.hasBuild {
		length = max(length, len(c.Version.numbers))
	}
	for i := range length {
		if c.Version.number(i) != s.Version.number(i) {
			return false
		}
	}
	return !s.Version.hasBuild || c.Version.build == s.Version.build
}

// Resolve returns the index of the highest candidate that matches the spec.
func (s Spec) Resolve(candidates []Candidate) (int, bool) {
	best := -1
	for i, c := range candidates {
		if s.Matches(c) && (best < 0 || c.Version.Compare(candidates[best].Version) > 0) {
			best = i
		}
	}
	return best, best >= 0
}
