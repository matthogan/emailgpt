# Feature 006: Contract And Integration Test Coverage

Status: Complete

## Problem

The project has useful unit tests, but the evaluation recommends higher-level tests that protect the full architecture: fake Gmail provider, scanner, store, outbox, fake LLM, mailer, and final request state.

## Goal

Add integration tests around complete request lifecycle behavior without requiring real Gmail or OpenAI credentials.

## Non-Goals

- Do not call live Gmail or OpenAI from normal CI.
- Do not require secrets in CI.
- Do not replace unit tests.

## Test Harness

Use fake providers:

- Fake mail provider implementing scanner and mailer interfaces.
- Fake history provider for Gmail history checkpoint behavior.
- Fake LLM provider returning deterministic responses or controlled errors.
- Temporary SQLite database per test.

## Required Scenarios

### Happy Path Draft

1. Fake Gmail contains one matching message.
2. Scanner ingests it.
3. LLM worker generates response.
4. Mailer creates draft.
5. Final request status is `drafted`.
6. One send row exists.

### Duplicate Message

1. Scan the same provider message ID twice.
2. Only one request row is created.
3. Only one response/send path occurs.

### RFC 822 Duplicate

1. Two provider IDs share one RFC 822 `Message-ID`.
2. Only one accepted request is created.

### Sender Policy

- Blocked sender is persisted as `ignored`.
- Non-allowlisted sender is persisted as `ignored` when allowlist is non-empty.
- Allowlisted sender is accepted.
- Matching is case-insensitive.

### Auto/List Mail

- `Auto-Submitted` messages are ignored.
- Bulk/list messages are ignored.

### Rate Limits

- Global hourly limit rejects excess accepted requests.
- Per-sender hourly limit rejects excess requests.
- Per-sender monthly limit rejects excess requests.

### History Checkpoint

- First scan bootstraps with bounded search.
- Later scan uses history cursor.
- Expired history falls back to bounded search.

### LLM Failure

- Retryable LLM failure updates state and outbox attempts.
- Generic error reply is queued when configured behavior applies.

### Ambiguous Send

- Send accepted but DB completion fails.
- Request enters `send_ambiguous`.
- Normal retry path does not blindly resend.

## Acceptance Criteria

- CI runs integration tests without external credentials.
- Tests cover scanner-to-store-to-worker-to-mailer flow.
- Tests use temporary filesystem/database state.
- Tests are deterministic and do not depend on wall-clock sleeps except bounded polling helpers.

## Test Plan

This feature is itself a test plan. Implementation should add focused integration tests alongside existing unit tests rather than one large brittle scenario.

## Risks

Overly broad integration tests can become slow or flaky. Keep fakes small, deterministic, and package-local where possible.
