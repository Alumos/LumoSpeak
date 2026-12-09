-- name: CreateJoinCode :exec
INSERT INTO join_codes (code, pw_hash, target_kind, channel_id, room_name, title, created_by,
                        max_guests, guest_perms, expires_at, last_active_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetActiveJoinCode :one
SELECT * FROM join_codes
WHERE code = ? AND revoked_at IS NULL AND expires_at > ?;

-- name: GetJoinCode :one
SELECT * FROM join_codes WHERE code = ?;

-- name: ListChannelJoinCodes :many
SELECT * FROM join_codes
WHERE channel_id = ? AND revoked_at IS NULL AND expires_at > ?
ORDER BY created_at DESC;

-- name: RevokeJoinCode :execrows
UPDATE join_codes SET revoked_at = ? WHERE code = ? AND revoked_at IS NULL;

-- name: ListActiveTempRooms :many
SELECT code, room_name, expires_at, last_active_at FROM join_codes
WHERE target_kind = 'temp' AND revoked_at IS NULL;

-- name: TouchJoinCode :exec
UPDATE join_codes SET last_active_at = ? WHERE code = ?;

-- name: DeleteDeadJoinCodes :execrows
DELETE FROM join_codes WHERE revoked_at IS NOT NULL OR expires_at <= ?;

-- name: CreateGuest :exec
INSERT INTO guests (id, join_code, nickname, token_hash, ip, created_at, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: GetGuestByTokenHash :one
SELECT * FROM guests WHERE token_hash = ?;

-- name: GetGuest :one
SELECT * FROM guests WHERE id = ?;

-- name: ListGuestIDsByCode :many
SELECT id FROM guests WHERE join_code = ? AND kicked_at IS NULL;

-- name: KickGuest :exec
UPDATE guests SET kicked_at = ? WHERE id = ? AND kicked_at IS NULL;

-- name: DeleteGuest :exec
DELETE FROM guests WHERE id = ?;

-- name: DeleteExpiredGuests :execrows
DELETE FROM guests WHERE expires_at <= ? OR kicked_at IS NOT NULL;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= ?;
