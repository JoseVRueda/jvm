package foojay

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/JoseVRueda/jvm/internal/spec"
)

// Package is an installable JDK.
type Package struct {
	ID      string
	Version spec.Version
	Major   int
	LTS     bool
}

// Distribution is a JDK vendor build.
type Distribution struct {
	ID   string // the name used in specs, e.g. "zulu"
	Name string
}

type rawPackage struct {
	ID           string   `json:"id"`
	Distribution string   `json:"distribution"`
	Major        int      `json:"major_version"`
	JavaVersion  string   `json:"java_version"`
	Term         string   `json:"term_of_support"`
	Features     []string `json:"feature"`
}

type rawDistribution struct {
	ID         string `json:"api_parameter"`
	Name       string `json:"name"`
	Maintained bool   `json:"maintained"`
}

// excluded reports distributions that number their releases in a way that shows
// up as the wrong Java version.
func excluded(distro string) bool {
	return strings.HasPrefix(distro, "graalvm_ce") || distro == "gluon_graalvm"
}

func windowsQuery() url.Values {
	return url.Values{
		"operating_system":      {"windows"},
		"architecture":          {"x64"},
		"archive_type":          {"zip"},
		"package_type":          {"jdk"},
		"release_status":        {"ga"},
		"javafx_bundled":        {"false"},
		"directly_downloadable": {"true"},
	}
}

// Packages lists the versions of a distribution, newest first. With
// allVersions false, only the newest of each major is returned.
func (c *Client) Packages(ctx context.Context, distro string, allVersions bool) ([]Package, error) {
	if excluded(distro) {
		return nil, fmt.Errorf("distribution %q is not supported", distro)
	}
	query := windowsQuery()
	query.Set("distribution", distro)
	if !allVersions {
		query.Set("latest", "available")
	}
	raw, err := get[rawPackage](ctx, c, "/packages", query)
	if err != nil {
		return nil, err
	}

	// Plain builds go first, so they win over variants such as CRaC when the
	// duplicates are removed below.
	slices.SortStableFunc(raw, func(a, b rawPackage) int {
		return cmp.Compare(len(a.Features), len(b.Features))
	})
	var packages []Package
	for _, r := range raw {
		version, err := spec.ParseVersion(r.JavaVersion)
		if err != nil {
			continue
		}
		packages = append(packages, Package{ID: r.ID, Version: version, Major: r.Major, LTS: r.Term == "lts"})
	}
	slices.SortStableFunc(packages, func(a, b Package) int { return b.Version.Compare(a.Version) })

	return slices.CompactFunc(packages, func(a, b Package) bool {
		if allVersions {
			return a.Version.Compare(b.Version) == 0
		}
		return a.Major == b.Major
	}), nil
}

// Distributions lists the maintained distributions that have something to
// install on Windows, sorted by ID.
func (c *Client) Distributions(ctx context.Context) ([]Distribution, error) {
	query := windowsQuery()
	query.Set("latest", "available")
	packages, err := get[rawPackage](ctx, c, "/packages", query)
	if err != nil {
		return nil, err
	}
	available := map[string]bool{}
	for _, p := range packages {
		available[p.Distribution] = true
	}

	raw, err := get[rawDistribution](ctx, c, "/distributions", url.Values{"include_versions": {"false"}})
	if err != nil {
		return nil, err
	}
	var distributions []Distribution
	for _, r := range raw {
		if r.Maintained && available[r.ID] && !excluded(r.ID) {
			distributions = append(distributions, Distribution{ID: r.ID, Name: r.Name})
		}
	}
	slices.SortFunc(distributions, func(a, b Distribution) int { return cmp.Compare(a.ID, b.ID) })
	return distributions, nil
}
