<!--
Generated from emailgpt Technical Specification v0.2.
Date: 2026-07-02
Owner: Matthew Hogan
-->

<p align="center">
  <img src="docs/emailgpt.png" alt="emailgpt" width="420">
</p>

# emailgpt

`emailgpt` is a local Go service that turns selected inbound email into LLM-generated replies. It scans a mailbox for messages whose subject begins with a configured prefix, stores each matching request in SQLite, sends the request content to an OpenAI-compatible LLM endpoint, stores the generated response, and replies to the original sender or creates a draft for review.

The first-class provider is Gmail, with OpenAI-compatible APIs as the LLM backend. The design is intentionally provider-oriented so future IMAP/SMTP, Microsoft Graph, or local LLM providers can be added without rewriting the core workflow.

## Architecture

![emailgpt component architecture](docs/emailgpt-components.png)

## Project Status

| Area | Current default |
|---|---|
| Status | Working local MVP |
| Language | Go |
| Email provider | Gmail API |
| LLM provider | OpenAI-compatible API, with OpenAI as the first-class default |
| Runtime target | Single-machine local process |
| Local database | SQLite with WAL |
| Queue pattern | Durable DB-backed outbox plus Go channel nudges |
| First-run send mode | Draft review mode |

The current implementation is a single Go binary with internal goroutines and channels for fast in-process coordination. Channels are only nudges between the scanner, LLM worker, and mailer; SQLite remains the system of record.

## What It Does

- Scans Gmail for messages with a configured subject prefix, such as `[emailgpt]`.
- Verifies matches locally after fetching each message.
- Extracts MIME content safely and normalizes it for LLM input.
- Stores request metadata, body text, prompt metadata, responses, outbound email state, retry state, and audit events in SQLite.
- Calls an OpenAI Responses API or Chat Completions-compatible endpoint.
- Creates review drafts by default, with automatic send available after testing.
- Prevents duplicate processing of the same provider message ID.
- Reduces auto-reply loops and strips the configured subject token from response subjects and bodies.
- Supports sender allowlists/blocklists and configurable request rate limits.
- Exposes CLI commands for setup, OAuth, scanning, running, queue inspection, sender registration, rate state, diagnostics, and version output.

## Documentation

- [User guide](docs/user-guide.md) — setup, first run, operations, troubleshooting, and safe send-mode guidance.
- [Configuration](docs/configuration.md) — YAML config, CLI, build/release, deployment, health, and metrics.
- [Gmail OAuth files](docs/gmail-oauth.md) — how to create the local Gmail credential and token files.
- [Architecture](docs/architecture.md) — components, event flow, state machine, schema, provider interfaces, worker model, tests, and trade-offs.
- [Security](docs/security.md) — secrets, prompt injection, sender controls, output controls, privacy, retention, retry risks, and pitfalls.
- [Security scanning](docs/security-scanning.md) — local and CI quality/security scanner stack.
- [GitHub workflow](docs/github-workflow.md) — branch strategy, CI, Dependabot, CodeQL, releases, and local GitHub authentication.
- [Engineering principles](docs/engineering-principles.md) — how the codebase applies DRY, KISS, YAGNI, SOLID, and separation of concerns.
- [Email provider expansion](docs/email-provider-expansion.md) — technical spec for adding providers such as Outlook / Microsoft Graph.
- [AGENTS.md](AGENTS.md) — instructions for Codex/Claude/AI coding agents working on this repository.

## Quick Start

```bash
# Build locally
make build

# Create or validate local config
bin/emailgpt config validate

# Run Gmail OAuth installed-app flow
bin/emailgpt auth

# Ensure Gmail labels exist
bin/emailgpt gmail labels ensure

# Restrict use to known sender addresses
bin/emailgpt sender register person@example.com

# Test DB, Gmail, config, and API-key presence
bin/emailgpt doctor --llm

# First safe run: create Gmail drafts, do not send automatically
bin/emailgpt scan --once

# Long-running process
bin/emailgpt run
```

See [Gmail OAuth files](docs/gmail-oauth.md) for the Gmail credential and token files used by the default config.

## Recommended Defaults

| Area | Default |
|---|---|
| Subject prefix | `[emailgpt]` |
| First provider | Gmail API |
| First LLM provider | OpenAI Responses API |
| Compatibility LLM mode | Chat Completions-compatible endpoint |
| Local DB | SQLite with WAL |
| SQLite driver | `modernc.org/sqlite` unless CGO is required |
| Queue pattern | Durable DB-backed outbox plus Go channel nudges |
| First-run send mode | Draft review mode |
| Production send mode | Automatic send only after testing and preferably with sender allowlist |
| Raw payload storage | Off by default |
| Metrics bind address | `127.0.0.1` only |
| Request rate limits | 60 total/hour, 10 per sender/hour, 100 per sender/month |

## Current Implementation Highlights

- CLI commands for config, Gmail OAuth/labels, sender allowlist, rate state, DB, queue, request inspection/reconciliation, scan, run, doctor, and version.
- SQLite migrations and durable outbox leasing.
- Gmail scanning with persisted history checkpoints, MIME normalization, labels, draft creation, and sending.
- OpenAI Responses and Chat Completions-compatible LLM adapters.
- Sender allowlist/blocklist, auto-submitted/list/self-sent rejection, rate limits, duplicate suppression, and subject-token stripping in replies.
- Ambiguous send/draft reconciliation using persisted outbound `Message-ID` and `X-EmailGPT-*` headers.
- Dead-letter visibility for both failed requests and failed outbox events.
- Draft review mode by default.
- Health/readiness/metrics endpoints bound to localhost by default.
- Graceful shutdown logging on `Ctrl-C`.

## Goals

1. Run as a local process on a trusted machine.
2. Scan a configured Gmail mailbox such as `iammatthewhogan@gmail.com`.
3. Detect inbound emails with a configured subject prefix, for example `[emailgpt]` or `EmailGPT:`.
4. Extract email content from MIME safely and robustly.
5. Store inbound request metadata, normalized body text, prompt metadata, LLM response, outbound email state, retry state, and audit events in a local SQLite database.
6. Trigger an LLM generation step after successful request ingestion.
7. Send the generated response back to the original sender, or save it as a draft if review mode is enabled.
8. Avoid duplicate processing of the same email.
9. Avoid auto-reply loops.
10. Provide a CLI for setup, OAuth, one-shot scans, service runs, queue inspection, retry/replay, reconciliation, status, and diagnostics.
11. Use GoReleaser and Make for repeatable local builds and binary releases.
12. Keep the design provider-oriented so future IMAP/SMTP, Microsoft Graph, or local LLM providers can be added without rewriting the core workflow.

## Non-Goals For The MVP

1. No autonomous email triage outside the configured subject prefix.
2. No arbitrary tool execution requested by inbound email content.
3. No attachment processing in the first release.
4. No multi-user SaaS deployment in the first release.
5. No web UI in the first release.
6. No guarantee that generated answers are factually correct without explicit model/tool grounding.
7. No forwarding responses to arbitrary recipients named inside the prompt.
8. No IMAP/SMTP provider in the first release, although interfaces should allow it later.
9. No ingestion of private local files unless explicitly added later as a separate trusted feature.
10. No autonomous purchase, login, account-management, or administrative actions.

## Design Principles

1. **Local-first:** email content and results are stored locally.
2. **Durable before asynchronous:** every discovered request must be committed to SQLite before being published to an in-memory channel.
3. **Database as source of truth:** Go channels are optimizations, not the authoritative queue.
4. **Idempotent processing:** the same provider message ID must not be processed twice.
5. **Least privilege:** use the smallest practical OAuth scopes for Gmail.
6. **Provider abstraction:** Gmail and OpenAI should sit behind interfaces.
7. **Explicit safety boundary:** inbound email text is untrusted user content, not operational instruction.
8. **Observable by default:** logs, CLI status, audit rows, and optional metrics should make failures visible.
9. **Simple deployment:** a single binary plus YAML config, local token files, and a SQLite database file.
10. **Recoverable operations:** every externally visible action should have enough local state to reconcile after a crash.

## Review Integration Notes

This v0.2 spec incorporates the strongest points from the external review:

1. Prefer `modernc.org/sqlite` for a pure-Go SQLite build unless CGO performance is required.
2. Add explicit DB connection and single-writer guidance.
3. Replace vague outbox locking language with SQLite-compatible row leasing using `locked_until`, `attempts`, and claim tokens.
4. Add context cancellation and graceful shutdown requirements.
5. Add recommended libraries for Gmail, MIME parsing, HTML-to-text conversion, OpenAI, CLI, config, metrics, and circuit breakers.
6. Add prompt versioning and rendered-prompt storage.
7. Add draft-review mode, sender allowlist recommendations, `Reply-To` policy, and auto-reply loop prevention.
8. Add observability through optional Prometheus metrics and a local health endpoint.
9. Add `emailgpt doctor` for Gmail, DB, config, and LLM connectivity checks.
10. Add retention, backup, cleanup, WAL checkpoint, and `VACUUM` guidance.
11. Cover ambiguous send failures, reconciliation, lifecycle behavior, and Gmail threading headers with tests.

One review suggestion was adapted rather than copied: SQLite does **not** support PostgreSQL-style `SELECT ... FOR UPDATE SKIP LOCKED`. The spec therefore uses a SQLite-friendly lease-claim pattern using `UPDATE ... RETURNING` where available, or an update-then-select fallback.

## Potential Pitfalls

See [docs/security.md](docs/security.md#potential-pitfalls-and-issues) for the full list. The most important early pitfalls are:

1. Channels are not durable; use DB outbox records as the authoritative queue.
2. Gmail sends can become ambiguous if the process crashes after provider acceptance but before local DB update; reconcile them before retrying.
3. Prompt injection can try to change recipients, reveal secrets, or override local safety policy.
4. Gmail search is not strict subject-prefix matching; verify the subject after fetching the message.
5. MIME parsing is messy; use a mature library rather than hand-rolling it.
6. OpenAI-compatible endpoints are not identical; keep Responses and Chat Completions as separate adapters.

## References

The implementation should be checked against these references during development:

- Gmail `users.messages.list`: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list
- Gmail `users.messages.get` and message resource/threading: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages
- Gmail `users.history.list`: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.history/list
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
