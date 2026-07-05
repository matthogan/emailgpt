package store

import (
	"context"
	"database/sql"
)

func (db *DB) InsertResponseAndQueueSend(ctx context.Context, resp NewLLMResponse) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		if err := tx.InsertLLMResponse(ctx, resp); err != nil {
			return err
		}
		if err := tx.SetRequestStatus(ctx, resp.RequestID, "send_pending", ""); err != nil {
			return err
		}
		return tx.InsertOutboxEvent(ctx, "email.response.ready", "email_request", resp.RequestID, "")
	})
}

func (tx *Tx) InsertLLMResponse(ctx context.Context, resp NewLLMResponse) error {
	_, err := tx.exec(ctx, `
INSERT INTO llm_responses (
 id, request_id, provider, api_surface, base_url, model, prompt_version, prompt_hash,
 rendered_prompt, request_json, response_text, response_json, provider_request_id,
 input_tokens, output_tokens, finish_reason, latency_ms, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		resp.ID, resp.RequestID, resp.Provider, resp.APISurface, resp.BaseURL, resp.Model, resp.PromptVersion, nullString(resp.PromptHash),
		nullString(resp.RenderedPrompt), nullString(resp.RequestJSON), resp.ResponseText, nullString(resp.ResponseJSON), nullString(resp.ProviderRequestID),
		resp.InputTokens, resp.OutputTokens, nullString(resp.FinishReason), resp.LatencyMs, nowString())
	return err
}

func (db *DB) GetLatestResponse(ctx context.Context, requestID string) (LLMResponse, error) {
	row := db.sql.QueryRowContext(ctx, `SELECT id, request_id, provider, api_surface, base_url, model, prompt_version, prompt_hash,
rendered_prompt, request_json, response_text, response_json, provider_request_id, input_tokens, output_tokens, finish_reason, latency_ms, created_at
FROM llm_responses WHERE request_id = ? ORDER BY created_at DESC LIMIT 1`, requestID)
	var resp LLMResponse
	err := row.Scan(&resp.ID, &resp.RequestID, &resp.Provider, &resp.APISurface, &resp.BaseURL, &resp.Model, &resp.PromptVersion, &resp.PromptHash,
		&resp.RenderedPrompt, &resp.RequestJSON, &resp.ResponseText, &resp.ResponseJSON, &resp.ProviderRequestID, &resp.InputTokens, &resp.OutputTokens, &resp.FinishReason, &resp.LatencyMs, &resp.CreatedAt)
	if err == sql.ErrNoRows {
		return resp, err
	}
	return resp, err
}
