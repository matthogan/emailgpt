package gmail

import (
	"context"

	gmailapi "google.golang.org/api/gmail/v1"

	"github.com/matthogan/emailgpt/internal/providers/email"
)

func (c *Client) Send(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	rawBytes, err := BuildReply(msg)
	if err != nil {
		return email.SendResult{}, "", err
	}
	gmsg := &gmailapi.Message{Raw: EncodeRawMessage(rawBytes), ThreadId: msg.ThreadID}
	resp, err := c.service.Users.Messages.Send(c.cfg.Scanner.UserID, gmsg).Context(ctx).Do()
	if err != nil {
		return email.SendResult{}, string(rawBytes), err
	}
	return email.SendResult{ProviderMessageID: resp.Id, ProviderThreadID: resp.ThreadId}, string(rawBytes), nil
}
