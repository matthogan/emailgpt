package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/matthogan/emailgpt/internal/safety"
	"github.com/matthogan/emailgpt/internal/store"
)

func rateCommand(opts *rootOptions) *cobra.Command {
	var sender string
	cmd := &cobra.Command{
		Use:   "rate",
		Short: "Show current rate-limit usage",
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
			now := time.Now().UTC()
			hourSince := now.Add(-time.Hour)
			monthSince := now.AddDate(0, -1, 0)
			globalHour, err := db.CountAcceptedRequestsSince(cmd.Context(), hourSince)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "global_hour: %d/%s\n", globalHour, limitString(cfg.RateLimits.TotalRequestsPerHour))
			fmt.Fprintf(cmd.OutOrStdout(), "window_hour_since: %s\n", hourSince.Format(time.RFC3339))
			fmt.Fprintf(cmd.OutOrStdout(), "window_month_since: %s\n", monthSince.Format(time.RFC3339))
			fmt.Fprintln(cmd.OutOrStdout())
			fmt.Fprintf(cmd.OutOrStdout(), "%-36s %12s %13s\n", "sender", "hour", "month")
			fmt.Fprintf(cmd.OutOrStdout(), "%-36s %12s %13s\n", strings.Repeat("-", 36), strings.Repeat("-", 12), strings.Repeat("-", 13))
			if sender != "" {
				addr, _, ok := safety.NormalizeAddr(sender)
				if !ok {
					return fmt.Errorf("invalid sender email address: %s", sender)
				}
				hourCount, err := db.CountAcceptedRequestsBySenderSince(cmd.Context(), addr, hourSince)
				if err != nil {
					return err
				}
				monthCount, err := db.CountAcceptedRequestsBySenderSince(cmd.Context(), addr, monthSince)
				if err != nil {
					return err
				}
				printSenderRate(cmd, store.SenderRateState{FromAddr: addr, HourCount: hourCount, MonthCount: monthCount}, cfg.RateLimits.PerSenderRequestsPerHour, cfg.RateLimits.PerSenderRequestsPerMonth)
				return nil
			}
			states, err := db.ListSenderRateStates(cmd.Context(), hourSince, monthSince)
			if err != nil {
				return err
			}
			states = mergeRegisteredSenders(states, cfg.Safety.AllowedSenders)
			if len(states) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "(no accepted requests in current month window)")
				return nil
			}
			for _, state := range states {
				printSenderRate(cmd, state, cfg.RateLimits.PerSenderRequestsPerHour, cfg.RateLimits.PerSenderRequestsPerMonth)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&sender, "sender", "", "show rate state for one sender email address")
	return cmd
}

func mergeRegisteredSenders(states []store.SenderRateState, registered []string) []store.SenderRateState {
	seen := make(map[string]bool, len(states)+len(registered))
	for _, state := range states {
		seen[state.FromAddr] = true
	}
	for _, raw := range registered {
		addr, _, ok := safety.NormalizeAddr(raw)
		if !ok || seen[addr] {
			continue
		}
		states = append(states, store.SenderRateState{FromAddr: addr})
		seen[addr] = true
	}
	return states
}

func printSenderRate(cmd *cobra.Command, state store.SenderRateState, hourLimit, monthLimit int) {
	fmt.Fprintf(cmd.OutOrStdout(), "%-36s %12s %13s\n",
		state.FromAddr,
		fmt.Sprintf("%d/%s", state.HourCount, limitString(hourLimit)),
		fmt.Sprintf("%d/%s", state.MonthCount, limitString(monthLimit)),
	)
}

func limitString(limit int) string {
	if limit == 0 {
		return "unlimited"
	}
	return fmt.Sprintf("%d", limit)
}
