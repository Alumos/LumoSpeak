-- name: CreateInvite :exec
INSERT INTO invites (code, created_by, max_uses, expires_at, created_at) VALUES (?, ?, ?, ?, ?);

-- name: ListInvites :many
SELECT i.code, i.max_uses, i.used_count, i.expires_at, i.revoked_at, i.created_at, u.display_name AS created_by_name
FROM invites i JOIN users u ON u.id = i.created_by
ORDER BY i.created_at DESC;

-- name: GetInvite :one
SELECT code, max_uses, used_count, expires_at, revoked_at FROM invites WHERE code = ?;

-- name: UseInvite :execrows
UPDATE invites SET used_count = used_count + 1
WHERE code = ? AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > ?)
  AND (max_uses IS NULL OR used_count < max_uses);

-- name: RecordInviteUse :exec
INSERT INTO invite_uses (code, user_id, used_at) VALUES (?, ?, ?);

-- name: RevokeInvite :execrows
UPDATE invites SET revoked_at = ? WHERE code = ? AND revoked_at IS NULL;

-- name: GetSetting :one
SELECT value FROM settings WHERE key = ?;
