package scanner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/safety"
	"github.com/matthogan/emailgpt/internal/store"
)

type MailProvider interface {
	ListMessageIDs(ctx context.Context, query string, limit int) ([]string, error)
	GetMessage(ctx context.Context, id string) (email.Message, error)
	ApplyLabel(ctx context.Context, id, label string) error
}

type HistoryProvider interface {
	CurrentHistoryID(ctx context.Context) (string, error)
	ListHistoryMessageIDs(ctx context.Context, historyID string, pageSize int) (email.HistorySync, error)
}

type Scanner struct {
	cfg        app.Config
	log        *slog.Logger
	store      *store.DB
	provider   MailProvider
	normalizer Normalizer
	nudge      func()
}

func New(cfg app.Config, log *slog.Logger, st *store.DB, provider MailProvider, nudge func()) *Scanner {
	return &Scanner{cfg: cfg, log: log, store: st, provider: provider, normalizer: NewNormalizer(cfg), nudge: nudge}
}

func (s *Scanner) BuildQuery() string {
	parts := []string{s.cfg.Scanner.QueryExtra, `subject:"` + strings.ReplaceAll(s.cfg.Scanner.SubjectPrefix, `"`, `\"`) + `"`}
	if s.cfg.Scanner.OnlyUnread {
		parts = append(parts, "is:unread")
	}
	for _, label := range []string{
		s.cfg.Scanner.ReceivedLabel,
		s.cfg.Scanner.IgnoredLabel,
		s.cfg.Scanner.ProcessedLabel,
		s.cfg.Scanner.ErrorLabel,
	} {
		if label != "" {
			parts = append(parts, "-label:"+gmailQueryLabel(label))
		}
	}
	return strings.Join(compact(parts), " ")
}

func gmailQueryLabel(label string) string {
	return strings.ReplaceAll(label, "/", "-")
}

func compact(in []string) []string {
	out := in[:0]
	for _, v := range in {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

func (s *Scanner) ScanOnce(ctx context.Context) error {
	start := time.Now()
	ids, scanMode, nextHistoryID, err := s.candidateMessageIDs(ctx, start)
	if err != nil {
		_ = s.store.SetScannerError(ctx, s.cfg.Scanner.Provider, s.cfg.Scanner.Mailbox, err.Error())
		return err
	}
	ingested, ignored, skipped, err := s.processMessageIDs(ctx, ids)
	if err == nil {
		err = s.store.UpsertScannerSuccess(ctx, s.cfg.Scanner.Provider, s.cfg.Scanner.Mailbox, nextHistoryID)
	}
	if err != nil {
		_ = s.store.SetScannerError(ctx, s.cfg.Scanner.Provider, s.cfg.Scanner.Mailbox, err.Error())
		return err
	}
	s.log.Info("scan completed", "mode", scanMode, "candidate_count", len(ids), "ingested", ingested, "ignored", ignored, "skipped", skipped, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *Scanner) candidateMessageIDs(ctx context.Context, start time.Time) ([]string, string, string, error) {
	if hp, ok := s.provider.(HistoryProvider); ok {
		state, err := s.store.GetScannerState(ctx, s.cfg.Scanner.Provider, s.cfg.Scanner.Mailbox)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, "", "", err
		}
		if err == nil && state.LastHistoryID.Valid && state.LastHistoryID.String != "" {
			s.log.Info("scan started", "mode", "history", "history_id", state.LastHistoryID.String, "limit", s.cfg.Scanner.MaxMessagesPerScan)
			sync, err := hp.ListHistoryMessageIDs(ctx, state.LastHistoryID.String, s.cfg.Scanner.MaxMessagesPerScan)
			if err == nil {
				s.log.Info("scan candidates listed", "mode", "history", "candidate_count", len(sync.MessageIDs), "next_history_id", sync.HistoryID, "duration_ms", time.Since(start).Milliseconds())
				return sync.MessageIDs, "history", sync.HistoryID, nil
			}
			if !errors.Is(err, email.ErrHistoryExpired) {
				return nil, "history", "", err
			}
			s.log.Warn("gmail history expired; falling back to bounded search", "history_id", state.LastHistoryID.String)
		}
		return s.bootstrapCandidateMessageIDs(ctx, hp, start)
	}
	ids, err := s.listSearchCandidateMessageIDs(ctx, start, "search")
	return ids, "search", "", err
}

func (s *Scanner) bootstrapCandidateMessageIDs(ctx context.Context, hp HistoryProvider, start time.Time) ([]string, string, string, error) {
	checkpoint, err := hp.CurrentHistoryID(ctx)
	if err != nil {
		return nil, "bootstrap", "", err
	}
	ids, err := s.listSearchCandidateMessageIDs(ctx, start, "bootstrap")
	if err != nil {
		return nil, "bootstrap", "", err
	}
	return ids, "bootstrap", checkpoint, nil
}

func (s *Scanner) listSearchCandidateMessageIDs(ctx context.Context, start time.Time, mode string) ([]string, error) {
	query := s.BuildQuery()
	s.log.Info("scan started", "mode", mode, "query", query, "limit", s.cfg.Scanner.MaxMessagesPerScan)
	ids, err := s.provider.ListMessageIDs(ctx, query, s.cfg.Scanner.MaxMessagesPerScan)
	if err != nil {
		return nil, err
	}
	s.log.Info("scan candidates listed", "mode", mode, "candidate_count", len(ids), "duration_ms", time.Since(start).Milliseconds())
	return ids, nil
}

func (s *Scanner) processMessageIDs(ctx context.Context, ids []string) (ingested, ignored, skipped int, err error) {
	fetchFailures := 0
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return ingested, ignored, skipped, err
		}
		exists, err := s.store.RequestExists(ctx, s.cfg.Scanner.Provider, s.cfg.Scanner.Mailbox, id)
		if err != nil {
			return ingested, ignored, skipped, err
		}
		if exists {
			skipped++
			continue
		}
		msg, err := s.provider.GetMessage(ctx, id)
		if err != nil {
			s.log.Warn("message fetch failed", "provider_message_id", id, "error", err)
			fetchFailures++
			continue
		}
		exists, err = s.store.RequestExistsByRFC822MessageID(ctx, msg.Provider, msg.Mailbox, msg.RFC822MessageID)
		if err != nil {
			return ingested, ignored, skipped, err
		}
		if exists {
			skipped++
			s.log.Info("message skipped by rfc822 dedupe", "provider_message_id", id, "rfc822_message_id", msg.RFC822MessageID)
			continue
		}
		if !safety.SubjectHasPrefix(msg.Subject, s.cfg.Scanner.SubjectPrefix, s.cfg.Safety.RequirePrefixExactCase) {
			skipped++
			continue
		}
		msg, err = s.normalizer.Normalize(msg)
		if err != nil {
			s.log.Warn("message normalization failed", "provider_message_id", id, "error", err)
			ignored++
			continue
		}
		req := s.newRequest(msg, "llm_pending")
		decision := safety.EvaluateSender(s.cfg, msg)
		if !decision.Allowed {
			if err := s.store.InsertIgnoredRequest(ctx, req, decision.Reason); err != nil {
				if store.IsUniqueViolation(err) || err == sql.ErrNoRows {
					continue
				}
				return ingested, ignored, skipped, err
			}
			s.applyIgnoredLabel(ctx, id)
			s.log.Info("message ignored by sender policy", "provider_message_id", id, "reason", decision.Reason)
			ignored++
			continue
		}
		if allowed, reason, err := s.rateLimitAllowed(ctx, msg.FromAddr); err != nil {
			return ingested, ignored, skipped, err
		} else if !allowed {
			if err := s.store.InsertIgnoredRequest(ctx, req, reason); err != nil {
				if store.IsUniqueViolation(err) || err == sql.ErrNoRows {
					continue
				}
				return ingested, ignored, skipped, err
			}
			s.applyIgnoredLabel(ctx, id)
			s.log.Info("message ignored by rate limit", "provider_message_id", id, "from_addr", msg.FromAddr, "reason", reason)
			ignored++
			continue
		}
		if err := s.store.InsertRequestWithOutbox(ctx, req, "email.request.ingested"); err != nil {
			if store.IsUniqueViolation(err) || err == sql.ErrNoRows {
				continue
			}
			return ingested, ignored, skipped, err
		}
		if s.cfg.Scanner.ReceivedLabel != "" {
			if err := s.provider.ApplyLabel(ctx, id, s.cfg.Scanner.ReceivedLabel); err != nil {
				s.log.Warn("received label failed", "provider_message_id", id, "error", err)
			}
		}
		if s.nudge != nil {
			s.nudge()
		}
		ingested++
	}
	if fetchFailures > 0 {
		return ingested, ignored, skipped, fmt.Errorf("message fetch failed for %d candidate(s)", fetchFailures)
	}
	return ingested, ignored, skipped, nil
}

func (s *Scanner) applyIgnoredLabel(ctx context.Context, providerMessageID string) {
	if s.cfg.Scanner.IgnoredLabel == "" {
		return
	}
	if err := s.provider.ApplyLabel(ctx, providerMessageID, s.cfg.Scanner.IgnoredLabel); err != nil {
		s.log.Warn("ignored label failed", "provider_message_id", providerMessageID, "error", err)
	}
}

func (s *Scanner) rateLimitAllowed(ctx context.Context, fromAddr string) (bool, string, error) {
	now := time.Now().UTC()
	if limit := s.cfg.RateLimits.TotalRequestsPerHour; limit > 0 {
		count, err := s.store.CountAcceptedRequestsSince(ctx, now.Add(-time.Hour))
		if err != nil {
			return false, "", err
		}
		if count >= limit {
			return false, fmt.Sprintf("rate limit exceeded: total requests per hour (%d)", limit), nil
		}
	}
	if limit := s.cfg.RateLimits.PerSenderRequestsPerHour; limit > 0 {
		count, err := s.store.CountAcceptedRequestsBySenderSince(ctx, fromAddr, now.Add(-time.Hour))
		if err != nil {
			return false, "", err
		}
		if count >= limit {
			return false, fmt.Sprintf("rate limit exceeded: sender requests per hour (%d)", limit), nil
		}
	}
	if limit := s.cfg.RateLimits.PerSenderRequestsPerMonth; limit > 0 {
		count, err := s.store.CountAcceptedRequestsBySenderSince(ctx, fromAddr, now.AddDate(0, -1, 0))
		if err != nil {
			return false, "", err
		}
		if count >= limit {
			return false, fmt.Sprintf("rate limit exceeded: sender requests per month (%d)", limit), nil
		}
	}
	return true, "", nil
}

func (s *Scanner) newRequest(msg email.Message, status string) store.NewEmailRequest {
	req := store.NewEmailRequest{
		ID: ulid.Make().String(), Provider: msg.Provider, Mailbox: msg.Mailbox, ProviderMessageID: msg.ProviderMessageID,
		ProviderThreadID: msg.ProviderThreadID, RFC822MessageID: msg.RFC822MessageID, FromAddr: msg.FromAddr, FromName: msg.FromName,
		ReplyToAddr: msg.ReplyToAddr, ToAddr: msg.ToAddr, Subject: msg.Subject, SubjectPrefix: s.cfg.Scanner.SubjectPrefix,
		NormalizedBody: msg.TextBody, RawSnippet: msg.Snippet, Status: status,
	}
	if !msg.ReceivedAt.IsZero() {
		req.ReceivedAt = msg.ReceivedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
	}
	if s.cfg.LLM.StoreRawPayloads || s.cfg.LLM.StoreRenderedPrompt {
		req.RawPayloadJSON = string(msg.RawPayloadJSON)
	}
	return req
}
