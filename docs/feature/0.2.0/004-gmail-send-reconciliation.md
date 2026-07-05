# Feature 004: Gmail Ambiguous Send Reconciliation

Status: Complete

## Problem

Email sending crosses a non-transactional boundary. Gmail can accept a send or draft request, then the process can crash before SQLite is updated. Retrying blindly risks duplicate replies.

The current schema already has `send_ambiguous`, `sending`, `sent`, `drafted`, and local idempotency fields. v0.2.0 should add an explicit reconciliation path.

## Goal

Before retrying an ambiguous send, search Gmail for a locally generated outbound identifier and reconcile local state.

## Non-Goals

- Do not guarantee perfect exactly-once delivery; Gmail does not provide that boundary.
- Do not automatically retry ambiguous sends without reconciliation.
- Do not send to any recipient derived from model output or email body.

## Proposed Behavior

Before provider send/draft:

1. Generate and persist a stable outbound ID.
2. Add that ID to the MIME message, for example:
   - `Message-ID`
   - `X-EmailGPT-Request-ID`
   - `X-EmailGPT-Send-ID`
3. Store the raw outbound identifier in `email_sends`.
4. Set send status to `sending`.
5. Call Gmail.

On uncertain failure or startup recovery:

1. Find `email_sends` or requests in `sending`/`ambiguous`.
2. Search Gmail for the outbound `Message-ID` or `X-EmailGPT-*` header when possible.
3. If found in sent mail or drafts, mark local state `sent` or `drafted`.
4. If not found, leave `send_ambiguous` for manual review or explicit retry.

## Data Model Changes

Possible additions to `email_sends`:

```sql
outbound_message_id TEXT,
emailgpt_request_header TEXT,
emailgpt_send_header TEXT,
reconciled_at TEXT,
reconciliation_status TEXT
```

Existing fields that remain useful:

- `idempotency_key`
- `provider_message_id`
- `provider_draft_id`
- `provider_thread_id`
- `status`

## CLI

Possible commands:

```text
emailgpt request reconcile <request-id>
emailgpt queue reconcile-ambiguous
```

## Acceptance Criteria

- Outbound messages include stable identifiers persisted before Gmail is called.
- Startup does not silently retry sends left in `sending`.
- Ambiguous sends can be reconciled through a command.
- If Gmail evidence is found, DB state is updated without sending again.
- If Gmail evidence is not found, the request remains explicit manual-review work.

## Test Plan

- Unit test MIME header generation for outbound identifiers.
- Worker test simulating crash after Gmail accept but before DB complete.
- Fake Gmail test where reconciliation finds the sent message.
- Fake Gmail test where reconciliation finds no message and leaves ambiguity.
- Test that ambiguous sends are not auto-retried by normal retry handling.

## Risks

Gmail search over custom headers can be inconsistent. Prefer RFC 822 `Message-ID` where practical, keep custom headers for operator visibility, and document residual risk.
