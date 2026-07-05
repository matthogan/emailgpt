package gmail

import (
	"context"

	gmailapi "google.golang.org/api/gmail/v1"
)

func (c *Client) EnsureLabel(ctx context.Context, name string) (string, error) {
	labels, err := c.service.Users.Labels.List(c.cfg.Scanner.UserID).Context(ctx).Do()
	if err != nil {
		return "", err
	}
	for _, label := range labels.Labels {
		if label.Name == name {
			return label.Id, nil
		}
	}
	created, err := c.service.Users.Labels.Create(c.cfg.Scanner.UserID, &gmailapi.Label{
		Name:                  name,
		LabelListVisibility:   "labelShow",
		MessageListVisibility: "show",
	}).Context(ctx).Do()
	if err != nil {
		return "", err
	}
	return created.Id, nil
}

func (c *Client) EnsureConfiguredLabels(ctx context.Context) error {
	for _, label := range []string{c.cfg.Scanner.ReceivedLabel, c.cfg.Scanner.IgnoredLabel, c.cfg.Scanner.ProcessedLabel, c.cfg.Scanner.ErrorLabel} {
		if label == "" {
			continue
		}
		if _, err := c.EnsureLabel(ctx, label); err != nil {
			return err
		}
	}
	return nil
}
