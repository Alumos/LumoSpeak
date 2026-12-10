-- name: ListUsersAdmin :many
SELECT u.id, u.username, u.display_name, u.avatar_url, u.site_role, u.created_at, u.disabled_at,
       CAST(COALESCE((SELECT MAX(s.last_seen_at) FROM sessions s WHERE s.user_id = u.id), 0) AS INTEGER) AS last_seen_at
FROM users u ORDER BY u.created_at;

-- name: GetUserAdmin :one
SELECT id, username, display_name, avatar_url, site_role, created_at, disabled_at FROM users WHERE id = ?;

-- name: SetUserRole :exec
UPDATE users SET site_role = ? WHERE id = ?;

-- name: SetUserDisabled :exec
UPDATE users SET disabled_at = ? WHERE id = ?;

-- name: DeleteAllUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: DeleteSessionByID :execrows
DELETE FROM sessions WHERE id = ?;

-- name: ListActiveJoinCodes :many
SELECT j.code, j.title, j.target_kind, j.room_name, j.expires_at, j.max_guests, j.created_at,
       CAST(j.pw_hash IS NOT NULL AS INTEGER) AS has_password,
       COALESCE(j.channel_id, '') AS channel_id,
       COALESCE(c.name, '') AS channel_name, COALESCE(s.name, '') AS space_name,
       COALESCE(u.display_name, '') AS creator_name
FROM join_codes j
LEFT JOIN channels c ON c.id = j.channel_id
LEFT JOIN spaces s ON s.id = c.space_id
LEFT JOIN users u ON u.id = j.created_by
WHERE j.revoked_at IS NULL AND j.expires_at > ?
ORDER BY j.created_at DESC;

-- name: InsertAdminLog :exec
INSERT INTO admin_log (id, at, actor_id, actor_name, action, target, detail) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ListAdminLog :many
SELECT id, at, actor_name, action, target, detail FROM admin_log ORDER BY at DESC, id DESC LIMIT ?;

-- name: DeleteOldAdminLog :exec
DELETE FROM admin_log WHERE at < ?;

-- name: ReassignSpaceOwner :exec
UPDATE spaces SET owner_id = ? WHERE owner_id = ?;

-- name: DeleteUser :exec
DELETE FROM users WHERE id = ?;
