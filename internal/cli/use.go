package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/spec"
	"github.com/JoseVRueda/jvm/internal/store"
)

func useCommand() *cobra.Command {
	var ifVersionFile bool
	command := &cobra.Command{
		Use:   "use [version]",
		Short: "Switch this terminal to an installed JDK (default: the one in " + spec.VersionFile + ")",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if ifVersionFile {
				return useIfVersionFile(cmd)
			}
			wanted, err := specOrVersionFile(args)
			if err != nil {
				return err
			}
			// Without an argument, install reads the same version file.
			install := "jvm install"
			if len(args) == 1 {
				install += " " + args[0]
			}
			return use(cmd, wanted, install, false)
		},
	}
	// What the cd hook runs.
	command.Flags().BoolVar(&ifVersionFile, "if-version-file", false, "")
	command.Flags().MarkHidden("if-version-file")
	return command
}

// useIfVersionFile says nothing unless there is a version file that asks for a
// change.
func useIfVersionFile(cmd *cobra.Command) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	wanted, _, err := spec.FindVersionFile(dir)
	if errors.Is(err, spec.ErrNoVersionFile) {
		return nil
	}
	if err != nil {
		return err
	}
	return use(cmd, wanted, "jvm install", true)
}

// use points the session of this terminal to the newest installed JDK that
// matches. install is the command that would get one.
func use(cmd *cobra.Command, wanted spec.Spec, install string, quiet bool) error {
	root, err := store.Root()
	if err != nil {
		return err
	}
	session, err := sessionPath(root)
	if err != nil {
		return err
	}
	jdk, err := newestInstalled(root, wanted, install)
	if err != nil {
		return err
	}
	dir := store.Dir(root, jdk.Distro, jdk.Version)
	if quiet && sameFolder(session, dir) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(session), 0o755); err != nil {
		return err
	}
	if err := store.SetJunction(session, dir); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Using %s\n", name(jdk))
	return nil
}

// newestInstalled returns the newest installed JDK that matches and works.
// install is the command that would get one.
func newestInstalled(root string, wanted spec.Spec, install string) (store.Installed, error) {
	installed, err := store.List(root)
	if err != nil {
		return store.Installed{}, err
	}
	distro := cmp.Or(wanted.Distro, spec.DefaultDistro)
	for _, jdk := range installed { // newest first
		if !jdk.Broken && jdk.Distro == distro && wanted.Matches(spec.Candidate{Version: jdk.Version, LTS: jdk.LTS}) {
			return jdk, nil
		}
	}
	return store.Installed{}, fmt.Errorf("that version of %s is not installed; run: %s", distro, install)
}

func sameFolder(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

func currentCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "Show the active version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := store.Root()
			if err != nil {
				return err
			}
			home := os.Getenv("JAVA_HOME")
			if home == "" {
				return errors.New("no active version: JAVA_HOME is not set")
			}
			if _, err := os.Stat(home); errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("no active version: JAVA_HOME points to %s, which does not exist", home)
			}
			installed, err := store.List(root)
			if err != nil {
				return err
			}
			for _, jdk := range installed {
				if sameFolder(home, store.Dir(root, jdk.Distro, jdk.Version)) {
					fmt.Fprintln(cmd.OutOrStdout(), name(jdk))
					return nil
				}
			}
			if target, err := os.Readlink(home); err == nil && store.IsSession(root, home) {
				home = target
			}
			return fmt.Errorf("JAVA_HOME points to %s, which jvm does not manage", home)
		},
	}
}
