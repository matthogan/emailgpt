package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func versionCommand(opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintf(cmd.OutOrStdout(), "%s commit=%s date=%s\n", opts.version, opts.commit, opts.date)
			return nil
		},
	}
}
