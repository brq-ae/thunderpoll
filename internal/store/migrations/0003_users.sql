CREATE TABLE users (
  id         INTEGER PRIMARY KEY,
  username   TEXT NOT NULL,        -- as the person typed it
  login      TEXT NOT NULL UNIQUE, -- the same name in one fixed form, for comparing
  password   TEXT NOT NULL,        -- only a slow, salted hash
  admin      INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
) STRICT;

-- Sessions now belong to a person. Those opened with the old shared code end.
DROP TABLE host_sessions;
CREATE TABLE sessions (
  token      BLOB PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
