package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/spec"
	"github.com/JoseVRueda/jvm/internal/store"
	"github.com/JoseVRueda/jvm/internal/winenv"
)

func defaultCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "default <version>",
		Short: "Set the version that new terminals and IDEs start on",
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
			jdk, err := newestInstalled(root, wanted, "jvm install "+args[0])
			if err != nil {
				return err
			}
			link := store.DefaultLink(root)
			if err := store.SetJunction(link, store.Dir(root, jdk.Distro, jdk.Version)); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Default is now %s\n", name(jdk))

			home, err := windows.user.Get("JAVA_HOME")
			if err == nil && !winenv.SameDir(home.Data, link) {
				fmt.Fprintf(cmd.OutOrStdout(), "JAVA_HOME does not point to %s yet; for IDEs and other programs to use it, run: jvm setup\n",
					filepath.Clean(link))
			}
			return err
		},
	}
}
