-- name: CreateAttachment :exec
INSERT INTO attachments (id, uploader, ext, bytes, width, height, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: AttachImage :execrows
UPDATE attachments SET message_id = ? WHERE id = ? AND uploader = ? AND message_id IS NULL;

-- name: ListMessageImages :many
SELECT id, message_id, ext, width, height FROM attachments
WHERE message_id IN (sqlc.slice(ids)) ORDER BY id;

-- name: ListImagesByAge :many
SELECT id, ext, bytes, created_at FROM attachments ORDER BY created_at, id;

-- name: DeleteAttachment :exec
DELETE FROM attachments WHERE id = ?;

-- name: DeleteUnattached :many
DELETE FROM attachments WHERE message_id IS NULL AND created_at < ? RETURNING id, ext;

-- name: DeleteEmptyMessages :execrows
DELETE FROM messages WHERE body = ''
  AND NOT EXISTS (SELECT 1 FROM attachments a WHERE a.message_id = messages.id);

-- name: ListAllImageIDs :many
SELECT id FROM attachments;

-- name: CountUploadsSince :one
SELECT count(*) FROM attachments WHERE uploader = ? AND created_at >= ?;

-- name: DeleteMessageImages :many
DELETE FROM attachments WHERE message_id = ? RETURNING id, ext;
