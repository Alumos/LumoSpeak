-- name: ListSettings :many
SELECT key, value FROM settings;

-- name: UpsertSetting :exec
INSERT INTO settings (key, value) VALUES (?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value;

-- name: InsertSettingAudit :exec
INSERT INTO settings_audit (id, key, old_value, new_value, changed_by, changed_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListSettingAudit :many
SELECT a.id, a.key, a.old_value, a.new_value, a.changed_at, COALESCE(u.display_name, '') AS changed_by_name
FROM settings_audit a LEFT JOIN users u ON u.id = a.changed_by
ORDER BY a.changed_at DESC, a.id DESC LIMIT ?;

-- name: DeleteOldAudit :exec
DELETE FROM settings_audit WHERE changed_at < ?;

-- name: CountMessagesBefore :one
SELECT count(*) AS n, CAST(COALESCE(sum(length(CAST(body AS BLOB))), 0) AS INTEGER) AS bytes
FROM messages WHERE created_at < ?;

-- name: DeleteMessagesBefore :execrows
DELETE FROM messages WHERE created_at < ?;

-- name: CountSessionsIdleSince :one
SELECT count(*) FROM sessions WHERE last_seen_at < ? OR expires_at <= ?;

-- name: DeleteSessionsIdleSince :execrows
DELETE FROM sessions WHERE last_seen_at < ? OR expires_at <= ?;

-- name: DeleteDeadInvites :execrows
DELETE FROM invites
WHERE revoked_at IS NOT NULL OR expires_at <= ? OR (max_uses IS NOT NULL AND used_count >= max_uses);

-- name: StorageCounts :one
SELECT
  (SELECT count(*) FROM messages) AS messages,
  (SELECT CAST(COALESCE(sum(length(CAST(body AS BLOB))), 0) AS INTEGER) FROM messages) AS message_bytes,
  (SELECT count(*) FROM sessions) AS sessions,
  (SELECT count(*) FROM guests) AS guests,
  (SELECT count(*) FROM join_codes) AS join_codes,
  (SELECT count(*) FROM invites) AS invites,
  (SELECT count(*) FROM users) AS users,
  (SELECT count(*) FROM sounds) AS sounds,
  (SELECT CAST(COALESCE(sum(bytes), 0) AS INTEGER) FROM sounds) AS sound_bytes,
  (SELECT count(*) FROM attachments) AS images,
  (SELECT CAST(COALESCE(sum(bytes), 0) AS INTEGER) FROM attachments) AS image_bytes;

-- name: ListUserSessions :many
SELECT id, ua, ip, created_at, last_seen_at FROM sessions
WHERE user_id = ? AND expires_at > ? ORDER BY last_seen_at DESC;

-- name: DeleteUserSession :execrows
DELETE FROM sessions WHERE id = ? AND user_id = ?;

-- name: DeleteOtherSessions :exec
DELETE FROM sessions WHERE user_id = ? AND id <> ?;

-- name: GetPasswordHash :one
SELECT pw_hash FROM users WHERE id = ?;

-- name: UpdatePassword :exec
UPDATE users SET pw_hash = ? WHERE id = ?;

-- name: UpdateDisplayName :exec
UPDATE users SET display_name = ? WHERE id = ?;

-- name: UpdateAvatar :exec
UPDATE users SET avatar_url = ? WHERE id = ?;
