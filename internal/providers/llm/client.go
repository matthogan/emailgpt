package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/matthogan/emailgpt/internal/app"
)

type Client interface {
	Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)
}

type GenerateRequest struct {
	SystemPrompt    string
	DeveloperPrompt string
	UserPrompt      string
	Model           string
	Temperature     float64
	MaxOutputTokens int
	Metadata        map[string]string
}

type GenerateResponse struct {
	Provider          string
	Model             string
	OutputText        string
	RawRequestJSON    []byte
	RawResponseJSON   []byte
	InputTokens       int
	OutputTokens      int
	FinishReason      string
	ProviderRequestID string
	LatencyMs         int64
}

type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("llm http %d: %s", e.StatusCode, strings.TrimSpace(string(e.Body)))
}

func New(cfg app.Config) (Client, error) {
	timeout, err := time.ParseDuration(cfg.LLM.Timeout)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(cfg.LLM.BaseURL, "/")
	switch cfg.LLM.APISurface {
	case "responses":
		return &ResponsesClient{cfg: cfg, http: &http.Client{Timeout: timeout}, baseURL: base}, nil
	case "chat_completions":
		return &ChatCompletionsClient{cfg: cfg, http: &http.Client{Timeout: timeout}, baseURL: base}, nil
	default:
		return nil, fmt.Errorf("unsupported llm api surface %q", cfg.LLM.APISurface)
	}
}

func doJSON(ctx context.Context, client *http.Client, apiKey, url string, body any, out any) ([]byte, []byte, int64, error) {
	reqJSON, err := json.Marshal(body)
	if err != nil {
		return nil, nil, 0, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqJSON))
	if err != nil {
		return nil, nil, 0, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	start := time.Now()
	resp, err := client.Do(httpReq)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return reqJSON, nil, latency, err
	}
	defer resp.Body.Close()
	respJSON, err := io.ReadAll(resp.Body)
	if err != nil {
		return reqJSON, nil, latency, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return reqJSON, respJSON, latency, &HTTPError{StatusCode: resp.StatusCode, Body: respJSON}
	}
	if err := json.Unmarshal(respJSON, out); err != nil {
		return reqJSON, respJSON, latency, err
	}
	return reqJSON, respJSON, latency, nil
}
