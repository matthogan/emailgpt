ALTER TABLE email_sends ADD COLUMN outbound_message_id TEXT;
ALTER TABLE email_sends ADD COLUMN emailgpt_request_header TEXT;
ALTER TABLE email_sends ADD COLUMN emailgpt_send_header TEXT;
ALTER TABLE email_sends ADD COLUMN reconciled_at TEXT;
ALTER TABLE email_sends ADD COLUMN reconciliation_status TEXT;

CREATE INDEX IF NOT EXISTS idx_email_sends_outbound_message_id ON email_sends(outbound_message_id);
CREATE INDEX IF NOT EXISTS idx_email_sends_reconciliation_status ON email_sends(reconciliation_status);
