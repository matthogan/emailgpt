package llm

import "context"

type MockClient struct {
	Response string
	Err      error
}

func (m MockClient) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	text := m.Response
	if text == "" {
		text = "Mock response."
	}
	return &GenerateResponse{
		Provider: "mock", Model: req.Model, OutputText: text,
		InputTokens: 1, OutputTokens: 1, FinishReason: "stop",
	}, nil
}
