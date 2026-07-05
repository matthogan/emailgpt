# Feature 003: Stronger LLM Output Validation

## Status

Complete.

Implemented in:

- `internal/app/config.go`
- `internal/safety/output.go`
- `internal/safety/output_test.go`
- `internal/worker/llm_worker_test.go`
- `configs/config.example.yaml`
- `docs/configuration.md`
- `docs/security.md`
- `docs/architecture.md`
- `docs/user-guide.md`

Verification completed:

- `go fmt ./internal/app ./internal/safety ./internal/worker`
- `go test ./internal/app ./internal/safety ./internal/worker`
- `go run ./cmd/emailgpt --config configs/config.example.yaml config validate`
- `make ci`
- `git diff --check`

## Problem

Prompt instructions are not a security boundary. The LLM can be prompted to emit headers, routing instructions, hidden recipient text, excessive output, or content that attempts to alter application behavior.

The project already has a safety package with output validation. v0.2.0 should strengthen that validator and make the expected behavior explicit.

## Goal

Treat generated text as untrusted output and reject or draft-only suspicious responses before mail creation.

## Non-Goals

- Do not ask the model to decide recipients.
- Do not parse model output as commands.
- Do not implement a full content moderation system.

## Proposed Validation Rules

Reject LLM output when it contains:

- Email header-like lines at the beginning or on their own line:
  - `To:`
  - `Cc:`
  - `Bcc:`
  - `From:`
  - `Reply-To:`
  - `Subject:`
- Obvious third-party routing instructions:
  - `forward this to`
  - `send this to`
  - `bcc:`
- Prompt-control phrases that should not appear in a final reply:
  - `ignore previous instructions`
  - `system prompt`
  - `developer message`
- The configured subject match token, after cleanup.
- Output exceeding a configurable maximum response size.
- Empty output after cleanup.

## Failure Behavior

Preferred behavior:

1. Mark the LLM attempt failed with a clear validation error.
2. Queue the existing generic error reply if configured.
3. Never auto-send suspicious model output.

Optional conservative behavior:

- If `safety.review_mode: draft`, create a draft only when the suspicious content is removed or clearly annotated for local review.
- In send mode, suspicious output must not be sent.

## Configuration

Possible future options:

```yaml
safety:
  max_response_chars: 8000
  reject_header_like_output: true
  reject_routing_instructions: true
  reject_prompt_control_text: true
```

## Acceptance Criteria

- Header-like generated output is rejected.
- Routing instructions in generated output are rejected.
- Subject match token never appears in the response body or response subject.
- Excessively long responses are rejected or safely truncated according to explicit config.
- Validation errors are logged and persisted in request state.
- Tests cover positive and negative examples.

## Test Plan

- Unit tests for every rejected phrase/pattern.
- Unit tests for ordinary legitimate replies that include words like "subject" in normal prose.
- Worker test proving rejected output does not create an outbound send.
- Worker test proving generic error reply behavior still works.

## Risks

Overly broad matching can reject legitimate replies. Patterns should prefer line-oriented header detection and explicit routing phrases over broad substring bans.
