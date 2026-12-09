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
INSERT INTO channels (id, space_id, kind, name, position, group_name, user_limit, voice_quality, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListChannels :many
SELECT id, space_id, kind, name, position, group_name, user_limit, voice_quality
FROM channels WHERE space_id = ? ORDER BY position, created_at;

-- name: GetChannel :one
SELECT id, space_id, kind, name, user_limit, voice_quality FROM channels WHERE id = ?;
