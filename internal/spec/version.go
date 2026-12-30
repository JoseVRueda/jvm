// Package spec parses version specs such as "temurin@21.0.5+11" and orders
// Java versions.
package spec

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Version is a Java version such as "21.0.13.1+2".
type Version struct {
	text     string
	numbers  []int
	build    int
	hasBuild bool
}

var versionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*(\+[0-9]+)?$`)

// ParseVersion parses dot-separated numbers with an optional "+build".
func ParseVersion(s string) (Version, error) {
	invalid := fmt.Errorf("invalid Java version %q", s)
	if !versionPattern.MatchString(s) {
		return Version{}, invalid
	}
	v := Version{text: s}
	numbers, build, hasBuild := strings.Cut(s, "+")
	for _, part := range strings.Split(numbers, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return Version{}, invalid
		}
		v.numbers = append(v.numbers, n)
	}
	if hasBuild {
		n, err := strconv.Atoi(build)
		if err != nil {
			return Version{}, invalid
		}
		v.build, v.hasBuild = n, true
	}
	return v, nil
}

func (v Version) String() string { return v.text }

// Major returns the first number of the version.
func (v Version) Major() int { return v.number(0) }

// IsMajorOnly reports whether the version is just a major, such as "21".
func (v Version) IsMajorOnly() bool { return len(v.numbers) == 1 && !v.hasBuild }

// number treats missing positions as zero, so "21" equals "21.0.0".
func (v Version) number(i int) int {
	if i < len(v.numbers) {
		return v.numbers[i]
	}
	return 0
}

// Compare returns -1, 0 or 1. Numbers are compared first, then the build.
func (v Version) Compare(o Version) int {
	for i := range max(len(v.numbers), len(o.numbers)) {
		if c := cmp.Compare(v.number(i), o.number(i)); c != 0 {
			return c
		}
	}
	return cmp.Compare(v.build, o.build)
}
