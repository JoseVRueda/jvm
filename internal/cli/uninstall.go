package cli

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/spec"
	"github.com/JoseVRueda/jvm/internal/store"
)

func uninstallCommand() *cobra.Command {
	var force bool
	command := &cobra.Command{
		Use:   "uninstall <version>",
		Short: "Remove an installed JDK",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wanted, err := spec.Parse(args[0])
			if err != nil {
				return err
			}
			root, err := store.Root()
			if err != nil {
				return err
			}
			store.Clean(root)
			jdk, err := findInstalled(root, wanted)
			if err != nil {
				return err
			}
			if store.IsDefault(root, jdk) && !force {
				return fmt.Errorf("%s is the default version; use --force to remove it anyway", name(jdk))
			}
			err = store.Remove(root, jdk)
			var leftover *store.LeftoverError
			switch {
			case errors.As(err, &leftover):
				warn(cmd, leftover.Error())
			case err != nil:
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Uninstalled %s\n", name(jdk))
			return nil
		},
	}
	command.Flags().BoolVar(&force, "force", false, "remove it even if it is the default")
	return command
}

// findInstalled returns the one installed JDK to remove. A partial version that
// fits several is refused rather than guessed.
func findInstalled(root string, wanted spec.Spec) (store.Installed, error) {
	installed, err := store.List(root)
	if err != nil {
		return store.Installed{}, err
	}
	distro := cmp.Or(wanted.Distro, spec.DefaultDistro)
	matches := slices.DeleteFunc(installed, func(jdk store.Installed) bool {
		return jdk.Distro != distro || !wanted.Matches(spec.Candidate{Version: jdk.Version, LTS: jdk.LTS})
	})
	switch {
	case len(matches) == 0:
		return store.Installed{}, errors.New("that version of " + distro + " is not installed; see jvm ls")
	case wanted.Alias != spec.NoAlias || len(matches) == 1:
		return matches[0], nil // List sorts the newest first
	}
	names := make([]string, len(matches))
	for i, jdk := range matches {
		if jdk.Version.String() == wanted.Version.String() {
			return jdk, nil
		}
		names[i] = name(jdk)
	}
	return store.Installed{}, fmt.Errorf("several versions match, choose one: %s", strings.Join(names, ", "))
}
