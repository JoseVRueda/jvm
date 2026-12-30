package cli

import "github.com/spf13/cobra"

func ltsCommand() *cobra.Command {
	options := listOptions{ltsOnly: true}
	command := &cobra.Command{
		Use:   "lts",
		Short: "List the long-term support versions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return list(cmd, nil, options)
		},
	}
	addDistroFlag(command, &options.distro)
	return command
}
