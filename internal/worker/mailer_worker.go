package worker

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/safety"
	"github.com/matthogan/emailgpt/internal/store"
)

type MailerProvider interface {
	Send(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error)
	Draft(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error)
	ApplyLabel(ctx context.Context, id, label string) error
}

var ErrSendAmbiguousRequiresReview = errors.New("send is ambiguous and requires reconciliation or manual review")

type MailerWorker struct {
	cfg          app.Config
	log          *slog.Logger
	store        *store.DB
	provider     MailerProvider
	bus          *EventBus
	initialDelay time.Duration
	maxDelay     time.Duration
}

func NewMailerWorker(cfg app.Config, log *slog.Logger, st *store.DB, provider MailerProvider, bus *EventBus, initialDelay, maxDelay time.Duration) *MailerWorker {
	return &MailerWorker{cfg: cfg, log: log, store: st, provider: provider, bus: bus, initialDelay: initialDelay, maxDelay: maxDelay}
}

func (w *MailerWorker) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-w.bus.ResponseReady:
			w.handle(ctx, ev)
		}
	}
}

func (w *MailerWorker) handle(ctx context.Context, ev store.OutboxEvent) {
	if err := w.process(ctx, ev); err != nil {
		if errors.Is(err, context.Canceled) {
			w.requeueCanceled(ev)
			return
		}
		if errors.Is(err, ErrSendAmbiguousRequiresReview) {
			w.log.Warn("mailer found ambiguous send requiring review", "request_id", ev.AggregateID, "event_id", ev.ID, "error", err)
			_ = w.store.SetRequestStatus(ctx, ev.AggregateID, "send_ambiguous", err.Error())
			_ = w.store.CompleteOutbox(ctx, ev.ID)
			return
		}
		w.log.Warn("mailer worker failed", "request_id", ev.AggregateID, "event_id", ev.ID, "error", err)
		delay := Backoff(ev.Attempts, w.initialDelay, w.maxDelay)
		_ = w.store.SetRequestStatus(ctx, ev.AggregateID, "send_failed", err.Error())
		if ev.Attempts >= w.cfg.Workers.MaxAttempts {
			_ = w.store.SetRequestStatus(ctx, ev.AggregateID, "dead_letter", err.Error())
			_ = w.store.Audit(ctx, "email_request", ev.AggregateID, "send_dead_letter", "system", `{"error":`+quoteJSON(err.Error())+`}`)
		}
		_ = w.store.FailOutbox(ctx, ev.ID, err.Error(), w.cfg.Workers.MaxAttempts, delay)
	}
}

func (w *MailerWorker) requeueCanceled(ev store.OutboxEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = w.store.SetRequestStatus(ctx, ev.AggregateID, "send_pending", "")
	_ = w.store.FailOutbox(ctx, ev.ID, "worker shutdown before mailer completion", w.cfg.Workers.MaxAttempts+ev.Attempts+1, 0)
}

func (w *MailerWorker) process(ctx context.Context, ev store.OutboxEvent) error {
	req, resp, err := w.store.LatestRequestResponse(ctx, ev.AggregateID)
	if err != nil {
		return err
	}
	if req.Status == "sent" || req.Status == "drafted" {
		return w.store.CompleteOutbox(ctx, ev.ID)
	}
	to, err := w.replyAddress(req)
	if err != nil {
		return err
	}
	body := safety.StripMatchToken(resp.ResponseText, w.cfg.Scanner.SubjectPrefix)
	subject := safety.ResponseSubject(req.Subject, w.cfg.Scanner.SubjectPrefix)
	sendID := ulid.Make().String()
	outboundMessageID := outboundMessageID(sendID)
	requestHeader := req.ID
	sendHeader := sendID
	mode := w.cfg.Safety.ReviewMode
	err = w.store.CreateSend(ctx, store.NewEmailSend{
		ID: sendID, RequestID: req.ID, ResponseID: resp.ID, Provider: "gmail", Mode: mode,
		ProviderThreadID: req.ProviderThreadID.String, ToAddr: to, Subject: subject, BodyText: body,
		IdempotencyKey: ulid.Make().String(), OutboundMessageID: outboundMessageID,
		EmailGPTRequestHeader: requestHeader, EmailGPTSendHeader: sendHeader,
	})
	if err != nil {
		if !store.IsUniqueViolation(err) {
			return err
		}
		existing, err := w.store.GetSendByRequestMode(ctx, req.ID, mode)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if existing.Status == "sent" || existing.Status == "drafted" {
			return w.store.CompleteOutbox(ctx, ev.ID)
		}
		if existing.Status == "sending" || existing.Status == "ambiguous" {
			return ErrSendAmbiguousRequiresReview
		}
		sendID = existing.ID
		outboundMessageID = existing.OutboundMessageID.String
		requestHeader = existing.EmailGPTRequestHeader.String
		sendHeader = existing.EmailGPTSendHeader.String
	}
	outbound := email.OutboundMessage{
		ToAddr: to, Subject: subject, BodyText: body, ThreadID: req.ProviderThreadID.String,
		InReplyTo: req.RFC822MessageID.String, MessageID: req.RFC822MessageID.String,
		OutboundMessageID: outboundMessageID, RequestID: requestHeader, SendID: sendHeader,
	}
	if err := w.store.SetSendSending(ctx, sendID); err != nil {
		return err
	}
	var result email.SendResult
	if mode == "draft" {
		result, _, err = w.provider.Draft(ctx, outbound)
	} else {
		result, _, err = w.provider.Send(ctx, outbound)
	}
	if err != nil {
		_ = w.store.MarkSendFailed(ctx, sendID, req.ID, "failed", err.Error())
		return err
	}
	if mode == "draft" {
		if err := w.store.MarkSendComplete(ctx, sendID, "drafted", result.ProviderMessageID, result.ProviderDraftID); err != nil {
			_ = w.store.MarkSendFailed(ctx, sendID, req.ID, "ambiguous", err.Error())
			return ErrSendAmbiguousRequiresReview
		}
	} else {
		if err := w.store.MarkSendComplete(ctx, sendID, "sent", result.ProviderMessageID, ""); err != nil {
			_ = w.store.MarkSendFailed(ctx, sendID, req.ID, "ambiguous", err.Error())
			return ErrSendAmbiguousRequiresReview
		}
	}
	if w.cfg.Scanner.ProcessedLabel != "" {
		if err := w.provider.ApplyLabel(ctx, req.ProviderMessageID, w.cfg.Scanner.ProcessedLabel); err != nil {
			w.log.Warn("processed label failed", "request_id", req.ID, "error", err)
		}
	}
	return w.store.CompleteOutbox(ctx, ev.ID)
}

func outboundMessageID(sendID string) string {
	return "<emailgpt-" + sendID + "@local.emailgpt>"
}

func (w *MailerWorker) replyAddress(req store.EmailRequest) (string, error) {
	from := req.FromAddr
	if _, _, ok := safety.NormalizeAddr(from); !ok {
		return "", errors.New("invalid from address")
	}
	if w.cfg.Safety.ReplyAddressPolicy == "reply_to_then_from" && req.ReplyToAddr.Valid && req.ReplyToAddr.String != "" {
		addr, _, ok := safety.NormalizeAddr(req.ReplyToAddr.String)
		if ok {
			return addr, nil
		}
	}
	addr, _, _ := safety.NormalizeAddr(from)
	return addr, nil
}
