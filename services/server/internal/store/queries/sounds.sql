-- name: CreateSound :exec
INSERT INTO sounds (id, space_id, name, created_by, bytes, duration_ms, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ListSounds :many
SELECT id, name, created_by, duration_ms FROM sounds WHERE space_id = ? ORDER BY created_at, id;

-- name: CountSounds :one
SELECT count(*) FROM sounds WHERE space_id = ?;

-- name: GetSound :one
SELECT id, space_id, created_by FROM sounds WHERE id = ?;

-- name: DeleteSound :exec
DELETE FROM sounds WHERE id = ?;

-- name: ListAllSoundIDs :many
SELECT id FROM sounds;
