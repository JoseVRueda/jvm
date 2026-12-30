package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/JoseVRueda/jvm/internal/spec"
)

func distrosCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "distros",
		Short: "List the available distributions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newClient(cmd)
			if err != nil {
				return err
			}
			distributions, err := client.Distributions(cmd.Context())
			if err != nil {
				return err
			}
			width := 0
			for _, d := range distributions {
				width = max(width, len(d.ID))
			}
			for _, d := range distributions {
				mark := " "
				if d.ID == spec.DefaultDistro {
					mark = "*"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s %-*s  %s\n", mark, width, d.ID, d.Name)
			}
			return nil
		},
	}
}
