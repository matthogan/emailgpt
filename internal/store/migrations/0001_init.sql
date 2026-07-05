CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS email_requests (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    mailbox TEXT NOT NULL,
    provider_message_id TEXT NOT NULL,
    provider_thread_id TEXT,
    rfc822_message_id TEXT,
    from_addr TEXT NOT NULL,
    from_name TEXT,
    reply_to_addr TEXT,
    to_addr TEXT,
    subject TEXT NOT NULL,
    subject_prefix TEXT NOT NULL,
    normalized_body TEXT NOT NULL,
    raw_snippet TEXT,
    raw_payload_json TEXT,
    received_at TEXT,
    detected_at TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN (
        'stored','llm_pending','llm_running','llm_done','llm_failed',
        'send_pending','sending','send_ambiguous','send_failed',
        'sent','drafted','dead_letter','ignored'
    )),
    retry_count INTEGER NOT NULL DEFAULT 0,
    last_error TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(provider, mailbox, provider_message_id)
);

CREATE INDEX IF NOT EXISTS idx_email_requests_status ON email_requests(status);
CREATE INDEX IF NOT EXISTS idx_email_requests_rfc822_message_id ON email_requests(rfc822_message_id);
CREATE INDEX IF NOT EXISTS idx_email_requests_received_at ON email_requests(received_at);

CREATE TABLE IF NOT EXISTS llm_responses (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES email_requests(id),
    provider TEXT NOT NULL,
    api_surface TEXT NOT NULL,
    base_url TEXT NOT NULL,
    model TEXT NOT NULL,
    prompt_version TEXT NOT NULL,
    prompt_hash TEXT,
    rendered_prompt TEXT,
    request_json TEXT,
    response_text TEXT NOT NULL,
    response_json TEXT,
    provider_request_id TEXT,
    input_tokens INTEGER,
    output_tokens INTEGER,
    finish_reason TEXT,
    latency_ms INTEGER,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_llm_responses_request_id ON llm_responses(request_id);
CREATE INDEX IF NOT EXISTS idx_llm_responses_provider_request_id ON llm_responses(provider_request_id);

CREATE TABLE IF NOT EXISTS email_sends (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES email_requests(id),
    response_id TEXT NOT NULL REFERENCES llm_responses(id),
    provider TEXT NOT NULL,
    mode TEXT NOT NULL CHECK(mode IN ('send','draft')),
    provider_message_id TEXT,
    provider_draft_id TEXT,
    provider_thread_id TEXT,
    to_addr TEXT NOT NULL,
    subject TEXT NOT NULL,
    body_text TEXT NOT NULL,
    raw_message TEXT,
    idempotency_key TEXT NOT NULL,
    sent_at TEXT,
    drafted_at TEXT,
    status TEXT NOT NULL CHECK(status IN ('pending','sending','sent','drafted','ambiguous','failed')),
    error TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(provider, request_id, mode)
);

CREATE INDEX IF NOT EXISTS idx_email_sends_request_id ON email_sends(request_id);
CREATE INDEX IF NOT EXISTS idx_email_sends_idempotency_key ON email_sends(idempotency_key);

CREATE TABLE IF NOT EXISTS outbox_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    event_type TEXT NOT NULL,
    aggregate_type TEXT NOT NULL,
    aggregate_id TEXT NOT NULL,
    payload_json TEXT,
    status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','leased','done','failed','dead_letter')),
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at TEXT NOT NULL,
    locked_until TEXT,
    lease_owner TEXT,
    last_error TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_outbox_events_pending
    ON outbox_events(status, available_at, locked_until);

CREATE INDEX IF NOT EXISTS idx_outbox_events_aggregate
    ON outbox_events(aggregate_type, aggregate_id);

CREATE TABLE IF NOT EXISTS scanner_state (
    provider TEXT NOT NULL,
    mailbox TEXT NOT NULL,
    last_successful_scan_at TEXT,
    last_history_id TEXT,
    last_error TEXT,
    updated_at TEXT NOT NULL,
    PRIMARY KEY(provider, mailbox)
);

CREATE TABLE IF NOT EXISTS audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    action TEXT NOT NULL,
    actor TEXT NOT NULL DEFAULT 'system',
    detail_json TEXT,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_log_entity ON audit_log(entity_type, entity_id);

