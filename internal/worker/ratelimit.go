package worker

// Rate limiting is intentionally centralized behind workers but is not enforced
// yet; the durable outbox and configured max input/output limits are the MVP controls.
