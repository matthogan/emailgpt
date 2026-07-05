package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/providers/gmail"
	"github.com/matthogan/emailgpt/internal/reconcile"
)

func queueCommand(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{Use: "queue", Short: "Queue commands"}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List outbox events",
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
			events, err := db.ListOutbox(cmd.Context(), 50)
			if err != nil {
				return err
			}
			for _, ev := range events {
				fmt.Fprintf(cmd.OutOrStdout(), "%d\t%s\t%s\t%s\tattempts=%d\tavailable=%s\n", ev.ID, ev.Status, ev.EventType, ev.AggregateID, ev.Attempts, ev.AvailableAt)
			}
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "retry <request-id>",
		Short: "Queue a retry for a request",
		Args:  cobra.ExactArgs(1),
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
			return db.RetryRequest(cmd.Context(), args[0])
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "reconcile-ambiguous",
		Short: "Reconcile ambiguous Gmail sends and drafts",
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
			client, err := gmail.NewClient(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			results, err := reconcile.New(db, client).ReconcileAmbiguous(cmd.Context(), 50)
			if err != nil {
				return err
			}
			for _, result := range results {
				printReconcileResult(cmd, result)
			}
			return nil
		},
	})
	dead := &cobra.Command{Use: "dead-letter", Short: "Dead-letter commands"}
	dead.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List dead-letter requests",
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
			reqs, err := db.ListRequestsByStatus(cmd.Context(), "dead_letter", 50)
			if err != nil {
				return err
			}
			for _, req := range reqs {
				fmt.Fprintf(cmd.OutOrStdout(), "request\t%s\t%s\t%s\t%s\n", req.ID, req.FromAddr, req.Subject, req.LastError.String)
			}
			events, err := db.ListOutboxByStatus(cmd.Context(), "dead_letter", 50)
			if err != nil {
				return err
			}
			for _, ev := range events {
				fmt.Fprintf(cmd.OutOrStdout(), "outbox_event\t%d\t%s\t%s\t%s\tattempts=%d\t%s\n", ev.ID, ev.EventType, ev.AggregateType, ev.AggregateID, ev.Attempts, ev.LastError.String)
			}
			return nil
		},
	})
	cmd.AddCommand(dead)
	return cmd
}
