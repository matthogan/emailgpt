package llm

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/matthogan/emailgpt/internal/app"
)

type ChatCompletionsClient struct {
	cfg     app.Config
	http    *http.Client
	baseURL string
}

func (c *ChatCompletionsClient) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	apiKey := os.Getenv(c.cfg.LLM.APIKeyEnv)
	if apiKey == "" {
		return nil, errors.New("missing LLM API key environment variable")
	}
	body := map[string]any{
		"model": req.Model,
		"messages": []map[string]string{
			{"role": "system", "content": req.SystemPrompt},
			{"role": "user", "content": req.UserPrompt},
		},
		"max_tokens":  req.MaxOutputTokens,
		"temperature": req.Temperature,
	}
	var parsed struct {
		ID      string `json:"id"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	reqJSON, respJSON, latency, err := doJSON(ctx, c.http, apiKey, c.baseURL+"/chat/completions", body, &parsed)
	if err != nil {
		return nil, err
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return nil, errors.New("chat completions API returned no message content")
	}
	return &GenerateResponse{
		Provider: c.cfg.LLM.Provider, Model: req.Model, OutputText: strings.TrimSpace(parsed.Choices[0].Message.Content),
		RawRequestJSON: reqJSON, RawResponseJSON: respJSON,
		InputTokens: parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens,
		FinishReason: parsed.Choices[0].FinishReason, ProviderRequestID: parsed.ID, LatencyMs: latency,
	}, nil
}
