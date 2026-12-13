CREATE TABLE dyndns_tokens (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  label         TEXT NOT NULL DEFAULT '',
  token_hash    TEXT NOT NULL UNIQUE,
  zone          TEXT NOT NULL COLLATE NOCASE,
  record_name   TEXT COLLATE NOCASE,
  allowed_types TEXT NOT NULL DEFAULT 'A,AAAA',
  allow_offline INTEGER NOT NULL DEFAULT 1,
  update_ptr    INTEGER NOT NULL DEFAULT 1,
  last_ip       TEXT,
  last_used_at  TEXT,
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_dyndns_user ON dyndns_tokens(user_id);
