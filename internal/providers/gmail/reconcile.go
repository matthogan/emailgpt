package gmail

import (
	"context"
	"strings"

	"github.com/matthogan/emailgpt/internal/providers/email"
)

func (c *Client) ReconcileOutbound(ctx context.Context, query email.ReconcileQuery) (email.ReconcileEvidence, error) {
	messageQuery := reconcileMessageQuery(query)
	if messageQuery == "" {
		return email.ReconcileEvidence{}, nil
	}
	if query.Mode == "draft" {
		evidence, err := c.findDraft(ctx, messageQuery)
		if err != nil || evidence.Found {
			return evidence, err
		}
	}
	return c.findSentMessage(ctx, messageQuery)
}

func (c *Client) findSentMessage(ctx context.Context, query string) (email.ReconcileEvidence, error) {
	resp, err := c.service.Users.Messages.List(c.cfg.Scanner.UserID).Q("in:sent " + query).MaxResults(1).Context(ctx).Do()
	if err != nil {
		return email.ReconcileEvidence{}, err
	}
	if len(resp.Messages) == 0 {
		return email.ReconcileEvidence{}, nil
	}
	msg, err := c.service.Users.Messages.Get(c.cfg.Scanner.UserID, resp.Messages[0].Id).Format("metadata").Context(ctx).Do()
	if err != nil {
		return email.ReconcileEvidence{}, err
	}
	return email.ReconcileEvidence{Found: true, Status: "sent", ProviderMessageID: msg.Id, ProviderThreadID: msg.ThreadId}, nil
}

func (c *Client) findDraft(ctx context.Context, query string) (email.ReconcileEvidence, error) {
	resp, err := c.service.Users.Drafts.List(c.cfg.Scanner.UserID).Q(query).MaxResults(1).Context(ctx).Do()
	if err != nil {
		return email.ReconcileEvidence{}, err
	}
	if len(resp.Drafts) == 0 {
		return email.ReconcileEvidence{}, nil
	}
	draft := resp.Drafts[0]
	evidence := email.ReconcileEvidence{Found: true, Status: "drafted", ProviderDraftID: draft.Id}
	if draft.Message != nil {
		evidence.ProviderMessageID = draft.Message.Id
		evidence.ProviderThreadID = draft.Message.ThreadId
	}
	if evidence.ProviderThreadID == "" || evidence.ProviderMessageID == "" {
		full, err := c.service.Users.Drafts.Get(c.cfg.Scanner.UserID, draft.Id).Format("metadata").Context(ctx).Do()
		if err != nil {
			return email.ReconcileEvidence{}, err
		}
		if full.Message != nil {
			evidence.ProviderMessageID = full.Message.Id
			evidence.ProviderThreadID = full.Message.ThreadId
		}
	}
	return evidence, nil
}

func reconcileMessageQuery(query email.ReconcileQuery) string {
	if query.OutboundMessageID != "" {
		return "rfc822msgid:" + strings.Trim(query.OutboundMessageID, "<>")
	}
	if query.EmailGPTSendHeader != "" {
		return `"` + strings.ReplaceAll(query.EmailGPTSendHeader, `"`, "") + `"`
	}
	if query.EmailGPTRequestHeader != "" {
		return `"` + strings.ReplaceAll(query.EmailGPTRequestHeader, `"`, "") + `"`
	}
	return ""
}
