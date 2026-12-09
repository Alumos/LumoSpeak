-- +goose Up
CREATE TABLE messages (
    id          TEXT PRIMARY KEY,
    channel_id  TEXT REFERENCES channels(id) ON DELETE CASCADE, -- 文字频道消息
    room_name   TEXT,                                           -- 语音房间侧边聊天，二选一
    author_id   TEXT NOT NULL,  -- LiveKit 身份：u:<user_id> | guest:<guest_id>
    author_name TEXT NOT NULL,  -- 发言时的名字快照（访客记录删除后仍能显示）
    body        TEXT NOT NULL,
    reply_to    TEXT,
    created_at  INTEGER NOT NULL,
    deleted_at  INTEGER,
    CHECK ((channel_id IS NULL) <> (room_name IS NULL))
);
CREATE INDEX messages_channel ON messages(channel_id, id) WHERE channel_id IS NOT NULL;
CREATE INDEX messages_room ON messages(room_name, id) WHERE room_name IS NOT NULL;
CREATE INDEX messages_created ON messages(created_at);

CREATE TABLE reactions (
    message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    author_id  TEXT NOT NULL,
    emoji      TEXT NOT NULL,
    PRIMARY KEY (message_id, author_id, emoji)
);

-- +goose Down
DROP TABLE reactions;
DROP TABLE messages;
