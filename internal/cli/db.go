package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/store"
)

func dbCommand(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{Use: "db", Short: "Database commands"}
	cmd.AddCommand(&cobra.Command{
		Use:   "migrate",
		Short: "Run database migrations",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			db, err := openDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			if err := db.Migrate(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "migrations ok")
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show database status",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			db, err := openDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			if err := db.Migrate(cmd.Context()); err != nil {
				return err
			}
			version, err := db.MigrationVersion(cmd.Context())
			if err != nil {
				return err
			}
			pending, leased, dead, err := db.QueueDepth(cmd.Context())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "db: %s\nschema: %s\noutbox_pending: %d\noutbox_leased: %d\noutbox_dead_letter: %d\n", cfg.App.DatabasePath, version, pending, leased, dead)
			return nil
		},
	})
	var olderThan string
	var vacuum bool
	cleanup := &cobra.Command{
		Use:   "cleanup",
		Short: "Apply retention cleanup",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			db, err := openDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			d, err := parseAge(olderThan)
			if err != nil {
				return err
			}
			before := time.Now().Add(-d)
			return db.Cleanup(cmd.Context(), store.CleanupOptions{RawPayloadBefore: before, RequestBodyBefore: before, ResponseBefore: before, Vacuum: vacuum})
		},
	}
	cleanup.Flags().StringVar(&olderThan, "older-than", "365d", "retention age, e.g. 365d")
	cleanup.Flags().BoolVar(&vacuum, "vacuum", false, "run VACUUM after cleanup")
	cmd.AddCommand(cleanup)
	cmd.AddCommand(&cobra.Command{
		Use:   "backup <path>",
		Short: "Copy the SQLite database file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			src, err := os.Open(cfg.App.DatabasePath)
			if err != nil {
				return err
			}
			defer src.Close()
			dst, err := os.OpenFile(args[0], os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			defer dst.Close()
			_, err = io.Copy(dst, src)
			return err
		},
	})
	return cmd
}

func parseAge(raw string) (time.Duration, error) {
	if strings.HasSuffix(raw, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if err != nil {
			return 0, err
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	return time.ParseDuration(raw)
}

func openDB(ctx context.Context, cfg app.Config) (*store.DB, error) {
	if err := app.EnsureDirs(cfg); err != nil {
		return nil, err
	}
	return store.Open(ctx, cfg.App.DatabasePath)
}
