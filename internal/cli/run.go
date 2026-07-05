package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/app"
	appruntime "github.com/matthogan/emailgpt/internal/runtime"
)

func runCommand(opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Run the long-lived scanner and worker service",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			log := app.NewLogger(cfg.App.LogLevel)
			return appruntime.NewSupervisor(cfg, log, opts.version, opts.commit, opts.date).Run(cmd.Context())
		},
	}
}

func scanCommand(opts *rootOptions) *cobra.Command {
	var once bool
	var drain string
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan the mailbox",
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = once
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			d, err := time.ParseDuration(drain)
			if err != nil {
				return err
			}
			log := app.NewLogger(cfg.App.LogLevel)
			return appruntime.NewSupervisor(cfg, log, opts.version, opts.commit, opts.date).ScanOnce(cmd.Context(), d)
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "perform one scan cycle")
	cmd.Flags().StringVar(&drain, "drain-timeout", "2m", "maximum time to allow queued work to drain")
	return cmd
}
