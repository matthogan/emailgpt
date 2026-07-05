package email

import (
	"errors"
	"time"
)

var ErrHistoryExpired = errors.New("gmail history expired")

type Message struct {
	Provider          string
	Mailbox           string
	ProviderMessageID string
	ProviderThreadID  string
	RFC822MessageID   string
	FromAddr          string
	FromName          string
	ReplyToAddr       string
	ToAddr            string
	Subject           string
	References        string
	InReplyTo         string
	ReceivedAt        time.Time
	Snippet           string
	TextBody          string
	HTMLBody          string
	RawPayloadJSON    []byte
	Headers           map[string]string
}

type OutboundMessage struct {
	ToAddr            string
	Subject           string
	BodyText          string
	ThreadID          string
	InReplyTo         string
	References        string
	MessageID         string
	FromAddr          string
	OutboundMessageID string
	RequestID         string
	SendID            string
}

type SendResult struct {
	ProviderMessageID string
	ProviderDraftID   string
	ProviderThreadID  string
}

type ReconcileQuery struct {
	Mode                  string
	OutboundMessageID     string
	EmailGPTRequestHeader string
	EmailGPTSendHeader    string
}

type ReconcileEvidence struct {
	Found             bool
	Status            string
	ProviderMessageID string
	ProviderDraftID   string
	ProviderThreadID  string
}

type HistorySync struct {
	MessageIDs []string
	HistoryID  string
}
