# Email Provider Expansion Technical Spec

## Purpose

Prepare `emailgpt` to support email providers beyond Gmail, especially Microsoft Outlook / Microsoft 365 mail through Microsoft Graph, without weakening the existing safety invariants:

- The database remains the source of truth.
- Provider message IDs must be deduplicated before work is queued.
- Replies must only go to trusted metadata-derived recipients.
- Provider-specific concepts must not leak into shared scanner/worker logic unless represented as explicit capabilities.

This document is a design specification only. It describes the changes needed; it does not require immediate implementation.

## Current State

The code already has useful seams:

- `internal/providers/email` defines provider-neutral `Message`, `OutboundMessage`, `SendResult`, and `HistorySync`.
- `internal/scanner.Scanner` consumes a `MailProvider` interface for list/get/label operations.
- `internal/scanner.HistoryProvider` is optional and supports incremental Gmail history sync.
- `internal/worker.MailerWorker` consumes a provider-like mailer interface for draft/send/label operations.
- SQLite tables already include `provider`, `mailbox`, and `provider_message_id` fields.

The current seams are still Gmail-shaped:

- `runtime.Supervisor` constructs only `gmailprovider.Client`.
- `Scanner.BuildQuery` builds Gmail search syntax directly.
- `MailProvider.ApplyLabel` and `MailerProvider.ApplyLabel` assume labels exist for all providers.
- `scanner_state.last_history_id` is named for Gmail, even though Outlook uses opaque delta links.
- `MailerWorker` currently creates `email_sends.provider` as `"gmail"`.
- CLI setup commands are Gmail-specific: `emailgpt auth`, `emailgpt gmail labels ensure`.
- Config has `gmail:` but no equivalent provider block for Outlook.

## Provider Differences

| Capability | Gmail API | Microsoft Graph Outlook mail | Design implication |
|---|---|---|---|
| User auth | Google OAuth installed-app flow using Gmail scopes such as `gmail.modify` and `gmail.send`. | Microsoft Entra OAuth. Local user flow should use delegated auth, usually authorization code with PKCE or device code. App-only exists but requires admin consent and broad tenant risk. | Auth must be provider-specific behind a common setup surface. |
| Read messages | `users.messages.list` then `users.messages.get`; raw MIME available. | `/me/mailFolders/{id}/messages`, `/me/messages/{id}`, and `$value` for MIME. JSON message fields are rich and often easier for metadata. | `GetMessage` should permit provider-specific fetch strategy, but return common `email.Message`. |
| Send mail | `users.messages.send` with raw MIME, or draft send. | `sendMail`, `message: reply`, `message: send`; supports JSON and MIME modes. | Common send API should not assume Gmail raw format. |
| Draft replies | `users.drafts.create` with raw MIME/thread metadata. | `messages/{id}/createReply`, update draft, then `message: send`, or create standalone draft. | Drafting should be represented as capability with provider-specific threading behavior. |
| Labels / markers | Gmail labels are first-class message tags and can be created through `users.labels.create`. | Outlook has categories and folders. Categories are defined in the user's master category list and assigned by display name to messages. | Rename shared concept to "marker"; implement Gmail labels and Outlook categories as marker backends. |
| Incremental sync | `users.history.list` from a numeric `historyId`; stale IDs typically return HTTP 404. | Message delta query is per mail folder and returns `@odata.nextLink` / `@odata.deltaLink` opaque URLs. | Store generic sync cursors per provider/mailbox/scope, not only `last_history_id`. |
| Push notifications | Gmail `users.watch` uses Google Cloud Pub/Sub and still requires history reconciliation. | Microsoft Graph subscriptions deliver webhooks for message/folder changes and still require fetch/delta reconciliation. | Push should be future optional nudge layer, not source of truth. |
| Search/filter | Gmail query language supports rich mailbox search and label exclusion. | Graph supports OData/filter/search patterns, but mail filtering/search semantics differ and are less Gmail-like. | Build a provider-neutral `SearchSpec`; always verify subject prefix locally. |
| Threading | Gmail `threadId` plus RFC headers. | Graph exposes `conversationId`, `conversationIndex`, `internetMessageId`, and supports reply actions. | Use RFC `Message-ID` for dedupe where available; provider-specific reply action should manage threading. |
| IDs | Gmail message IDs are stable within Gmail. | Graph `id` can change when moved unless `Prefer: IdType="ImmutableId"` is used. | Outlook adapter should request immutable IDs where possible. |

## Target Architecture

### Provider Registry

Introduce a provider factory layer so runtime code does not switch directly on Gmail:

```go
type ProviderFactory interface {
    Name() string
    NewMailbox(ctx context.Context, cfg app.Config) (MailboxProvider, error)
    NewOAuthManager(cfg app.Config) (OAuthManager, bool)
    Capabilities() ProviderCapabilities
}
```

`runtime.Supervisor` should ask a registry for `cfg.Scanner.Provider` and receive one provider instance that implements the relevant interfaces.

### Provider Capabilities

Replace implicit assumptions with explicit capability checks:

```go
type ProviderCapabilities struct {
    Search              bool
    IncrementalSync     bool
    MessageMarkers      bool
    DraftReplies        bool
    RawMIMEGet          bool
    RawMIMESend         bool
    ProviderReplyAction bool
    PushNotifications   bool
}
```

Capabilities decide which commands and scanner behaviors are available. Unsupported optional features should log once and continue, not fail a scan. Required features, such as message read and send/draft, should fail config validation if absent.

### Provider-Neutral Interfaces

Split the current broad assumptions:

```go
type MailboxReader interface {
    ListCandidateIDs(ctx context.Context, spec SearchSpec, limit int) ([]string, error)
    GetMessage(ctx context.Context, providerMessageID string) (email.Message, error)
}

type IncrementalReader interface {
    CurrentCursor(ctx context.Context, scope SyncScope) (string, error)
    ListChangedMessageIDs(ctx context.Context, scope SyncScope, cursor string, limit int) (email.HistorySync, error)
}

type MessageMarker interface {
    EnsureMarkers(ctx context.Context, markers []MarkerSpec) error
    ApplyMarker(ctx context.Context, providerMessageID string, marker MarkerSpec) error
}

type Mailer interface {
    Send(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error)
    Draft(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error)
}
```

`HistorySync` should be renamed later to `SyncResult`:

```go
type SyncResult struct {
    MessageIDs []string
    Cursor     string
}
```

### Search Specification

Replace Gmail query string construction with a provider-neutral spec:

```go
type SearchSpec struct {
    Mailbox        string
    Folder         string
    SubjectPrefix  string
    OnlyUnread     bool
    IncludeJunk    bool
    QueryExtra     string
    ExcludeMarkers []MarkerSpec
}
```

Gmail can translate this into Gmail search query syntax. Outlook can translate the folder/unread/date portions into Graph list/delta calls and treat the subject prefix as a local post-fetch verification if the exact server-side filter is not safe or portable.

### Message Markers

Replace config names such as `received_label` and `processed_label` with provider-neutral marker names while keeping backward-compatible Gmail aliases:

```yaml
scanner:
  provider: gmail
  markers:
    received: "emailgpt/received"
    ignored: "emailgpt/ignored"
    processed: "emailgpt/processed"
    error: "emailgpt/error"
```

Provider mappings:

- Gmail: markers are Gmail labels.
- Outlook: markers are Outlook categories, probably named `emailgpt received`, `emailgpt ignored`, etc. Slashes should be avoided because Outlook category display names are not hierarchical labels.
- IMAP: markers might be folders or flags, depending on server support.
- Providers with no marker capability should rely solely on DB dedupe and log that external mailbox marking is disabled.

## Configuration Changes

Keep current Gmail config working. Add a provider-specific structure:

```yaml
scanner:
  provider: gmail # gmail | outlook
  mailbox: "user@example.com"
  folder: "inbox"
  subject_prefix: "[emailgpt]"

providers:
  gmail:
    credentials_file: "~/.config/emailgpt/google_oauth_client.json"
    token_file: "~/.config/emailgpt/google_token.json"
    scopes:
      - "https://www.googleapis.com/auth/gmail.modify"
      - "https://www.googleapis.com/auth/gmail.send"

  outlook:
    tenant_id: "common" # common | organizations | consumers | tenant GUID
    client_id: ""
    token_file: "~/.config/emailgpt/outlook_token.json"
    auth_flow: "device_code" # device_code | auth_code_pkce
    scopes:
      - "offline_access"
      - "User.Read"
      - "Mail.ReadWrite"
      - "Mail.Send"
      - "MailboxSettings.ReadWrite" # only if categories are enabled/created
    folder: "inbox"
    marker_mode: "categories" # categories | none
```

OAuth notes:

- For local personal use, prefer delegated Microsoft Graph permissions. This matches the Gmail installed-app model.
- Avoid Graph application permissions for this local tool unless a tenant administrator explicitly wants app-only automation. Application `Mail.ReadWrite` / `Mail.Send` permissions are powerful because they can apply across mailboxes in a tenant.
- Outlook category creation requires mailbox settings permissions; if the user does not want that extra scope, `marker_mode: none` or manual category setup should be supported.

## Storage Changes

Existing tables are mostly provider-ready, but some fields need generalization:

### `scanner_state`

Current:

```sql
last_history_id TEXT
```

Target:

```sql
sync_scope TEXT NOT NULL DEFAULT 'default'
sync_cursor TEXT
sync_cursor_kind TEXT -- gmail_history_id | graph_delta_link | opaque
```

Rationale:

- Gmail stores a numeric history ID.
- Outlook stores an opaque delta link per folder/sync scope.
- Multiple Outlook folders require multiple state rows.

Migration strategy:

1. Add `sync_scope`, `sync_cursor`, and `sync_cursor_kind`.
2. Backfill `sync_cursor = last_history_id`, `sync_cursor_kind = 'gmail_history_id'`.
3. Keep `last_history_id` for one release for compatibility, then remove or ignore it.

### `email_sends`

Use `req.Provider` when creating send rows instead of hardcoding `"gmail"`.

### `email_requests`

Keep:

- `provider`
- `mailbox`
- `provider_message_id`
- `provider_thread_id`
- `rfc822_message_id`

For Outlook, use:

- `provider_message_id`: Graph message `id`, preferably immutable ID.
- `provider_thread_id`: Graph `conversationId`.
- `rfc822_message_id`: Graph `internetMessageId` or parsed RFC header from MIME.

## Outlook / Microsoft Graph Adapter Design

### Package

Add:

```text
internal/providers/outlook/
  client.go
  oauth.go
  scanner.go
  sender.go
  drafter.go
  categories.go
  mime.go
```

Recommended libraries:

- `github.com/microsoftgraph/msgraph-sdk-go`
- `github.com/microsoft/kiota-authentication-azure-go`
- Azure identity / MSAL-compatible token handling where practical

The Graph SDK is useful, but raw REST may be simpler for delta links because delta and next links are opaque URLs and must be replayed exactly.

### Auth

Initial implementation should support delegated auth for a single signed-in user:

- Device code flow is simplest for WSL/headless CLI.
- Authorization code with PKCE is closer to Gmail's browser flow.
- Store refresh/token cache in `~/.config/emailgpt/outlook_token.json` or the SDK's token cache format.

Scopes:

- `offline_access`
- `User.Read`
- `Mail.ReadWrite`
- `Mail.Send`
- `MailboxSettings.ReadWrite` only if creating/managing categories

### Bootstrap Scan

Recommended first version:

1. Resolve well-known folder `inbox`.
2. List recent messages with a bounded page size.
3. Select fields needed for local checks:
   - `id`
   - `conversationId`
   - `internetMessageId`
   - `internetMessageHeaders`
   - `subject`
   - `from`
   - `replyTo`
   - `toRecipients`
   - `receivedDateTime`
   - `bodyPreview`
   - `body`
   - `categories`
   - `isRead`
4. Verify the configured subject prefix locally.
5. Optionally fetch MIME with `$value` if JSON body/header data is insufficient or enmime normalization is preferred.

Do not depend on Graph search being semantically identical to Gmail search. Server-side filters are an optimization only.

### Incremental Sync

Use message delta query per folder:

```text
GET /me/mailFolders/{id}/messages/delta
```

Store the returned `@odata.deltaLink` as the sync cursor. While receiving `@odata.nextLink`, continue paging. On subsequent scans, call the saved delta link directly.

Important differences from Gmail:

- Gmail history is mailbox-level and numeric.
- Graph message delta is folder-scoped and returns opaque URLs.
- Delta can return updated/deleted records, not just new mail. The scanner should only fetch/process records representing new candidate messages, and ignore tombstones/deletes except for advancing the cursor.

### Categories as Markers

If `marker_mode: categories`:

1. Ensure configured category names exist in `/me/outlook/masterCategories`.
2. Apply category to a message by PATCHing its `categories` collection.
3. Preserve any existing categories when adding an `emailgpt` marker.

If category creation is disabled or permission is missing:

- Continue without provider-side markers.
- Rely on DB dedupe.
- Warn once at startup or first marker attempt.

### Draft and Send

Preferred Outlook implementation:

- Draft mode:
  1. Call `messages/{id}/createReply`.
  2. Update the draft body/headers/recipients as needed.
  3. Leave the draft unsent.
- Send mode:
  - Either call `message: reply` directly, or create a reply draft, update it, then call `message: send`.

The create-draft-then-send path is more consistent with existing idempotency and ambiguous send handling because it creates a local send row before provider send.

Keep the current invariant: never send to addresses from body/model output. Use Graph metadata `replyTo` or `from` only, according to `reply_address_policy`.

## Refactoring Plan

### Milestone A: Provider-neutral refactor, no behavior change

- Add provider registry.
- Move Gmail construction behind a Gmail factory.
- Rename scanner label concepts internally to marker concepts.
- Keep config backward-compatible.
- Remove hardcoded `"gmail"` from send creation.
- Rename `HistorySync` to `SyncResult` or alias it.
- Add capability checks.

### Milestone B: Generic sync cursor

- Add `sync_scope`, `sync_cursor`, `sync_cursor_kind`.
- Migrate existing Gmail `last_history_id`.
- Change scanner to use generic cursor names while Gmail continues to work.

### Milestone C: Outlook read-only ingestion

- Add Outlook OAuth device-code or PKCE auth command.
- Implement bounded bootstrap scan from Outlook Inbox.
- Normalize Graph messages into `email.Message`.
- Persist accepted/ignored requests without sending.
- Tests with fake Graph responses.

### Milestone D: Outlook categories and delta sync

- Implement category marker manager.
- Implement per-folder delta query and cursor persistence.
- Add expired/invalid cursor fallback to bounded bootstrap.

### Milestone E: Outlook draft/send

- Implement draft reply.
- Implement send reply.
- Preserve local idempotency and ambiguous send handling.
- Add integration tests using mock HTTP server.

### Milestone F: CLI and docs

- Add `emailgpt outlook auth`.
- Add `emailgpt provider doctor`.
- Replace `gmail labels ensure` with `provider markers ensure`, keeping Gmail command as alias.
- Update user guide and config examples.

## Tests Required

Provider-neutral:

- Scanner works with a provider that has no marker capability.
- Scanner uses provider name from config everywhere.
- Marker failures are warnings when optional.
- Sync cursor is not advanced if message fetch fails.
- Sync cursor supports opaque URLs.

Gmail regression:

- Existing Gmail labels and history tests still pass.
- Backward-compatible config maps old label fields to markers.

Outlook:

- OAuth config validation.
- Graph JSON message normalization.
- MIME `$value` fallback parsing.
- Category ensure/apply preserving existing categories.
- Delta initial/next/delta link flow.
- Delta tombstone handling.
- Draft reply creation.
- Send reply path and ambiguous send handling.

## Risks and Decisions

### Do not force labels onto all providers

Provider-side marking is operationally useful but optional. The DB dedupe path is mandatory. Providers without labels/categories must remain supported.

### Do not make Graph application permissions the default

Application `Mail.ReadWrite` and `Mail.Send` are tenant-wide style permissions and usually require admin consent. They are useful for enterprise deployment but too broad for the local single-user default.

### Do not rely on provider search semantics for safety

Gmail search, Graph search, and IMAP search do not have identical syntax or guarantees. Always fetch enough metadata and verify the subject prefix locally.

### Treat provider IDs carefully

For Outlook, request immutable IDs where possible because default message IDs can change when items move. Continue to dedupe by RFC 822 `Message-ID` where available.

### Push notifications are not a replacement for the DB/outbox

Gmail Pub/Sub and Graph webhooks should only nudge a scan. The scanner must still reconcile with history/delta and persist DB rows before workers act.

## References

- Gmail scopes: https://developers.google.com/workspace/gmail/api/auth/scopes
- Gmail labels create: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.labels/create
- Gmail history list: https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.history/list
- Gmail sending guide: https://developers.google.com/workspace/gmail/api/guides/sending
- Gmail draft guide: https://developers.google.com/workspace/gmail/api/guides/drafts
- Gmail push notifications: https://developers.google.com/workspace/gmail/api/guides/push
- Gmail quotas: https://developers.google.com/workspace/gmail/api/reference/quota
- Microsoft Graph auth concepts: https://learn.microsoft.com/en-us/graph/auth/auth-concepts
- Microsoft identity authorization code flow: https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow
- Microsoft Graph permissions overview: https://learn.microsoft.com/en-us/graph/permissions-overview
- Microsoft Graph permissions reference: https://learn.microsoft.com/en-us/graph/permissions-reference
- Microsoft Graph Go tutorial: https://learn.microsoft.com/en-us/graph/tutorials/go
- Microsoft Graph Go SDK: https://github.com/microsoftgraph/msgraph-sdk-go
- Microsoft Graph message resource: https://learn.microsoft.com/en-us/graph/api/resources/message
- Microsoft Graph get message / MIME `$value`: https://learn.microsoft.com/en-us/graph/api/message-get
- Microsoft Graph message delta: https://learn.microsoft.com/en-us/graph/api/message-delta
- Microsoft Graph delta overview: https://learn.microsoft.com/en-us/graph/delta-query-overview
- Microsoft Graph sendMail: https://learn.microsoft.com/en-us/graph/api/user-sendmail
- Microsoft Graph createReply: https://learn.microsoft.com/en-us/graph/api/message-createreply
- Microsoft Graph message send draft: https://learn.microsoft.com/en-us/graph/api/message-send
- Microsoft Graph Outlook categories: https://learn.microsoft.com/en-us/graph/api/resources/outlookcategory
- Microsoft Graph create category: https://learn.microsoft.com/en-us/graph/api/outlookuser-post-mastercategories
- Microsoft Graph change notifications: https://learn.microsoft.com/en-us/graph/change-notifications-overview
- Microsoft Graph webhook delivery: https://learn.microsoft.com/en-us/graph/change-notifications-delivery-webhooks
- Microsoft Graph throttling: https://learn.microsoft.com/en-us/graph/throttling
