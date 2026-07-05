package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/matthogan/emailgpt/internal/app"
)

func TestResponsesClientRetriesWithoutUnsupportedTemperature(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if calls == 1 {
			if _, ok := body["temperature"]; !ok {
				t.Fatal("first request should include temperature")
			}
			http.Error(w, `{"error":{"message":"Unsupported parameter: 'temperature' is not supported with this model.","param":"temperature"}}`, http.StatusBadRequest)
			return
		}
		if _, ok := body["temperature"]; ok {
			t.Fatal("retry should omit temperature")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp_1","output_text":"ok","usage":{"input_tokens":1,"output_tokens":1}}`))
	}))
	defer server.Close()

	t.Setenv("OPENAI_API_KEY", "test-key")
	cfg := app.DefaultConfig()
	cfg.LLM.BaseURL = server.URL
	cfg.LLM.Timeout = time.Second.String()
	client := &ResponsesClient{cfg: cfg, http: server.Client(), baseURL: server.URL}
	resp, err := client.Generate(context.Background(), GenerateRequest{
		SystemPrompt: "system", UserPrompt: "user", Model: "model", Temperature: 0.2, MaxOutputTokens: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.OutputText != "ok" || calls != 2 {
		t.Fatalf("unexpected response=%+v calls=%d", resp, calls)
	}
	if os.Getenv("OPENAI_API_KEY") == "" {
		t.Fatal("test env was not set")
	}
}
