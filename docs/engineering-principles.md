# Engineering Principles

This document explains how `emailgpt` applies DRY, KISS, YAGNI, SOLID, and Separation of Concerns. It is also a maintenance guide for future changes.

## DRY

DRY means shared behavior should have one clear home, but similar code should not be abstracted prematurely.

Current applications:

- Configuration defaults, path expansion, and validation live in `internal/app/config.go`. Commands load the same config shape instead of redefining config rules.
- SQLite setup, migrations, transactions, and utility behavior live in `internal/store`. Higher-level packages do not open raw SQLite connections directly.
- `store.WithTx` centralizes transaction commit/rollback behavior.
- Outbox lease claiming and retry state live in `internal/store/outbox.go`, so workers do not duplicate SQL leasing logic.
- Prompt rendering and prompt hashing live in `internal/safety/prompt.go`, so LLM workers do not hand-build prompts.
- Gmail MIME reply construction lives in `internal/providers/gmail/mime.go`, so send and draft paths share threading headers and raw-message encoding.
- Retry delay calculation lives in `internal/worker/retry.go`.

Maintenance rule:

- If duplicate code would enforce a system invariant, move it to the package that owns that invariant.
- If duplicate code is only two simple call sites with different reasons to change, leave it explicit.

## KISS

KISS means the MVP should use direct, understandable components before adding generalized infrastructure.

Current applications:

- SQLite uses a single open connection in `store.Open`, which is simple and appropriate for a local personal-service workload.
- Migrations use embedded SQL files and a small in-repo runner instead of a migration framework.
- Runtime coordination uses a durable SQLite outbox plus small Go channels as nudges. The database remains the source of truth.
- Provider adapters are plain Go interfaces and structs, not plugin systems.
- The CLI uses direct command functions under `internal/cli`, with one file per command group.
- The scanner polls Gmail instead of adding Gmail watch/PubSub infrastructure.

Maintenance rule:

- Prefer a direct implementation until there are real second or third use cases.
- Add infrastructure only when it removes operational risk or repeated complexity.

## YAGNI

YAGNI means the code should not carry features that are only hypothetical.

Current applications:

- There is no web UI, SaaS tenant model, arbitrary tool execution, or attachment processing.
- Gmail is the only implemented email provider, while provider-facing interfaces leave room for IMAP/Microsoft Graph later.
- LLM support covers the two required surfaces: OpenAI Responses and Chat Completions-compatible APIs.
- Rate limiting is enforced with simple SQLite counters over accepted requests instead of introducing a separate limiter service.
- The mailer supports the required `draft` and `send` modes only.
- Raw payload and rendered prompt storage are opt-in through config instead of always collecting extra data.

Maintenance rule:

- Do not add future-provider abstractions unless a concrete provider implementation is being added in the same change.
- Prefer documenting a future extension point over building unused framework code.

## SOLID

SOLID is applied pragmatically through package-level ownership and small interfaces.

Single Responsibility:

- `internal/app` owns config, logging, health, and metrics primitives.
- `internal/runtime` owns process orchestration and lifecycle.
- `internal/store` owns persistence and durable state transitions.
- `internal/scanner` owns mailbox scanning flow and message normalization.
- `internal/safety` owns sender policy, prompt construction, address handling, and output checks.
- `internal/providers/gmail` owns Gmail API, OAuth, labels, MIME, drafts, and sends.
- `internal/providers/llm` owns LLM API adapters.
- `internal/reconcile` owns ambiguous send/draft reconciliation workflow using provider evidence and store state transitions.
- `internal/worker` owns outbox dispatch and background job execution.

Open/Closed:

- `scanner.MailProvider` lets scanning logic stay closed while allowing another email provider to be introduced.
- `worker.MailerProvider` lets the mailer worker use drafts/sends without knowing Gmail-specific API calls.
- `llm.Client` lets workers call Responses, Chat Completions, or tests through the same generation contract.

Liskov Substitution:

- The mock LLM client in `internal/providers/llm/mock.go` satisfies the same interface as real LLM clients.
- Worker tests use fake mailer providers through the same provider contract used by Gmail.

Interface Segregation:

- Scanner code depends only on list/get/label methods.
- Mailer code depends only on send/draft/label methods.
- LLM worker code depends only on `Generate`.

Dependency Inversion:

- High-level scanner and worker flows depend on provider interfaces, not concrete Gmail or HTTP details.
- Concrete clients are assembled at the runtime boundary in `internal/runtime/supervisor.go`.

Maintenance rule:

- Define interfaces where the consumer needs them, not where the implementation lives.
- Keep interfaces narrow enough that tests and future providers can implement them without unrelated methods.

## Separation of Concerns

The main boundary is: commands load config, runtime wires components, packages own domain behavior, and store persists state.

Important boundaries:

- CLI commands should parse flags, load config, call application services, and print results. They should not embed Gmail, LLM, or SQL business logic.
- Runtime should assemble dependencies and supervise goroutines. It should not contain message parsing, prompt policy, or SQL details.
- Store should persist state and enforce durable transitions. It should not call Gmail or LLM APIs.
- Providers should translate external APIs into internal types. They should not decide whether a sender is allowed or whether a response is safe.
- Safety should own trust boundaries. It should not perform I/O.
- Workers should coordinate durable jobs. They should not hand-roll provider-specific protocol details.

Examples:

- The scanner fetches Gmail candidates through `MailProvider`, verifies local subject prefix and sender policy, then persists the request and outbox event together.
- The LLM worker renders prompts through `safety`, calls an `llm.Client`, stores the response, and queues the mailer event.
- The mailer worker derives recipients from trusted request metadata and config, while Gmail-specific MIME/threading details stay in the Gmail provider.

## Current Pressure Points

These are acceptable in the current MVP, but should be watched:

- `internal/runtime/supervisor.go` has some duplicated setup between `Run` and `ScanOnce`. If more entry points are added, extract a shared dependency builder.
- CLI commands are intentionally direct. If command behavior grows, move application workflows into small service types instead of expanding command functions.
- `internal/store` currently contains both SQL persistence and several state-transition helpers. If transition complexity grows, introduce focused workflow services while keeping SQL in store.
- Rate-limit enforcement currently lives in the scanner and store because accepted request counts are persisted in SQLite. If rate logic grows beyond count checks, move it behind a focused service rather than expanding scanner flow.

## Change Checklist

Before merging a new feature, check:

- Does the change preserve SQLite as the source of truth?
- Is the package that owns the invariant the package enforcing it?
- Is any new interface driven by a consumer need?
- Is any abstraction backed by at least two real call sites or a clear safety boundary?
- Does the CLI remain thin?
- Do provider packages avoid application policy decisions?
- Are untrusted email content and model output still isolated in `safety` and worker flow?
