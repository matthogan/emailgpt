package gmail

import (
	"context"

	gmailapi "google.golang.org/api/gmail/v1"

	"github.com/matthogan/emailgpt/internal/providers/email"
)

func (c *Client) Draft(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	rawBytes, err := BuildReply(msg)
	if err != nil {
		return email.SendResult{}, "", err
	}
	draft := &gmailapi.Draft{Message: &gmailapi.Message{Raw: EncodeRawMessage(rawBytes), ThreadId: msg.ThreadID}}
	resp, err := c.service.Users.Drafts.Create(c.cfg.Scanner.UserID, draft).Context(ctx).Do()
	if err != nil {
		return email.SendResult{}, string(rawBytes), err
	}
	result := email.SendResult{ProviderDraftID: resp.Id}
	if resp.Message != nil {
		result.ProviderMessageID = resp.Message.Id
		result.ProviderThreadID = resp.Message.ThreadId
	}
	return result, string(rawBytes), nil
}
