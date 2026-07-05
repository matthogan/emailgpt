<!--
Generated from emailgpt Technical Specification v0.2.
Date: 2026-07-02
Owner: Matthew Hogan
-->
# emailgpt Architecture

This document describes the current runtime architecture of `emailgpt`. It is intended to be accurate enough to use as source material for an architecture diagram.

`emailgpt` is a local Go service that scans a Gmail mailbox for messages with a configured subject prefix, stores matching requests in SQLite, calls an OpenAI-compatible LLM, stores the generated response, and either creates a draft or sends a reply to the original sender.

## Architecture Summary

- **Runtime shape:** one local Go process.
- **Primary email provider:** Gmail API.
- **Primary LLM provider:** OpenAI-compatible HTTP API.
- **Persistence:** SQLite, opened with one connection and WAL pragmas.
- **Queue model:** durable `outbox_events` rows plus in-process channel nudges.
- **Default mail mode:** Gmail draft creation.
- **Safety boundary:** inbound email body is untrusted user content.

The SQLite database is the source of truth. Go channels are used only to wake workers quickly after durable state has been written.

## System Context

```mermaid
flowchart LR
    User[Email sender] --> Gmail[(Gmail mailbox)]
    Gmail --> EmailGPT[emailgpt local process]
    EmailGPT --> Gmail
    EmailGPT --> SQLite[(SQLite database)]
    EmailGPT --> LLM[OpenAI-compatible LLM API]
    Operator[Local operator] --> CLI[emailgpt CLI]
    CLI --> EmailGPT
    CLI --> SQLite
    Browser[Local browser] --> Health[Local health and metrics HTTP server]
    Health --> SQLite
```

## Runtime Container Diagram

![emailgpt runtime component diagram](emailgpt-components.png)

```mermaid
flowchart TB
    subgraph Process[emailgpt process]
        CLI[CLI commands]
        Supervisor[runtime.Supervisor]
        Scanner[scanner.Scanner]
        Dispatcher[worker.Dispatcher]
        Bus[worker.EventBus]
        LLMWorker[worker.LLMWorker]
        MailerWorker[worker.MailerWorker]
        HealthServer[app.HealthServer]
        Config[app.Config]
        Store[store.DB]
        Safety[safety package]
        GmailClient[providers/gmail.Client]
        LLMClient[providers/llm.Client]
    end

    Config --> Supervisor
    CLI --> Supervisor
    Supervisor --> Store
    Supervisor --> GmailClient
    Supervisor --> LLMClient
    Supervisor --> Scanner
    Supervisor --> Dispatcher
    Supervisor --> LLMWorker
    Supervisor --> MailerWorker
    Supervisor --> HealthServer

    Scanner --> GmailClient
    Scanner --> Safety
    Scanner --> Store
    Scanner --> Bus

    Dispatcher --> Store
    Dispatcher --> Bus

    LLMWorker --> Store
    LLMWorker --> Safety
    LLMWorker --> LLMClient

    MailerWorker --> Store
    MailerWorker --> Safety
    MailerWorker --> GmailClient

    HealthServer --> Store
```

## Main Components

| Component | Package | Responsibility |
|---|---|---|
| CLI | `internal/cli` | Cobra command tree, config loading, local operations. |
| Supervisor | `internal/runtime` | Process lifecycle, DB initialization, provider creation, worker startup, signal handling. |
| Config | `internal/app` | YAML config structs, defaults, path expansion, validation. |
| Store | `internal/store` | SQLite connection, migrations, transactions, request/response/send/outbox/audit persistence. |
| Scanner | `internal/scanner` | Candidate retrieval, Gmail history/bootstrap selection, local subject verification, normalization, policy checks, rate checks, request ingestion. |
| Gmail provider | `internal/providers/gmail` | OAuth, Gmail list/get/history, MIME parsing, labels, draft creation, sending. |
| LLM provider | `internal/providers/llm` | OpenAI Responses and Chat Completions-compatible HTTP adapters. |
| Dispatcher | `internal/worker` | Claims pending outbox events and publishes them to in-process channels. |
| LLM worker | `internal/worker` | Renders prompts, calls LLM, stores responses, queues send work. |
| Mailer worker | `internal/worker` | Builds outbound reply, creates send row, calls Gmail draft/send, updates send/request state. |
| Safety | `internal/safety` | Address normalization, sender policy, prompt rendering, output cleaning, response subject/token stripping. |
| Health server | `internal/app` | Local `/healthz`, `/readyz`, and optional Prometheus `/metrics`. |

## CLI Surface

Current commands:

```text
emailgpt run
emailgpt scan --once
emailgpt auth
emailgpt config validate|print|init
emailgpt db migrate|status|cleanup|backup
emailgpt gmail labels ensure
emailgpt gmail auth
emailgpt sender register|unregister|list
emailgpt rate
emailgpt queue list|retry|reconcile-ambiguous|dead-letter list
emailgpt request show|replay-llm|resend|reconcile
emailgpt doctor
emailgpt version
```

`emailgpt run` starts the long-lived scanner and worker service. `emailgpt scan --once` starts the workers, performs one scan, waits for queued work to drain up to `--drain-timeout`, then shuts down. `emailgpt auth` is a top-level alias for `emailgpt gmail auth`.

## Configuration Model

Config is loaded from `EMAILGPT_CONFIG`, a passed `--config` path, or the default user config path. `~` and environment variables are expanded for file paths.

Top-level config sections:

| Section | Purpose |
|---|---|
| `app` | instance ID, logging, data directory, DB path, shutdown timeout. |
| `scanner` | provider name, mailbox, Gmail user ID, subject prefix, polling, search options, label names. |
| `gmail` | OAuth client credentials file, token file, scope profile, and optional explicit Gmail scopes. |
| `llm` | provider, API surface, base URL, model, timeout, token limits, privacy flags. |
| `prompt` | system prompt and response footer. |
| `workers` | worker counts, outbox poll interval, lease duration, retry/backoff settings. |
| `safety` | sender lists, loop prevention, size limits, reply policy, review mode. |
| `rate_limits` | global and per-sender request limits. |
| `observability` | local health/metrics bind address and metrics path. |
| `retention` | cleanup retention settings. |

## Provider Interfaces

The scanner depends on a small mail-provider interface:

```go
type MailProvider interface {
    ListMessageIDs(ctx context.Context, query string, limit int) ([]string, error)
    GetMessage(ctx context.Context, id string) (email.Message, error)
    ApplyLabel(ctx context.Context, id, label string) error
}
```

Incremental sync is optional:

```go
type HistoryProvider interface {
    CurrentHistoryID(ctx context.Context) (string, error)
    ListHistoryMessageIDs(ctx context.Context, historyID string, pageSize int) (email.HistorySync, error)
}
```

The mailer depends on:

```go
type MailerProvider interface {
    Send(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error)
    Draft(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error)
    ApplyLabel(ctx context.Context, id, label string) error
}
```

The LLM worker depends on:

```go
type Client interface {
    Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)
}
```

The code has provider seams, but the runtime currently constructs `providers/gmail.Client` directly. The mailer also records `email_sends.provider` as `"gmail"`. Provider expansion should address those Gmail-specific runtime assumptions.

## Durable Event Model

There are currently two outbox event types:

| Event type | Aggregate | Consumer |
|---|---|---|
| `email.request.ingested` | `email_request` | `LLMWorker` |
| `email.response.ready` | `email_request` | `MailerWorker` |

`worker.EventBus` carries full leased `store.OutboxEvent` values:

```go
type EventBus struct {
    RequestIngested chan store.OutboxEvent
    ResponseReady   chan store.OutboxEvent
    Nudge           chan struct{}
}
```

The event bus is not authoritative. The authoritative queue is `outbox_events`.

## End-To-End Flow

```mermaid
sequenceDiagram
    autonumber
    participant Gmail as Gmail API
    participant Scanner as scanner.Scanner
    participant DB as SQLite store
    participant Bus as EventBus
    participant Dispatcher as Dispatcher
    participant LLMWorker as LLMWorker
    participant LLM as LLM API
    participant Mailer as MailerWorker

    Scanner->>DB: read scanner_state
    alt last_history_id exists
        Scanner->>Gmail: users.history.list(startHistoryId)
    else first run or expired history
        Scanner->>Gmail: users.getProfile() for checkpoint
        Scanner->>Gmail: users.messages.list(query, limit)
    end
    Scanner->>Gmail: users.messages.get(format=raw) for each candidate
    Scanner->>Scanner: parse MIME, normalize body, verify subject prefix
    Scanner->>Scanner: apply sender policy and rate limits
    Scanner->>DB: insert email_requests + outbox_events in one transaction
    Scanner->>Gmail: apply received or ignored label
    Scanner->>Bus: nudge

    Dispatcher->>DB: requeue expired leases
    Dispatcher->>DB: claim pending outbox_events
    Dispatcher->>Bus: publish leased event

    Bus->>LLMWorker: email.request.ingested
    LLMWorker->>DB: set request llm_running
    LLMWorker->>LLM: generate response
    LLMWorker->>DB: insert llm_responses + email.response.ready event
    LLMWorker->>DB: complete outbox event

    Dispatcher->>Bus: publish email.response.ready
    Bus->>Mailer: email.response.ready
    Mailer->>DB: create email_sends row
    Mailer->>DB: set send/request sending
    alt safety.review_mode == draft
        Mailer->>Gmail: users.drafts.create
        Mailer->>DB: mark drafted
    else safety.review_mode == send
        Mailer->>Gmail: users.messages.send
        Mailer->>DB: mark sent
    end
    Mailer->>Gmail: apply processed label
    Mailer->>DB: complete outbox event
```

## Scanner Behavior

`scanner.Scanner.ScanOnce` has three scan modes:

| Mode | When used | Gmail calls |
|---|---|---|
| `bootstrap` | First scan or after history expiry. | `users.getProfile` for current `historyId`, then `users.messages.list` using the bounded query. |
| `history` | Normal scan after a stored checkpoint exists. | `users.history.list` with `historyTypes=messageAdded`. |
| `search` | Fallback for providers that do not implement `HistoryProvider`. | `ListMessageIDs` only. |

The Gmail bootstrap/search query is built from:

- `scanner.query_extra`
- `subject:"<scanner.subject_prefix>"`
- optional `is:unread`
- negative label terms for received, ignored, processed, and error labels

Example:

```text
in:inbox subject:"[emailgpt]" -label:emailgpt-received -label:emailgpt-ignored -label:emailgpt-processed -label:emailgpt-error
```

Gmail search is only a candidate filter. The scanner always fetches the full message and verifies the subject prefix locally through `safety.SubjectHasPrefix`.

For each candidate message ID:

1. Skip if `(provider, mailbox, provider_message_id)` already exists.
2. Fetch raw MIME with Gmail `users.messages.get(format=raw)`.
3. Decode Gmail base64url raw payload.
4. Parse MIME with `enmime`.
5. Skip if RFC 822 `Message-ID` already exists for the same provider/mailbox.
6. Verify subject prefix locally.
7. Normalize body text.
8. Evaluate sender policy.
9. Evaluate rate limits.
10. Insert accepted requests with an `email.request.ingested` outbox event in the same transaction.
11. Insert rejected/rate-limited messages as `ignored`.
12. Apply received or ignored Gmail labels where configured.
13. Persist scanner success and the next `last_history_id`.

If Gmail reports an expired history window, the scanner logs a warning and falls back to a bounded bootstrap search. This avoids growing-inbox full scans, but it can miss older unprocessed matches outside `scanner.max_messages_per_scan` after a long outage.

## MIME And Normalization

Gmail messages are fetched as raw MIME. `providers/gmail.ParseRawMessage` extracts:

- provider and mailbox identifiers
- Gmail message ID and thread ID
- RFC 822 `Message-ID`
- `From`, `Reply-To`, and `To`
- `Subject`, `References`, and `In-Reply-To`
- Gmail snippet and received timestamp
- plain text body and HTML body
- selected policy headers: `Auto-Submitted`, `Precedence`, `List-ID`, `List-Unsubscribe`, `Mailing-List`

`scanner.Normalizer`:

- prefers `text/plain`
- falls back to HTML-to-text conversion with `jaytaylor/html2text`
- normalizes line endings
- rejects empty body text
- enforces `safety.max_email_size_bytes`
- strips quoted replies when configured

Attachments are not processed.

## Safety Controls

The current safety layer enforces:

- Case-insensitive sender matching through normalized email addresses.
- Optional sender allowlist and blocklist.
- Self-sent mail rejection when `safety.ignore_self_sent` is enabled.
- Auto-submitted mail rejection.
- Bulk/list mail rejection based on selected headers.
- Reply recipient selection from trusted metadata only.
- Prompt rendering with inbound body in the user prompt, not the system prompt.
- Max LLM input truncation.
- Output rejection if the model returns email-header-like content.
- Output rejection for obvious third-party forwarding/sending instructions.
- Output rejection for prompt-control text, excessive length, and subject-token leakage.
- Configured subject token stripping from response body and subject.
- Optional footer insertion.
- Default draft review mode.

The mailer sends only to the original sender or accepted `Reply-To` address according to `safety.reply_address_policy`. It does not send to addresses found in the email body or model output.

## LLM Flow

`LLMWorker` consumes `email.request.ingested` events.

```mermaid
flowchart LR
    Event[email.request.ingested] --> Running[Set request llm_running]
    Running --> Prompt[Render prompt and hash]
    Prompt --> API[Call LLM client]
    API --> Clean[Clean output]
    Clean --> Store[Insert llm_responses]
    Store --> Queue[Queue email.response.ready]
    Queue --> Done[Complete outbox event]
```

LLM adapters:

| API surface | Adapter | Endpoint style |
|---|---|---|
| `responses` | `ResponsesClient` | `/v1/responses` |
| `chat_completions` | `ChatCompletionsClient` | `/v1/chat/completions` |
| test | `MockClient` | deterministic in-process fake |

Raw LLM request/response JSON is stored only when `llm.store_raw_payloads` is enabled. Rendered prompts are stored only when `llm.store_rendered_prompt` is enabled. Otherwise the response row stores the prompt hash and metadata.

If LLM generation fails for an accepted request, `LLMWorker` best-effort queues a generic light reply by inserting an internal-error `llm_responses` row and an `email.response.ready` event. If that fallback cannot be queued, normal retry/dead-letter behavior applies.

## Mailer Flow

`MailerWorker` consumes `email.response.ready` events.

```mermaid
flowchart LR
    Event[email.response.ready] --> Load[Load latest request and response]
    Load --> Recipient[Choose trusted reply address]
    Recipient --> Body[Strip subject token from response body]
    Body --> SendRow[Create email_sends row]
    SendRow --> Sending[Set send/request sending]
    Sending --> Mode{review_mode}
    Mode -->|draft| Draft[Gmail drafts.create]
    Mode -->|send| Send[Gmail messages.send]
    Draft --> MarkDrafted[Mark drafted]
    Send --> MarkSent[Mark sent]
    MarkDrafted --> Label[Apply processed label]
    MarkSent --> Label
    Label --> Done[Complete outbox event]
```

Outbound MIME construction sets:

- `To`
- `Subject`
- `Auto-Submitted: auto-replied`
- `X-Auto-Response-Suppress: All`
- `Message-ID` with a locally generated outbound ID
- `X-EmailGPT-Request-ID`
- `X-EmailGPT-Send-ID`
- `X-EmailGPT-Request-Message-ID`
- `In-Reply-To`
- `References`
- `Content-Type: text/plain; charset=UTF-8`

The local `email_sends.idempotency_key` prevents the application from intentionally issuing duplicate sends. Gmail does not provide a universal idempotency key for `messages.send`, so outbound `Message-ID` and `X-EmailGPT-*` identifiers are persisted before provider calls and used by `emailgpt request reconcile` / `emailgpt queue reconcile-ambiguous`.

On startup, the supervisor marks stale requests and send rows left in `sending` for more than two minutes as ambiguous.

## State Machine

```mermaid
stateDiagram-v2
    [*] --> llm_pending: accepted message inserted
    [*] --> ignored: policy or rate rejected
    llm_pending --> llm_running: LLM worker claimed
    llm_running --> send_pending: response stored
    llm_running --> llm_failed: generation failed
    llm_failed --> llm_pending: retry
    llm_failed --> dead_letter: max attempts
    send_pending --> sending: mailer claimed
    sending --> drafted: draft created
    sending --> sent: message sent
    sending --> send_failed: send failed
    sending --> send_ambiguous: provider may have accepted send
    send_failed --> send_pending: retry
    send_failed --> dead_letter: max attempts
    send_ambiguous --> sent: reconciliation finds sent message
    send_ambiguous --> drafted: reconciliation finds draft
    sent --> [*]
    drafted --> [*]
    ignored --> [*]
    dead_letter --> [*]
```

Valid `email_requests.status` values in the migration are:

```text
stored
llm_pending
llm_running
llm_done
llm_failed
send_pending
sending
send_ambiguous
send_failed
sent
drafted
dead_letter
ignored
```

`stored` and `llm_done` remain valid schema states, although the current scanner normally inserts accepted requests directly as `llm_pending` and response insertion moves requests to `send_pending`. Normal retry commands reject `send_ambiguous` requests; reconcile them first with `emailgpt request reconcile <request-id>` or `emailgpt queue reconcile-ambiguous`.

## SQLite Data Model

SQLite is opened through `modernc.org/sqlite` with:

```go
db.SetMaxOpenConns(1)
db.SetMaxIdleConns(1)
db.SetConnMaxLifetime(0)
```

Startup pragmas:

```sql
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=5000;
```

Tables:

| Table | Purpose |
|---|---|
| `schema_migrations` | Applied embedded SQL migration versions. |
| `email_requests` | Inbound request metadata, normalized body, provider identifiers, processing state. |
| `llm_responses` | Generated response text, prompt metadata/hash, token usage, optional raw payloads. |
| `email_sends` | Draft/send attempts, provider IDs, local idempotency key, outbound reconciliation identifiers, send state. |
| `outbox_events` | Durable work queue with lease, attempt, availability, and dead-letter state. |
| `scanner_state` | Per-provider/mailbox scan checkpoint and last error. |
| `audit_log` | System audit events. |

Important constraints and indexes:

- `email_requests` has `UNIQUE(provider, mailbox, provider_message_id)`.
- `email_sends` has `UNIQUE(provider, request_id, mode)`.
- `email_requests` is indexed by `status`, `rfc822_message_id`, and `received_at`.
- `outbox_events` is indexed by `(status, available_at, locked_until)` and `(aggregate_type, aggregate_id)`.
- `scanner_state` primary key is `(provider, mailbox)`.

## Outbox Leasing

The dispatcher claims work using SQLite `UPDATE ... RETURNING`:

```sql
UPDATE outbox_events
SET status = 'leased',
    locked_until = ?,
    lease_owner = ?,
    attempts = attempts + 1,
    updated_at = ?
WHERE id IN (
    SELECT id
    FROM outbox_events
    WHERE status = 'pending'
      AND available_at <= ?
      AND (locked_until IS NULL OR locked_until <= ?)
    ORDER BY available_at ASC, id ASC
    LIMIT ?
)
RETURNING id, event_type, aggregate_type, aggregate_id, payload_json,
          status, attempts, available_at, locked_until, lease_owner,
          last_error, created_at, updated_at;
```

Before each claim, expired leases are moved back to `pending`. Failed events are delayed with exponential backoff. Once attempts reach `workers.max_attempts`, the outbox event becomes `dead_letter`. Unknown outbox event types are dead-lettered immediately and recorded in the audit log.

## Observability

Logs use `log/slog`. Current notable log events include:

- startup version metadata
- scanner loop startup
- scan started
- scan candidates listed
- scan completed
- message ignored by policy or rate limit
- message fetch/normalization/label failures
- worker failures
- stale sending records marked ambiguous
- shutdown requested
- normal or error shutdown

The health server binds to `observability.health_addr`, which defaults to `127.0.0.1:9876`.

Endpoints:

```text
GET /healthz
GET /readyz
GET /metrics   when observability.enable_metrics is true
```

`/readyz` checks DB connectivity with `PingContext`. The metrics endpoint uses the Prometheus HTTP handler. The app package currently defines `emailgpt_scans_total` and `emailgpt_requests_ingested_total` counters; additional operational metrics can be added without changing the main flow.

## Current Package Layout

```text
emailgpt/
  cmd/emailgpt/main.go
  internal/
    app/
      config.go
      health.go
      logging.go
      metrics.go
    cli/
      config.go
      db.go
      doctor.go
      gmail.go
      queue.go
      rate.go
      request.go
      root.go
      run.go
      sender.go
      version.go
    providers/
      email/types.go
      gmail/
        client.go
        drafter.go
        labels.go
        mime.go
        oauth.go
        reconcile.go
        scanner.go
        sender.go
      llm/
        chat_completions.go
        client.go
        mock.go
        openai_responses.go
    runtime/supervisor.go
    safety/
      addresses.go
      output.go
      policy.go
      prompt.go
      response.go
    scanner/
      normalizer.go
      scanner.go
    store/
      audit.go
      db.go
      migrations.go
      migrations/0001_init.sql
      migrations/0002_send_reconciliation.sql
      outbox.go
      requests.go
      responses.go
      retention.go
      scanner_state.go
      sends.go
      types.go
    reconcile/
      service.go
    worker/
      dispatcher.go
      events.go
      llm_worker.go
      mailer_worker.go
      ratelimit.go
      retry.go
    integration/
      lifecycle_test.go
  configs/config.example.yaml
  docs/
  .github/
  .goreleaser.yaml
  Makefile
  go.mod
  README.md
```

## Diagram Notes

For a high-level diagram, include these external systems:

- Gmail API
- OpenAI-compatible LLM API
- SQLite database file
- Local CLI/operator
- Local health/metrics HTTP endpoint

For an internal component diagram, include these in-process components:

- `runtime.Supervisor`
- `scanner.Scanner`
- `worker.Dispatcher`
- `worker.EventBus`
- `worker.LLMWorker`
- `worker.MailerWorker`
- `store.DB`
- `providers/gmail.Client`
- `providers/llm.Client`
- `safety`
- `app.HealthServer`

For a data-flow diagram, the most important arrows are:

1. Gmail API to scanner for candidate IDs and raw MIME messages.
2. Scanner to SQLite for request and outbox insertion.
3. Dispatcher to SQLite for event leases.
4. Dispatcher to event bus for worker nudges.
5. LLM worker to LLM API for generation.
6. LLM worker to SQLite for response and send-event insertion.
7. Mailer worker to Gmail API for draft/send.
8. Mailer worker to SQLite for send state.
9. Reconciliation service to Gmail API for persisted outbound identifiers when sends or drafts are ambiguous.

## Known Current Limitations

- Runtime provider construction is Gmail-specific.
- Scanner query construction uses Gmail search syntax and Gmail label escaping.
- `ApplyLabel` is part of the current scanner and mailer provider interfaces, even though labels are not universal across email providers.
- `scanner_state.last_history_id` is named for Gmail history IDs; providers such as Outlook would use a different cursor shape.
- `MailerWorker` records `email_sends.provider` as `"gmail"`.
- Metrics are minimal.
- Attachments are ignored.
- There is no web UI.
- Gmail watch / Pub/Sub is not implemented; scanning is polling plus Gmail history checkpoints.
