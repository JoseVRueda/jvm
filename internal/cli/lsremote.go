package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/foojay"
	"github.com/JoseVRueda/jvm/internal/spec"
	"github.com/JoseVRueda/jvm/internal/store"
)

type listOptions struct {
	distro  string
	ltsOnly bool
	all     bool
}

func lsRemoteCommand() *cobra.Command {
	var options listOptions
	command := &cobra.Command{
		Use:   "ls-remote [version]",
		Short: "List the versions that can be installed",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var filter *spec.Spec
			if len(args) == 1 {
				s, err := spec.Parse(args[0])
				if err != nil {
					return err
				}
				filter = &s
			}
			return list(cmd, filter, options)
		},
	}
	addDistroFlag(command, &options.distro)
	command.Flags().BoolVar(&options.ltsOnly, "lts", false, "only long-term support versions")
	command.Flags().BoolVar(&options.all, "all", false, "every version, not just the newest of each major")
	return command
}

func addDistroFlag(command *cobra.Command, distro *string) {
	command.Flags().StringVar(distro, "distro", "", "distribution to list (default "+spec.DefaultDistro+")")
}

func list(cmd *cobra.Command, filter *spec.Spec, options listOptions) error {
	distro := strings.ToLower(options.distro)
	if filter != nil && filter.Distro != "" {
		if distro != "" && distro != filter.Distro {
			return fmt.Errorf("two distributions given: %s and %s", filter.Distro, distro)
		}
		distro = filter.Distro
	}
	distro = cmp.Or(distro, spec.DefaultDistro)

	client, err := newClient(cmd)
	if err != nil {
		return err
	}
	// The newest of each major is not enough to find an exact version.
	exact := filter != nil && filter.Alias == spec.NoAlias && !filter.Version.IsMajorOnly()
	packages, err := client.Packages(cmd.Context(), distro, options.all || exact)
	if err != nil {
		return err
	}

	rows := selectPackages(packages, filter, options)
	if len(rows) == 0 {
		return errors.New("no versions of " + distro + " match")
	}
	installed, err := installedVersions(distro)
	if err != nil {
		warn(cmd, "cannot tell which versions are installed: "+err.Error())
	}
	printPackages(cmd.OutOrStdout(), rows, latestLTS(packages), installed)
	return nil
}

// selectPackages filters packages, which are sorted from newest to oldest.
func selectPackages(packages []foojay.Package, filter *spec.Spec, options listOptions) []foojay.Package {
	all := candidates(packages)
	if filter != nil && filter.Alias != spec.NoAlias {
		i, ok := filter.Resolve(all)
		if !ok || options.ltsOnly && !packages[i].LTS {
			return nil
		}
		return packages[i : i+1]
	}

	var rows []foojay.Package
	for i, p := range packages {
		if options.ltsOnly && !p.LTS || filter != nil && !filter.Matches(all[i]) {
			continue
		}
		rows = append(rows, p)
	}
	if !options.all {
		rows = slices.CompactFunc(rows, func(a, b foojay.Package) bool { return a.Major == b.Major })
	}
	return rows
}

// latestLTS returns the major of the newest long-term support version, or 0.
func latestLTS(packages []foojay.Package) int {
	major := 0
	for _, p := range packages {
		if p.LTS {
			major = max(major, p.Major)
		}
	}
	return major
}

func candidates(packages []foojay.Package) []spec.Candidate {
	c := make([]spec.Candidate, len(packages))
	for i, p := range packages {
		c[i] = spec.Candidate{Version: p.Version, LTS: p.LTS}
	}
	return c
}

// installedVersions returns the versions of a distribution that are installed.
func installedVersions(distro string) (map[string]bool, error) {
	root, err := store.Root()
	if err != nil {
		return nil, err
	}
	installed, err := store.List(root)
	if err != nil {
		return nil, err
	}
	versions := map[string]bool{}
	for _, jdk := range installed {
		if jdk.Distro == distro && !jdk.Broken {
			versions[jdk.Version.String()] = true
		}
	}
	return versions, nil
}

func printPackages(out io.Writer, packages []foojay.Package, latestLTSMajor int, installed map[string]bool) {
	width := 0
	for _, p := range packages {
		width = max(width, len(p.Version.String()))
	}
	for _, p := range packages {
		note := ""
		if p.LTS {
			note = "LTS"
			if p.Major == latestLTSMajor {
				note = "LTS (latest)"
			}
		}
		if installed[p.Version.String()] {
			// "LTS (latest)" is the widest note.
			note = fmt.Sprintf("%-12s  installed", note)
		}
		line := fmt.Sprintf("  %2d  %-*s  %s", p.Major, width, p.Version, note)
		fmt.Fprintln(out, strings.TrimRight(line, " "))
	}
}
