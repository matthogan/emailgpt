package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/llm"
	"github.com/matthogan/emailgpt/internal/safety"
	"github.com/matthogan/emailgpt/internal/store"
)

type LLMWorker struct {
	cfg          app.Config
	log          *slog.Logger
	store        *store.DB
	client       llm.Client
	bus          *EventBus
	initialDelay time.Duration
	maxDelay     time.Duration
}

func NewLLMWorker(cfg app.Config, log *slog.Logger, st *store.DB, client llm.Client, bus *EventBus, initialDelay, maxDelay time.Duration) *LLMWorker {
	return &LLMWorker{cfg: cfg, log: log, store: st, client: client, bus: bus, initialDelay: initialDelay, maxDelay: maxDelay}
}

func (w *LLMWorker) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-w.bus.RequestIngested:
			w.handle(ctx, ev)
		}
	}
}

func (w *LLMWorker) handle(ctx context.Context, ev store.OutboxEvent) {
	if err := w.process(ctx, ev); err != nil {
		if errors.Is(err, context.Canceled) {
			w.requeueCanceled(ev)
			return
		}
		w.log.Warn("llm worker failed", "request_id", ev.AggregateID, "event_id", ev.ID, "error", err)
		if w.queueGenericErrorReply(ev, err) {
			return
		}
		delay := Backoff(ev.Attempts, w.initialDelay, w.maxDelay)
		_ = w.store.SetRequestStatus(ctx, ev.AggregateID, "llm_failed", err.Error())
		if ev.Attempts >= w.cfg.Workers.MaxAttempts {
			_ = w.store.SetRequestStatus(ctx, ev.AggregateID, "dead_letter", err.Error())
			_ = w.store.Audit(ctx, "email_request", ev.AggregateID, "llm_dead_letter", "system", `{"error":`+quoteJSON(err.Error())+`}`)
		}
		_ = w.store.FailOutbox(ctx, ev.ID, err.Error(), w.cfg.Workers.MaxAttempts, delay)
	}
}

func (w *LLMWorker) queueGenericErrorReply(ev store.OutboxEvent, cause error) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := w.store.GetRequest(ctx, ev.AggregateID)
	if err != nil {
		return false
	}
	switch req.Status {
	case "ignored", "sent", "drafted", "send_pending", "sending", "send_ambiguous", "dead_letter":
		return false
	}
	text := safety.StripMatchToken("Sorry, emailgpt hit a snag while working on your request. Please try again in a little while.", w.cfg.Scanner.SubjectPrefix)
	resp := store.NewLLMResponse{
		ID: ulid.Make().String(), RequestID: req.ID, Provider: "emailgpt", APISurface: "internal_error",
		BaseURL: "", Model: "generic-error", PromptVersion: w.cfg.LLM.PromptVersion,
		ResponseText: text, FinishReason: "error_fallback",
	}
	if err := w.store.InsertResponseAndQueueSend(ctx, resp); err != nil {
		return false
	}
	_ = w.store.Audit(ctx, "email_request", req.ID, "queued_generic_error_reply", "system", `{"error":`+quoteJSON(cause.Error())+`}`)
	return w.store.CompleteOutbox(ctx, ev.ID) == nil
}

func (w *LLMWorker) requeueCanceled(ev store.OutboxEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = w.store.SetRequestStatus(ctx, ev.AggregateID, "llm_pending", "")
	_ = w.store.FailOutbox(ctx, ev.ID, "worker shutdown before LLM completion", w.cfg.Workers.MaxAttempts+ev.Attempts+1, 0)
}

func (w *LLMWorker) process(ctx context.Context, ev store.OutboxEvent) error {
	if err := w.store.SetRequestStatus(ctx, ev.AggregateID, "llm_running", ""); err != nil {
		return err
	}
	req, err := w.store.GetRequest(ctx, ev.AggregateID)
	if err != nil {
		return err
	}
	prompt := safety.RenderPrompt(w.cfg, req)
	resp, err := w.client.Generate(ctx, llm.GenerateRequest{
		SystemPrompt: prompt.System, UserPrompt: prompt.User, Model: w.cfg.LLM.Model,
		Temperature: w.cfg.LLM.Temperature, MaxOutputTokens: w.cfg.LLM.MaxOutputTokens,
		Metadata: map[string]string{"request_id": req.ID},
	})
	if err != nil {
		return err
	}
	clean, err := safety.CleanOutput(w.cfg, resp.OutputText)
	if err != nil {
		return err
	}
	rendered := ""
	if w.cfg.LLM.StoreRenderedPrompt {
		rendered = prompt.Combined
	}
	requestJSON, responseJSON := "", ""
	if w.cfg.LLM.StoreRawPayloads {
		requestJSON = string(resp.RawRequestJSON)
		responseJSON = string(resp.RawResponseJSON)
	}
	record := store.NewLLMResponse{
		ID: ulid.Make().String(), RequestID: req.ID, Provider: resp.Provider, APISurface: w.cfg.LLM.APISurface,
		BaseURL: w.cfg.LLM.BaseURL, Model: resp.Model, PromptVersion: prompt.PromptVersion, PromptHash: prompt.Hash,
		RenderedPrompt: rendered, RequestJSON: requestJSON, ResponseText: clean, ResponseJSON: responseJSON,
		ProviderRequestID: resp.ProviderRequestID, InputTokens: resp.InputTokens, OutputTokens: resp.OutputTokens,
		FinishReason: resp.FinishReason, LatencyMs: resp.LatencyMs,
	}
	if err := w.store.InsertResponseAndQueueSend(ctx, record); err != nil {
		return err
	}
	return w.store.CompleteOutbox(ctx, ev.ID)
}

func quoteJSON(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for _, r := range s {
		switch r {
		case '\\', '"':
			b = append(b, '\\', byte(r))
		case '\n':
			b = append(b, '\\', 'n')
		default:
			b = append(b, string(r)...)
		}
	}
	b = append(b, '"')
	return string(b)
}
