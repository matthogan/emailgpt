# Feature 005: Unknown Outbox Events Become Dead-Letter

Status: Complete

## Problem

Unknown outbox event types should not be marked complete. Completing unknown work can hide migration bugs, rollout mistakes, or future feature integration errors.

## Goal

Fail closed when the dispatcher sees an event type it does not understand.

## Non-Goals

- Do not introduce a new queue system.
- Do not require all future event types to be implemented immediately.

## Current Event Types

Known event types are:

```text
email.request.ingested
email.response.ready
```

## Proposed Behavior

When the dispatcher claims an unknown event type:

1. Do not publish it to a worker channel.
2. Mark the outbox event as `dead_letter` or `failed` with a non-retryable error.
3. Write an audit row containing:
   - event ID
   - event type
   - aggregate type
   - aggregate ID
   - reason
4. Log a warning or error.

Preferred status:

```text
dead_letter
```

Reason:

```text
unknown outbox event type
```

## Acceptance Criteria

- Unknown event types are never marked `done`.
- Unknown event types are visible in `emailgpt queue dead-letter list`.
- Operator can inspect the event and aggregate ID.
- Existing known event types continue to dispatch normally.

## Test Plan

- Insert an outbox event with `event_type = 'unknown.test'`.
- Run dispatcher once.
- Assert event is `dead_letter`.
- Assert known events still publish to the expected channel.
- Assert audit/log behavior is present.

## Risks

During active development this can surface migration sequencing issues earlier. That is desirable for release safety.
