ALTER TABLE tickets ADD COLUMN archived_at DATETIME;

CREATE INDEX IF NOT EXISTS idx_tickets_archived_at ON tickets(archived_at);
