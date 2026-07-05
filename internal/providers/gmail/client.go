package gmail

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	gmailapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
)

type Client struct {
	cfg     app.Config
	service *gmailapi.Service
}

func NewClient(ctx context.Context, cfg app.Config) (*Client, error) {
	httpClient, err := HTTPClient(ctx, cfg.Gmail.CredentialsFile, cfg.Gmail.TokenFile, cfg.EffectiveGmailScopes())
	if err != nil {
		return nil, err
	}
	return NewClientWithHTTP(ctx, cfg, httpClient)
}

func NewClientWithHTTP(ctx context.Context, cfg app.Config, httpClient *http.Client) (*Client, error) {
	svc, err := gmailapi.NewService(ctx, option.WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	return &Client{cfg: cfg, service: svc}, nil
}

func (c *Client) Profile(ctx context.Context) (*gmailapi.Profile, error) {
	return c.service.Users.GetProfile(c.cfg.Scanner.UserID).Context(ctx).Do()
}

func (c *Client) CurrentHistoryID(ctx context.Context) (string, error) {
	profile, err := c.Profile(ctx)
	if err != nil {
		return "", err
	}
	if profile.HistoryId == 0 {
		return "", nil
	}
	return strconv.FormatUint(profile.HistoryId, 10), nil
}

func (c *Client) ListHistoryMessageIDs(ctx context.Context, historyID string, pageSize int) (email.HistorySync, error) {
	startHistoryID, err := strconv.ParseUint(historyID, 10, 64)
	if err != nil {
		return email.HistorySync{}, err
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	if pageSize > 500 {
		pageSize = 500
	}
	call := c.service.Users.History.List(c.cfg.Scanner.UserID).
		StartHistoryId(startHistoryID).
		HistoryTypes("messageAdded").
		MaxResults(int64(pageSize))

	seen := map[string]struct{}{}
	out := email.HistorySync{}
	err = call.Pages(ctx, func(resp *gmailapi.ListHistoryResponse) error {
		if resp.HistoryId != 0 {
			out.HistoryID = strconv.FormatUint(resp.HistoryId, 10)
		}
		for _, record := range resp.History {
			for _, added := range record.MessagesAdded {
				if added.Message == nil || added.Message.Id == "" {
					continue
				}
				if _, ok := seen[added.Message.Id]; ok {
					continue
				}
				seen[added.Message.Id] = struct{}{}
				out.MessageIDs = append(out.MessageIDs, added.Message.Id)
			}
		}
		return nil
	})
	if err != nil {
		var apiErr *googleapi.Error
		if errors.As(err, &apiErr) && apiErr.Code == http.StatusNotFound {
			return email.HistorySync{}, email.ErrHistoryExpired
		}
		return email.HistorySync{}, err
	}
	if out.HistoryID == "" {
		out.HistoryID = historyID
	}
	return out, nil
}

func (c *Client) ListMessageIDs(ctx context.Context, query string, limit int) ([]string, error) {
	call := c.service.Users.Messages.List(c.cfg.Scanner.UserID).Q(query).MaxResults(int64(limit)).IncludeSpamTrash(c.cfg.Scanner.IncludeSpamTrash).Context(ctx)
	resp, err := call.Do()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(resp.Messages))
	for _, msg := range resp.Messages {
		ids = append(ids, msg.Id)
	}
	return ids, nil
}

func (c *Client) GetMessage(ctx context.Context, id string) (email.Message, error) {
	msg, err := c.service.Users.Messages.Get(c.cfg.Scanner.UserID, id).Format("raw").Context(ctx).Do()
	if err != nil {
		return email.Message{}, err
	}
	if msg.Raw == "" {
		return email.Message{}, errors.New("gmail message had no raw payload")
	}
	raw, err := DecodeRawMessage(msg.Raw)
	if err != nil {
		return email.Message{}, err
	}
	payload, _ := json.Marshal(msg)
	return ParseRawMessage(raw, "gmail", c.cfg.Scanner.Mailbox, msg.Id, msg.ThreadId, msg.Snippet, msg.InternalDate, payload)
}

func (c *Client) ApplyLabel(ctx context.Context, id, labelName string) error {
	if labelName == "" {
		return nil
	}
	labelID, err := c.EnsureLabel(ctx, labelName)
	if err != nil {
		return err
	}
	_, err = c.service.Users.Messages.Modify(c.cfg.Scanner.UserID, id, &gmailapi.ModifyMessageRequest{AddLabelIds: []string{labelID}}).Context(ctx).Do()
	return err
}
