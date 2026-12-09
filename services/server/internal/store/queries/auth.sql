-- name: CountOwners :one
SELECT COUNT(*) FROM users WHERE site_role = 'owner';

-- name: CreateUser :exec
INSERT INTO users (id, username, display_name, pw_hash, site_role, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetUser :one
SELECT id, username, display_name, avatar_url, site_role
FROM users WHERE id = ? AND disabled_at IS NULL;

-- name: CreateSession :exec
INSERT INTO sessions (id, user_id, token_hash, ua, ip, created_at, last_seen_at, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetSessionByTokenHash :one
SELECT id, user_id, last_seen_at, expires_at FROM sessions WHERE token_hash = ?;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = ?;

-- name: GetUserByUsername :one
SELECT id, pw_hash, disabled_at FROM users WHERE username = ?;
