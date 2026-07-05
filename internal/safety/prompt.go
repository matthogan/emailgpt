package safety

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/store"
)

type RenderedPrompt struct {
	System        string
	User          string
	Combined      string
	Hash          string
	PromptVersion string
}

func RenderPrompt(cfg app.Config, req store.EmailRequest) RenderedPrompt {
	body := req.NormalizedBody
	if cfg.LLM.MaxInputChars > 0 && len([]rune(body)) > cfg.LLM.MaxInputChars {
		r := []rune(body)
		body = string(r[:cfg.LLM.MaxInputChars])
	}
	received := req.ReceivedAt.String
	if received == "" {
		received = time.Now().UTC().Format(time.RFC3339)
	}
	user := fmt.Sprintf(`Original email metadata:
From: %s
Reply-To: %s
Subject: %s
Received: %s
Request ID: %s

Original email body:
---
%s
---

Write a reply to the sender.
Return only the reply body, not email headers.`,
		req.FromAddr, req.ReplyToAddr.String, req.Subject, received, req.ID, body)
	combined := strings.TrimSpace(cfg.Prompt.System) + "\n\n" + user
	sum := sha256.Sum256([]byte(combined))
	return RenderedPrompt{
		System: cfg.Prompt.System, User: user, Combined: combined,
		Hash: hex.EncodeToString(sum[:]), PromptVersion: cfg.LLM.PromptVersion,
	}
}
