package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/providers/gmail"
	"github.com/matthogan/emailgpt/internal/reconcile"
)

func requestCommand(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{Use: "request", Short: "Request commands"}
	cmd.AddCommand(&cobra.Command{
		Use:   "show <request-id>",
		Short: "Show a request",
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
			req, err := db.GetRequest(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "id: %s\nstatus: %s\nfrom: %s\nreply_to: %s\nsubject: %s\nreceived: %s\nlast_error: %s\n\n%s\n",
				req.ID, req.Status, req.FromAddr, req.ReplyToAddr.String, req.Subject, req.ReceivedAt.String, req.LastError.String, req.NormalizedBody)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "replay-llm <request-id>",
		Short: "Queue LLM replay for a request",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return retryRequest(opts, cmd, args[0])
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "resend <request-id>",
		Short: "Queue send retry for a request",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return retryRequest(opts, cmd, args[0])
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "reconcile <request-id>",
		Short: "Reconcile an ambiguous Gmail send or draft",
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
			client, err := gmail.NewClient(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			result, err := reconcile.New(db, client).ReconcileRequest(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			printReconcileResult(cmd, result)
			return nil
		},
	})
	return cmd
}

func printReconcileResult(cmd *cobra.Command, result reconcile.Result) {
	if result.Found {
		fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\tfound\n", result.RequestID, result.SendID, result.Status)
		return
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n", result.RequestID, result.SendID, result.Status, result.Reason)
}

func retryRequest(opts *rootOptions, cmd *cobra.Command, id string) error {
	cfg, err := loadConfig(opts)
	if err != nil {
		return err
	}
	db, err := openDB(cmd.Context(), cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.RetryRequest(cmd.Context(), id)
}
