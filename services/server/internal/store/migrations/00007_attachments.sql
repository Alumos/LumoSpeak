-- +goose Up
-- 聊天图片。上传时 message_id 为空，发消息时挂上；一小时内没挂上的由清理任务删掉。
CREATE TABLE attachments (
    id         TEXT PRIMARY KEY,
    message_id TEXT REFERENCES messages(id) ON DELETE CASCADE,
    uploader   TEXT NOT NULL,  -- LiveKit 身份：u:<user_id> | guest:<guest_id>
    ext        TEXT NOT NULL,  -- webp | jpg
    bytes      INTEGER NOT NULL,
    width      INTEGER NOT NULL,
    height     INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX attachments_message ON attachments(message_id);
CREATE INDEX attachments_created ON attachments(created_at);

-- +goose Down
DROP TABLE attachments;
