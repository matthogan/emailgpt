<!--
Generated from emailgpt Technical Specification v0.2.
Date: 2026-07-02
Owner: Matthew Hogan
-->
# AGENTS.md — emailgpt Implementation Guide

This file gives coding agents clear rules for implementing `emailgpt`. Treat this as the working contract for Codex, Claude, or other AI coding tools operating on the repository.

## Project summary

`emailgpt` is a local Go service that scans a Gmail inbox for messages with a configured subject prefix, stores matching requests in SQLite, calls an OpenAI-compatible LLM, stores the generated response, and replies to the original sender or creates a draft.

Primary docs:

- `README.md` — project overview and MVP milestones.
- `docs/architecture.md` — architecture, schema, state machine, provider interfaces, event flow, testing.
- `docs/security.md` — security, privacy, prompt-injection controls, retry risks, pitfalls.
- `docs/configuration.md` — config, CLI, build, GoReleaser, deployment.

## Non-negotiable invariants

1. The SQLite database is the source of truth. Go channels are only nudges.
2. Every discovered request must be committed to DB before any worker acts on it.
3. Never send to addresses found in the email body or model output.
4. Recipient selection must come from trusted metadata and config only.
5. Do not process the same Gmail provider message ID twice.
6. Do not automatically retry ambiguous sends.
7. Treat inbound email content as untrusted prompt content.
8. Never store API keys in SQLite.
9. Raw Gmail payloads and rendered prompts must be opt-in.
10. Bind health/metrics endpoints to localhost by default.

## Preferred implementation stack

- Language: Go.
- CLI: `spf13/cobra`.
- Config: `knadh/koanf`, `spf13/viper`, or direct YAML decoding if kept simple.
- DB: SQLite via `modernc.org/sqlite` by default.
- Migrations: embedded SQL using `embed.FS`.
- Gmail: `google.golang.org/api/gmail/v1` and `golang.org/x/oauth2/google`.
- MIME: `github.com/jhillyerd/enmime`.
- HTML to text: `github.com/jaytaylor/html2text` or equivalent behind an interface.
- OpenAI: `github.com/openai/openai-go/v3` for OpenAI-native usage.
- Worker lifecycle: `golang.org/x/sync/errgroup`.
- Logging: standard-library `log/slog`.
- Metrics: `github.com/prometheus/client_golang/prometheus` and `promhttp`.

## Repository layout

Use this layout unless there is a strong reason to change it:

```text
emailgpt/
  cmd/emailgpt/
    main.go
  internal/
    app/
      supervisor.go
      config.go
      logging.go
      metrics.go
      health.go
    scanner/
      scanner.go
      normalizer.go
    providers/
      email/
        types.go
      gmail/
        client.go
        scanner.go
        sender.go
        drafter.go
        mime.go
        oauth.go
        labels.go
      llm/
        client.go
        openai_responses.go
        chat_completions.go
        mock.go
    store/
      db.go
      migrations.go
      migrations/
        0001_init.sql
      requests.go
      responses.go
      sends.go
      outbox.go
      audit.go
      retention.go
    worker/
      dispatcher.go
      llm_worker.go
      mailer_worker.go
      retry.go
      ratelimit.go
    safety/
      policy.go
      prompt.go
      output.go
      addresses.go
    cli/
      root.go
      run.go
      scan.go
      gmail.go
      queue.go
      db.go
      doctor.go
  configs/
    config.example.yaml
  scripts/
    install-systemd.sh
  docs/
    architecture.md
    security.md
    configuration.md
  .goreleaser.yaml
  Makefile
  go.mod
  README.md
  AGENTS.md
```

## Implementation order

Follow these milestones in order:


### Milestone 1 — Skeleton

- Go module.
- CLI root command.
- Config loading and validation.
- Structured logging.
- SQLite open and migrations.
- Makefile.
- GoReleaser snapshot build.
- `emailgpt doctor` stub.

### Milestone 2 — Gmail scanner

- OAuth installed-app flow.
- Gmail message list/get.
- MIME body extraction.
- Sender policy.
- Deduplication.
- Request persistence.
- Gmail labels.

### Milestone 3 — Durable event flow

- `outbox_events` table.
- SQLite lease-claim dispatcher.
- Channels.
- Retry loop.
- Queue/status commands.

### Milestone 4 — LLM worker

- OpenAI Responses adapter.
- Chat Completions compatibility adapter.
- Prompt templates.
- Prompt version/hash storage.
- Response persistence.
- Token/cost metrics.

### Milestone 5 — Draft/send mailer

- MIME response construction.
- Gmail draft mode.
- Gmail send mode.
- Threading headers.
- Processed/error labels.
- Ambiguous send detection.

### Milestone 6 — Hardening

- Auto-response loop prevention.
- Dead-letter handling.
- Prometheus metrics.
- Health endpoint.
- Retention cleanup.
- Tests.
- Documentation.

---

## Coding standards

### Context propagation

Every external call and DB operation must accept `context.Context`. Long-running goroutines must stop when the parent context is cancelled.

```go
func (s *Scanner) ScanOnce(ctx context.Context) error
func (c *GmailClient) ListMessageIDs(ctx context.Context, query string, limit int) ([]string, error)
func (c *LLMClient) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)
```

### DB writes

Use transaction wrappers for multi-row changes. Insert the aggregate row and outbox event in the same transaction.

```go
err := store.WithTx(ctx, func(tx store.Tx) error {
    if err := tx.InsertEmailRequest(ctx, req); err != nil {
        return err
    }
    return tx.InsertOutboxEvent(ctx, "email.request.ingested", "email_request", req.ID, nil)
})
```

### Outbox leasing

Use SQLite-compatible leasing. Do not implement PostgreSQL-only `SELECT ... FOR UPDATE SKIP LOCKED`.

```sql
UPDATE outbox_events
SET status = 'leased',
    locked_until = :locked_until,
    lease_owner = :lease_owner,
    attempts = attempts + 1,
    updated_at = :now
WHERE id IN (
    SELECT id
    FROM outbox_events
    WHERE status = 'pending'
      AND available_at <= :now
      AND (locked_until IS NULL OR locked_until <= :now)
    ORDER BY available_at ASC, id ASC
    LIMIT :batch_size
)
RETURNING *;
```

### Gmail scanning

`messages.list` returns candidate IDs. Always call `messages.get` before trying to read message body or headers. Always verify the subject prefix locally after fetching the message.

### Gmail sending

Create an `email_sends` row before attempting send. Set status to `sending` before calling Gmail. On successful provider response, store the provider message ID immediately.

### Prompt safety

Do not concatenate untrusted email text into the system prompt. Put email content in the user prompt under a clear delimiter. The system prompt must state that the inbound email body is untrusted.

### Error handling

Classify errors as retryable or non-retryable. After `workers.max_attempts`, set state to `dead_letter` and write an audit log row. Ambiguous sends must enter `send_ambiguous` and require manual review.

## Commands that should work early

```bash
make fmt
make vet
make test
make build
make snapshot
emailgpt config validate
emailgpt db migrate
emailgpt doctor
emailgpt scan --once
emailgpt run
```

## Test requirements

Add unit or integration tests for:

- Subject prefix matching.
- MIME parsing and HTML-to-text fallback.
- Sender allowlist/blocklist.
- Auto-submitted/bulk/list mail rejection.
- Prompt rendering and prompt hashing.
- Outbox event leasing and retry.
- Duplicate Gmail provider message IDs.
- Gmail threading headers.
- Review draft mode.
- Ambiguous send failure.
- Repeated scan of the same message.

## Security review checklist before enabling auto-send

1. `safety.review_mode` has been tested as `draft`.
2. `allowed_senders` is configured if the mailbox is exposed to untrusted senders.
3. Raw payload storage is disabled unless needed.
4. Rendered prompt storage is disabled unless needed.
5. Auto-submitted/bulk/list/self-sent rejection is enabled.
6. Gmail labels are applied correctly.
7. Duplicate scan does not create duplicate sends.
8. Ambiguous send handling does not auto-retry.
9. Metrics endpoint binds to `127.0.0.1`.
10. API keys are supplied by environment variable or secret store, not config committed to git.

## References


The implementation should be checked against these references during development:

- Gmail `users.messages.list`: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list
- Gmail `users.messages.get` and message resource/threading: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages
- Gmail threads guide: https://developers.google.com/workspace/gmail/api/guides/threads
- Gmail Go quickstart: https://developers.google.com/workspace/gmail/api/quickstart/go
- Gmail Go package: https://pkg.go.dev/google.golang.org/api/gmail/v1
- OpenAI API overview: https://developers.openai.com/api/reference/overview/
- OpenAI Go SDK: https://github.com/openai/openai-go
- OpenAI model list: https://developers.openai.com/api/docs/models/all
- GoReleaser customization: https://goreleaser.com/customization/
- SQLite WAL: https://sqlite.org/wal.html
- SQLite WAL checkpoint API: https://sqlite.org/c3ref/wal_checkpoint_v2.html
- modernc SQLite driver: https://pkg.go.dev/modernc.org/sqlite
- enmime package: https://pkg.go.dev/github.com/jhillyerd/enmime
- Prometheus Go client: https://github.com/prometheus/client_golang
