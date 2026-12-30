package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/store"
)

func lsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List the installed versions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := store.Root()
			if err != nil {
				return err
			}
			installed, err := store.List(root)
			if err != nil {
				return err
			}
			if len(installed) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "No versions installed; try: jvm install lts")
				return nil
			}
			width := 0
			for _, jdk := range installed {
				width = max(width, len(name(jdk)))
			}
			home := os.Getenv("JAVA_HOME")
			for _, jdk := range installed {
				note := ""
				if jdk.LTS {
					note = "LTS"
				}
				if jdk.Broken {
					note = "broken link"
				}
				mark := " "
				if home != "" && sameFolder(home, store.Dir(root, jdk.Distro, jdk.Version)) {
					mark = "*"
				}
				line := fmt.Sprintf("%s %-*s  %s", mark, width, name(jdk), note)
				fmt.Fprintln(cmd.OutOrStdout(), strings.TrimRight(line, " "))
			}
			return nil
		},
	}
}

// name is the spec that selects exactly this JDK.
func name(jdk store.Installed) string { return jdk.Distro + "@" + jdk.Version.String() }
