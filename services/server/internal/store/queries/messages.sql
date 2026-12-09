-- name: CreateMessage :exec
INSERT INTO messages (id, channel_id, room_name, author_id, author_name, body, reply_to, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetMessage :one
SELECT * FROM messages WHERE id = ? AND deleted_at IS NULL;

-- name: ListChannelMessages :many
SELECT * FROM messages
WHERE channel_id = ? AND id < ? AND deleted_at IS NULL
ORDER BY id DESC LIMIT ?;

-- name: ListRoomMessages :many
SELECT * FROM messages
WHERE room_name = ? AND id < ? AND deleted_at IS NULL
ORDER BY id DESC LIMIT ?;

-- name: DeleteMessage :exec
UPDATE messages SET deleted_at = ?, body = '' WHERE id = ?;

-- name: DeleteRoomMessages :execrows
DELETE FROM messages WHERE room_name = ?;

-- name: AddReaction :exec
INSERT INTO reactions (message_id, author_id, emoji) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: RemoveReaction :exec
DELETE FROM reactions WHERE message_id = ? AND author_id = ? AND emoji = ?;

-- name: ListReactions :many
SELECT message_id, author_id, emoji FROM reactions
WHERE message_id IN (sqlc.slice('ids'));

-- name: CountTextChannels :one
SELECT count(*) FROM channels WHERE space_id = ? AND kind = 'text';
