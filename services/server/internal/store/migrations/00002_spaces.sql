-- +goose Up
CREATE TABLE invites (
  code        TEXT PRIMARY KEY,
  created_by  TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  max_uses    INTEGER,            -- NULL = 不限次数
  used_count  INTEGER NOT NULL DEFAULT 0,
  expires_at  INTEGER,            -- NULL = 不过期
  revoked_at  INTEGER,
  created_at  INTEGER NOT NULL
);

CREATE TABLE invite_uses (
  code    TEXT NOT NULL REFERENCES invites(code) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  used_at INTEGER NOT NULL
);
CREATE INDEX invite_uses_code ON invite_uses(code);

CREATE TABLE spaces (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  icon       TEXT NOT NULL DEFAULT '',
  owner_id   TEXT NOT NULL REFERENCES users(id),
  created_at INTEGER NOT NULL
);

CREATE TABLE space_members (
  space_id  TEXT NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
  user_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role      TEXT NOT NULL CHECK (role IN ('admin', 'member')),
  joined_at INTEGER NOT NULL,
  PRIMARY KEY (space_id, user_id)
);
CREATE INDEX space_members_user ON space_members(user_id);

CREATE TABLE channels (
  id            TEXT PRIMARY KEY,
  space_id      TEXT NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL CHECK (kind IN ('text', 'voice')),
  name          TEXT NOT NULL,
  position      INTEGER NOT NULL DEFAULT 0,
  group_name    TEXT NOT NULL DEFAULT '',
  user_limit    INTEGER NOT NULL DEFAULT 0,   -- 0 = 不限
  voice_quality TEXT NOT NULL DEFAULT 'standard' CHECK (voice_quality IN ('standard', 'hd')),
  created_at    INTEGER NOT NULL
);
CREATE INDEX channels_space ON channels(space_id, position);

-- +goose Down
DROP TABLE channels;
DROP TABLE space_members;
DROP TABLE spaces;
DROP TABLE invite_uses;
DROP TABLE invites;
