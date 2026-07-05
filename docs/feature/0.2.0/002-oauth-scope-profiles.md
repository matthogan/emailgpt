# Feature 002: Gmail OAuth Scope Profiles

## Status

Complete.

Implemented in:

- `internal/app/config.go`
- `internal/app/config_test.go`
- `internal/providers/gmail/client.go`
- `internal/cli/gmail.go`
- `configs/config.example.yaml`
- `docs/configuration.md`
- `docs/gmail-oauth.md`
- `docs/user-guide.md`
- `docs/security.md`
- `docs/architecture.md`
- `docs/email-provider-expansion.md`

Verification completed:

- `go fmt ./internal/app ./internal/providers/gmail ./internal/cli`
- `go test ./internal/app ./internal/cli ./internal/providers/gmail`
- `go run ./cmd/emailgpt --config configs/config.example.yaml config validate`
- `make ci`

## Problem

The current Gmail scopes are powerful because the application reads, labels, drafts, and sends mail. Users need explicit documentation and configuration guidance that explains what each scope permits and which features require it.

## Goal

Define OAuth scope profiles as threat boundaries, even if the initial implementation remains simple.

## Non-Goals

- Do not implement a new OAuth provider.
- Do not remove existing Gmail behavior.
- Do not require users to understand Google Cloud internals beyond the permissions they grant.

## Proposed Profiles

### `draft_only`

For users who want responses created as drafts for review.

Likely scopes:

```text
https://www.googleapis.com/auth/gmail.modify
https://www.googleapis.com/auth/gmail.compose
```

Rationale:

- `gmail.modify` supports reading matching mail and applying labels.
- `gmail.compose` supports creating and managing drafts.
- Google describes `gmail.modify` as broad enough to include send behavior, so this profile is an `emailgpt` application policy boundary rather than a token that is technically incapable of sending.

### `auto_send`

For users who explicitly enable automatic sending.

Likely scopes:

```text
https://www.googleapis.com/auth/gmail.modify
https://www.googleapis.com/auth/gmail.send
```

Rationale:

- `gmail.modify` supports scanning and labels.
- `gmail.send` supports sending replies.

## Configuration Shape

Possible future config:

```yaml
gmail:
  scope_profile: "draft_only"
  credentials_file: "~/.config/emailgpt/google_oauth_client.json"
  token_file: "~/.config/emailgpt/google_token.json"
  scopes: []
```

Rules:

- `scope_profile` selects recommended scopes.
- Explicit `scopes` can override the profile for advanced users.
- Config validation warns when `safety.review_mode: send` is used without a send-capable scope.

## Documentation Requirements

Document for each scope:

- What it allows.
- Why `emailgpt` needs it.
- Which features are unavailable without it.
- How to revoke access from the Google Account security page.
- When to delete and recreate the local token file after changing scopes.

## Acceptance Criteria

- User docs clearly explain `draft_only` and `auto_send`.
- Config docs explain the relationship between Gmail scopes and review mode.
- Doctor command can eventually warn when configured scopes do not match intended behavior.
- Existing explicit `gmail.scopes` continues to work.

## Test Plan

- Validate config examples for both profiles.
- Exercise OAuth with draft-only scopes and verify draft creation path.
- Exercise send mode with send scopes.
- Verify missing/incompatible scopes produce actionable errors.

## Risks

Google scope names and verification rules can change. Keep docs tied to current Gmail API scope documentation and avoid overpromising least-privilege guarantees.
