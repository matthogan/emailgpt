package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/providers/gmail"
)

func doctorCommand(opts *rootOptions) *cobra.Command {
	var checkLLM bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Run diagnostics",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "config: ok")
			db, err := openDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			if err := db.Migrate(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "db: ok")
			if _, err := os.Stat(cfg.Gmail.TokenFile); err == nil {
				client, err := gmail.NewClient(cmd.Context(), cfg)
				if err != nil {
					fmt.Fprintf(cmd.OutOrStdout(), "gmail: %v\n", err)
				} else if profile, err := client.Profile(cmd.Context()); err != nil {
					fmt.Fprintf(cmd.OutOrStdout(), "gmail: %v\n", err)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "gmail: ok (%s)\n", profile.EmailAddress)
				}
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "gmail: token not found (%s)\n", cfg.Gmail.TokenFile)
			}
			if os.Getenv(cfg.LLM.APIKeyEnv) == "" {
				fmt.Fprintf(cmd.OutOrStdout(), "llm: missing %s\n", cfg.LLM.APIKeyEnv)
			} else if checkLLM {
				fmt.Fprintln(cmd.OutOrStdout(), "llm: api key present; live request not run by doctor MVP")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "llm: api key present")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&checkLLM, "llm", false, "include LLM connectivity diagnostics")
	return cmd
}
