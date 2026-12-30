package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/install"
	"github.com/JoseVRueda/jvm/internal/spec"
	"github.com/JoseVRueda/jvm/internal/store"
)

func installCommand() *cobra.Command {
	var allowUnverified bool
	command := &cobra.Command{
		Use:   "install [version]",
		Short: "Download and install a JDK (default: the one in " + spec.VersionFile + ")",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wanted, err := specOrVersionFile(args)
			if err != nil {
				return err
			}
			return installSpec(cmd, wanted, allowUnverified)
		},
	}
	command.Flags().BoolVar(&allowUnverified, "allow-unverified", false, "install a download that has no published checksum")
	return command
}

// specOrVersionFile parses the argument, or reads the project's version file
// when there is none.
func specOrVersionFile(args []string) (spec.Spec, error) {
	if len(args) == 1 {
		return spec.Parse(args[0])
	}
	dir, err := os.Getwd()
	if err != nil {
		return spec.Spec{}, err
	}
	s, _, err := spec.FindVersionFile(dir)
	return s, err
}

func installSpec(cmd *cobra.Command, wanted spec.Spec, allowUnverified bool) error {
	distro := cmp.Or(wanted.Distro, spec.DefaultDistro)
	root, err := store.Root()
	if err != nil {
		return err
	}
	store.Clean(root)
	client, err := newClient(cmd)
	if err != nil {
		return err
	}
	// The newest of each major is not enough to find an exact version.
	exact := wanted.Alias == spec.NoAlias && !wanted.Version.IsMajorOnly()
	packages, err := client.Packages(cmd.Context(), distro, exact)
	if err != nil {
		return err
	}
	i, ok := wanted.Resolve(candidates(packages))
	if !ok {
		return errors.New("no versions of " + distro + " match")
	}
	found := packages[i]
	name := distro + "@" + found.Version.String()

	dest := store.Dir(root, distro, found.Version)
	if _, err := os.Stat(dest); err == nil {
		fmt.Fprintf(cmd.OutOrStdout(), "%s is already installed\n", name)
		return nil
	}
	// Something is there, but it leads nowhere.
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("%s is a link to a folder that no longer exists; remove it with: jvm uninstall %s", name, name)
	}

	download, err := client.Details(cmd.Context(), found.ID)
	if err != nil {
		return err
	}
	request := install.Request{
		URL:             download.URL,
		Checksum:        download.Checksum,
		ChecksumType:    download.ChecksumType,
		ChecksumURI:     download.ChecksumURI,
		AllowUnverified: allowUnverified,
		DownloadDir:     filepath.Join(root, "cache", "downloads"),
		Dest:            dest,
		Finish:          func(dir string) error { return store.WriteMetadata(dir, found.LTS) },
	}
	if !request.Unverified() || allowUnverified {
		if request.Unverified() {
			fmt.Fprintf(cmd.ErrOrStderr(), "jvm: warning: no checksum published for %s; installing it unverified\n", name)
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "Downloading %s...\n", name)
	}
	err = install.Install(cmd.Context(), request)
	if errors.Is(err, install.ErrAlreadyInstalled) {
		fmt.Fprintf(cmd.OutOrStdout(), "%s is already installed\n", name)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Installed %s\n", name)
	return nil
}
