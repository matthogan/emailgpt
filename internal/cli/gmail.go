package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/providers/gmail"
)

func gmailCommand(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{Use: "gmail", Short: "Gmail commands"}
	cmd.AddCommand(authCommand(opts))
	labels := &cobra.Command{Use: "labels", Short: "Gmail label commands"}
	labels.AddCommand(&cobra.Command{
		Use:   "ensure",
		Short: "Ensure configured Gmail labels exist",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			client, err := gmail.NewClient(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			if err := client.EnsureConfiguredLabels(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "labels ok")
			return nil
		},
	})
	cmd.AddCommand(labels)
	return cmd
}

func authCommand(opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "auth",
		Short: "Run Gmail installed-app OAuth",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			return gmail.RunInstalledAppAuth(cmd.Context(), cfg.Gmail.CredentialsFile, cfg.Gmail.TokenFile, cfg.EffectiveGmailScopes())
		},
	}
}
