# v0.2.0 Feature Specifications

This directory translates the evaluation in `.test/evaluations/chatgpt-04072026.txt` into implementation-ready technical specifications for the next hardening release.

The evaluation describes the current project as a solid local-first v0.1 architecture and recommends targeted improvements rather than a rewrite. The specs here focus on security, release confidence, retry safety, provider durability, and higher-level test coverage.

## Feature List

| Spec | Feature | Theme |
|---|---|---|
| [001](001-blocking-ci-security.md) | Blocking CI security checks | Release safety |
| [002](002-oauth-scope-profiles.md) | Gmail OAuth scope profiles | User trust and least privilege |
| [003](003-llm-output-validation.md) | Stronger LLM output validation | Prompt-injection hardening |
| [004](004-gmail-send-reconciliation.md) | Gmail ambiguous send reconciliation | Duplicate-send prevention |
| [005](005-unknown-outbox-event-dead-letter.md) | Unknown outbox events become dead-letter | Durable event safety |
| [006](006-contract-integration-tests.md) | Contract and integration test coverage | Regression protection |
| [007](007-response-subject-normalization.md) | Response subject normalization cleanup | Small correctness cleanup |

## Release Goal

v0.2.0 should preserve the current local-first design while tightening the boundaries that matter most before broader use:

- CI should fail on high-confidence security and vulnerability failures.
- Gmail OAuth permissions should be documented as explicit feature/risk trade-offs.
- LLM output should be treated as untrusted text after generation, not merely guided by prompts.
- Ambiguous Gmail sends should be reconcilable before retry.
- Durable outbox behavior should fail closed on unknown event types.
- End-to-end behavior should be protected by integration tests using fake providers.

## Non-Goals

- No SaaS or multi-user architecture.
- No replacement of SQLite with an external queue or database.
- No broad provider rewrite.
- No attachment-processing feature.
- No web UI.
