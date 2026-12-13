CREATE TABLE zone_templates (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE,
  description TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL DEFAULT 'Native' CHECK (kind IN ('Native','Master','Slave')),
  default_ttl INTEGER NOT NULL DEFAULT 3600,
  nameservers TEXT NOT NULL DEFAULT '[]',
  records TEXT NOT NULL DEFAULT '[]',
  masters TEXT NOT NULL DEFAULT '[]',
  created_by TEXT,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
