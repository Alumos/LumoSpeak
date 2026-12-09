-- +goose Up
CREATE TABLE settings_audit (
    id         TEXT PRIMARY KEY,
    key        TEXT NOT NULL,
    old_value  TEXT NOT NULL,
    new_value  TEXT NOT NULL,
    changed_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    changed_at INTEGER NOT NULL
);
CREATE INDEX settings_audit_time ON settings_audit(changed_at);
CREATE INDEX sessions_last_seen ON sessions(last_seen_at);

-- +goose Down
DROP INDEX sessions_last_seen;
DROP TABLE settings_audit;
