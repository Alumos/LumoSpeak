-- +goose Up
ALTER TABLE channels ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE channels ADD COLUMN expires_at INTEGER; -- NULL = permanent
CREATE INDEX channels_expires ON channels(expires_at) WHERE expires_at IS NOT NULL;

-- +goose Down
DROP INDEX channels_expires;
ALTER TABLE channels DROP COLUMN expires_at;
ALTER TABLE channels DROP COLUMN created_by;
