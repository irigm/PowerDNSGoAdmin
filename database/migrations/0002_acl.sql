CREATE TABLE user_groups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE group_members (
  group_id INTEGER NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES users(id)       ON DELETE CASCADE,
  PRIMARY KEY (group_id, user_id)
);
CREATE INDEX idx_group_members_user ON group_members(user_id);

-- Права на зоны: ровно одна из ссылок (user_id / group_id) заполнена.
-- zone — FQDN с точкой либо '*' (все зоны). write подразумевает read.
CREATE TABLE zone_permissions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id  INTEGER REFERENCES users(id)      ON DELETE CASCADE,
  group_id INTEGER REFERENCES user_groups(id) ON DELETE CASCADE,
  zone TEXT NOT NULL COLLATE NOCASE,
  permission TEXT NOT NULL CHECK (permission IN ('read','write')),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  CHECK ((user_id IS NULL) <> (group_id IS NULL))
);
CREATE UNIQUE INDEX idx_zoneperm_user
  ON zone_permissions(user_id, zone, permission) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX idx_zoneperm_group
  ON zone_permissions(group_id, zone, permission) WHERE group_id IS NOT NULL;
