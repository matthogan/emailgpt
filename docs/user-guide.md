# User Guide

This guide explains how to set up and run `emailgpt` as a local Gmail-to-LLM email assistant.

## What emailgpt Does

`emailgpt` watches a Gmail mailbox for messages whose subject starts with a configured prefix, such as `[emailgpt]`. For matching messages, it stores the request in SQLite, asks an OpenAI-compatible LLM to write a response, and either creates a Gmail draft or sends the reply.

The safe default is draft review mode. Use draft mode until you have verified Gmail threading, duplicate detection, and response quality.

## Requirements

- Go installed locally.
- A Gmail account.
- A Google Cloud project with Gmail API enabled.
- A Desktop OAuth client JSON file.
- An OpenAI-compatible API key.
- A local config file.

For Gmail OAuth setup, see [Gmail OAuth Files](gmail-oauth.md).

## Build

From the repository root:

```bash
make build
```

This creates:

```text
bin/emailgpt
```

You can either run `bin/emailgpt` directly or copy it somewhere on your `PATH`.

## Create Config

Start from the example config:

```bash
mkdir -p ~/.config/emailgpt
cp configs/config.example.yaml ~/.config/emailgpt/config.yaml
chmod 600 ~/.config/emailgpt/config.yaml
```

Edit:

```text
~/.config/emailgpt/config.yaml
```

Important fields:

```yaml
scanner:
  mailbox: "your-address@gmail.com"
  subject_prefix: "[emailgpt]"

gmail:
  credentials_file: "~/.config/emailgpt/google_oauth_client.json"
  token_file: "~/.config/emailgpt/google_token.json"
  scope_profile: "draft_only"

llm:
  api_key_env: "OPENAI_API_KEY"
  model: "gpt-5.5"

safety:
  review_mode: "draft"
```

For early testing, keep:

```yaml
safety:
  review_mode: "draft"
```

Switch to `send` only after you have tested duplicates, threading, and output quality. When you switch to send mode, also set:

```yaml
gmail:
  scope_profile: "auto_send"

safety:
  review_mode: "send"
```

After changing Gmail scope profile or explicit scopes, delete or replace the configured token file and rerun `emailgpt auth`.

## Set API Key

Set the environment variable named by `llm.api_key_env`:

```bash
export OPENAI_API_KEY="..."
```

If you run `emailgpt` under systemd or another service manager, provide this variable through that service environment instead of typing it into a shell.

## Validate Config and Database

Run:

```bash
bin/emailgpt config validate
bin/emailgpt db migrate
bin/emailgpt db status
```

Expected result:

- `config validate` prints `config ok`.
- `db migrate` creates or updates the SQLite database.
- `db status` shows the DB path, schema version, and outbox counts.

## Gmail Authorization

Install your downloaded Desktop OAuth client JSON at:

```text
~/.config/emailgpt/google_oauth_client.json
```

Then run:

```bash
bin/emailgpt auth
```

The command prints a Google authorization URL and an expected OAuth state value. Open it in a browser, approve access, then paste the full returned localhost URL into the terminal when possible.

If the browser redirects to `http://localhost/...`, that is expected. Paste the full URL so `emailgpt` can validate the OAuth `state` parameter and extract the `code=` value. If the browser shows only a bare authorization code, paste that code instead.

On success, `emailgpt` writes:

```text
~/.config/emailgpt/google_token.json
```

Keep both JSON files private.

## Gmail Labels

Create or verify the configured Gmail labels:

```bash
bin/emailgpt gmail labels ensure
```

The default labels are:

```text
emailgpt/received
emailgpt/ignored
emailgpt/processed
emailgpt/error
```

## Register Allowed Senders

By default, an empty `safety.allowed_senders` list means any sender with the matching subject prefix can create a request. To restrict `emailgpt` to known senders, register one or more sender addresses:

```bash
bin/emailgpt sender register person@example.com
```

After the first sender is registered, only addresses in `safety.allowed_senders` are accepted and responded to. Everyone else is ignored by sender policy.

List registered senders:

```bash
bin/emailgpt sender list
```

Remove a sender:

```bash
bin/emailgpt sender unregister person@example.com
```

The command edits the configured YAML file and stores normalized lowercase email addresses under:

```yaml
safety:
  allowed_senders:
    - person@example.com
```

## Rate Limits

`emailgpt` enforces request limits before sending accepted messages to the LLM. Rate-limited messages are stored as ignored requests and are not responded to.

Default limits:

```yaml
rate_limits:
  total_requests_per_hour: 60
  per_sender_requests_per_month: 100
  per_sender_requests_per_hour: 10
```

Meanings:

- `total_requests_per_hour`: maximum accepted requests across all senders in a rolling hour.
- `per_sender_requests_per_month`: maximum accepted requests from one sender in a rolling month.
- `per_sender_requests_per_hour`: maximum accepted requests from one sender in a rolling hour.

Set a limit to `0` to disable that specific limit.

Print current usage:

```bash
bin/emailgpt rate
```

This includes registered allowed senders even if they have not sent any accepted requests yet.

Show one sender:

```bash
bin/emailgpt rate --sender person@example.com
```

## Doctor Check

Run:

```bash
bin/emailgpt doctor
```

This checks config, database migration, Gmail token/profile access when available, and LLM API key presence.

`doctor --llm` currently verifies API-key presence but does not make a live LLM request.

## First Test Run

Send yourself an email with a matching subject:

```text
[emailgpt] Write a short test response
```

Then run:

```bash
bin/emailgpt scan --once
```

In draft mode, check Gmail Drafts for the generated response. Inspect:

- Recipient is only the original sender or allowed reply-to address.
- Subject and thread look correct.
- Body is acceptable and does not include email headers, third-party recipient instructions, prompt-control text, or the configured subject prefix token.
- No duplicate draft appears when you run the scan again.

## Run Continuously

After the first test works:

```bash
bin/emailgpt run
```

The process scans on `scanner.poll_interval`, dispatches queued jobs from SQLite, and exposes health endpoints if configured.

Startup and scan progress are logged to stderr. On `Ctrl-C`, `emailgpt` logs a normal shutdown instead of printing `context canceled`.

Default health endpoints:

```text
http://127.0.0.1:9876/healthz
http://127.0.0.1:9876/readyz
http://127.0.0.1:9876/metrics
```

## How Scanning Scales

The first scan for a mailbox runs a bounded Gmail search using `scanner.query_extra`, `scanner.subject_prefix`, label exclusions, and `scanner.max_messages_per_scan`. It also stores Gmail's current `historyId` in SQLite.

Later scans use Gmail history from that stored checkpoint. In the normal steady state, `emailgpt` asks Gmail for message IDs added since the previous checkpoint and only fetches those changed messages. The usual local checks still run after fetch: provider-message dedupe, RFC822 `Message-ID` dedupe, subject-prefix verification, sender policy, and rate limits.

If Gmail says the stored history checkpoint is too old, `emailgpt` falls back to the bounded search and stores a fresh checkpoint. To reduce bootstrap work in a very large mailbox, keep `scanner.query_extra` narrow, for example `in:inbox newer_than:30d`, and keep the default labels enabled.

## Inspect Queue and Requests

List durable outbox events:

```bash
bin/emailgpt queue list
```

Show dead-lettered requests and outbox events:

```bash
bin/emailgpt queue dead-letter list
```

Reconcile ambiguous sends or drafts without sending again:

```bash
bin/emailgpt request reconcile <request-id>
bin/emailgpt queue reconcile-ambiguous
```

Retry a request:

```bash
bin/emailgpt queue retry <request-id>
```

`queue retry`, `request replay-llm`, and `request resend` refuse requests in `send_ambiguous`. Reconcile ambiguous sends or drafts before retrying so the app does not create a duplicate reply.

Show a stored request:

```bash
bin/emailgpt request show <request-id>
```

`request show` prints request metadata, normalized inbound body text, and the last request error. It does not print raw Gmail payloads.

## Backups and Cleanup

Create a database backup:

```bash
bin/emailgpt db backup ~/emailgpt-backup.db
```

Apply retention cleanup:

```bash
bin/emailgpt db cleanup --older-than 365d
```

Run `VACUUM` only when the service is stopped or during a maintenance window:

```bash
bin/emailgpt db cleanup --older-than 365d --vacuum
```

## Sending Automatically

Before changing to automatic send mode:

1. Test with `safety.review_mode: "draft"`.
2. Register allowed senders with `bin/emailgpt sender register <email>` if the mailbox may receive mail from untrusted senders.
3. Re-run the same source message and confirm no duplicate draft/send is created.
4. Confirm Gmail threading headers look correct.
5. Confirm the response does not include email headers or third-party recipient instructions.

If a send or draft becomes ambiguous, run `bin/emailgpt request reconcile <request-id>` before considering any manual retry. Reconciliation searches Gmail for the persisted outbound `Message-ID` and `X-EmailGPT-*` identifiers, then marks local state `sent` or `drafted` when evidence is found. If no evidence is found, the request remains `send_ambiguous`.

Then change:

```yaml
safety:
  review_mode: "send"
```

Restart `emailgpt`.

## Troubleshooting

`unknown command "auth"`:

- Rebuild with `make build`.
- Use `bin/emailgpt auth` or `bin/emailgpt gmail auth`.

OAuth browser redirects to `localhost`:

- This is expected for a Desktop OAuth client.
- Paste the full redirect URL into the terminal when possible so `emailgpt` can validate the OAuth `state` value.
- If only a bare code is shown, paste the `code=` value into the terminal.
- If it fails, rerun `bin/emailgpt auth`; codes are short-lived and single-use.

`gmail: token not found`:

- Run `bin/emailgpt auth`.
- Confirm `gmail.token_file` points to the file you created.

`missing OPENAI_API_KEY`:

- Export the environment variable named by `llm.api_key_env`.
- If running as a service, set it in the service environment.

No messages are detected:

- Confirm the subject starts with `scanner.subject_prefix`.
- Confirm `scanner.mailbox` matches the Gmail account.
- Confirm the message is in a location covered by `scanner.query_extra`, such as `in:inbox`.
- Gmail search/history is only a candidate filter; the app also verifies the prefix locally.

Drafts are not created:

- Run `bin/emailgpt queue list`.
- Run `bin/emailgpt request show <request-id>` for failed requests.
- Confirm the LLM API key is present.
- Confirm `safety.review_mode` is `draft`.

An accepted request fails during LLM processing:

- `emailgpt` queues a generic light error reply to the sender.
- In draft mode, check Gmail Drafts for that error reply.
- Sender-policy rejections, self-sent messages, and rate-limited messages are ignored and do not receive error replies.

Duplicate behavior:

- The database enforces uniqueness for each Gmail provider message ID.
- The database also checks RFC822 `Message-ID` where available.
- Gmail history checkpoints are persisted in `scanner_state` so normal scans do not repeatedly search the growing inbox.
- Ignored sender-policy and rate-limit decisions are persisted so the same message is not repeatedly logged on later scans.
- If you delete the SQLite database, `emailgpt` loses local dedupe history.

## Operational Safety

- Do not commit config files containing secrets.
- Do not commit `google_oauth_client.json` or `google_token.json`.
- Keep raw payload storage disabled unless debugging MIME issues.
- Keep rendered prompt storage disabled unless needed.
- Keep metrics bound to `127.0.0.1`.
- Treat inbound email body text as untrusted input.
- Never rely on model output for recipients; recipients are chosen from trusted email metadata and config only.
