package store

import "database/sql"

type EmailRequest struct {
	ID                string
	Provider          string
	Mailbox           string
	ProviderMessageID string
	ProviderThreadID  sql.NullString
	RFC822MessageID   sql.NullString
	FromAddr          string
	FromName          sql.NullString
	ReplyToAddr       sql.NullString
	ToAddr            sql.NullString
	Subject           string
	SubjectPrefix     string
	NormalizedBody    string
	RawSnippet        sql.NullString
	RawPayloadJSON    sql.NullString
	ReceivedAt        sql.NullString
	DetectedAt        string
	Status            string
	RetryCount        int
	LastError         sql.NullString
	CreatedAt         string
	UpdatedAt         string
}

type NewEmailRequest struct {
	ID                string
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
	SubjectPrefix     string
	NormalizedBody    string
	RawSnippet        string
	RawPayloadJSON    string
	ReceivedAt        string
	Status            string
}

type LLMResponse struct {
	ID                string
	RequestID         string
	Provider          string
	APISurface        string
	BaseURL           string
	Model             string
	PromptVersion     string
	PromptHash        sql.NullString
	RenderedPrompt    sql.NullString
	RequestJSON       sql.NullString
	ResponseText      string
	ResponseJSON      sql.NullString
	ProviderRequestID sql.NullString
	InputTokens       sql.NullInt64
	OutputTokens      sql.NullInt64
	FinishReason      sql.NullString
	LatencyMs         sql.NullInt64
	CreatedAt         string
}

type NewLLMResponse struct {
	ID                string
	RequestID         string
	Provider          string
	APISurface        string
	BaseURL           string
	Model             string
	PromptVersion     string
	PromptHash        string
	RenderedPrompt    string
	RequestJSON       string
	ResponseText      string
	ResponseJSON      string
	ProviderRequestID string
	InputTokens       int
	OutputTokens      int
	FinishReason      string
	LatencyMs         int64
}

type EmailSend struct {
	ID                    string
	RequestID             string
	ResponseID            string
	Provider              string
	Mode                  string
	ProviderMessageID     sql.NullString
	ProviderDraftID       sql.NullString
	ProviderThreadID      sql.NullString
	ToAddr                string
	Subject               string
	BodyText              string
	RawMessage            sql.NullString
	IdempotencyKey        string
	OutboundMessageID     sql.NullString
	EmailGPTRequestHeader sql.NullString
	EmailGPTSendHeader    sql.NullString
	SentAt                sql.NullString
	DraftedAt             sql.NullString
	Status                string
	Error                 sql.NullString
	ReconciledAt          sql.NullString
	ReconciliationStatus  sql.NullString
	CreatedAt             string
	UpdatedAt             string
}

type NewEmailSend struct {
	ID                    string
	RequestID             string
	ResponseID            string
	Provider              string
	Mode                  string
	ProviderThreadID      string
	ToAddr                string
	Subject               string
	BodyText              string
	RawMessage            string
	IdempotencyKey        string
	OutboundMessageID     string
	EmailGPTRequestHeader string
	EmailGPTSendHeader    string
}

type OutboxEvent struct {
	ID            int64
	EventType     string
	AggregateType string
	AggregateID   string
	PayloadJSON   sql.NullString
	Status        string
	Attempts      int
	AvailableAt   string
	LockedUntil   sql.NullString
	LeaseOwner    sql.NullString
	LastError     sql.NullString
	CreatedAt     string
	UpdatedAt     string
}

type SenderRateState struct {
	FromAddr   string
	HourCount  int
	MonthCount int
}
