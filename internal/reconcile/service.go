package reconcile

import (
	"context"
	"database/sql"
	"errors"

	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/store"
)

type Provider interface {
	ReconcileOutbound(ctx context.Context, query email.ReconcileQuery) (email.ReconcileEvidence, error)
}

type Result struct {
	RequestID string
	SendID    string
	Found     bool
	Status    string
	Reason    string
}

type Service struct {
	store    *store.DB
	provider Provider
}

func New(st *store.DB, provider Provider) *Service {
	return &Service{store: st, provider: provider}
}

func (s *Service) ReconcileRequest(ctx context.Context, requestID string) (Result, error) {
	send, err := s.store.GetLatestSendByRequestID(ctx, requestID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Result{RequestID: requestID, Reason: "no send record found"}, err
		}
		return Result{RequestID: requestID}, err
	}
	return s.ReconcileSend(ctx, send)
}

func (s *Service) ReconcileSend(ctx context.Context, send store.EmailSend) (Result, error) {
	result := Result{RequestID: send.RequestID, SendID: send.ID, Status: send.Status}
	if send.Status == "sent" || send.Status == "drafted" {
		result.Found = true
		return result, nil
	}
	evidence, err := s.provider.ReconcileOutbound(ctx, email.ReconcileQuery{
		Mode:                  send.Mode,
		OutboundMessageID:     send.OutboundMessageID.String,
		EmailGPTRequestHeader: send.EmailGPTRequestHeader.String,
		EmailGPTSendHeader:    send.EmailGPTSendHeader.String,
	})
	if err != nil {
		return result, err
	}
	if !evidence.Found {
		result.Status = "send_ambiguous"
		result.Reason = "no Gmail evidence found"
		return result, s.store.MarkSendReconciliationNotFound(ctx, send.ID, result.Reason)
	}
	if evidence.Status != "sent" && evidence.Status != "drafted" {
		result.Status = "send_ambiguous"
		result.Reason = "Gmail evidence had unsupported status"
		return result, s.store.MarkSendReconciliationNotFound(ctx, send.ID, result.Reason)
	}
	if err := s.store.MarkSendReconciled(ctx, send.ID, evidence.Status, evidence.ProviderMessageID, evidence.ProviderDraftID, evidence.ProviderThreadID); err != nil {
		return result, err
	}
	result.Found = true
	result.Status = evidence.Status
	return result, nil
}

func (s *Service) ReconcileAmbiguous(ctx context.Context, limit int) ([]Result, error) {
	sends, err := s.store.ListAmbiguousSends(ctx, limit)
	if err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(sends))
	for _, send := range sends {
		result, err := s.ReconcileSend(ctx, send)
		if err != nil {
			return results, err
		}
		results = append(results, result)
	}
	return results, nil
}
