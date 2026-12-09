-- +goose Up
CREATE TABLE join_codes (
    code           TEXT PRIMARY KEY,
    pw_hash        TEXT,
    target_kind    TEXT NOT NULL CHECK (target_kind IN ('temp', 'channel')),
    channel_id     TEXT REFERENCES channels(id) ON DELETE CASCADE,
    room_name      TEXT NOT NULL,
    title          TEXT NOT NULL DEFAULT '',
    created_by     TEXT REFERENCES users(id) ON DELETE SET NULL,
    max_guests     INTEGER NOT NULL DEFAULT 0, -- 0 = 不限
    guest_perms    TEXT NOT NULL DEFAULT '{"speak":true}',
    expires_at     INTEGER NOT NULL,
    revoked_at     INTEGER,
    last_active_at INTEGER NOT NULL, -- 临时房间最后一次有人在的时间，用于空闲销毁
    created_at     INTEGER NOT NULL
);
CREATE INDEX join_codes_room ON join_codes(room_name);

CREATE TABLE guests (
    id         TEXT PRIMARY KEY,
    join_code  TEXT NOT NULL REFERENCES join_codes(code) ON DELETE CASCADE,
    nickname   TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    ip         TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    kicked_at  INTEGER
);
CREATE INDEX guests_code ON guests(join_code);

-- +goose Down
DROP TABLE guests;
DROP TABLE join_codes;
