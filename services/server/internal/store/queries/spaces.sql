-- name: CountSpaces :one
SELECT COUNT(*) FROM spaces;

-- name: CreateSpace :exec
INSERT INTO spaces (id, name, icon, owner_id, created_at) VALUES (?, ?, ?, ?, ?);

-- name: AddSpaceMember :exec
INSERT INTO space_members (space_id, user_id, role, joined_at) VALUES (?, ?, ?, ?)
ON CONFLICT (space_id, user_id) DO NOTHING;

-- name: ListSpaceIDs :many
SELECT id FROM spaces ORDER BY created_at;

-- name: ListUserSpaces :many
SELECT s.id, s.name, s.icon, m.role
FROM spaces s JOIN space_members m ON m.space_id = s.id
WHERE m.user_id = ?
ORDER BY s.created_at;

-- name: GetMemberRole :one
SELECT role FROM space_members WHERE space_id = ? AND user_id = ?;

-- name: CreateChannel :exec
INSERT INTO channels (id, space_id, kind, name, position, group_name, user_limit, voice_quality, created_at, created_by, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListChannels :many
SELECT c.id, c.space_id, c.kind, c.name, c.position, c.group_name, c.user_limit, c.voice_quality,
       c.created_by, c.expires_at, COALESCE(u.display_name, '') AS creator_name
FROM channels c LEFT JOIN users u ON u.id = c.created_by
WHERE c.space_id = ? ORDER BY c.position, c.created_at;

-- name: GetChannel :one
SELECT id, space_id, kind, name, user_limit, voice_quality, created_by, expires_at FROM channels WHERE id = ?;

-- name: UpdateChannel :exec
UPDATE channels SET name = ?, user_limit = ?, voice_quality = ?, expires_at = ? WHERE id = ?;

-- name: DeleteChannel :exec
DELETE FROM channels WHERE id = ?;

-- name: ListExpiredChannels :many
SELECT id, space_id, kind FROM channels WHERE expires_at IS NOT NULL AND expires_at <= ?;

-- name: CountActiveTempChannels :one
SELECT COUNT(*) FROM channels WHERE created_by = ? AND expires_at IS NOT NULL AND expires_at > ?;

-- name: NextChannelPosition :one
SELECT CAST(COALESCE(MAX(position), 0) + 1 AS INTEGER) FROM channels WHERE space_id = ?;

-- name: ListChannelsByCreator :many
SELECT c.id, c.space_id, c.kind, c.name, c.expires_at, c.created_at, s.name AS space_name
FROM channels c JOIN spaces s ON s.id = c.space_id
WHERE c.created_by = ? ORDER BY c.created_at DESC;

-- name: GetSpace :one
SELECT id, name, icon, owner_id, created_at FROM spaces WHERE id = ?;

-- name: UpdateSpace :exec
UPDATE spaces SET name = ?, icon = ? WHERE id = ?;

-- name: DeleteSpace :exec
DELETE FROM spaces WHERE id = ?;

-- name: AddAllUsersToSpace :exec
INSERT INTO space_members (space_id, user_id, role, joined_at)
SELECT ?, id, CASE WHEN site_role = 'member' THEN 'member' ELSE 'admin' END, ? FROM users
WHERE TRUE
ON CONFLICT (space_id, user_id) DO NOTHING;
