package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/matthogan/emailgpt/internal/app"
)

type ResponsesClient struct {
	cfg     app.Config
	http    *http.Client
	baseURL string
}

func (c *ResponsesClient) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	apiKey := os.Getenv(c.cfg.LLM.APIKeyEnv)
	if apiKey == "" {
		return nil, errors.New("missing LLM API key environment variable")
	}
	body := responsesBody(req, true)
	var parsed responsesPayload
	reqJSON, respJSON, latency, err := c.doGenerate(ctx, apiKey, body, &parsed)
	if unsupportedTemperature(err) {
		parsed = responsesPayload{}
		body = responsesBody(req, false)
		reqJSON, respJSON, latency, err = c.doGenerate(ctx, apiKey, body, &parsed)
	}
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(parsed.OutputText)
	if text == "" {
		for _, item := range parsed.Output {
			for _, content := range item.Content {
				if content.Text != "" {
					text += content.Text
				}
			}
		}
		text = strings.TrimSpace(text)
	}
	if text == "" {
		var generic any
		_ = json.Unmarshal(respJSON, &generic)
		return nil, errors.New("responses API returned no output text")
	}
	return &GenerateResponse{
		Provider: c.cfg.LLM.Provider, Model: req.Model, OutputText: text,
		RawRequestJSON: reqJSON, RawResponseJSON: respJSON,
		InputTokens: parsed.Usage.InputTokens, OutputTokens: parsed.Usage.OutputTokens,
		ProviderRequestID: parsed.ID, LatencyMs: latency,
	}, nil
}

type responsesPayload struct {
	ID         string `json:"id"`
	OutputText string `json:"output_text"`
	Output     []struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"output"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

func responsesBody(req GenerateRequest, includeTemperature bool) map[string]any {
	body := map[string]any{
		"model": req.Model,
		"input": []map[string]any{
			{"role": "system", "content": req.SystemPrompt},
			{"role": "user", "content": req.UserPrompt},
		},
		"max_output_tokens": req.MaxOutputTokens,
		"metadata":          req.Metadata,
	}
	if includeTemperature {
		body["temperature"] = req.Temperature
	}
	return body
}

func (c *ResponsesClient) doGenerate(ctx context.Context, apiKey string, body map[string]any, parsed *responsesPayload) ([]byte, []byte, int64, error) {
	return doJSON(ctx, c.http, apiKey, c.baseURL+"/responses", body, parsed)
}

func unsupportedTemperature(err error) bool {
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusBadRequest {
		return false
	}
	body := strings.ToLower(string(httpErr.Body))
	return strings.Contains(body, "temperature") && strings.Contains(body, "unsupported parameter")
}
